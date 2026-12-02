package library

import (
	"context"
	"database/sql"
	"errors"

	"knowflick.local/workbench-go/internal/errtext"
)

// TombstoneUpdate 说清这次同步状态推进要怎么处理删除态（墓碑）。
//
// 为什么不能用一个 *int64：nil 既可能表示「这次是普通写，别动删除态」，
// 也可能表示「恢复，明确清掉墓碑」——两种含义相反，混用会让
// **编辑一篇仍在回收站的笔记把墓碑抹掉**：笔记还是删除态，
// 但推出去的分片不再带 deletedAt，另一端就把它当成一次普通编辑，
// 删除永远传不过去。
//
// 三态各自对应一条真实路径：
//   - TombstoneKeep：普通内容编辑，保留现有墓碑；
//   - TombstoneSet：删除，写入删除时间；
//   - TombstoneClear：回收站恢复，明确清掉墓碑。
type TombstoneUpdate struct {
	// value 非 nil 时表示写入这个删除时间；nil 表示没有墓碑。
	value *int64
	// clear 为 true 时表示「明确清空」，与 value==nil 但不是 KEEP 的情形区分开。
	clear bool
	// keep 为 true 时表示「保留现有值」，不写任何东西。
	keep bool
}

// TombstoneKeep 保留现有删除态（普通内容编辑用）。
var TombstoneKeep = TombstoneUpdate{keep: true}

// TombstoneClear 明确清空删除态（回收站恢复用）。
var TombstoneClear = TombstoneUpdate{clear: true}

// TombstoneSet 写入某个删除时间（删除时用）。
func TombstoneSet(at int64) TombstoneUpdate {
	return TombstoneUpdate{value: &at}
}

// resolve 算出这次推进后删除态该是什么。
//
// current 是库里现有的值（新建行时传 nil）。
func (t TombstoneUpdate) resolve(current sql.NullInt64) *int64 {
	switch {
	case t.keep:
		if !current.Valid {
			return nil
		}
		value := current.Int64
		return &value
	case t.clear:
		return nil
	default:
		return t.value
	}
}

// markDeletedTx 在调用方事务里给实体写墓碑并推进同步版本。
//
// 与 ensureSyncState 的区别：这里要**明确**把 deleted_at 写进去。
// 它只在「删除」这一条路径上被调，所以不需要额外的标志位——
// 调用点本身就说明了意图（而 ensureSyncState 是通用写路径，不能猜）。
func markDeletedTx(ctx context.Context, tx *sql.Tx, kind, id string, now int64) error {
	if exists, err := tableExistsTx(ctx, tx, "sync_state"); err != nil {
		return errtext.Wrap("检查同步表失败", err)
	} else if !exists {
		// 老库没有同步表：删除照常成功。同步是附加能力，不是删除的前置条件。
		return nil
	}
	device, err := deviceInTx(ctx, tx)
	if err != nil {
		return err
	}
	_, err = ensureSyncState(ctx, tx, kind, id, device, now, TombstoneSet(now))
	return err
}

// clearDeletedTx 在调用方事务里清掉墓碑并推进同步版本（回收站恢复时调）。
func clearDeletedTx(ctx context.Context, tx *sql.Tx, kind, id string, now int64) error {
	if exists, err := tableExistsTx(ctx, tx, "sync_state"); err != nil {
		return errtext.Wrap("检查同步表失败", err)
	} else if !exists {
		return nil
	}
	device, err := deviceInTx(ctx, tx)
	if err != nil {
		return err
	}
	_, err = ensureSyncState(ctx, tx, kind, id, device, now, TombstoneClear)
	return err
}

// deviceInTx 在调用方事务内读本机设备标识。
// 单独抽出来是因为删除与恢复两条路径都要它，而两边都不能调
// CurrentDeviceID（那个会再开一个事务，在已开的事务里会死锁或读到旧快照）。
func deviceInTx(ctx context.Context, tx *sql.Tx) (string, error) {
	var device string
	err := tx.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", localDeviceKey).Scan(&device)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", errtext.Wrap("读取本机设备标识失败", err)
	}
	// 还没登记设备身份时用空串占位：这不是「没同步过」，只是身份还没初始化。
	return device, nil
}

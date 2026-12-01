package library

import (
	"context"
	"database/sql"
	"errors"

	"knowflick.local/workbench-go/internal/errtext"
)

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
	_, err = ensureSyncState(ctx, tx, kind, id, device, now, &now)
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
	_, err = ensureSyncState(ctx, tx, kind, id, device, now, nil)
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

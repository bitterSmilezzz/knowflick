package feeds

import (
	"context"
	"database/sql"
	"errors"
)

// PruneOldItems 按各订阅源的保留天数删除未被收藏的旧条目：
// 已收藏（saved）的条目永不自动清理；archive/read/unread 超过保留期才删。
// 返回清理的条目总数。
func PruneOldItems(ctx context.Context, db *sql.DB, now int64) (int, error) {
	if db == nil {
		return 0, errors.New("清理旧条目需要数据库连接")
	}
	sources, err := ListSources(ctx, db, true)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, source := range sources {
		if source.RetentionDays <= 0 {
			continue
		}
		cutoff := now - int64(source.RetentionDays)*24*60*60*1000
		result, err := db.ExecContext(ctx,
			`DELETE FROM feed_items WHERE source_id = ? AND state <> ?
			 AND COALESCE(NULLIF(published_at, 0), fetched_at) < ?`,
			source.ID, ItemSaved, cutoff)
		if err != nil {
			return total, err
		}
		removed, err := result.RowsAffected()
		if err != nil {
			return total, err
		}
		total += int(removed)
	}
	return total, nil
}

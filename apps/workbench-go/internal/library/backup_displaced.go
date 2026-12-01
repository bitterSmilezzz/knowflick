package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
)

// captureDisplacedRevisions 读被「采用远端」覆盖掉的本地历史（P3-1.3）。
//
// 为什么必须进备份：这些行是用户**真正丢掉**的那一版内容，留在库里可查、
// 可复制，但备份带不走——换一台机器就永久丢失。
// 返回 nil 表示没有；调用方据此决定是否抬版本（与 v15 note_meta 同一口径）。
func captureDisplacedRevisions(ctx context.Context, tx *sql.Tx) (json.RawMessage, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT note_id, revision, title, body_md, saved_at FROM sync_displaced_revisions
		ORDER BY note_id, revision`)
	if err != nil {
		// 表不存在不是错误：没有同步表的旧库本来就没有被覆盖历史。
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, errtext.Wrap("读取被覆盖的笔记修订失败", err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var noteID, title, body string
		var revision, savedAt int64
		if err := rows.Scan(&noteID, &revision, &title, &body, &savedAt); err != nil {
			return nil, errtext.Wrap("读取被覆盖的笔记修订失败", err)
		}
		out = append(out, map[string]any{
			"noteId": noteID, "revision": revision, "title": title, "bodyMd": body, "savedAt": savedAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, errtext.Wrap("读取被覆盖的笔记修订失败", err)
	}
	// 空表必须当作「没有」，返回 nil 而不是 "[]"：
	// 写入端用 len(...) > 0 判断「有没有被覆盖历史」，若这里回一个空数组，
	// 它会被当成「有数据」，然后解析出 0 条并报「结构无效」——
	// 实测就是这么让三处既有备份用例同时变红的。
	if len(out) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, errtext.Wrap("编码被覆盖的笔记修订失败", err)
	}
	return encoded, nil
}

package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
)

// 嵌套标签（P2-4）。
//
// 标签用完整路径表达层级：「工作/项目A/会议」以 '/' 分段。**同名不同父是不同标签**
// （「工作/会议」与「生活/会议」是两个），所以身份是 path 而不是末段名字。
// 改名重写路径前缀、关联按 tag id 走 —— 这就是「批量改名不丢关联」。
//
// 兼容窗口：旧 notes.tags_json 暂不删除（老版本客户端只认它），读时以 note_tags 为准，
// 写时双写。迁移完成后才切读。这是已知的，不是遗漏。

// 层级深度上限：超过就拒绝，避免造出无法浏览的深链。
const maxTagDepth = 8

type Tag struct {
	ID       string  `json:"id"`
	Path     string  `json:"path"`
	ParentID *string `json:"parentId"`
}

// normalizeTagPath 校验并规整标签路径。
//
// 拒绝空段（"a//b"）、前导或尾部分隔符、以及超过深度上限的路径——
// 这些都会让层级浏览出现「看不见的节点」。
func normalizeTagPath(raw string) (string, error) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "", errors.New("标签不能为空，请填写一个名字")
	}
	segments := strings.Split(path, "/")
	if len(segments) > maxTagDepth {
		return "", fmt.Errorf("标签层级最多 %d 级，请减少层级后再保存", maxTagDepth)
	}
	for _, segment := range segments {
		if strings.TrimSpace(segment) == "" {
			return "", errors.New("标签路径里不能有空层级（如「工作//会议」），请检查斜杠")
		}
	}
	return strings.Join(segments, "/"), nil
}

// ensureTagPath 在事务里保证整条路径的每一级都存在，返回末级标签 id。
//
// 为什么逐级建：只建末级会让上级缺失，层级浏览就断链；而且父级 id 是外键。
func ensureTagPath(ctx context.Context, tx *sql.Tx, path string, now int64) (string, error) {
	segments := strings.Split(path, "/")
	var parentID any
	current := ""
	lastID := ""
	for _, segment := range segments {
		if current == "" {
			current = segment
		} else {
			current = current + "/" + segment
		}
		var id string
		err := tx.QueryRowContext(ctx, "SELECT id FROM tags WHERE path = ?", current).Scan(&id)
		if err == nil {
			lastID = id
			parentID = id
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", errtext.Wrap("读取标签失败", err)
		}
		id = "tag-" + hashTagPath(current)
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO tags (id, path, parent_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
			id, current, parentID, now, now); err != nil {
			return "", errtext.Wrap("新增标签失败", err)
		}
		lastID = id
		parentID = id
	}
	return lastID, nil
}

// hashTagPath 由路径生成稳定 id：同一路径重复创建得到同一个 id，
// 也让迁移与「建标签」共用一套身份规则。
func hashTagPath(path string) string {
	// 简单的确定性散列即可：id 只要稳定唯一，不需要对抗性。
	var sum uint64 = 1469598103934665603
	for _, r := range path {
		sum ^= uint64(r)
		sum *= 1099511628211
	}
	return fmt.Sprintf("%016x", sum)
}

// ListTags 列出全部标签，按路径排序（层级浏览按前缀折叠即可）。
func (l *Library) ListTags(ctx context.Context) ([]Tag, error) {
	items := make([]Tag, 0)
	if !l.hasTags {
		return items, nil
	}
	rows, err := l.db.QueryContext(ctx, "SELECT id, path, parent_id FROM tags ORDER BY path")
	if err != nil {
		return nil, errtext.Wrap("读取标签失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item Tag
		var parent sql.NullString
		if err := rows.Scan(&item.ID, &item.Path, &parent); err != nil {
			return nil, errtext.Wrap("读取标签失败", err)
		}
		if parent.Valid {
			value := parent.String
			item.ParentID = &value
		}
		items = append(items, item)
	}
	return items, errtext.Wrap("读取标签失败", rows.Err())
}

// CreateTag 建标签（逐级补齐父级）。已存在则返回现有 id，不报错——
// 用户重复建同一个标签不是错误，只是没有新东西要建。
func (l *Library) CreateTag(ctx context.Context, path string, now int64) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	normalized, err := normalizeTagPath(path)
	if err != nil {
		return "", err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return "", errtext.Wrap("无法开始新增标签", err)
	}
	defer tx.Rollback()
	id, err := ensureTagPath(ctx, tx, normalized, now)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", errtext.Wrap("新增标签失败", err)
	}
	return id, nil
}

// RenameTag 把标签改名，其下所有子标签的路径前缀**一并改写**。
//
// 关联一张不动：note_tags 按 tag id 关联，改 path 不影响关系——
// 这正是「批量改名不丢笔记」的落地方式。删旧建新会丢关联，所以不能用那种写法。
func (l *Library) RenameTag(ctx context.Context, id, newPath string, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	normalized, err := normalizeTagPath(newPath)
	if err != nil {
		return 0, err
	}
	var oldPath string
	if err := l.db.QueryRowContext(ctx, "SELECT path FROM tags WHERE id = ?", id).Scan(&oldPath); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, errors.New("找不到要改名的标签，请刷新后重试")
		}
		return 0, errtext.Wrap("读取标签失败", err)
	}
	if oldPath == normalized {
		return 0, nil
	}
	// 新名字不能与已有的另一棵树冲突（否则合并两棵树，语义不明）。
	var conflict int
	if err := l.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM tags WHERE path = ? AND id <> ?", normalized, id).Scan(&conflict); err != nil {
		return 0, errtext.Wrap("检查标签名冲突失败", err)
	}
	if conflict > 0 {
		return 0, errors.New("已有同名标签，请换一个名字或在原标签下加子级")
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errtext.Wrap("无法开始标签改名", err)
	}
	defer tx.Rollback()
	// 子树：自身 + 所有以 "oldPath/" 开头的后代。
	//
	// 为什么在 Go 侧算新路径、再按 id 逐行更新，而不是一条 SQL 用 substr 截前缀：
	// ① Go 的 len() 按**字节**、SQLite 的 substr/length 按**字符**，中文路径会截错位；
	// ② SQLite 逐行执行 UPDATE，中间态可能与已有 path 撞 UNIQUE（工作→职业 时
	//    「职业/项目A」恰好存在）。逐行改成**不冲突的目标值**再写入，两步都避开了。
	prefix := oldPath + "/"
	type subtree struct{ id, path string }
	var rows []subtree
	sub, err := tx.QueryContext(ctx,
		"SELECT id, path FROM tags WHERE path = ? OR path LIKE ? ORDER BY length(path) DESC",
		oldPath, prefix+"%")
	if err != nil {
		return 0, errtext.Wrap("读取标签子树失败", err)
	}
	for sub.Next() {
		var item subtree
		if err := sub.Scan(&item.id, &item.path); err != nil {
			sub.Close()
			return 0, errtext.Wrap("读取标签子树失败", err)
		}
		rows = append(rows, item)
	}
	sub.Close()
	if err := sub.Err(); err != nil {
		return 0, errtext.Wrap("读取标签子树失败", err)
	}
	// 先全部清空 parent_id：改路径期间外键不该指向旧关系。
	if _, err := tx.ExecContext(ctx, "UPDATE tags SET parent_id = NULL WHERE path = ? OR path LIKE ?",
		oldPath, prefix+"%"); err != nil {
		return 0, errtext.Wrap("标签改名失败", err)
	}
	// 按深度从深到浅更新，且写入的是**最终目标路径**（不是中间态）。
	changed := 0
	for _, item := range rows {
		next := normalized + strings.TrimPrefix(item.path, oldPath)
		if _, err := tx.ExecContext(ctx,
			"UPDATE tags SET path = ?, updated_at = ? WHERE id = ?", next, now, item.id); err != nil {
			return 0, errtext.Wrap("标签改名失败", err)
		}
		changed++
	}
	// 重算 parent_id：按新路径的最长前缀找父级。
	if _, err := tx.ExecContext(ctx, `UPDATE tags SET parent_id = (
            SELECT p.id FROM tags p
            WHERE p.path <> tags.path
              AND substr(tags.path, 1, length(p.path) + 1) = p.path || '/'
            ORDER BY length(p.path) DESC LIMIT 1
        ) WHERE path = ? OR path LIKE ?`, normalized, normalized+"/%"); err != nil {
		return 0, errtext.Wrap("标签层级重算失败", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, errtext.Wrap("标签改名失败", err)
	}
	return int(changed), nil
}

func lastSegment(path string) string {
	if index := strings.LastIndex(path, "/"); index >= 0 {
		return path[index+1:]
	}
	return path
}

// DeleteTag 删标签。子标签**升为顶级**，不连坐删除——用户的标签不该因为删父级而消失。
func (l *Library) DeleteTag(ctx context.Context, id string, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	var path string
	if err := l.db.QueryRowContext(ctx, "SELECT path FROM tags WHERE id = ?", id).Scan(&path); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("找不到要删除的标签，请刷新后重试")
		}
		return errtext.Wrap("读取标签失败", err)
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return errtext.Wrap("无法开始删除标签", err)
	}
	defer tx.Rollback()
	// 先把子标签升为顶级（parent_id 置空），再删父级；外键是 ON DELETE CASCADE，
	// 不先提升就会把整棵子树连坐删掉。
	if _, err := tx.ExecContext(ctx,
		"UPDATE tags SET parent_id = NULL, updated_at = ? WHERE parent_id = ?", now, id); err != nil {
		return errtext.Wrap("提升子标签失败", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM tags WHERE id = ?", id); err != nil {
		return errtext.Wrap("删除标签失败", err)
	}
	if err := tx.Commit(); err != nil {
		return errtext.Wrap("删除标签失败", err)
	}
	return nil
}

// SetNoteTags 用路径列表设定一条笔记的标签，并**双写** tags_json（兼容窗口）。
func (l *Library) SetNoteTags(ctx context.Context, noteID string, paths []string, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	var live int
	if err := l.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM notes WHERE id = ? AND is_deleted = 0)", noteID).Scan(&live); err != nil {
		return 0, errtext.Wrap("检查笔记归属失败", err)
	}
	if live == 0 {
		return 0, errors.New("找不到要打标签的笔记，请刷新或从回收站恢复后重试")
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errtext.Wrap("无法开始保存标签", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM note_tags WHERE note_id = ?", noteID); err != nil {
		return 0, errtext.Wrap("清除标签关联失败", err)
	}
	normalized := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, raw := range paths {
		path, err := normalizeTagPath(raw)
		if err != nil {
			return 0, err
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		id, err := ensureTagPath(ctx, tx, path, now)
		if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO note_tags (note_id, tag_id) VALUES (?, ?) ON CONFLICT DO NOTHING", noteID, id); err != nil {
			return 0, errtext.Wrap("保存标签关联失败", err)
		}
		normalized = append(normalized, path)
	}
	// 双写 tags_json：老版本客户端只认它，备份回退不能丢标签。
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return 0, errtext.Wrap("编码标签失败", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE notes SET tags_json = ?, updated_at = ? WHERE id = ?", string(encoded), now, noteID); err != nil {
		return 0, errtext.Wrap("写入标签兼容字段失败", err)
	}
	// **标签变更也要推进同步版本**（2026-12-14 修，独立审查发现）：
	// 原来写完 note_tags 与 tags_json 就直接 Commit，sync_state 不动——
	// 于是「改标签」在界面上显示同步成功，另一台机器永远收不到。
	// sync_state.go 的注释本就写着「各写入路径（Upsert / Delete / SetNoteTags /
	// 建属性…）在同一事务里调它」，这里是漏掉的调用点之一。
	if err := touchSyncStateTx(ctx, tx, "note", noteID, now); err != nil {
		return 0, errtext.Wrap("推进同步版本失败", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, errtext.Wrap("保存标签失败", err)
	}
	return len(normalized), nil
}

// NativeNoteTags 读一条笔记的标签路径（读时以 note_tags 为准）。
func (l *Library) NativeNoteTags(ctx context.Context, noteID string) ([]string, error) {
	items := make([]string, 0)
	if !l.hasTags {
		return items, nil
	}
	rows, err := l.db.QueryContext(ctx, `
        SELECT t.path FROM note_tags nt JOIN tags t ON t.id = nt.tag_id
        JOIN notes n ON n.id = nt.note_id AND n.is_deleted = 0
        WHERE nt.note_id = ? ORDER BY t.path`, noteID)
	if err != nil {
		return nil, errtext.Wrap("读取笔记标签失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, errtext.Wrap("读取笔记标签失败", err)
		}
		items = append(items, path)
	}
	return items, errtext.Wrap("读取笔记标签失败", rows.Err())
}

// MigrateLegacyTags 把 notes.tags_json 里的扁平标签迁到 tags / note_tags。
//
// 无损要求：原有每个标签都要在 note_tags 里有对应行；tags_json **不删除**
// （老版本客户端只认它）。幂等：重复执行不产生重复关联。
func (l *Library) MigrateLegacyTags(ctx context.Context, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errtext.Wrap("无法开始迁移标签", err)
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
        SELECT id, tags_json FROM notes
        WHERE tags_json <> '[]' AND tags_json <> ''`)
	if err != nil {
		return 0, errtext.Wrap("读取旧标签失败", err)
	}
	type legacy struct{ id, tags string }
	batch := make([]legacy, 0)
	for rows.Next() {
		var item legacy
		if err := rows.Scan(&item.id, &item.tags); err != nil {
			rows.Close()
			return 0, errtext.Wrap("读取旧标签失败", err)
		}
		batch = append(batch, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, errtext.Wrap("读取旧标签失败", err)
	}
	links := 0
	for _, note := range batch {
		var paths []string
		if err := json.Unmarshal([]byte(note.tags), &paths); err != nil {
			// 旧数据损坏不该让整次迁移失败：跳过这一条，其余照迁。
			continue
		}
		for _, raw := range paths {
			path, err := normalizeTagPath(raw)
			if err != nil {
				continue
			}
			id, err := ensureTagPath(ctx, tx, path, now)
			if err != nil {
				return 0, err
			}
			inserted, err := tx.ExecContext(ctx,
				"INSERT INTO note_tags (note_id, tag_id) VALUES (?, ?) ON CONFLICT DO NOTHING", note.id, id)
			if err != nil {
				return 0, errtext.Wrap("迁移标签关联失败", err)
			}
			// 只数真正新增的关联：无条件 links++ 会让「重复迁移」永远报非零，
			// 而幂等正是这条迁移的验收要求。
			if rows, err := inserted.RowsAffected(); err == nil && rows > 0 {
				links++
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, errtext.Wrap("迁移标签失败", err)
	}
	return links, nil
}

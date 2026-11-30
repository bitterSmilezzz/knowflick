package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
)

// 笔记别名（P2-3）。
//
// 别名与标题同权参与检索，但**标题仍唯一**；别名允许与他人别名重名——
// 重名时搜索返回多条，不静默取第一条（用户搜「周会」可能真的有两篇周会记录）。
//
// 别名并进 fts_notes 的**同一次查询**：写入时把别名拼进 body 列，
// 不另起一张 FTS 表。中文两字别名（「周会」）只走 FTS5 会落空，所以必须有 LIKE 兜底
// ——与既有笔记检索同一口径。

// 别名长度上限：只是防手滑贴进一整段正文。
const maxAliasRunes = 60

func validateAlias(alias string) (string, error) {
	trimmed := strings.TrimSpace(alias)
	if trimmed == "" {
		return "", errors.New("别名不能为空，请填写一个常用叫法")
	}
	if len([]rune(trimmed)) > maxAliasRunes {
		return "", fmt.Errorf("别名太长（上限 %d 个字），请缩短后再保存", maxAliasRunes)
	}
	return trimmed, nil
}

// aliasIndexSuffix 生成拼进 FTS body 列的别名片段。
//
// 为什么拼进 body 而不是给 fts5 加一列：fts5 建表语句是既有库的契约，
// 加列要重建索引；拼进 body 更省，语义上也合理——「按别名能搜到」与
// 「正文里出现这个词能搜到」对用户是同一件事。
func aliasIndexSuffix(aliases []string) string {
	if len(aliases) == 0 {
		return ""
	}
	return "\n" + strings.Join(aliases, " ")
}

// syncNoteFTSWithAliases 重建一篇笔记的 FTS 行，把别名附在 body 之后。
func syncNoteFTSWithAliases(ctx context.Context, tx *sql.Tx, noteID, title, body string, deleted bool) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM fts_notes WHERE note_id=?1", noteID); err != nil {
		return err
	}
	if deleted {
		return nil
	}
	aliases, err := noteAliasesIn(ctx, tx, noteID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO fts_notes (note_id, title, body) VALUES (?1,?2,?3)",
		noteID, title, body+aliasIndexSuffix(aliases))
	return err
}

func noteAliasesIn(ctx context.Context, tx *sql.Tx, noteID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT alias FROM note_aliases WHERE note_id = ? ORDER BY created_at, alias", noteID)
	if err != nil {
		return nil, errtext.Wrap("读取别名失败", err)
	}
	defer rows.Close()
	items := make([]string, 0)
	for rows.Next() {
		var alias string
		if err := rows.Scan(&alias); err != nil {
			return nil, errtext.Wrap("读取别名失败", err)
		}
		items = append(items, alias)
	}
	return items, errtext.Wrap("读取别名失败", rows.Err())
}

// NoteAliases 列出一条笔记的别名。
func (l *Library) NoteAliases(ctx context.Context, noteID string) ([]string, error) {
	items := make([]string, 0)
	if !l.hasAliases {
		return items, nil
	}
	rows, err := l.db.QueryContext(ctx, `
        SELECT a.alias FROM note_aliases a
        JOIN notes n ON n.id = a.note_id AND n.is_deleted = 0
        WHERE a.note_id = ? ORDER BY a.created_at, a.alias`, noteID)
	if err != nil {
		return nil, errtext.Wrap("读取别名失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var alias string
		if err := rows.Scan(&alias); err != nil {
			return nil, errtext.Wrap("读取别名失败", err)
		}
		items = append(items, alias)
	}
	return items, errtext.Wrap("读取别名失败", rows.Err())
}

// AddNoteAlias 给笔记加一个别名，并**在同一个事务里重建该笔记的 FTS 行**。
//
// 不重建索引的话，别名要等下次保存笔记才生效——用户加了别名搜不到，
// 而界面明明显示已经加上了。
func (l *Library) AddNoteAlias(ctx context.Context, noteID, alias string, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	if !l.hasAliases {
		return errors.New("资料库还没有别名表，请先打开一次资料库让应用建表")
	}
	normalized, err := validateAlias(alias)
	if err != nil {
		return err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return errtext.Wrap("无法开始新增别名", err)
	}
	defer tx.Rollback()
	var live int
	if err := tx.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM notes WHERE id = ? AND is_deleted = 0)", noteID).Scan(&live); err != nil {
		return errtext.Wrap("检查笔记归属失败", err)
	}
	if live == 0 {
		return errors.New("找不到要加别名的笔记，请刷新或从回收站恢复后重试")
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO note_aliases (note_id, alias, created_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING",
		noteID, normalized, now); err != nil {
		return errtext.Wrap("新增别名失败", err)
	}
	var title, body string
	if err := tx.QueryRowContext(ctx,
		"SELECT title, body_md FROM notes WHERE id = ?", noteID).Scan(&title, &body); err != nil {
		return errtext.Wrap("读取笔记失败", err)
	}
	if err := syncNoteFTSWithAliases(ctx, tx, noteID, title, body, false); err != nil {
		return errtext.Wrap("重建笔记索引失败", err)
	}
	if err := tx.Commit(); err != nil {
		return errtext.Wrap("新增别名失败", err)
	}
	return nil
}

// RemoveNoteAlias 删别名并重建索引：不重建的话「删了别名还能搜到」，
// 用户会以为删除没生效。
func (l *Library) RemoveNoteAlias(ctx context.Context, noteID, alias string) error {
	if !l.writable {
		return ErrReadOnly
	}
	normalized, err := validateAlias(alias)
	if err != nil {
		return err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return errtext.Wrap("无法开始删除别名", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		"DELETE FROM note_aliases WHERE note_id = ? AND alias = ?", noteID, normalized)
	if err != nil {
		return errtext.Wrap("删除别名失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return errtext.Wrap("无法确认别名删除结果", err)
	}
	if changed == 0 {
		return errors.New("找不到要删除的别名，请刷新后重试")
	}
	var title, body string
	var deleted int
	if err := tx.QueryRowContext(ctx,
		"SELECT title, body_md, is_deleted FROM notes WHERE id = ?", noteID).Scan(&title, &body, &deleted); err != nil {
		return errtext.Wrap("读取笔记失败", err)
	}
	if err := syncNoteFTSWithAliases(ctx, tx, noteID, title, body, deleted != 0); err != nil {
		return errtext.Wrap("重建笔记索引失败", err)
	}
	if err := tx.Commit(); err != nil {
		return errtext.Wrap("删除别名失败", err)
	}
	return nil
}

// AliasHit 是「按别名命中」的标注：搜索结果是靠别名命中的，
// 界面要说明是哪一条，否则用户不知道为什么搜「周会」出来了标题不同的笔记。
type AliasHit struct {
	NoteID string `json:"noteId"`
	Alias  string `json:"alias"`
}

// MatchNoteAliases 找出与查询串匹配的别名（LIKE 兜底，大小写不敏感）。
//
// 单独暴露一个方法而不是塞进 SearchKnowledgeBaseNotes：搜索主流程要按
// 「FTS 命中优先、没有才走 LIKE」的顺序走，别名标注是附加信息，
// 由调用方决定怎么合并——这样既有检索行为一个字都不改。
func (l *Library) MatchNoteAliases(ctx context.Context, query string) ([]AliasHit, error) {
	clean := strings.TrimSpace(query)
	if clean == "" || !l.hasAliases {
		return []AliasHit{}, nil
	}
	rows, err := l.db.QueryContext(ctx, `
        SELECT a.note_id, a.alias FROM note_aliases a
        JOIN notes n ON n.id = a.note_id AND n.is_deleted = 0
        WHERE a.alias LIKE ? ESCAPE '\'
        ORDER BY a.alias, a.note_id LIMIT ?`,
		"%"+escapeLike(clean)+"%", PageSize)
	if err != nil {
		return nil, errtext.Wrap("按别名检索失败", err)
	}
	defer rows.Close()
	hits := make([]AliasHit, 0)
	for rows.Next() {
		var item AliasHit
		if err := rows.Scan(&item.NoteID, &item.Alias); err != nil {
			return nil, errtext.Wrap("按别名检索失败", err)
		}
		hits = append(hits, item)
	}
	return hits, errtext.Wrap("按别名检索失败", rows.Err())
}

// escapeLike 转义 LIKE 的通配符：用户输入里带 % 或 _ 时不该当通配符用。
func escapeLike(text string) string {
	// 反斜杠是 ESCAPE 字符：先转义它自己，再转义 % 与 _。
	const slash = "\\"
	replacer := strings.NewReplacer(slash, slash+slash, "%", slash+"%", "_", slash+"_")
	return replacer.Replace(text)
}

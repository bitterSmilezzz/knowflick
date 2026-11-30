package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
)

// 笔记结构数据备份（P2-3 / P2-4 / P2-5 / P2-7）。
//
// 为什么单独打包成一个 note_meta.json 而不是五个文件：这五类都是**用户亲手建的**，
// 但都只是「分类与显示方式」，量小且一起用；分成五个文件要五个版本门槛与五处条数核对，
// 收益不成比例。打包后仍是用户数据、随包迁移、缺失要报出来。
//
// 五类：标签层级（tags + note_tags）、别名（note_aliases）、视图配置（note_views）、
// 对象类型（note_types + note_type_members）、核实记录（content_verifications + verification_log）。

type noteMetaBackup struct {
	Tags            []backupTag             `json:"tags"`
	NoteTags        []backupNoteTag         `json:"noteTags"`
	Aliases         []backupAlias           `json:"aliases"`
	Views           []backupView            `json:"views"`
	Types           []backupType            `json:"types"`
	TypeMembers     []backupTypeMember      `json:"typeMembers"`
	Verifications   []backupVerification    `json:"verifications"`
	VerificationLog []backupVerificationLog `json:"verificationLog"`
}

type backupTag struct {
	ID        string  `json:"id"`
	Path      string  `json:"path"`
	ParentID  *string `json:"parentId"`
	CreatedAt int64   `json:"createdAt"`
	UpdatedAt int64   `json:"updatedAt"`
}

type backupNoteTag struct {
	NoteID string `json:"noteId"`
	TagID  string `json:"tagId"`
}

type backupAlias struct {
	NoteID    string `json:"noteId"`
	Alias     string `json:"alias"`
	CreatedAt int64  `json:"createdAt"`
}

type backupView struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	FilterJSON    string  `json:"filterJson"`
	SortJSON      string  `json:"sortJson"`
	GroupProperty *string `json:"groupProperty"`
	DateProperty  *string `json:"dateProperty"`
	ImageProperty *string `json:"imageProperty"`
	ColumnsJSON   string  `json:"columnsJson"`
	CreatedAt     int64   `json:"createdAt"`
	UpdatedAt     int64   `json:"updatedAt"`
}

type backupType struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	PropertyIDs string  `json:"propertyIds"`
	DefaultView *string `json:"defaultView"`
	CreatedAt   int64   `json:"createdAt"`
	UpdatedAt   int64   `json:"updatedAt"`
}

type backupTypeMember struct {
	NoteID string `json:"noteId"`
	TypeID string `json:"typeId"`
}

type backupVerification struct {
	TargetKind string `json:"targetKind"`
	TargetID   string `json:"targetId"`
	State      string `json:"state"`
	Owner      string `json:"owner"`
	Note       string `json:"note"`
	DueAt      *int64 `json:"dueAt"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type backupVerificationLog struct {
	ID         string `json:"id"`
	TargetKind string `json:"targetKind"`
	TargetID   string `json:"targetId"`
	FromState  string `json:"fromState"`
	ToState    string `json:"toState"`
	Owner      string `json:"owner"`
	Note       string `json:"note"`
	ChangedAt  int64  `json:"changedAt"`
}

// readBackupNoteMeta 在调用方事务里采集五类数据。表不存在时返回空结构而不是错误。
func readBackupNoteMeta(ctx context.Context, tx *sql.Tx) (*noteMetaBackup, error) {
	// 全部预置成空切片而不是 nil：nil 会被 json.Marshal 编成 null，
	// 前端按「必须是数组」校验会直接判格式无效——空库反而是最容易踩到的那个。
	// 与本仓 systemSnapshotV4「即使集合为空也要提供显式 JSON 数组」的约定一致。
	result := &noteMetaBackup{
		Tags:            []backupTag{},
		NoteTags:        []backupNoteTag{},
		Aliases:         []backupAlias{},
		Views:           []backupView{},
		Types:           []backupType{},
		TypeMembers:     []backupTypeMember{},
		Verifications:   []backupVerification{},
		VerificationLog: []backupVerificationLog{},
	}
	if exists, err := tableExistsInTx(ctx, tx, "tags"); err != nil {
		return nil, err
	} else if exists {
		rows, err := tx.QueryContext(ctx, "SELECT id,path,parent_id,created_at,updated_at FROM tags ORDER BY path")
		if err != nil {
			return nil, errtext.Wrap("读取标签失败", err)
		}
		for rows.Next() {
			var item backupTag
			var parent sql.NullString
			if err := rows.Scan(&item.ID, &item.Path, &parent, &item.CreatedAt, &item.UpdatedAt); err != nil {
				rows.Close()
				return nil, errtext.Wrap("读取标签失败", err)
			}
			if parent.Valid {
				value := parent.String
				item.ParentID = &value
			}
			result.Tags = append(result.Tags, item)
		}
		rows.Close()
	}
	if exists, err := tableExistsInTx(ctx, tx, "note_tags"); err != nil {
		return nil, err
	} else if exists {
		rows, err := tx.QueryContext(ctx, "SELECT note_id,tag_id FROM note_tags")
		if err != nil {
			return nil, errtext.Wrap("读取标签关联失败", err)
		}
		for rows.Next() {
			var item backupNoteTag
			if err := rows.Scan(&item.NoteID, &item.TagID); err != nil {
				rows.Close()
				return nil, errtext.Wrap("读取标签关联失败", err)
			}
			result.NoteTags = append(result.NoteTags, item)
		}
		rows.Close()
	}
	if exists, err := tableExistsInTx(ctx, tx, "note_aliases"); err != nil {
		return nil, err
	} else if exists {
		rows, err := tx.QueryContext(ctx, "SELECT note_id,alias,created_at FROM note_aliases ORDER BY note_id,alias")
		if err != nil {
			return nil, errtext.Wrap("读取别名失败", err)
		}
		for rows.Next() {
			var item backupAlias
			if err := rows.Scan(&item.NoteID, &item.Alias, &item.CreatedAt); err != nil {
				rows.Close()
				return nil, errtext.Wrap("读取别名失败", err)
			}
			result.Aliases = append(result.Aliases, item)
		}
		rows.Close()
	}
	if exists, err := tableExistsInTx(ctx, tx, "note_views"); err != nil {
		return nil, err
	} else if exists {
		rows, err := tx.QueryContext(ctx, `
			SELECT id,name,kind,filter_json,sort_json,group_property,date_property,image_property,
			       columns_json,created_at,updated_at FROM note_views ORDER BY created_at,id`)
		if err != nil {
			return nil, errtext.Wrap("读取视图失败", err)
		}
		for rows.Next() {
			var item backupView
			var group, date, image sql.NullString
			if err := rows.Scan(&item.ID, &item.Name, &item.Kind, &item.FilterJSON, &item.SortJSON,
				&group, &date, &image, &item.ColumnsJSON, &item.CreatedAt, &item.UpdatedAt); err != nil {
				rows.Close()
				return nil, errtext.Wrap("读取视图失败", err)
			}
			if group.Valid {
				value := group.String
				item.GroupProperty = &value
			}
			if date.Valid {
				value := date.String
				item.DateProperty = &value
			}
			if image.Valid {
				value := image.String
				item.ImageProperty = &value
			}
			result.Views = append(result.Views, item)
		}
		rows.Close()
	}
	if exists, err := tableExistsInTx(ctx, tx, "note_types"); err != nil {
		return nil, err
	} else if exists {
		rows, err := tx.QueryContext(ctx, `
			SELECT id,name,property_ids,default_view,created_at,updated_at FROM note_types ORDER BY created_at,id`)
		if err != nil {
			return nil, errtext.Wrap("读取类型失败", err)
		}
		for rows.Next() {
			var item backupType
			var view sql.NullString
			if err := rows.Scan(&item.ID, &item.Name, &item.PropertyIDs, &view, &item.CreatedAt, &item.UpdatedAt); err != nil {
				rows.Close()
				return nil, errtext.Wrap("读取类型失败", err)
			}
			if view.Valid {
				value := view.String
				item.DefaultView = &value
			}
			result.Types = append(result.Types, item)
		}
		rows.Close()
	}
	if exists, err := tableExistsInTx(ctx, tx, "note_type_members"); err != nil {
		return nil, err
	} else if exists {
		rows, err := tx.QueryContext(ctx, "SELECT note_id,type_id FROM note_type_members")
		if err != nil {
			return nil, errtext.Wrap("读取类型成员失败", err)
		}
		for rows.Next() {
			var item backupTypeMember
			if err := rows.Scan(&item.NoteID, &item.TypeID); err != nil {
				rows.Close()
				return nil, errtext.Wrap("读取类型成员失败", err)
			}
			result.TypeMembers = append(result.TypeMembers, item)
		}
		rows.Close()
	}
	if exists, err := tableExistsInTx(ctx, tx, "content_verifications"); err != nil {
		return nil, err
	} else if exists {
		rows, err := tx.QueryContext(ctx, `
			SELECT target_kind,target_id,state,owner,note,due_at,updated_at FROM content_verifications`)
		if err != nil {
			return nil, errtext.Wrap("读取核实状态失败", err)
		}
		for rows.Next() {
			var item backupVerification
			var due sql.NullInt64
			if err := rows.Scan(&item.TargetKind, &item.TargetID, &item.State, &item.Owner,
				&item.Note, &due, &item.UpdatedAt); err != nil {
				rows.Close()
				return nil, errtext.Wrap("读取核实状态失败", err)
			}
			if due.Valid {
				value := due.Int64
				item.DueAt = &value
			}
			result.Verifications = append(result.Verifications, item)
		}
		rows.Close()
	}
	if exists, err := tableExistsInTx(ctx, tx, "verification_log"); err != nil {
		return nil, err
	} else if exists {
		rows, err := tx.QueryContext(ctx, `
			SELECT id,target_kind,target_id,from_state,to_state,owner,note,changed_at
			FROM verification_log ORDER BY changed_at,id`)
		if err != nil {
			return nil, errtext.Wrap("读取复核记录失败", err)
		}
		for rows.Next() {
			var item backupVerificationLog
			if err := rows.Scan(&item.ID, &item.TargetKind, &item.TargetID, &item.FromState,
				&item.ToState, &item.Owner, &item.Note, &item.ChangedAt); err != nil {
				rows.Close()
				return nil, errtext.Wrap("读取复核记录失败", err)
			}
			result.VerificationLog = append(result.VerificationLog, item)
		}
		rows.Close()
	}
	return result, nil
}

// tableExists 检查一张表在不在：旧库缺表时按「没有这类数据」处理，不报错。
func tableExistsInTx(ctx context.Context, tx *sql.Tx, name string) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = ?)", name).Scan(&exists)
	return exists, err
}

// NoteMetaBackup 供备份与归档使用。返回的条数就是清单 stats 的唯一来源。
func (l *Library) NoteMetaBackup(ctx context.Context) (*noteMetaBackup, error) {
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, errtext.Wrap("读取笔记结构数据失败", err)
	}
	defer tx.Rollback()
	items, err := readBackupNoteMeta(ctx, tx)
	if err != nil {
		return nil, errtext.Wrap("读取笔记结构数据失败", err)
	}
	return items, nil
}

// RestoreNoteMeta 恢复五类数据。**冲突一律保留目标库已有值**：
// 这些全是用户亲手建的东西，包里没有权威时间戳能判断谁更新——静默覆盖等于删掉用户当前的工作。
// 与 OCR 纠错、属性取值同一策略。
type NoteMetaRestoreCounts struct {
	Inserted  int `json:"inserted"`
	Skipped   int `json:"skipped"`
	Conflicts int `json:"conflicts"`
}

func (l *Library) RestoreNoteMeta(ctx context.Context, data json.RawMessage) (NoteMetaRestoreCounts, error) {
	var counts NoteMetaRestoreCounts
	if !l.writable {
		return counts, ErrReadOnly
	}
	var items noteMetaBackup
	if err := json.Unmarshal(data, &items); err != nil {
		return counts, errors.New("note_meta.json 不是有效的笔记结构备份")
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return counts, errtext.Wrap("无法开始恢复笔记结构数据", err)
	}
	defer tx.Rollback()
	counts, err = restoreNoteMetaInTx(ctx, tx, data)
	if err != nil {
		return NoteMetaRestoreCounts{}, err
	}
	if err := tx.Commit(); err != nil {
		return NoteMetaRestoreCounts{}, errtext.Wrap("恢复笔记结构数据失败", err)
	}
	return counts, nil
}

// restoreNoteMetaInTx 在调用方事务里恢复五类数据（供恢复主事务直接调用）。
func restoreNoteMetaInTx(ctx context.Context, tx *sql.Tx, data json.RawMessage) (NoteMetaRestoreCounts, error) {
	var counts NoteMetaRestoreCounts
	var items noteMetaBackup
	if err := json.Unmarshal(data, &items); err != nil {
		return counts, errors.New("note_meta.json 不是有效的笔记结构备份")
	}

	// 标签：按 path 去重（path 是唯一键）。先建父级再建子级，靠路径长度排序保证顺序。
	//
	// id 映射是本函数最容易漏的一处：目标库可能已有同名同路径但 **id 不同**的标签
	// （比如用户在两台机器上各自建了「工作」）。那种情况必须把包里的 id 记成「已经
	// 对应到本库的哪个 id」，后面的标签关联与 parent_id 都要按映射换过去；
	// 否则关联会拿包里的旧 id 去插，可达性检查失败后整条被跳过——用户恢复完
	// 备份发现笔记一个标签都没了，而回执上只写「已存在，跳过」，看不出丢了什么。
	tagIDMap := map[string]string{}
	sortByPathDepth(items.Tags)
	for _, tag := range items.Tags {
		var existing string
		err := tx.QueryRowContext(ctx, "SELECT id FROM tags WHERE path = ?", tag.Path).Scan(&existing)
		if err == nil {
			tagIDMap[tag.ID] = existing
			if existing != tag.ID {
				// 不同 id 不是冲突而是「同一个标签的两份副本」，算映射成功，
				// 但要计一次跳过量，让回执说明本库原来就有它。
				counts.Skipped++
			}
			continue
		}
		tagIDMap[tag.ID] = tag.ID
		// parent_id 也必须换成本库的 id：包里的父标签可能已被映射到别的 id。
		parentID := tag.ParentID
		if parentID != nil {
			if mapped, ok := tagIDMap[*parentID]; ok {
				value := mapped
				parentID = &value
			}
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tags (id,path,parent_id,created_at,updated_at) VALUES (?,?,?,?,?)`,
			tag.ID, tag.Path, parentID, tag.CreatedAt, tag.UpdatedAt); err != nil {
			return counts, errtext.Wrap("恢复标签失败", err)
		}
		counts.Inserted++
	}
	// 标签关联：只写两端都存在的，否则会造出悬空关联。
	// tag_id 必须先按 tagIDMap 换成本库真实存在的 id——同名不同 id 的库里，
	// 直接用包里的旧 id 会「检查失败 → 跳过」，于是笔记的标签全丢。
	for _, link := range items.NoteTags {
		tagID, ok := tagIDMap[link.TagID]
		if !ok {
			// 包里说关联到这个标签，却没随包带该标签：结构不完整，跳过并计入。
			counts.Skipped++
			continue
		}
		var reachable int
		if err := tx.QueryRowContext(ctx, `
			SELECT (SELECT COUNT(*) FROM notes WHERE id = ?) * (SELECT COUNT(*) FROM tags WHERE id = ?)`,
			link.NoteID, tagID).Scan(&reachable); err != nil {
			return counts, errtext.Wrap("检查标签关联失败", err)
		}
		if reachable == 0 {
			counts.Skipped++
			continue
		}
		res, err := tx.ExecContext(ctx,
			"INSERT INTO note_tags (note_id,tag_id) VALUES (?,?) ON CONFLICT DO NOTHING", link.NoteID, tagID)
		if err != nil {
			return counts, errtext.Wrap("恢复标签关联失败", err)
		}
		if rows, err := res.RowsAffected(); err == nil && rows > 0 {
			counts.Inserted++
		} else {
			counts.Skipped++
		}
	}
	// 别名：主键 (note_id, alias)，同名同笔记跳过、不同笔记允许重名。
	for _, alias := range items.Aliases {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO note_aliases (note_id,alias,created_at) VALUES (?,?,?)
			ON CONFLICT DO NOTHING`, alias.NoteID, alias.Alias, alias.CreatedAt)
		if err != nil {
			return counts, errtext.Wrap("恢复别名失败", err)
		}
		if rows, err := res.RowsAffected(); err == nil && rows > 0 {
			counts.Inserted++
		} else {
			counts.Skipped++
		}
	}
	// 视图：按 id 与 name 双去重（表上 name 没唯一约束，靠应用层保证）。
	for _, view := range items.Views {
		var sameName int
		if err := tx.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM note_views WHERE id = ? OR name = ?", view.ID, view.Name).Scan(&sameName); err != nil {
			return counts, errtext.Wrap("检查视图冲突失败", err)
		}
		if sameName > 0 {
			counts.Conflicts++
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO note_views (id,name,kind,filter_json,sort_json,group_property,date_property,
			                        image_property,columns_json,created_at,updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			view.ID, view.Name, view.Kind, view.FilterJSON, view.SortJSON, view.GroupProperty,
			view.DateProperty, view.ImageProperty, view.ColumnsJSON, view.CreatedAt, view.UpdatedAt); err != nil {
			return counts, errtext.Wrap("恢复视图失败", err)
		}
		counts.Inserted++
	}
	// 类型：同名不同 id 也计冲突（表上没有 name 唯一约束，不挡会造出两个同名类型）。
	for _, item := range items.Types {
		var sameName int
		if err := tx.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM note_types WHERE id = ? OR name = ?", item.ID, item.Name).Scan(&sameName); err != nil {
			return counts, errtext.Wrap("检查类型冲突失败", err)
		}
		if sameName > 0 {
			counts.Conflicts++
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO note_types (id,name,property_ids,default_view,created_at,updated_at)
			VALUES (?,?,?,?,?,?)`,
			item.ID, item.Name, item.PropertyIDs, item.DefaultView, item.CreatedAt, item.UpdatedAt); err != nil {
			return counts, errtext.Wrap("恢复类型失败", err)
		}
		counts.Inserted++
	}
	for _, member := range items.TypeMembers {
		res, err := tx.ExecContext(ctx,
			"INSERT INTO note_type_members (note_id,type_id) VALUES (?,?) ON CONFLICT DO NOTHING",
			member.NoteID, member.TypeID)
		if err != nil {
			return counts, errtext.Wrap("恢复类型成员失败", err)
		}
		if rows, err := res.RowsAffected(); err == nil && rows > 0 {
			counts.Inserted++
		} else {
			counts.Skipped++
		}
	}
	// 核实状态：同目标已有记录就保留本库的（与属性取值同一策略）。
	for _, item := range items.Verifications {
		var same int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM content_verifications WHERE target_kind = ? AND target_id = ?`,
			item.TargetKind, item.TargetID).Scan(&same); err != nil {
			return counts, errtext.Wrap("检查核实状态冲突失败", err)
		}
		if same > 0 {
			counts.Conflicts++
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO content_verifications (target_kind,target_id,state,owner,note,due_at,updated_at)
			VALUES (?,?,?,?,?,?,?)`,
			item.TargetKind, item.TargetID, item.State, item.Owner, item.Note, item.DueAt, item.UpdatedAt); err != nil {
			return counts, errtext.Wrap("恢复核实状态失败", err)
		}
		counts.Inserted++
	}
	// 复核记录只增不改：按 id 去重即可（它本来就是审计流水）。
	for _, item := range items.VerificationLog {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO verification_log (id,target_kind,target_id,from_state,to_state,owner,note,changed_at)
			VALUES (?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`,
			item.ID, item.TargetKind, item.TargetID, item.FromState, item.ToState,
			item.Owner, item.Note, item.ChangedAt)
		if err != nil {
			return counts, errtext.Wrap("恢复复核记录失败", err)
		}
		if rows, err := res.RowsAffected(); err == nil && rows > 0 {
			counts.Inserted++
		} else {
			counts.Skipped++
		}
	}
	return counts, nil
}

// sortByPathDepth 按路径层级从浅到深排：父级必须先于子级落库（parent_id 是外键）。
func sortByPathDepth(tags []backupTag) {
	sort.SliceStable(tags, func(i, j int) bool {
		left := strings.Count(tags[i].Path, "/")
		right := strings.Count(tags[j].Path, "/")
		if left != right {
			return left < right
		}
		return tags[i].Path < tags[j].Path
	})
}

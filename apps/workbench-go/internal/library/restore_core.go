package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"knowflick.local/workbench-go/internal/errtext"
	"strings"

	"knowflick.local/workbench-go/internal/archive"
	"knowflick.local/workbench-go/internal/cards"
	"knowflick.local/workbench-go/internal/libfiles"
	"knowflick.local/workbench-go/internal/media"
)

// CoreRestoreCounts 是核心数据恢复结果。
type CoreRestoreCounts struct {
	Materials        int `json:"materials"`
	Cards            int `json:"cards"`
	Artifacts        int `json:"artifacts"`
	Media            int `json:"media"`
	Notes            int `json:"notes"`
	Revisions        int `json:"revisions"`
	KnowledgeBases   int `json:"knowledgeBases"`
	Membership       int `json:"membership"`
	Subscriptions    int `json:"subscriptions"`
	ReviewEvents     int `json:"reviewEvents"`
	DeletedMaterials int `json:"deletedMaterials"`
	DeletedCards     int `json:"deletedCards"`
	DeletedArtifacts int `json:"deletedArtifacts"`
	MailAccounts     int `json:"mailAccounts"`
	MailSyncStates   int `json:"mailSyncStates"`
	MailImports      int `json:"mailImports"`
	MailRejected     int `json:"mailRejected"`
	R4Rows           int `json:"r4Rows"`
	Snapshots        int `json:"snapshots"`
	// 人工纠错（P1-1.3）单独计数：新增/更新合并成一档，「跳过」按既有口径并入 Skipped，
	// 冲突单独列出——「保留目标值、没覆盖」这件事必须对用户可见。
	OCRCorrections          int                   `json:"ocrCorrections"`
	OCRCorrectionsSkipped   int                   `json:"ocrCorrectionsSkipped"`
	OCRCorrectionsConflicts int                   `json:"ocrCorrectionsConflicts"`
	Skipped                 int                   `json:"skipped"`
	NoteProperties          PropertyRestoreCounts `json:"noteProperties"`
	NoteMeta                NoteMetaRestoreCounts `json:"noteMeta"`
}

// RestoreCoreBackup 把校验过的备份写入目标库：素材、卡片、产物、附件与设置。
// 同标识记录已存在时按主键冲突跳过并计数——恢复是合并，不是覆盖。
// **笔记会恢复**（含 `notes.json`、`note_revisions.json`，并重建整篇 FTS 与分块索引——
// 派生索引不重建的话「按片段召回」会落空，正文仍能被 LIKE 兜底搜到，是静默降级）。
// 更新于 2026-12-09：早先这里写「笔记、知识库、历史…仍未迁移」，与实现不符——
// 代码已经恢复笔记，注释滞后，会让读者以为恢复是残缺的、从而不敢用或重复实现一遍。
func (l *Library) RestoreCoreBackup(ctx context.Context, backup archive.SystemBackup, dir string) (CoreRestoreCounts, error) {
	var counts CoreRestoreCounts
	var materials []backupMaterial
	if err := json.Unmarshal(backup.Materials, &materials); err != nil || materials == nil {
		return counts, errors.New("materials.json 必须是有效的 JSON 数组")
	}
	var cardList []cards.Card
	if err := json.Unmarshal(backup.Cards, &cardList); err != nil || cardList == nil {
		return counts, errors.New("cards.json 必须是有效的 JSON 数组")
	}
	var artifactList []backupArtifact
	if err := json.Unmarshal(backup.Artifacts, &artifactList); err != nil || artifactList == nil {
		return counts, errors.New("artifacts.json 必须是有效的 JSON 数组")
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return counts, errtext.Wrap("打开恢复事务失败", err)
	}
	defer tx.Rollback()
	for _, item := range materials {
		inserted, err := insertIgnore(ctx, tx, "INSERT INTO materials (id,source_type,title,source_url,raw_text,cleaned_markdown,content_hash,media_path,media_size_bytes,metadata_json,inbox_status,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING",
			item.ID, item.SourceType, item.Title, item.SourceURL, item.RawText, item.CleanedMarkdown, item.ContentHash, item.MediaPath, item.MediaSizeBytes, item.MetadataJSON, item.InboxStatus, item.CreatedAt, item.UpdatedAt)
		if err != nil {
			return counts, errtext.Wrap("恢复素材失败", err)
		}
		if inserted {
			counts.Materials++
		} else {
			counts.Skipped++
		}
	}
	for _, card := range cardList {
		links, tags, prereq, err := encodeCardJSON(card)
		if err != nil {
			return counts, err
		}
		inserted, err := insertIgnore(ctx, tx, "INSERT INTO cards (id,material_id,category,headline,summary,details,links_json,tags_json,source,seen_at,swiped,is_favorite,favorited_at,review_count,mastery_level,last_reviewed_at,repetition,interval_days,ease_factor,stability,difficulty,subject,branch,level,track,order_key,prereq_json,created_at,edited_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING",
			card.ID, card.MaterialID, card.Category, card.Headline, card.Summary, card.Details, links, tags, card.Source, card.SeenAt, card.Swiped, favoriteValue(card.IsFavorite), card.FavoritedAt, card.ReviewCount, card.MasteryLevel, card.LastReviewedAt, card.Repetition, card.IntervalDays, card.EaseFactor, card.Stability, card.Difficulty, card.Subject, card.Branch, card.Level, card.Track, card.OrderKey, prereq, card.CreatedAt, card.EditedAt, cardUpdatedAtForRestore(card))
		if err != nil {
			return counts, errtext.Wrap("恢复卡片失败", err)
		}
		if inserted {
			content := cards.Content{Category: card.Category, Headline: card.Headline, Summary: card.Summary, Details: card.Details, Tags: card.Tags}
			if err := cards.IndexContent(ctx, tx, card.ID, content); err != nil {
				return counts, errtext.Wrap("恢复卡片索引失败", err)
			}
			counts.Cards++
		} else {
			counts.Skipped++
		}
	}
	for _, item := range artifactList {
		cardIDs, noteIDs, err := encodeArtifactIDs(item)
		if err != nil {
			return counts, err
		}
		inserted, err := insertIgnore(ctx, tx, "INSERT INTO artifacts (id,artifact_type,title,content_markdown,source_card_ids,source_note_ids,date_scope_start,date_scope_end,created_at,updated_at,is_deleted) VALUES (?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING",
			item.ID, item.ArtifactType, item.Title, item.ContentMarkdown, cardIDs, noteIDs, item.DateScopeStart, item.DateScopeEnd, item.CreatedAt, item.UpdatedAt, artifactDeletedValue(item.IsDeleted))
		if err != nil {
			return counts, errtext.Wrap("恢复产物失败", err)
		}
		if inserted {
			counts.Artifacts++
		} else {
			counts.Skipped++
		}
	}
	var notes []backupNote
	if len(backup.Notes) > 0 {
		if err := json.Unmarshal(backup.Notes, &notes); err != nil || notes == nil {
			return counts, errors.New("notes.json 必须是有效的 JSON 数组")
		}
	}
	for _, note := range notes {
		noteTags, err := json.Marshal(note.Tags)
		if err != nil {
			return counts, err
		}
		inserted, err := insertIgnore(ctx, tx, "INSERT INTO notes (id,title,body_md,notebook,tags_json,is_pinned,is_favorite,archived_at,source_material_id,current_revision,created_at,updated_at,is_deleted,deleted_at,exclude_from_profile) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING",
			note.ID, note.Title, note.BodyMD, note.Notebook, string(noteTags), favoriteValue(note.IsPinned), favoriteValue(note.IsFavorite), note.ArchivedAt, note.SourceMaterialID, note.CurrentRevision, note.CreatedAt, note.UpdatedAt, favoriteValue(note.IsDeleted), note.DeletedAt, favoriteValue(note.ExcludeFromProfile))
		if err != nil {
			return counts, errtext.Wrap("恢复笔记失败", err)
		}
		if inserted {
			counts.Notes++
			// 恢复的笔记必须重建索引：整篇 FTS 与分块（含分块 FTS）都是派生数据，
			// 不重建的话分块检索会落空——正文能浏览、能被 LIKE 兜底搜到，
			// 但「按片段召回」拿不到任何命中。逐条恢复入口走的是 SaveNote（会重建），
			// 这里必须显式补上，否则两条恢复入口行为不一致。
			if favoriteValue(note.IsDeleted) == 0 {
				if err := rebuildNoteChunks(ctx, tx, note.ID, note.BodyMD, note.CurrentRevision); err != nil {
					return counts, errtext.Wrap("恢复笔记分块失败", err)
				}
				if err := syncNoteFTS(ctx, tx, note.ID, note.Title, note.BodyMD, false); err != nil {
					return counts, errtext.Wrap("恢复笔记索引失败", err)
				}
			}
		} else {
			counts.Skipped++
		}
	}
	var revisionList []backupNoteRevision
	if len(backup.NoteRevisions) > 0 {
		if err := json.Unmarshal(backup.NoteRevisions, &revisionList); err != nil || revisionList == nil {
			return counts, errors.New("note_revisions.json 必须是有效的 JSON 数组")
		}
	}
	for _, revision := range revisionList {
		inserted, err := insertIgnore(ctx, tx, "INSERT INTO note_revisions (note_id,revision,title,body_md,saved_at) VALUES (?,?,?,?,?) ON CONFLICT(note_id,revision) DO NOTHING",
			revision.NoteID, revision.Revision, revision.Title, revision.BodyMD, revision.SavedAt)
		if err != nil {
			return counts, errtext.Wrap("恢复笔记历史失败", err)
		}
		if inserted {
			counts.Revisions++
		} else {
			counts.Skipped++
		}
	}
	var knowledgeBases struct {
		Items      []KnowledgeBase  `json:"knowledgeBases"`
		Membership map[string]int64 `json:"membership"`
	}
	if len(backup.KnowledgeBases) > 0 {
		if err := json.Unmarshal(backup.KnowledgeBases, &knowledgeBases); err != nil || knowledgeBases.Items == nil {
			return counts, errors.New("knowledge_bases.json 结构无效")
		}
	}
	for _, base := range knowledgeBases.Items {
		inserted, err := insertIgnore(ctx, tx, "INSERT INTO knowledge_bases (id,name,description,created_at,updated_at) VALUES (?,?,?,?,?) ON CONFLICT(id) DO NOTHING",
			base.ID, base.Name, base.Description, base.CreatedAt, base.UpdatedAt)
		if err != nil {
			return counts, errtext.Wrap("恢复知识库失败", err)
		}
		if inserted {
			counts.KnowledgeBases++
		} else {
			counts.Skipped++
		}
	}
	for key, addedAt := range knowledgeBases.Membership {
		parts := strings.Split(key, "\n")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return counts, errors.New("知识库成员关系键无效")
		}
		inserted, err := insertIgnore(ctx, tx, "INSERT INTO kb_membership (kb_id,note_id,added_at) VALUES (?,?,?) ON CONFLICT(kb_id,note_id) DO NOTHING",
			parts[0], parts[1], addedAt)
		if err != nil {
			return counts, errtext.Wrap("恢复知识库成员关系失败", err)
		}
		if inserted {
			counts.Membership++
		} else {
			counts.Skipped++
		}
	}
	subscriptions, err := restoreSubscriptions(ctx, tx, backup)
	if err != nil {
		return counts, err
	}
	counts.Subscriptions = subscriptions
	reviewEvents, err := restoreReviewHistory(ctx, tx, backup)
	if err != nil {
		return counts, err
	}
	counts.ReviewEvents = reviewEvents
	deletedMaterials, deletedCards, deletedArtifacts, err := restoreDeletedRecords(ctx, tx, backup)
	if err != nil {
		return counts, err
	}
	counts.DeletedMaterials, counts.DeletedCards, counts.DeletedArtifacts = deletedMaterials, deletedCards, deletedArtifacts
	mailAccounts, mailSyncStates, mailImports, mailRejected, err := restoreMail(ctx, tx, backup)
	if err != nil {
		return counts, err
	}
	counts.MailAccounts, counts.MailSyncStates, counts.MailImports, counts.MailRejected = mailAccounts, mailSyncStates, mailImports, mailRejected
	r4Rows, err := restoreR4(ctx, tx, backup)
	if err != nil {
		return counts, err
	}
	counts.R4Rows = r4Rows
	snapshots, skippedSnapshots, err := restoreSnapshots(ctx, tx, backup)
	if err != nil {
		return counts, err
	}
	counts.Snapshots = snapshots
	counts.Skipped += skippedSnapshots
	corrections, err := restoreOCRCorrections(ctx, tx, backup)
	if err != nil {
		return counts, err
	}
	counts.OCRCorrections = corrections.Inserted + corrections.Updated
	counts.OCRCorrectionsSkipped = corrections.Skipped
	counts.OCRCorrectionsConflicts = corrections.Conflicts
	counts.Skipped += corrections.Skipped
	// 五类结构数据（标签/别名/视图/类型/核实记录）同一事务恢复：漏掉不会报错，
	// 只会让用户换机后「标签、别名、视图全没了」。
	if len(backup.NoteMeta) > 0 {
		meta, err := restoreNoteMetaInTx(ctx, tx, backup.NoteMeta)
		if err != nil {
			return counts, err
		}
		counts.NoteMeta = meta
	}
	// v16：被「采用远端」覆盖掉的本地历史。写回 sync_displaced_revisions——
	// 备份带了却不写回去，等于承诺了「带走丢失的版本」却没兑现。
	if len(backup.DisplacedRevisions) > 0 {
		var items []struct {
			NoteID   string `json:"noteId"`
			Revision int64  `json:"revision"`
			Title    string `json:"title"`
			BodyMD   string `json:"bodyMd"`
			SavedAt  int64  `json:"savedAt"`
		}
		if err := json.Unmarshal(backup.DisplacedRevisions, &items); err != nil {
			return counts, errors.New("sync_displaced_revisions.json 必须是有效的 JSON 数组")
		}
		for _, item := range items {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO sync_displaced_revisions (note_id, revision, title, body_md, saved_at)
				VALUES (?,?,?,?,?) ON CONFLICT (note_id, revision) DO NOTHING`,
				item.NoteID, item.Revision, item.Title, item.BodyMD, item.SavedAt); err != nil {
				// 旧库可能没有这张表（早期侧车表结构不同）：那是附加数据，不该让整次恢复失败。
				if !strings.Contains(err.Error(), "no such table") && !strings.Contains(err.Error(), "no such column") {
					return counts, errtext.Wrap("恢复被覆盖的笔记修订失败", err)
				}
			}
		}
	}
	if len(backup.NoteProperties) > 0 {
		properties, err := parseBackupProperties(backup.NoteProperties)
		if err != nil {
			return counts, err
		}
		counts.NoteProperties, err = restorePropertyRows(ctx, tx, properties)
		if err != nil {
			return counts, err
		}
	}
	if err := tx.Commit(); err != nil {
		return counts, errtext.Wrap("提交恢复事务失败", err)
	}
	if len(backup.Settings) > 0 && string(backup.Settings) != "{}" {
		if err := libfiles.SaveSettings(dir, string(backup.Settings)); err != nil {
			return counts, errtext.Wrap("恢复设置失败", err)
		}
	}
	for relative, body := range backup.Media {
		if _, err := media.Restore(dir, relative, body); err != nil {
			return counts, errtext.Wrap(fmt.Sprintf("恢复附件 %s 失败", relative), err)
		}
		counts.Media++
	}
	return counts, nil
}

// restoreSnapshots 恢复网页快照行（P1-2）。返回（新增行数，已存在跳过数）。
//
// 快照是用户数据：清单声明了、包内却缺正文文件时**直接报错**，不恢复成
// 「行在、正文读不回」的空壳——那比不恢复更糟，用户会以为当时那份还在。
func restoreSnapshots(ctx context.Context, tx *sql.Tx, backup archive.SystemBackup) (int, int, error) {
	if len(backup.Snapshots) == 0 {
		return 0, 0, nil
	}
	items, err := parseBackupSnapshots(backup.Snapshots)
	if err != nil {
		return 0, 0, err
	}
	var missing []string
	for _, item := range items {
		if _, ok := backup.Media[item.HTMLPath]; !ok {
			missing = append(missing, item.HTMLPath)
			continue
		}
		if item.TextPath == nil || *item.TextPath == "" {
			continue
		}
		if _, ok := backup.Media[*item.TextPath]; !ok {
			missing = append(missing, *item.TextPath)
		}
	}
	if len(missing) > 0 {
		return 0, 0, fmt.Errorf("备份清单声明了 %d 条网页快照，但包内缺少 %d 个正文文件（如 %s），已拒绝恢复：不能把快照恢复成读不回正文的空记录",
			len(items), len(missing), missing[0])
	}
	return insertBackupSnapshots(ctx, tx, items)
}

func insertBackupSnapshots(ctx context.Context, tx *sql.Tx, items []backupSnapshot) (int, int, error) {
	inserted, skipped := 0, 0
	for _, item := range items {
		var textValue any
		if item.TextPath != nil && *item.TextPath != "" {
			textValue = *item.TextPath
		}
		ok, err := insertIgnore(ctx, tx,
			"INSERT INTO source_snapshots (source_id,captured_at,content_hash,html_path,text_path) VALUES (?,?,?,?,?) ON CONFLICT(source_id,captured_at) DO NOTHING",
			item.SourceID, item.CapturedAt, item.ContentHash, item.HTMLPath, textValue)
		if err != nil {
			return inserted, skipped, errtext.Wrap("恢复网页快照失败", err)
		}
		if ok {
			inserted++
		} else {
			skipped++
		}
	}
	return inserted, skipped, nil
}

func insertIgnore(ctx context.Context, tx *sql.Tx, statement string, args ...any) (bool, error) {
	result, err := tx.ExecContext(ctx, statement, args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func encodeCardJSON(card cards.Card) (string, string, string, error) {
	links, err := json.Marshal(card.Links)
	if err != nil {
		return "", "", "", err
	}
	tags, err := json.Marshal(card.Tags)
	if err != nil {
		return "", "", "", err
	}
	prereq, err := json.Marshal(card.Prereq)
	if err != nil {
		return "", "", "", err
	}
	return string(links), string(tags), string(prereq), nil
}

func encodeArtifactIDs(item backupArtifact) (string, string, error) {
	cardIDs, err := json.Marshal(item.SourceCardIDs)
	if err != nil {
		return "", "", err
	}
	noteIDs, err := json.Marshal(item.SourceNoteIDs)
	if err != nil {
		return "", "", err
	}
	return string(cardIDs), string(noteIDs), nil
}

func favoriteValue(favorite bool) int {
	if favorite {
		return 1
	}
	return 0
}

func artifactDeletedValue(deleted bool) int {
	if deleted {
		return 1
	}
	return 0
}

// cardUpdatedAtForRestore 决定恢复卡片时 updated_at 写什么。
//
// **2026-12-14 复查后的准确结论**：cards.updated_at 是**死列**，不需要维护。
// 证据：`columnList` 里没有它（所以正常保存路径从不写），`cards` 的所有查询
// （`cards.go:83/110`、`deleted.go:16/31`）都按 `created_at` 排序，
// **没有任何一处读 updated_at**；备份走 `cards.Card` 结构体的 JSON，结构体也没有这一列。
// schema.go 为它建的 `idx_cards_updated` 因此也是死索引。
//
// 所以正确做法不是「补上维护逻辑」，而是不要在恢复时用一个语义不同的时间冒充它。
// 这里优先用 editedAt（更接近「最后一次改动」），没有再退回 CreatedAt。
//
// 若要彻底清理：删列或删索引属对外 schema 的破坏性变更，要按迁移规程走，
// 不在发布前夜做。上一版注释写的「那个按更新时间排序的意图从未生效」不够准确——
// 不是意图未生效，是**根本没有这个意图**。
func cardUpdatedAtForRestore(card cards.Card) int64 {
	if card.EditedAt != nil {
		return *card.EditedAt
	}
	return card.CreatedAt
}

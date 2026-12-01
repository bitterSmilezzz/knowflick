package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// ImportAndroidNotes 导入安卓「导出给桌面」产出的两份 JSON（P3-5.3 之前的回传路径）。
//
// 为什么单独一个入口：安卓在没有同步通道时只能靠导文件把改动带回来，
// 而它产出的正是桌面备份里的那两份（notes.json / note_revisions.json）。
// 走 [RestoreNoteWithHistory] 而不是普通编辑，与备份恢复同一口径：
// 保留修订号与时间、本地更新时跳过、同修订分歧拒绝——
// 借道 Upsert 会把「第 7 版」写成「第 1 版」（审计 KF-003 的教训）。
//
// 返回逐条处置结果，不静默跳。
func (l *Library) ImportAndroidNotes(ctx context.Context, notesJSON, revisionsJSON []byte) (AndroidImportReport, error) {
	var report AndroidImportReport
	if !l.writable {
		return report, ErrReadOnly
	}
	// 必须用 backupNote 解码，不能用 Note：两者的 JSON 字段名不是一套——
	// Note 用 body / tagsJson / revision，backupNote 用 bodyMd / tags / currentRevision。
	// 我第一版用 Note 解，标题正文静默落空，恢复时报「当前笔记与历史修订不一致」，
	// 而错误信息完全指不到真正的原因（字段名对不上）。
	var raw []backupNote
	if err := json.Unmarshal(notesJSON, &raw); err != nil {
		return report, errors.New("安卓导出的 notes.json 不是有效数组，请确认选对了文件")
	}
	var revisions []backupNoteRevision
	if len(revisionsJSON) > 0 {
		if err := json.Unmarshal(revisionsJSON, &revisions); err != nil {
			return report, errors.New("安卓导出的 note_revisions.json 不是有效数组，请确认选对了文件")
		}
	}
	// 按笔记分组：恢复要连同它自己的历史一起写，否则「当前修订那一版的历史行」可能缺失。
	byNote := map[string][]backupNoteRevision{}
	for _, rev := range revisions {
		byNote[rev.NoteID] = append(byNote[rev.NoteID], rev)
	}
	for _, item := range raw {
		tagsJSON, err := json.Marshal(item.Tags)
		if err != nil {
			return report, fmt.Errorf("安卓导出的标签格式无效：%s", item.ID)
		}
		note := Note{
			ID: item.ID, Title: item.Title, Body: item.BodyMD, Notebook: item.Notebook,
			TagsJSON: string(tagsJSON), Pinned: item.IsPinned, Favorite: item.IsFavorite,
			ArchivedAt: item.ArchivedAt, SourceMaterialID: item.SourceMaterialID,
			Revision: item.CurrentRevision, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
			Deleted: item.IsDeleted, DeletedAt: item.DeletedAt, ExcludeFromProfile: item.ExcludeFromProfile,
		}
		revision := note.Revision
		if revision < 1 {
			revision = 1
		}
		history, ok := byNote[note.ID]
		if !ok {
			history = nil
		}
		outcome, err := l.RestoreNoteWithHistory(ctx, note, revision, nil, history)
		if err != nil {
			// 一条坏笔记不该挡住其它所有条目：记进失败清单并继续，
			// 但**不假装成功**——回执要能说清哪一篇没进来、为什么。
			report.Failed = append(report.Failed, AndroidImportFailure{ID: note.ID, Error: err.Error()})
			continue
		}
		switch outcome.Status {
		case RestoreCreated:
			report.Created++
		case RestoreUpdated:
			report.Updated++
		case RestoreCurrent:
			report.Current++
		case RestoreSkippedLocalNew:
			report.SkippedLocalNewer++
		case RestoreSkippedDiverged:
			report.SkippedDivergent++
		default:
			report.Failed = append(report.Failed, AndroidImportFailure{ID: note.ID, Error: fmt.Sprintf("未知的恢复结果：%s", outcome.Status)})
		}
	}
	return report, nil
}

// AndroidImportReport 是导入回执。
//
// 五类计数分开报而不是只给「成功 N 条」：跳过与失败的处理方式不同，
// 用户需要知道是「已经在本地」（安全）还是「有分歧没覆盖」（要人工处理）。
type AndroidImportReport struct {
	Created           int
	Updated           int
	Current           int
	SkippedLocalNewer int
	SkippedDivergent  int
	Failed            []AndroidImportFailure
}

type AndroidImportFailure struct {
	ID    string
	Error string
}

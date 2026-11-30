package library

import (
	"context"
	"encoding/json"
	"fmt"

	"knowflick.local/workbench-go/internal/cards"
	"knowflick.local/workbench-go/internal/errtext"
)

// DatabaseBackupSnapshot 是 backup_capture_database 的快照：与 Rust 同名结构同形，
// JSON 键全部 camelCase，供前端逐实体恢复流程消费。
type DatabaseBackupSnapshot struct {
	Materials           []backupMaterial      `json:"materials"`
	Cards               []cards.Card          `json:"cards"`
	Notes               []backupNote          `json:"notes"`
	NoteRevisions       []backupNoteRevision  `json:"noteRevisions"`
	Subscriptions       json.RawMessage       `json:"subscriptions"`
	SubscriptionsError  *string               `json:"subscriptionsError"`
	Mail                json.RawMessage       `json:"mail"`
	MailError           *string               `json:"mailError"`
	ReviewHistory       json.RawMessage       `json:"reviewHistory"`
	ReviewHistoryError  *string               `json:"reviewHistoryError"`
	KnowledgeBases      KnowledgeBaseSnapshot `json:"knowledgeBases"`
	Membership          map[string]int64      `json:"membership"`
	Artifacts           []backupArtifact      `json:"artifacts"`
	ArtifactsError      *string               `json:"artifactsError"`
	Snapshots           json.RawMessage       `json:"snapshots"`
	SnapshotsError      *string               `json:"snapshotsError"`
	OCRCorrections      json.RawMessage       `json:"ocrCorrections"`
	OCRCorrectionsError *string               `json:"ocrCorrectionsError"`
	NoteProperties      json.RawMessage       `json:"noteProperties"`
	NotePropertiesError *string               `json:"notePropertiesError"`
	// NoteMeta 是标签/别名/视图/类型/核实记录（P2-3~P2-7）：都是用户亲手建的，
	// 与属性一样属于「读不出来就不能假装没有」的数据，所以另带一条错误字段。
	NoteMeta      json.RawMessage `json:"noteMeta"`
	NoteMetaError *string         `json:"noteMetaError"`
	DeletedRecords      json.RawMessage       `json:"deletedRecords"`
	DeletedRecordsError *string               `json:"deletedRecordsError"`
	R4                  json.RawMessage       `json:"r4"`
	R4Error             *string               `json:"r4Error"`
}

// CaptureDatabaseSnapshot 在只读事务里采集与 Rust capture_database 同一份数据。
func (l *Library) CaptureDatabaseSnapshot(ctx context.Context) (DatabaseBackupSnapshot, error) {
	database, err := l.captureBackupDatabase(ctx)
	if err != nil {
		return DatabaseBackupSnapshot{}, err
	}
	snapshot := DatabaseBackupSnapshot{
		Materials:      database.materials,
		Cards:          database.cards,
		Notes:          database.notes,
		NoteRevisions:  database.noteRevisions,
		KnowledgeBases: database.knowledgeBases,
		Artifacts:      database.artifacts,
		ReviewHistory:  database.reviewHistory,
		R4:             database.r4,
		Membership:     map[string]int64{},
	}
	if database.knowledgeBases.Membership != nil {
		snapshot.Membership = database.knowledgeBases.Membership
	}
	if data, err := json.Marshal(database.subscriptions); err == nil {
		snapshot.Subscriptions = json.RawMessage(data)
	} else {
		message := fmt.Sprintf("订阅快照读取失败：%v", err)
		snapshot.SubscriptionsError = &message
	}
	if data, err := json.Marshal(database.mail); err == nil {
		snapshot.Mail = json.RawMessage(data)
	} else {
		message := fmt.Sprintf("邮箱快照读取失败：%v", err)
		snapshot.MailError = &message
	}
	if len(database.reviewHistory) > 0 {
		snapshot.ReviewHistory = database.reviewHistory
	} else {
		message := "复习历史快照读取失败"
		snapshot.ReviewHistoryError = &message
	}
	if data, err := json.Marshal(database.deletedRecords); err == nil {
		snapshot.DeletedRecords = json.RawMessage(data)
	} else {
		message := fmt.Sprintf("回收站快照读取失败：%v", err)
		snapshot.DeletedRecordsError = &message
	}
	// 属性是用户数据：读失败要如实记缺口，不能当成「本来就没有」。
	propertiesErr := database.propertiesErr
	if propertiesErr == nil && database.properties != nil {
		snapshot.NoteProperties, propertiesErr = json.Marshal(database.properties)
	}
	if propertiesErr != nil {
		message := errtext.Wrap("笔记属性读取失败", propertiesErr).Error()
		snapshot.NotePropertiesError = &message
	}
	snapshotsErr := database.snapshotsErr
	if snapshotsErr == nil {
		snapshot.Snapshots, snapshotsErr = json.Marshal(database.snapshots)
	}
	if snapshotsErr != nil {
		message := errtext.Wrap("网页快照读取失败", snapshotsErr).Error()
		snapshot.SnapshotsError = &message
	}
	if len(database.r4) > 0 {
		snapshot.R4 = database.r4
	} else {
		message := "项目与画像快照读取失败"
		snapshot.R4Error = &message
	}
	// 人工纠错与网页快照同理：行读了、写不出去时单独报告，不让整次采集变成空快照。
	ocrCorrectionsErr := database.ocrCorrectionsErr
	if ocrCorrectionsErr == nil {
		snapshot.OCRCorrections, ocrCorrectionsErr = json.Marshal(database.ocrCorrections)
	}
	if ocrCorrectionsErr != nil {
		message := errtext.Wrap("文字识别纠错读取失败", ocrCorrectionsErr).Error()
		snapshot.OCRCorrectionsError = &message
	}
	// 笔记结构数据（标签/别名/视图/类型/核实记录）同口径：读失败要单独报缺口。
	noteMetaErr := database.noteMetaErr
	if noteMetaErr == nil && database.noteMeta != nil {
		snapshot.NoteMeta, noteMetaErr = json.Marshal(database.noteMeta)
	}
	if noteMetaErr != nil {
		message := errtext.Wrap("笔记结构数据读取失败", noteMetaErr).Error()
		snapshot.NoteMetaError = &message
	}
	return snapshot, nil
}

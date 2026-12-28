package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/feeds"
	"knowflick.local/workbench-go/internal/questions"
)

// 扩展同步实体（WP-09）：学习目标、题库题目、笔记碎片、信息流收藏。
// 分片载荷是这些表的整行快照（不含凭据本体）；应用端原样 upsert，冲突仍由通用 shard 判定处理。
const (
	SyncKindNoteFragment = "note_fragment"
	SyncKindLearningGoal = "learning_goal"
	SyncKindQuestion     = "question"
	SyncKindFeedSaved    = "feedsaved"
	SyncKindArtifact     = "artifact"
	SyncKindTranscript   = "transcript"
	SyncKindAttempt      = "question_attempt"
)

type syncedFragment struct {
	NoteID        string `json:"noteId"`
	Kind          string `json:"kind"`
	SourceURL     string `json:"sourceUrl"`
	NormalizedURL string `json:"normalizedUrl"`
	Site          string `json:"site"`
	Author        string `json:"author"`
	CapturedAt    int64  `json:"capturedAt"`
	Intent        string `json:"intent"`
	Status        string `json:"status"`
	SnapshotRef   string `json:"snapshotRef"`
	CreatedAt     int64  `json:"createdAt"`
	UpdatedAt     int64  `json:"updatedAt"`
}

type syncedLearningGoal struct {
	ID              string   `json:"id"`
	ExamName        string   `json:"examName"`
	ExamDate        int64    `json:"examDate"`
	Target          string   `json:"target"`
	Subjects        []string `json:"subjects"`
	SyllabusSource  string   `json:"syllabusSource"`
	SyllabusVersion string   `json:"syllabusVersion"`
	ArchivedAt      *int64   `json:"archivedAt"`
	CreatedAt       int64    `json:"createdAt"`
	UpdatedAt       int64    `json:"updatedAt"`
}

type syncedQuestion struct {
	ID          string             `json:"id"`
	Type        string             `json:"type"`
	Stem        string             `json:"stem"`
	Options     []questions.Option `json:"options"`
	Answer      questions.Answer   `json:"answer"`
	Explanation string             `json:"explanation"`
	Difficulty  int                `json:"difficulty"`
	NodeIDs     []string           `json:"nodeIds"`
	SourceKind  string             `json:"sourceKind"`
	SourceRef   string             `json:"sourceRef"`
	Verified    bool               `json:"verified"`
	CreatedAt   int64              `json:"createdAt"`
	UpdatedAt   int64              `json:"updatedAt"`
}

type syncedFeedSaved struct {
	ID            string `json:"id"`
	SourceID      string `json:"sourceId"`
	GUID          string `json:"guid"`
	URL           string `json:"url"`
	NormalizedURL string `json:"normalizedUrl"`
	Title         string `json:"title"`
	Summary       string `json:"summary"`
	Author        string `json:"author"`
	PublishedAt   int64  `json:"publishedAt"`
	FetchedAt     int64  `json:"fetchedAt"`
	ContentHash   string `json:"contentHash"`
	State         string `json:"state"`
	SnapshotRef   string `json:"snapshotRef"`
	CreatedAt     int64  `json:"createdAt"`
	UpdatedAt     int64  `json:"updatedAt"`
	SourceTitle   string `json:"sourceTitle"`
	SourceType    string `json:"sourceType"`
	SourceTarget  string `json:"sourceTargetUrl"`
}

type syncedArtifact struct {
	ID              string   `json:"id"`
	ArtifactType    string   `json:"artifactType"`
	Title           string   `json:"title"`
	ContentMarkdown string   `json:"contentMarkdown"`
	SourceCardIDs   []string `json:"sourceCardIds"`
	SourceNoteIDs   []string `json:"sourceNoteIds"`
	DateScopeStart  *int64   `json:"dateScopeStart"`
	DateScopeEnd    *int64   `json:"dateScopeEnd"`
	Template        string   `json:"template,omitempty"`
	Model           string   `json:"model,omitempty"`
	BasedOn         string   `json:"basedOn,omitempty"`
	Status          string   `json:"status,omitempty"`
	GeneratedAt     int64    `json:"generatedAt,omitempty"`
	CreatedAt       int64    `json:"createdAt"`
	UpdatedAt       int64    `json:"updatedAt"`
	IsDeleted       bool     `json:"isDeleted"`
}

// 作答事件跨端同步（FR-SYN-04）：一次作答是一条**不可变事件**，实体 id 就是作答 id。
// 只追加不改写——同 id 已存在即视为同一事件，跳过而不是覆盖。
type syncedAttempt struct {
	ID           string `json:"id"`
	QuestionID   string `json:"questionId"`
	Mode         string `json:"mode"`
	StartedAt    int64  `json:"startedAt"`
	DurationMs   int64  `json:"durationMs"`
	ResponseJSON string `json:"responseJson"`
	Correct      bool   `json:"correct"`
	CreatedAt    int64  `json:"createdAt"`
}

// 转写分段跨端同步策略（WP-09）：按 note 聚合，每个 (note, sourceRef) 只同步**最新 rev**
// 的 run 与分段；历史版本保留本机不搬运，删除随笔记墓碑级联（不单独发转写墓碑）。
type syncedTranscriptSegment struct {
	ID        string `json:"id"`
	SourceRef string `json:"sourceRef"`
	Rev       int64  `json:"rev"`
	StartMs   int64  `json:"startMs"`
	EndMs     int64  `json:"endMs"`
	Text      string `json:"text"`
	Lang      string `json:"lang"`
	Speaker   string `json:"speaker"`
	Model     string `json:"model"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

type syncedTranscriptRun struct {
	SourceRef    string `json:"sourceRef"`
	Rev          int64  `json:"rev"`
	Model        string `json:"model"`
	Lang         string `json:"lang"`
	SegmentCount int    `json:"segmentCount"`
	AudioMs      int64  `json:"audioMs"`
	CreatedAt    int64  `json:"createdAt"`
}

type syncedTranscript struct {
	NoteID   string                    `json:"noteId"`
	Runs     []syncedTranscriptRun     `json:"runs"`
	Segments []syncedTranscriptSegment `json:"segments"`
}

func syncedShardPayload(ctx context.Context, tx *sql.Tx, kind, id string) (json.RawMessage, bool, error) {
	switch kind {
	case SyncKindNoteFragment:
		var item syncedFragment
		err := tx.QueryRowContext(ctx,
			`SELECT note_id, kind, source_url, normalized_url, site, author, captured_at, intent, status, snapshot_ref, created_at, updated_at
			 FROM note_fragments WHERE note_id = ?`, id).
			Scan(&item.NoteID, &item.Kind, &item.SourceURL, &item.NormalizedURL, &item.Site, &item.Author,
				&item.CapturedAt, &item.Intent, &item.Status, &item.SnapshotRef, &item.CreatedAt, &item.UpdatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, true, nil
		}
		if err != nil {
			return nil, true, err
		}
		data, err := json.Marshal(item)
		return data, true, err
	case SyncKindLearningGoal:
		var item syncedLearningGoal
		var subjectsJSON string
		err := tx.QueryRowContext(ctx,
			`SELECT id, exam_name, exam_date, target, subjects_json, syllabus_source, syllabus_version, archived_at, created_at, updated_at
			 FROM learning_goals WHERE id = ?`, id).
			Scan(&item.ID, &item.ExamName, &item.ExamDate, &item.Target, &subjectsJSON, &item.SyllabusSource,
				&item.SyllabusVersion, &item.ArchivedAt, &item.CreatedAt, &item.UpdatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, true, nil
		}
		if err != nil {
			return nil, true, err
		}
		item.Subjects = []string{}
		if subjectsJSON != "" && subjectsJSON != "[]" {
			if err := json.Unmarshal([]byte(subjectsJSON), &item.Subjects); err != nil {
				return nil, true, errtext.Wrap("解析学习目标科目列表失败", err)
			}
		}
		if item.Subjects == nil {
			item.Subjects = []string{}
		}
		data, err := json.Marshal(item)
		return data, true, err
	case SyncKindQuestion:
		var item syncedQuestion
		var optionsJSON, answerJSON, nodesJSON string
		var verified int
		err := tx.QueryRowContext(ctx,
			`SELECT id, type, stem, options_json, answer_json, explanation, difficulty, node_ids_json, source_kind, source_ref, verified, created_at, updated_at
			 FROM questions WHERE id = ?`, id).
			Scan(&item.ID, &item.Type, &item.Stem, &optionsJSON, &answerJSON, &item.Explanation, &item.Difficulty,
				&nodesJSON, &item.SourceKind, &item.SourceRef, &verified, &item.CreatedAt, &item.UpdatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, true, nil
		}
		if err != nil {
			return nil, true, err
		}
		item.Options = []questions.Option{}
		if optionsJSON != "" && optionsJSON != "[]" {
			if err := json.Unmarshal([]byte(optionsJSON), &item.Options); err != nil {
				return nil, true, errtext.Wrap("解析题目选项失败", err)
			}
		}
		if item.Options == nil {
			item.Options = []questions.Option{}
		}
		if answerJSON != "" && answerJSON != "{}" {
			if err := json.Unmarshal([]byte(answerJSON), &item.Answer); err != nil {
				return nil, true, errtext.Wrap("解析题目答案失败", err)
			}
		}
		item.NodeIDs = []string{}
		if nodesJSON != "" && nodesJSON != "[]" {
			if err := json.Unmarshal([]byte(nodesJSON), &item.NodeIDs); err != nil {
				return nil, true, errtext.Wrap("解析题目关联知识点失败", err)
			}
		}
		if item.NodeIDs == nil {
			item.NodeIDs = []string{}
		}
		item.Verified = verified != 0
		data, err := json.Marshal(item)
		return data, true, err
	case SyncKindArtifact:
		var item syncedArtifact
		var cardsJSON, notesJSON string
		var deleted int
		err := tx.QueryRowContext(ctx,
			`SELECT id, artifact_type, title, content_markdown, source_card_ids, source_note_ids,
			        date_scope_start, date_scope_end, template, model, based_on, status, generated_at,
			        created_at, updated_at, is_deleted
			 FROM artifacts WHERE id = ?`, id).
			Scan(&item.ID, &item.ArtifactType, &item.Title, &item.ContentMarkdown, &cardsJSON, &notesJSON,
				&item.DateScopeStart, &item.DateScopeEnd, &item.Template, &item.Model, &item.BasedOn,
				&item.Status, &item.GeneratedAt, &item.CreatedAt, &item.UpdatedAt, &deleted)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, true, nil
		}
		if err != nil {
			return nil, true, err
		}
		item.SourceCardIDs = []string{}
		if cardsJSON != "" && cardsJSON != "[]" {
			if err := json.Unmarshal([]byte(cardsJSON), &item.SourceCardIDs); err != nil {
				return nil, true, errtext.Wrap("解析产物来源卡片列表失败", err)
			}
		}
		if item.SourceCardIDs == nil {
			item.SourceCardIDs = []string{}
		}
		item.SourceNoteIDs = []string{}
		if notesJSON != "" && notesJSON != "[]" {
			if err := json.Unmarshal([]byte(notesJSON), &item.SourceNoteIDs); err != nil {
				return nil, true, errtext.Wrap("解析产物来源笔记列表失败", err)
			}
		}
		if item.SourceNoteIDs == nil {
			item.SourceNoteIDs = []string{}
		}
		item.IsDeleted = deleted != 0
		data, err := json.Marshal(item)
		return data, true, err
	case SyncKindFeedSaved:
		var item syncedFeedSaved
		var sourceTitle, sourceType, sourceTarget sql.NullString
		err := tx.QueryRowContext(ctx,
			`SELECT i.id, i.source_id, i.guid, i.url, i.normalized_url, i.title, i.summary, i.author,
			        i.published_at, i.fetched_at, i.content_hash, i.state, i.snapshot_ref, i.created_at, i.updated_at,
			        s.title, s.type, s.target_url
			 FROM feed_items i LEFT JOIN feed_sources s ON s.id = i.source_id WHERE i.id = ?`, id).
			Scan(&item.ID, &item.SourceID, &item.GUID, &item.URL, &item.NormalizedURL, &item.Title, &item.Summary,
				&item.Author, &item.PublishedAt, &item.FetchedAt, &item.ContentHash, &item.State, &item.SnapshotRef,
				&item.CreatedAt, &item.UpdatedAt, &sourceTitle, &sourceType, &sourceTarget)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, true, nil
		}
		if err != nil {
			return nil, true, err
		}
		if item.State != "saved" && item.State != "archived" {
			return nil, true, nil
		}
		item.SourceTitle = sourceTitle.String
		item.SourceType = sourceType.String
		item.SourceTarget = sourceTarget.String
		data, err := json.Marshal(item)
		return data, true, err
	case SyncKindTranscript:
		runRows, err := tx.QueryContext(ctx,
			`SELECT source_ref, rev, model, lang, segment_count, audio_ms, created_at
			 FROM transcript_runs r
			 WHERE note_id = ? AND rev = (
			   SELECT MAX(rev) FROM transcript_runs r2 WHERE r2.note_id = r.note_id AND r2.source_ref = r.source_ref
			 )
			 ORDER BY source_ref`, id)
		if err != nil {
			return nil, true, err
		}
		item := syncedTranscript{NoteID: id, Runs: []syncedTranscriptRun{}, Segments: []syncedTranscriptSegment{}}
		type runKey struct {
			sourceRef string
			rev       int64
		}
		keys := make([]runKey, 0)
		for runRows.Next() {
			var run syncedTranscriptRun
			if err := runRows.Scan(&run.SourceRef, &run.Rev, &run.Model, &run.Lang, &run.SegmentCount, &run.AudioMs, &run.CreatedAt); err != nil {
				runRows.Close()
				return nil, true, err
			}
			item.Runs = append(item.Runs, run)
			keys = append(keys, runKey{run.SourceRef, run.Rev})
		}
		if err := runRows.Err(); err != nil {
			runRows.Close()
			return nil, true, err
		}
		runRows.Close()
		if len(item.Runs) == 0 {
			return nil, true, nil
		}
		for _, key := range keys {
			segRows, err := tx.QueryContext(ctx,
				`SELECT id, source_ref, rev, start_ms, end_ms, text, lang, speaker, model, created_at, updated_at
				 FROM transcript_segments WHERE note_id = ? AND source_ref = ? AND rev = ? ORDER BY start_ms, id`,
				id, key.sourceRef, key.rev)
			if err != nil {
				return nil, true, err
			}
			for segRows.Next() {
				var seg syncedTranscriptSegment
				if err := segRows.Scan(&seg.ID, &seg.SourceRef, &seg.Rev, &seg.StartMs, &seg.EndMs, &seg.Text,
					&seg.Lang, &seg.Speaker, &seg.Model, &seg.CreatedAt, &seg.UpdatedAt); err != nil {
					segRows.Close()
					return nil, true, err
				}
				item.Segments = append(item.Segments, seg)
			}
			if err := segRows.Err(); err != nil {
				segRows.Close()
				return nil, true, err
			}
			segRows.Close()
		}
		data, err := json.Marshal(item)
		return data, true, err
	case SyncKindAttempt:
		var item syncedAttempt
		err := tx.QueryRowContext(ctx,
			`SELECT id, question_id, mode, started_at, duration_ms, response_json, correct, created_at
			 FROM question_attempts WHERE id = ?`, id).
			Scan(&item.ID, &item.QuestionID, &item.Mode, &item.StartedAt, &item.DurationMs,
				&item.ResponseJSON, &item.Correct, &item.CreatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, true, nil
		}
		if err != nil {
			return nil, true, err
		}
		data, err := json.Marshal(item)
		return data, true, err
	default:
		return nil, false, nil
	}
}

func applySyncedShardPayload(ctx context.Context, tx *sql.Tx, body syncShardBody) (bool, error) {
	switch body.Kind {
	case SyncKindNoteFragment:
		var item syncedFragment
		if err := json.Unmarshal(body.Payload, &item); err != nil {
			return true, errtext.Wrap("解析远端碎片失败", err)
		}
		if item.NoteID != body.ID {
			return true, errors.New("远端碎片标识与分片不一致")
		}
		var noteExists int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes WHERE id = ?", item.NoteID).Scan(&noteExists); err != nil {
			return true, err
		}
		if noteExists == 0 {
			return true, errors.New("远端碎片对应的笔记尚未同步")
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO note_fragments (note_id, kind, source_url, normalized_url, site, author, captured_at, intent, status, snapshot_ref, created_at, updated_at)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,?)
			 ON CONFLICT(note_id) DO UPDATE SET
			   kind = excluded.kind, source_url = excluded.source_url, normalized_url = excluded.normalized_url,
			   site = excluded.site, author = excluded.author, captured_at = excluded.captured_at,
			   intent = excluded.intent, status = excluded.status, snapshot_ref = excluded.snapshot_ref,
			   updated_at = excluded.updated_at`,
			item.NoteID, item.Kind, item.SourceURL, item.NormalizedURL, item.Site, item.Author, item.CapturedAt,
			item.Intent, item.Status, item.SnapshotRef, item.CreatedAt, item.UpdatedAt)
		return true, err
	case SyncKindLearningGoal:
		var item syncedLearningGoal
		if err := json.Unmarshal(body.Payload, &item); err != nil {
			return true, errtext.Wrap("解析远端学习目标失败", err)
		}
		if item.ID != body.ID {
			return true, errors.New("远端学习目标标识与分片不一致")
		}
		subjects := item.Subjects
		if subjects == nil {
			subjects = []string{}
		}
		subjectsJSON, err := json.Marshal(subjects)
		if err != nil {
			return true, errors.New("远端学习目标学科序列化失败")
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO learning_goals (id, exam_name, exam_date, target, subjects_json, syllabus_source, syllabus_version, archived_at, created_at, updated_at)
			 VALUES (?,?,?,?,?,?,?,?,?,?)
			 ON CONFLICT(id) DO UPDATE SET
			   exam_name = excluded.exam_name, exam_date = excluded.exam_date, target = excluded.target,
			   subjects_json = excluded.subjects_json, syllabus_source = excluded.syllabus_source,
			   syllabus_version = excluded.syllabus_version, archived_at = excluded.archived_at,
			   updated_at = excluded.updated_at`,
			item.ID, item.ExamName, item.ExamDate, item.Target, string(subjectsJSON), item.SyllabusSource,
			item.SyllabusVersion, item.ArchivedAt, item.CreatedAt, item.UpdatedAt)
		return true, err
	case SyncKindQuestion:
		var item syncedQuestion
		if err := json.Unmarshal(body.Payload, &item); err != nil {
			return true, errtext.Wrap("解析远端题目失败", err)
		}
		if item.ID != body.ID {
			return true, errors.New("远端题目标识与分片不一致")
		}
		if item.Options == nil {
			item.Options = []questions.Option{}
		}
		if item.NodeIDs == nil {
			item.NodeIDs = []string{}
		}
		optionsJSON, err := json.Marshal(item.Options)
		if err != nil {
			return true, errors.New("远端题目选项序列化失败")
		}
		answerJSON, err := json.Marshal(item.Answer)
		if err != nil {
			return true, errors.New("远端题目答案序列化失败")
		}
		nodesJSON, err := json.Marshal(item.NodeIDs)
		if err != nil {
			return true, errors.New("远端题目知识点序列化失败")
		}
		verified := 0
		if item.Verified {
			verified = 1
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO questions (id, type, stem, options_json, answer_json, explanation, difficulty, node_ids_json, source_kind, source_ref, verified, created_at, updated_at)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
			 ON CONFLICT(id) DO UPDATE SET
			   type = excluded.type, stem = excluded.stem, options_json = excluded.options_json,
			   answer_json = excluded.answer_json, explanation = excluded.explanation, difficulty = excluded.difficulty,
			   node_ids_json = excluded.node_ids_json, source_kind = excluded.source_kind, source_ref = excluded.source_ref,
			   verified = excluded.verified, updated_at = excluded.updated_at`,
			item.ID, item.Type, item.Stem, string(optionsJSON), string(answerJSON), item.Explanation, item.Difficulty,
			string(nodesJSON), item.SourceKind, item.SourceRef, verified, item.CreatedAt, item.UpdatedAt)
		return true, err
	case SyncKindArtifact:
		var item syncedArtifact
		if err := json.Unmarshal(body.Payload, &item); err != nil {
			return true, errtext.Wrap("解析远端产物失败", err)
		}
		if item.ID != body.ID {
			return true, errors.New("远端产物标识与分片不一致")
		}
		if item.SourceCardIDs == nil {
			item.SourceCardIDs = []string{}
		}
		if item.SourceNoteIDs == nil {
			item.SourceNoteIDs = []string{}
		}
		cardsJSON, err := json.Marshal(item.SourceCardIDs)
		if err != nil {
			return true, errors.New("远端产物来源序列化失败")
		}
		notesJSON, err := json.Marshal(item.SourceNoteIDs)
		if err != nil {
			return true, errors.New("远端产物笔记来源序列化失败")
		}
		deleted := 0
		if item.IsDeleted {
			deleted = 1
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO artifacts (id, artifact_type, title, content_markdown, source_card_ids, source_note_ids,
			                        date_scope_start, date_scope_end, template, model, based_on, status, generated_at,
			                        created_at, updated_at, is_deleted)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			 ON CONFLICT(id) DO UPDATE SET
			   artifact_type = excluded.artifact_type, title = excluded.title, content_markdown = excluded.content_markdown,
			   source_card_ids = excluded.source_card_ids, source_note_ids = excluded.source_note_ids,
			   date_scope_start = excluded.date_scope_start, date_scope_end = excluded.date_scope_end,
			   template = excluded.template, model = excluded.model, based_on = excluded.based_on,
			   status = excluded.status, generated_at = excluded.generated_at,
			   updated_at = excluded.updated_at, is_deleted = excluded.is_deleted`,
			item.ID, item.ArtifactType, item.Title, item.ContentMarkdown, string(cardsJSON), string(notesJSON),
			item.DateScopeStart, item.DateScopeEnd, item.Template, item.Model, item.BasedOn, item.Status,
			item.GeneratedAt, item.CreatedAt, item.UpdatedAt, deleted)
		return true, err
	case SyncKindFeedSaved:
		var item syncedFeedSaved
		if err := json.Unmarshal(body.Payload, &item); err != nil {
			return true, errtext.Wrap("解析远端收藏条目失败", err)
		}
		if item.ID != body.ID {
			return true, errors.New("远端收藏条目标识与分片不一致")
		}
		if item.State != "saved" && item.State != "archived" {
			item.State = "saved"
		}
		sourceType := strings.TrimSpace(item.SourceType)
		if sourceType == "" {
			sourceType = feeds.TypeOther
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO feed_sources (id, type, title, target_url, created_at, updated_at)
			 VALUES (?,?,?,?,?,?)
			 ON CONFLICT(id) DO NOTHING`,
			item.SourceID, sourceType, item.SourceTitle, item.SourceTarget, item.CreatedAt, item.UpdatedAt); err != nil {
			return true, errtext.Wrap("写入远端订阅源失败", err)
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO feed_items (id, source_id, guid, url, normalized_url, title, summary, author, published_at, fetched_at, content_hash, state, snapshot_ref, created_at, updated_at)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			 ON CONFLICT(id) DO UPDATE SET
			   guid = excluded.guid, url = excluded.url, normalized_url = excluded.normalized_url,
			   title = excluded.title, summary = excluded.summary, author = excluded.author,
			   published_at = excluded.published_at, fetched_at = excluded.fetched_at, content_hash = excluded.content_hash,
			   state = CASE WHEN feed_items.state IN ('saved', 'archived') THEN feed_items.state ELSE excluded.state END,
			   snapshot_ref = excluded.snapshot_ref, updated_at = excluded.updated_at`,
			item.ID, item.SourceID, item.GUID, item.URL, item.NormalizedURL, item.Title, item.Summary, item.Author,
			item.PublishedAt, item.FetchedAt, item.ContentHash, item.State, item.SnapshotRef, item.CreatedAt, item.UpdatedAt)
		return true, err
	case SyncKindAttempt:
		var item syncedAttempt
		if err := json.Unmarshal(body.Payload, &item); err != nil {
			return true, errtext.Wrap("解析远端作答失败", err)
		}
		if item.ID != body.ID {
			return true, errors.New("远端作答标识与分片不一致")
		}
		if item.QuestionID == "" {
			return true, errors.New("远端作答缺少题目标识")
		}
		// 题目还没同步过来时**不能应用**：外键会失败，整次拉取失败则会把这一批都卡住。
		// 所以显式判一次并返回「延后」——不写本库、不记回执，等题目到齐后的下一轮再试。
		var questionExists int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM questions WHERE id = ?", item.QuestionID).Scan(&questionExists); err != nil {
			return true, err
		}
		if questionExists == 0 {
			return true, errtext.Wrap("远端作答关联的题目尚未同步，本次先不应用", errShardDeferred)
		}
		// 不可变事件：同 id 已存在就跳过，不覆盖历史。
		_, err := tx.ExecContext(ctx,
			`INSERT INTO question_attempts (id, question_id, mode, started_at, duration_ms, response_json, correct, created_at)
			 VALUES (?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`,
			item.ID, item.QuestionID, item.Mode, item.StartedAt, item.DurationMs, item.ResponseJSON,
			boolInt(item.Correct), item.CreatedAt)
		return true, err
	case SyncKindTranscript:
		var item syncedTranscript
		if err := json.Unmarshal(body.Payload, &item); err != nil {
			return true, errtext.Wrap("解析远端转写分段失败", err)
		}
		if item.NoteID != body.ID {
			return true, errors.New("远端转写标识与分片不一致")
		}
		var noteExists int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes WHERE id = ?", item.NoteID).Scan(&noteExists); err != nil {
			return true, err
		}
		if noteExists == 0 {
			return true, errors.New("远端转写对应的笔记尚未同步")
		}
		allowed := make(map[string]bool, len(item.Runs))
		for _, run := range item.Runs {
			allowed[fmt.Sprintf("%s\x00%d", run.SourceRef, run.Rev)] = true
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO transcript_runs (note_id, source_ref, rev, model, lang, segment_count, audio_ms, created_at)
				 VALUES (?,?,?,?,?,?,?,?)
				 ON CONFLICT(note_id, source_ref, rev) DO UPDATE SET
				   model = excluded.model, lang = excluded.lang, segment_count = excluded.segment_count,
				   audio_ms = excluded.audio_ms, created_at = excluded.created_at`,
				item.NoteID, run.SourceRef, run.Rev, run.Model, run.Lang, run.SegmentCount, run.AudioMs, run.CreatedAt); err != nil {
				return true, err
			}
			if _, err := tx.ExecContext(ctx,
				"DELETE FROM transcript_segments WHERE note_id = ? AND source_ref = ? AND rev = ?",
				item.NoteID, run.SourceRef, run.Rev); err != nil {
				return true, err
			}
		}
		for _, seg := range item.Segments {
			if !allowed[fmt.Sprintf("%s\x00%d", seg.SourceRef, seg.Rev)] {
				return true, errors.New("远端转写分段引用了清单之外的运行版本")
			}
			if seg.ID == "" {
				return true, errors.New("远端转写分段缺少标识")
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO transcript_segments (id, note_id, source_ref, rev, start_ms, end_ms, text, lang, speaker, model, created_at, updated_at)
				 VALUES (?,?,?,?,?,?,?,?,?,?,?,?)
				 ON CONFLICT(id) DO UPDATE SET
				   note_id = excluded.note_id, source_ref = excluded.source_ref, rev = excluded.rev,
				   start_ms = excluded.start_ms, end_ms = excluded.end_ms, text = excluded.text,
				   lang = excluded.lang, speaker = excluded.speaker, model = excluded.model,
				   created_at = excluded.created_at, updated_at = excluded.updated_at`,
				seg.ID, item.NoteID, seg.SourceRef, seg.Rev, seg.StartMs, seg.EndMs, seg.Text,
				seg.Lang, seg.Speaker, seg.Model, seg.CreatedAt, seg.UpdatedAt); err != nil {
				return true, err
			}
		}
		return true, nil
	default:
		return false, nil
	}
}

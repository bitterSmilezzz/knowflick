package library

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/questions"
)

// 分片协议黄金向量导出器（跨端分片字节对拍）。
//
// 两类向量：
//  1. **分片体级**：给定分片体（含已编码 payload），核对整份字节与分片名；
//  2. **实体级**：给一篇笔记的原始字段，核对安卓能否自己编出与桌面**逐字节相同**的 payload。
//
// 第二类才是真缺口：第一类可以从桌面字节里切 payload，绕过了编码能力。
//
// 用法：
//
//	go test ./internal/library -run TestGenerateShardProtocolVectors -write-shard-golden
const shardGoldenPath = "../../../../apps/android/shared-data/src/jvmTest/resources/sync-shard-vectors.json"

var writeShardGolden = flag.Bool("write-shard-golden", false, "写出分片协议黄金向量")

type shardVector struct {
	Name      string        `json:"name"`
	Body      syncShardBody `json:"body"`
	Bytes     []byte        `json:"bytes"`
	ShardName string        `json:"shardName"`
}

// noteEntityVector 是「实体级」向量：给原始字段，核对编出的 payload 字节。
type noteEntityVector struct {
	Name             string   `json:"name"`
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	BodyMD           string   `json:"bodyMd"`
	Notebook         *string  `json:"notebook"`
	Tags             []string `json:"tags"`
	IsPinned         bool     `json:"isPinned"`
	IsFavorite       bool     `json:"isFavorite"`
	ArchivedAt       *int64   `json:"archivedAt"`
	SourceMaterialID *string  `json:"sourceMaterialId"`
	Revision         int64    `json:"currentRevision"`
	CreatedAt        int64    `json:"createdAt"`
	UpdatedAt        int64    `json:"updatedAt"`
	// 删除态也参与内容寻址：墓碑的 payload 与正文版不同，两端字节必须一致。
	IsDeleted bool   `json:"isDeleted"`
	DeletedAt *int64 `json:"deletedAt"`
	// NoteCreatedAt 等缺失时用到的零值字段也在结构里，保持与 backupNote 一致。
	ExpectedPayload []byte `json:"expectedPayload"`
}

// questionEntityVector 是题目实体级向量：安卓要能从自己的题库题目编出与桌面
// `json.Marshal(syncedQuestion)` 逐字节相同的 payload，否则两端算出的分片名不同、互相看不见。
type questionEntityVector struct {
	Name            string             `json:"name"`
	ID              string             `json:"id"`
	Type            string             `json:"type"`
	Stem            string             `json:"stem"`
	Options         []questions.Option `json:"options"`
	Answer          questions.Answer   `json:"answer"`
	Explanation     string             `json:"explanation"`
	Difficulty      int                `json:"difficulty"`
	NodeIDs         []string           `json:"nodeIds"`
	SourceKind      string             `json:"sourceKind"`
	SourceRef       string             `json:"sourceRef"`
	Verified        bool               `json:"verified"`
	CreatedAt       int64              `json:"createdAt"`
	UpdatedAt       int64              `json:"updatedAt"`
	ExpectedPayload []byte             `json:"expectedPayload"`
}

// attemptEntityVector 是作答实体级向量：安卓要能从自己的作答记录编出与桌面
// `json.Marshal(syncedAttempt)` 逐字节相同的 payload。
type attemptEntityVector struct {
	Name            string `json:"name"`
	ID              string `json:"id"`
	QuestionID      string `json:"questionId"`
	Mode            string `json:"mode"`
	StartedAt       int64  `json:"startedAt"`
	DurationMs      int64  `json:"durationMs"`
	ResponseJSON    string `json:"responseJson"`
	Correct         bool   `json:"correct"`
	CreatedAt       int64  `json:"createdAt"`
	ExpectedPayload []byte `json:"expectedPayload"`
}

type shardGoldenFile struct {
	Shards    []shardVector          `json:"shards"`
	Notes     []noteEntityVector     `json:"notes"`
	Questions []questionEntityVector `json:"questions"`
	Attempts  []attemptEntityVector  `json:"attempts"`
}

func TestGenerateShardProtocolVectors(t *testing.T) {
	if !*writeShardGolden {
		t.Skip("用 -write-shard-golden 生成")
	}
	deletedAt := int64(1700000000000)
	payload := json.RawMessage(`{"id":"n1","title":"标题","bodyMd":"正文","currentRevision":2}`)
	cases := []struct {
		name string
		body syncShardBody
	}{
		{
			name: "笔记分片",
			body: syncShardBody{
				Kind: "note", ID: "note-with-dash", Revision: 2,
				OriginDevice: "device-abc", Base: "01188bc16821d6ab81c328e9bf122d5247129da45c7f70c6ae08754bbcfc9539",
				Payload: payload,
			},
		},
		{
			name: "删除态分片",
			body: syncShardBody{
				Kind: "note", ID: "n2", Revision: 5, DeletedAt: &deletedAt,
				OriginDevice: "device-abc", Payload: payload,
			},
		},
		{
			name: "id 含需替换字符",
			body: syncShardBody{
				Kind: "note", ID: "a/b:c d", Revision: 1,
				OriginDevice: "device-abc", Payload: payload,
			},
		},
		{
			name: "顶层 id 含 HTML 字符",
			body: syncShardBody{
				Kind: "note", ID: "id<a>&b", Revision: 1,
				OriginDevice: "dev<ice>",
				Payload:      json.RawMessage(`{"id":"n4","title":"普通标题","bodyMd":"正文"}`),
			},
		},
		{
			name: "净化 id 超长截断补短哈希",
			body: syncShardBody{
				Kind:     "note",
				ID:       "abcdefghijabcdefghijabcdefghijabcdefghijabcdefghijabcdefghij",
				Revision: 1, OriginDevice: "device-abc", Payload: payload,
			},
		},
	}
	vectors := make([]shardVector, 0, len(cases))
	for _, item := range cases {
		data, err := json.Marshal(item.body)
		if err != nil {
			t.Fatal(err)
		}
		vectors = append(vectors, shardVector{
			Name: item.name, Body: item.body, Bytes: data,
			ShardName: SyncShardName(item.body.Kind, item.body.ID, item.body.Revision) + "." + shardDigest(data),
		})
	}

	// 实体级：桌面真实链路先 Marshal 实体，安卓要能独立编出同一串。
	notebook := "工作"
	archivedAt := int64(1700000001111)
	sourceMaterial := "m-1"
	noteCases := []struct {
		name string
		note backupNote
	}{
		{
			name: "普通笔记",
			note: backupNote{ID: "n6", Title: "标题", BodyMD: "正文", Tags: []string{},
				CurrentRevision: 1, CreatedAt: 100, UpdatedAt: 200},
		},
		{
			name: "含 HTML 字符与换行",
			note: backupNote{ID: "n7", Title: "a<b>&c\"d", BodyMD: "行1\n行2\t制表",
				Tags: []string{"x&y"}, CurrentRevision: 3, CreatedAt: 100, UpdatedAt: 300},
		},
		{
			// 删除态笔记（墓碑）：同步刚打通的是这条路径，
			// 但此前实体级向量里一条删除态都没有——两端墓碑 payload 的字节一致性从未被钉住。
			name: "删除态笔记（墓碑）",
			note: backupNote{ID: "n9", Title: "已删除的笔记", BodyMD: "正文",
				Tags: []string{}, IsDeleted: true, DeletedAt: &deletedAt,
				CurrentRevision: 3, CreatedAt: 100, UpdatedAt: 300},
		},
		{
			// 笔记本 / 归档 / 来源素材这三个字段**参与内容寻址**：
			// 安卓原先编 payload 时漏了它们，两端会算出不同的分片名，
			// 于是同一篇笔记在两台上互相看不见。这条向量就是钉住它们的。
			name: "带笔记本与归档的笔记",
			note: backupNote{ID: "n8", Title: "带笔记本", BodyMD: "正文",
				Notebook: &notebook, Tags: []string{"t1"},
				ArchivedAt: &archivedAt, SourceMaterialID: &sourceMaterial,
				CurrentRevision: 4, CreatedAt: 100, UpdatedAt: 400},
		},
	}
	noteVectors := make([]noteEntityVector, 0, len(noteCases))
	for _, item := range noteCases {
		encoded, err := json.Marshal(item.note)
		if err != nil {
			t.Fatal(err)
		}
		noteVectors = append(noteVectors, noteEntityVector{
			Name: item.name, ID: item.note.ID, Title: item.note.Title, BodyMD: item.note.BodyMD,
			Notebook: item.note.Notebook,
			Tags:     item.note.Tags, IsPinned: item.note.IsPinned, IsFavorite: item.note.IsFavorite,
			ArchivedAt: item.note.ArchivedAt, SourceMaterialID: item.note.SourceMaterialID,
			Revision: item.note.CurrentRevision, CreatedAt: item.note.CreatedAt, UpdatedAt: item.note.UpdatedAt,
			IsDeleted: item.note.IsDeleted, DeletedAt: item.note.DeletedAt,
			ExpectedPayload: encoded,
		})
	}

	questionCases := []struct {
		name string
		item syncedQuestion
	}{
		{
			name: "判断题",
			item: syncedQuestion{ID: "q-1", Type: questions.TypeJudge, Stem: "水的沸点是 100℃",
				Options: []questions.Option{}, Answer: questions.Answer{Bool: boolPtr(true)},
				NodeIDs: []string{}, SourceKind: questions.SourceUser, CreatedAt: 100, UpdatedAt: 200},
		},
		{
			name: "单选题（含 HTML 字符与换行）",
			item: syncedQuestion{ID: "q-2", Type: questions.TypeSingle, Stem: "a<b>&c\"d\n行2",
				Options: []questions.Option{{Key: "A", Text: "甲 <x>"}, {Key: "B", Text: "乙 & 丙"}},
				Answer:  questions.Answer{Keys: []string{"A"}},
				NodeIDs: []string{}, SourceKind: questions.SourceUser, CreatedAt: 100, UpdatedAt: 300},
		},
		{
			name: "主观题（参考答案）",
			item: syncedQuestion{ID: "q-3", Type: questions.TypeCase, Stem: "简述",
				Options: []questions.Option{}, Answer: questions.Answer{Reference: "采分点 1\n采分点 2"},
				NodeIDs: []string{}, SourceKind: questions.SourceUser, CreatedAt: 100, UpdatedAt: 400},
		},
	}
	questionVectors := make([]questionEntityVector, 0, len(questionCases))
	for _, item := range questionCases {
		encoded, err := json.Marshal(item.item)
		if err != nil {
			t.Fatal(err)
		}
		questionVectors = append(questionVectors, questionEntityVector{
			Name: item.name, ID: item.item.ID, Type: item.item.Type, Stem: item.item.Stem,
			Options: item.item.Options, Answer: item.item.Answer, Explanation: item.item.Explanation,
			Difficulty: item.item.Difficulty, NodeIDs: item.item.NodeIDs, SourceKind: item.item.SourceKind,
			SourceRef: item.item.SourceRef, Verified: item.item.Verified,
			CreatedAt: item.item.CreatedAt, UpdatedAt: item.item.UpdatedAt,
			ExpectedPayload: encoded,
		})
	}

	attemptCases := []struct {
		name string
		item syncedAttempt
	}{
		{
			name: "客观题作答",
			item: syncedAttempt{ID: "android-device-a-1", QuestionID: "android-device-a-q-1", Mode: questions.ModeDrill,
				StartedAt: 1000, DurationMs: 0, ResponseJSON: `{"keys":["A"]}`, Correct: true, CreatedAt: 1000},
		},
		{
			name: "作答含 HTML 字符",
			item: syncedAttempt{ID: "android-device-a-2", QuestionID: "android-device-a-q-2", Mode: questions.ModeDrill,
				StartedAt: 2000, DurationMs: 0, ResponseJSON: `{"reference":"a<b>&c"}`, Correct: false, CreatedAt: 2000},
		},
	}
	attemptVectors := make([]attemptEntityVector, 0, len(attemptCases))
	for _, item := range attemptCases {
		encoded, err := json.Marshal(item.item)
		if err != nil {
			t.Fatal(err)
		}
		attemptVectors = append(attemptVectors, attemptEntityVector{
			Name: item.name, ID: item.item.ID, QuestionID: item.item.QuestionID, Mode: item.item.Mode,
			StartedAt: item.item.StartedAt, DurationMs: item.item.DurationMs, ResponseJSON: item.item.ResponseJSON,
			Correct: item.item.Correct, CreatedAt: item.item.CreatedAt, ExpectedPayload: encoded,
		})
	}

	file := shardGoldenFile{Shards: vectors, Notes: noteVectors, Questions: questionVectors, Attempts: attemptVectors}
	out, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(shardGoldenPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shardGoldenPath, out, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("已写出 %d 条分片向量 + %d 条笔记向量 + %d 条题目向量 + %d 条作答向量到 %s", len(vectors), len(noteVectors), len(questionVectors), len(attemptVectors), shardGoldenPath)
}

package library

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// 分片协议黄金向量导出器（跨端分片字节对拍）。
//
// 判据已经用黄金向量钉住了（P3-5.3），但**分片字节本身**也要钉：
// 分片名 = kind-id-rN.<sha256(分片体字节)>，两端必须算出同一个名字、
// 同一串字节，否则内容寻址会互相看不见。
//
// 用法：
//   go test ./internal/library -run TestGenerateShardProtocolVectors -write-golden
// 生成 apps/android/shared-data/src/jvmTest/resources/sync-shard-vectors.json。
const shardGoldenPath = "../../../../apps/android/shared-data/src/jvmTest/resources/sync-shard-vectors.json"

// 复用前一个导出器的 flag 会重复注册同名 flag 导致 panic，这里用独立名字。
var writeShardGolden = flag.Bool("write-shard-golden", false, "写出分片协议黄金向量")

type shardVector struct {
	Name string `json:"name"`
	// Body 是分片体（引擎里的真实结构）。
	Body syncShardBody `json:"body"`
	// Bytes 是引擎 json.Marshal 后的**真实字节**（base64）。
	Bytes []byte `json:"bytes"`
	// ShardName 期望的分片名（引擎算出来的）。
	ShardName string `json:"shardName"`
}

func TestGenerateShardProtocolVectors(t *testing.T) {
	if !*writeShardGolden {
		t.Skip("用 -write-golden 生成")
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
			name: "含 HTML 字符与引号",
			body: syncShardBody{
				Kind: "note", ID: "n3", Revision: 1,
				OriginDevice: "device-abc",
				Payload: json.RawMessage(`{"id":"n3","title":"a<b>&c\"d","bodyMd":"行1\n行2"}`),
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
				Payload: json.RawMessage(`{"id":"n4","title":"普通标题","bodyMd":"正文"}`),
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
			Name: item.name,
			Body: item.body,
			Bytes: data,
			ShardName: SyncShardName(item.body.Kind, item.body.ID, item.body.Revision) + "." + shardDigest(data),
		})
	}
	out, err := json.MarshalIndent(vectors, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(shardGoldenPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shardGoldenPath, out, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("已写出 %d 条分片协议向量到 %s", len(vectors), shardGoldenPath)
}
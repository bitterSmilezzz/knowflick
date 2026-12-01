package syncback

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// PROPFIND 解析黄金向量导出器（跨端对拍）。
//
// 安卓要复刻同一套 WebDAV 协议，但不能调 Go 代码——两份解析器必然漂移。
// 办法与同步判据、分片协议一致：**期望值来自桌面的实际输出**，不是手写。
//
// 用法：
//
//	go test ./internal/syncback -run TestGeneratePropfindVectors -write-propfind-golden
//
// 生成 apps/android/shared-data/src/jvmTest/resources/sync-propfind-vectors.json。
const propfindGoldenPath = "../../../../apps/android/shared-data/src/jvmTest/resources/sync-propfind-vectors.json"

var writePropfindGolden = flag.Bool("write-propfind-golden", false, "写出 PROPFIND 解析黄金向量")

type propfindVector struct {
	Name string `json:"name"`
	// XML 是服务端会返回的原始响应体。
	XML string `json:"xml"`
	// Expect 是桌面解析出来的分片名（按排序后的顺序）。
	Expect []string `json:"expect"`
}

func TestGeneratePropfindVectors(t *testing.T) {
	vectors := buildPropfindVectors(t)
	data, err := json.MarshalIndent(vectors, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !*writePropfindGolden {
		checkedIn, err := os.ReadFile(propfindGoldenPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(checkedIn) != string(data) {
			t.Fatal("PROPFIND 向量过期，请运行 go test ./internal/syncback -run TestGeneratePropfindVectors -write-propfind-golden")
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(propfindGoldenPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(propfindGoldenPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("已写出 %d 条 PROPFIND 向量到 %s", len(vectors), propfindGoldenPath)
}

func buildPropfindVectors(t *testing.T) []propfindVector {
	t.Helper()
	const head = "<?xml version=\"1.0\" encoding=\"utf-8\"?><D:multistatus xmlns:D=\"DAV:\">"
	cases := []struct {
		name string
		xml  string
	}{
		{
			name: "普通目录列举",
			xml: head +
				"<D:response><D:href>/dav/</D:href></D:response>" +
				"<D:response><D:href>/dav/note-a-r1.abc</D:href></D:response>" +
				"<D:response><D:href>/dav/note-b-r2.def</D:href></D:response>" +
				"</D:multistatus>",
		},
		{
			name: "服务端自带前缀",
			xml: head +
				"<D:response><D:href>/remote.php/dav/files/alice/KnowFlick%20Sync/</D:href></D:response>" +
				"<D:response><D:href>/remote.php/dav/files/alice/KnowFlick%20Sync/note-x-r3.ghi</D:href></D:response>" +
				"</D:multistatus>",
		},
		{
			name: "带 contentlength 的 propstat",
			xml: head +
				"<D:response><D:href>/dav/</D:href></D:response>" +
				"<D:response><D:href>/dav/material-m-r1.jkl</D:href>" +
				"<D:propstat><D:prop><D:getcontentlength>42</D:getcontentlength></D:prop></D:propstat></D:response>" +
				"</D:multistatus>",
		},
		{
			name: "重复名字只留一条",
			xml: head +
				"<D:response><D:href>/dav/note-dup-r1.aaa</D:href></D:response>" +
				"<D:response><D:href>/other/note-dup-r1.aaa</D:href></D:response>" +
				"</D:multistatus>",
		},
		{
			name: "百分号转义的名字要解码回来",
			xml: head +
				"<D:response><D:href>/dav/note%20with%20space-r1.mmm</D:href></D:response>" +
				"</D:multistatus>",
		},
		{
			name: "没有 href 的响应要跳过",
			xml: head +
				"<D:response><D:propstat><D:prop><D:getcontentlength>1</D:getcontentlength></D:prop></D:propstat></D:response>" +
				"<D:response><D:href>/dav/only-r1.nnn</D:href></D:response>" +
				"</D:multistatus>",
		},
	}
	vectors := make([]propfindVector, 0, len(cases))
	for _, item := range cases {
		refs, err := parsePropfind([]byte(item.xml))
		if err != nil {
			t.Fatalf("%s：解析应成功：%v", item.name, err)
		}
		names := make([]string, 0, len(refs))
		for _, ref := range refs {
			names = append(names, ref.Name)
		}
		vectors = append(vectors, propfindVector{Name: item.name, XML: item.xml, Expect: names})
	}
	return vectors
}

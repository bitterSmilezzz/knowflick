package syncback

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/webdav"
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
	vectors := make([]propfindVector, 0, len(cases)+1)
	for _, item := range cases {
		vectors = append(vectors, vectorFromXML(t, item.name, item.xml))
	}
	// 最后一条来自**真实服务端**：上面六条都是手写 XML，只能证明安卓与我们的解析器
	// 在同一份我们自己编的输入上一致；真实服务端会带自己的命名空间前缀、状态行、
	// 额外的 propstat 字段，这些都是手写样本覆盖不到的。
	vectors = append(vectors, captureRealServerVector(t))
	return vectors
}

// vectorFromXML 用本仓解析器算出期望值。
func vectorFromXML(t *testing.T, name, xml string) propfindVector {
	t.Helper()
	refs, err := parsePropfind([]byte(xml))
	if err != nil {
		t.Fatalf("%s：解析应成功：%v", name, err)
	}
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		names = append(names, ref.Name)
	}
	return propfindVector{Name: name, XML: xml, Expect: names}
}

// captureRealServerVector 起一个 x/net/webdav 服务端，PUT 几个分片名，
// 真发一次 PROPFIND（Depth: 1），把**服务端的原始响应体**整段采下来当向量。
//
// 为什么不能自己拼一份「像真实服务端的 XML」：那样仍是我们对手写样本的想象，
// 服务端的命名空间前缀、是否带 status、propstat 的层叠方式都由实现决定。
func captureRealServerVector(t *testing.T) propfindVector {
	t.Helper()
	h := &webdav.Handler{Prefix: "/dav", FileSystem: webdav.Dir(t.TempDir()), LockSystem: webdav.NewMemLS()}
	server := httptest.NewServer(h)
	defer server.Close()

	// 放两份「分片」+ 一份杂项文件：杂项要被解析器忽略，分片要按名字认出来。
	for _, name := range []string{"note-n1-r2.abc", "note-dup-r1.aaa", "其它工具的杂项.txt"} {
		req, err := http.NewRequest(http.MethodPut, server.URL+"/dav/"+name, strings.NewReader("x"))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			t.Fatalf("PUT %s 失败：%d", name, resp.StatusCode)
		}
	}

	body := strings.NewReader(`<?xml version="1.0" encoding="utf-8"?>` +
		`<propfind xmlns="DAV:"><prop><getcontentlength/></prop></propfind>`)
	req, err := http.NewRequest("PROPFIND", server.URL+"/dav/", body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fatalErr := fmt.Sprintf("真实服务端 PROPFIND 失败：%v", err)
		t.Fatal(fatalErr)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 207 {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("真实服务端应回 207，得到 %d：%s", resp.StatusCode, raw)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return vectorFromXML(t, "真实服务端（x/net/webdav）响应", string(raw))
}

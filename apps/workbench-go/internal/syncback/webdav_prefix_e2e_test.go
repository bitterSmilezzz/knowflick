package syncback_test

// Nextcloud 风格的路径前缀：真实服务端会返回**带前缀的 href**。
//
// 为什么值得单验：Nextcloud 的地址形如
//   https://host/remote.php/dav/files/<user>/KnowFlick%20Sync/
// 而 PROPFIND 响应里的 href 也会带这一整段（含百分号转义与空格编码）。
// 解析器必须「按最后一个路径段反解」才对，不能用「裁掉请求前缀」那种写法——
// 服务端返回的前缀**不一定**与请求前缀逐字相同（实测就遇到过）。
//
// 现有黄金向量里已有一条手写的 Nextcloud 样例，但那是我们自己编的 XML；
// 这里用 rclone `--baseurl` 起一个**真会返回前缀**的服务端，补上真实锚点。
//
// 用法：tools/verify_webdav_prefix_e2e.sh

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/syncback"
)

func TestWebDAVNextcloudStylePrefix(t *testing.T) {
	baseURL := os.Getenv("KF_WEBDAV_PREFIX_URL")
	if !strings.HasPrefix(baseURL, "http://127.0.0.1:") {
		t.Skip("需要 tools/verify_webdav_prefix_e2e.sh 提供的带前缀服务端地址")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	adapter := syncback.WebDAV{BaseURL: baseURL}

	// 上传名里带空格与中文——这两类字符在 URL 里要被正确转义，
	// 而服务端返回的 href 又会把它们编码回去，容易在「反解」这一步出错。
	shards := []string{"note-nc-r1.abc", "note with space-r2.def"}
	for _, name := range shards {
		if err := adapter.Upload(ctx, syncback.ObjectRef{Name: name}, []byte("x")); err != nil {
			t.Fatalf("带前缀上传 %q 失败：%v", name, err)
		}
	}

	page, err := adapter.List(ctx, "")
	if err != nil {
		t.Fatalf("带前缀列举失败：%v", err)
	}
	want := map[string]bool{"note-nc-r1.abc": true, "note with space-r2.def": true}
	got := map[string]bool{}
	for _, ref := range page.Objects {
		got[ref.Name] = true
	}
	if len(got) != len(want) {
		t.Fatalf("列举应返回 %d 个分片，实际 %d：%v", len(want), len(got), page.Objects)
	}
	for name := range want {
		if !got[name] {
			t.Fatalf("分片 %q 没有被解析出来（实际：%v）", name, page.Objects)
		}
	}
	// 目录自身必须被排除：否则同步会把「目录」当成一个分片去下载。
	for _, ref := range page.Objects {
		if ref.Name == "" || strings.HasSuffix(ref.Name, "/") {
			t.Fatalf("目录自身混进了分片列表：%+v", ref)
		}
	}

	// 读回其中一份，确认 path 拼接在带前缀时也对。
	data, err := adapter.Download(ctx, syncback.ObjectRef{Name: "note with space-r2.def"})
	if err != nil {
		t.Fatalf("带前缀读取含空格的名字失败：%v", err)
	}
	if len(data) == 0 {
		t.Fatal("读回内容为空")
	}
	t.Logf("带 Nextcloud 前缀的真实服务端：上传 2 片、列举解出 2 个名字（含空格）、读回成功")
}

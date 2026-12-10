package library

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/httpx"
)

// P1-2 的**端到端**用例：真实抓取链路（httpx.FetchClip 走真实 HTTP）→ SaveSnapshot →
// 原页改版 → ReadSnapshot 仍返回当时那份。
//
// 为什么单列：库层已有 10 条快照用例，但它们都直接喂夹具 HTML，绕过了抓取与解码；
// P1 规格把「snapshot_smoke.mjs 待建」记成缺口，原因正是「抓取链路（fetch_clip →
// saveSnapshot）与详情页显示仍是真机待验」。这条用例把其中**可自动判定**的那半
// 补上：抓取→落盘的字节确实来自网络响应，且改版后不漂移。
//
// 用本机回环服务，不触外网：httpx.ValidateURL 只允许 https 或回环 HTTP，
// 所以 httptest.NewServer 正好合规，也不引入任何外部依赖。
//
// 不能证明什么：不覆盖前端详情页的显示（那是界面层，真机待验）；
// 不覆盖原页彻底下线（那是 404/超时分支，库层已由素材删除用例覆盖）。
func TestClipThenSnapshotSurvivesPageEdit(t *testing.T) {
	lib, dir := newDocumentLibrary(t)

	// 1. 服务端第一版正文。
	body := "<html><body><h1>季度复盘</h1><p>本季度预算 1200 万</p></body></html>"
	var editPage bool
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if editPage {
			// 原页改版：正文被换掉（这是快照存在的理由）。
			fmt.Fprint(w, "<html><body><h1>季度复盘</h1><p>本季度预算 800 万（已修订）</p></body></html>")
			return
		}
		fmt.Fprint(w, body)
	}))
	defer srv.Close()

	// 2. 真实抓取。
	page, err := httpx.FetchClip(t.Context(), srv.URL)
	if err != nil {
		t.Fatalf("抓取失败: %v", err)
	}
	if hits != 1 {
		t.Fatalf("应只请求一次，实际 %d 次", hits)
	}
	if !strings.Contains(page.Text, "1200 万") {
		t.Fatalf("抓到的正文应含当时的数字，实际 %q", page.Text)
	}
	if page.FinalURL != srv.URL {
		t.Fatalf("最终地址应等于请求地址，实际 %q", page.FinalURL)
	}

	// 3. 落盘（把抓到的原文与抽出文本一起存）。用夹具库里的 material-active——
	// SaveSnapshot 会拒绝不存在的素材（这是对的，别绕过它去造假行）。
	const capturedAt int64 = 1700001000000
	if _, err := lib.SaveSnapshot(t.Context(), dir, "material-active", capturedAt, page.Text, page.Text); err != nil {
		t.Fatalf("保存快照失败: %v", err)
	}

	// 4. 原页改版，再抓一次——同一素材写第二份快照。
	editPage = true
	paged, err := httpx.FetchClip(t.Context(), srv.URL)
	if err != nil {
		t.Fatalf("改版后抓取失败: %v", err)
	}
	if !strings.Contains(paged.Text, "800 万") {
		t.Fatalf("改版后应抓到新数字，实际 %q", paged.Text)
	}
	const secondAt int64 = 1700002000000
	if _, err := lib.SaveSnapshot(t.Context(), dir, "material-active", secondAt, paged.Text, paged.Text); err != nil {
		t.Fatalf("保存第二份快照失败: %v", err)
	}

	// 5. 关键判据：按**第一次的时间点**读，必须仍是当时那份（不是最新）。
	first, err := lib.ReadSnapshot(t.Context(), dir, "material-active", capturedAt)
	if err != nil {
		t.Fatalf("读回第一份快照失败: %v", err)
	}
	if !strings.Contains(first.Text, "1200 万") || strings.Contains(first.Text, "800 万") {
		t.Fatalf("按时间点读回的应是当时那份（1200 万），实际 %q", first.Text)
	}
	if first.CapturedAt != capturedAt {
		t.Fatalf("时间戳应原样保留，实际 %d", first.CapturedAt)
	}

	// 不传时间点取最新：这是详情页默认口径。
	latest, err := lib.ReadSnapshot(t.Context(), dir, "material-active", 0)
	if err != nil {
		t.Fatalf("读回最新快照失败: %v", err)
	}
	if !strings.Contains(latest.Text, "800 万") {
		t.Fatalf("不带时间点应取最新那份，实际 %q", latest.Text)
	}
	if latest.CapturedAt != secondAt {
		t.Fatalf("最新那份的时间戳应是第二次，实际 %d", latest.CapturedAt)
	}

	t.Logf("真实抓取 %d 次；两份快照都留着；按时间点读到当时那份（1200 万），默认读到最新（800 万）", hits)
}

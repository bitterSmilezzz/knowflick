package library

import (
	"strconv"
	"strings"
	"testing"
)

// 长文本（超过片段上限）走真实检索入口时，片段必须包含命中词。
//
// 这条守的是一个真 bug：MATCH 用的词带引号（`"预算"`），片段定位拿同一份词去原文里
// 找，永远找不到，于是片段从正文开头截、把命中点挤出窗口。短文本（不足上限）会原样
// 返回，所以旧用例测不出它。
func TestAttachmentSearchSnippetKeepsHitInLongText(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	// 命中词放在 300 个「领先字」之后：远超片段上限，必须靠定位才能落在窗口里。
	leading := strings.Repeat("铺垫文字", 75)
	trailing := strings.Repeat("收尾文字", 75)
	segments := `[{"kind":"page","index":1,"label":"第 1 页","text":` +
		strconv.Quote(leading+"预算口径在这里"+trailing) + `}]`
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "长文.pdf", "长文", "正文",
		segments, []byte("%PDF-1.7 long"), 1700000000000)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := lib.SearchAttachmentTexts(t.Context(), "预算", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits: %+v", hits)
	}
	if hits[0].MaterialID != item.ID {
		t.Fatalf("wrong material: %+v", hits[0])
	}
	if !strings.Contains(hits[0].Snippet, "预算") {
		t.Fatalf("snippet lost the hit: %q", hits[0].Snippet)
	}
	if !strings.HasPrefix(hits[0].Snippet, "…") {
		t.Fatalf("snippet should start mid-text for a long page: %q", hits[0].Snippet)
	}
}

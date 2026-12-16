package meeting

import (
	"reflect"
	"testing"
)

func TestExtractAttachmentPaths(t *testing.T) {
	body := "会议记录\n![board](media/image/board.png)\n[议程](media/document/agenda.pdf)\n" +
		"![again](media/image/board.png)\n[外链](https://example.com/a.png)\n" +
		"[穿越](media/image/../secret.png)\n[录音](media/audio/meeting.ogg)\n[手写](media/ink/a.json)\n" +
		"[坏路径](media/image/..%2Fsecret.png)\n[其它](media/snapshot/page.html)"
	got := ExtractAttachmentPaths(body)
	want := []string{"media/image/board.png", "media/document/agenda.pdf", "media/audio/meeting.ogg", "media/ink/a.json"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("extracted paths = %v, want %v", got, want)
	}
	if len(ExtractAttachmentPaths("")) != 0 {
		t.Fatal("empty body should yield no paths")
	}
}

func TestCollectAttachmentsTrimsLongText(t *testing.T) {
	// trimAttachmentText 是纯函数，验证截断与空白清理。
	if got := trimAttachmentText("  abc  "); got != "abc" {
		t.Fatalf("trim = %q", got)
	}
	if got := trimAttachmentText(""); got != "" {
		t.Fatalf("empty trim = %q", got)
	}
	long := make([]rune, maxAttachmentTextRunes+10)
	for i := range long {
		long[i] = '长'
	}
	trimmed := trimAttachmentText(string(long))
	if len([]rune(trimmed)) != maxAttachmentTextRunes+1 {
		t.Fatalf("long text rune count = %d", len([]rune(trimmed)))
	}
}

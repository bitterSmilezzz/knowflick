package library

import (
	"strconv"
	"testing"
	"time"
)

// 同一素材同时有「过期修订」与「过期解析器」两组行时，折叠不能把
// 本来正确的一组误判成需要重建——误报会让界面显示虚假的待重建数量，
// 也不能让某一组过期行的解析器身份顶替这条素材自己的身份。
func TestAttachmentIndexTargetCollapsesMultipleStaleGroups(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	segments := `[{"kind":"page","index":1,"label":"第 1 页","text":` + strconv.Quote("第一页文字") + `}]`
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "多组.pdf", "多组", "正文",
		segments, []byte("%PDF-1.7 multi"), 1700000000000)
	if err != nil {
		t.Fatal(err)
	}
	path := *item.MediaPath
	now := time.Now().UnixMilli()
	// 人为制造两组过期行：一组修订号过期、一组解析器身份过期，都不属于当前。
	stale := []struct {
		index    int
		text     string
		parser   string
		revision int64
	}{
		{2, "旧修订的内容", "pdf-textlayer", 1},
		{3, "旧解析器的内容", "legacy-pdf", item.MediaSizeBytes}, // 修订号用素材自身版本以外的值
	}
	for _, row := range stale {
		if _, err := lib.db.Exec(
			"INSERT INTO attachment_texts (material_id, relative_path, position_kind, position_index, label, text, parser, content_revision, updated_at) VALUES (?,?,?,?,?,?,?,?,?)",
			item.ID, path, "page", row.index, "第 "+strconv.Itoa(row.index)+" 页", row.text, row.parser, row.revision, now); err != nil {
			t.Fatal(err)
		}
	}

	target := attachmentTarget(t, lib, item.ID)
	if target == nil {
		t.Fatal("missing target")
	}
	if !target.NeedsRebuild {
		t.Fatal("stale groups should mark the target")
	}
	if target.Parser != "pdf-textlayer" || target.MIME != "application/pdf" {
		t.Fatalf("parser/mime hijacked by a stale group: %+v", target)
	}
}

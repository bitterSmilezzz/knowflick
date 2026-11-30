package library

import (
	"encoding/json"
	"strings"
	"testing"
)

// 标签层级（P2-4）验收用例，对应 P2-STRUCTURE-SPEC §4。

// containsPath 判断某个路径在列表里（用例只关心自己造的标签，忽略启动迁移的）。
func containsPath(tags []Tag, path string) bool {
	for _, tag := range tags {
		if tag.Path == path {
			return true
		}
	}
	return false
}

// 同名不同父是**不同标签**：身份是完整路径，不是末段名字。
func TestTagHierarchyDistinguishesSameLeafName(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	workID, err := lib.CreateTag(ctx, "工作/会议", 1)
	if err != nil {
		t.Fatal(err)
	}
	lifeID, err := lib.CreateTag(ctx, "生活/会议", 2)
	if err != nil {
		t.Fatal(err)
	}
	if workID == lifeID {
		t.Fatal("同名不同父必须是两个不同标签")
	}
	tags, err := lib.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 逐级建：工作/会议 → 工作、工作/会议；生活/会议 → 生活、生活/会议。
	// 夹具里还有启动迁移带出来的「活动」（旧 tags_json），所以只断言这几条在。
	for _, want := range []string{"工作", "工作/会议", "生活", "生活/会议"} {
		if !containsPath(tags, want) {
			t.Fatalf("缺少逐级建出的标签 %s：%+v", want, tags)
		}
	}
	if len(tags) != 5 {
		t.Fatalf("应有 4 条新建 + 1 条迁移来的标签，得到 %d：%+v", len(tags), tags)
	}
	// 挂到笔记上，读回只认自己的那一个。
	if count, err := lib.SetNoteTags(ctx, "note-active", []string{"工作/会议"}, 3); err != nil || count != 1 {
		t.Fatalf("打标签：%d, %v", count, err)
	}
	got, err := lib.NativeNoteTags(ctx, "note-active")
	if err != nil || len(got) != 1 || got[0] != "工作/会议" {
		t.Fatalf("读回标签：%+v, %v", got, err)
	}
}

// 改名父标签：子树路径一并改，关联一条不丢（关联按 id，不按 path）。
func TestTagRenameCascadesWithoutLosingNotes(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if _, err := lib.CreateTag(ctx, "工作/项目A/会议", 1); err != nil {
		t.Fatal(err)
	}
	if count, err := lib.SetNoteTags(ctx, "note-active", []string{"工作/项目A/会议"}, 2); err != nil || count != 1 {
		t.Fatalf("打标签：%d, %v", count, err)
	}
	before, err := lib.NativeNoteTags(ctx, "note-active")
	if err != nil || len(before) != 1 {
		t.Fatalf("前置标签：%+v, %v", before, err)
	}
	var workID string
	if err := lib.db.QueryRowContext(ctx, "SELECT id FROM tags WHERE path = '工作'").Scan(&workID); err != nil {
		t.Fatal(err)
	}
	if changed, err := lib.RenameTag(ctx, workID, "职业", 3); err != nil || changed != 3 {
		t.Fatalf("改名应覆盖 工作 / 工作/项目A / 工作/项目A/会议 三条：%d, %v", changed, err)
	}
	tags, err := lib.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 只剩新路径（「活动」是夹具启动迁移来的，与改名无关）。
	if !containsPath(tags, "职业") || !containsPath(tags, "职业/项目A") || !containsPath(tags, "职业/项目A/会议") {
		t.Fatalf("改名后应出现新路径：%+v", tags)
	}
	if containsPath(tags, "工作") || containsPath(tags, "工作/项目A") || containsPath(tags, "工作/项目A/会议") {
		t.Fatalf("改名后不该留下旧路径：%+v", tags)
	}
	// 关联仍在（读的是同一组 tag id）。
	after, err := lib.NativeNoteTags(ctx, "note-active")
	if err != nil || len(after) != 1 || after[0] != "职业/项目A/会议" {
		t.Fatalf("改名后关联应仍在：%+v, %v", after, err)
	}
}

// 删父标签：子标签升为顶级，不连坐删除（外键是 CASCADE，不先提升会删光整棵子树）。
func TestTagDeletePromotesChildren(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if _, err := lib.CreateTag(ctx, "工作/项目A", 1); err != nil {
		t.Fatal(err)
	}
	if count, err := lib.SetNoteTags(ctx, "note-active", []string{"工作/项目A"}, 2); err != nil || count != 1 {
		t.Fatalf("打标签：%d, %v", count, err)
	}
	var workID string
	if err := lib.db.QueryRowContext(ctx, "SELECT id FROM tags WHERE path = '工作'").Scan(&workID); err != nil {
		t.Fatal(err)
	}
	if err := lib.DeleteTag(ctx, workID, 3); err != nil {
		t.Fatalf("删父标签：%v", err)
	}
	tags, err := lib.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var promoted *Tag
	for index := range tags {
		if tags[index].Path == "工作/项目A" {
			promoted = &tags[index]
		}
	}
	if promoted == nil || promoted.ParentID != nil {
		t.Fatalf("子标签应升为顶级：%+v", tags)
	}
	// 笔记仍带着这个标签。
	got, err := lib.NativeNoteTags(ctx, "note-active")
	if err != nil || len(got) != 1 || got[0] != "工作/项目A" {
		t.Fatalf("删父级后关联应仍在：%+v, %v", got, err)
	}
}

// 旧 tags_json 迁移：无损、幂等、tags_json 保留（兼容窗口）。
func TestLegacyTagsJsonMigratesWithoutLoss(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	// 夹具笔记的 tags_json 是 ["活动"]。
	legacy := []string{"活动", "工作/会议"}
	encoded, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.db.ExecContext(ctx, "UPDATE notes SET tags_json = ? WHERE id = 'note-active'", string(encoded)); err != nil {
		t.Fatal(err)
	}
	links, err := lib.MigrateLegacyTags(ctx, 1)
	if err != nil || links < 1 {
		t.Fatalf("迁移：%d, %v", links, err)
	}
	got, err := lib.NativeNoteTags(ctx, "note-active")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("原两个标签都要迁过来：%+v", got)
	}
	// tags_json 不删：老版本客户端只认它。
	var kept string
	if err := lib.db.QueryRowContext(ctx, "SELECT tags_json FROM notes WHERE id = 'note-active'").Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != string(encoded) {
		t.Fatalf("tags_json 不该被改写：%s", kept)
	}
	// 幂等：再迁一次不产生重复关联。
	again, err := lib.MigrateLegacyTags(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if again != 0 {
		t.Fatalf("重复迁移应无新增关联，得到 %d", again)
	}
	got, _ = lib.NativeNoteTags(ctx, "note-active")
	if len(got) != 2 {
		t.Fatalf("重复迁移后关联数不该变：%+v", got)
	}
}

// 深度上限与空段都要拒绝：它们会让层级浏览出现看不见的节点。
func TestTagRejectsBadPaths(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	for _, tc := range []struct {
		path, want string
	}{
		{"", "不能为空"},
		{"  ", "不能为空"},
		{"工作//会议", "空层级"},
		{"a/b/c/d/e/f/g/h/i", "最多 8 级"},
	} {
		if _, err := lib.CreateTag(ctx, tc.path, 1); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("路径 %q 应被拒绝并说明「%s」，得到 %v", tc.path, tc.want, err)
		}
	}
}

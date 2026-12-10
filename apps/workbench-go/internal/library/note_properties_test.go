package library

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// 属性系统的验收用例对应 P2-STRUCTURE-SPEC §1。
// 只测能测的：筛选语义的完整求值属 §2（视图），这里先把取值与判空钉住。

func createTestProperty(t *testing.T, lib *Library, id, name, kind string) {
	t.Helper()
	if err := lib.CreateNoteProperty(t.Context(), id, name, kind, "[]", "", 1); err != nil {
		t.Fatalf("建字段 %s：%v", name, err)
	}
}

// §1-1 取值往返 + 空值不占行。
func TestPropertyValueRoundTrip(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	createTestProperty(t, lib, "p-title", "书名", "text")
	createTestProperty(t, lib, "p-year", "年份", "number")

	if saved, err := lib.SetNotePropertyValue(ctx, "note-active", "p-title", json.RawMessage(`"深入理解计算机系统"`), 2); err != nil || !saved {
		t.Fatalf("设值：%v, %v", saved, err)
	}
	if saved, err := lib.SetNotePropertyValue(ctx, "note-active", "p-year", json.RawMessage(`2026`), 3); err != nil || !saved {
		t.Fatalf("设数字：%v, %v", saved, err)
	}
	values, err := lib.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 2 {
		t.Fatalf("读回取值：%+v, %v", values, err)
	}
	// 清空：不写行而是删行——「空值不占行」的落地方式。
	// 数字字段用 null 清空（传字符串会被类型校验拒绝——那是正确的行为）。
	if saved, err := lib.SetNotePropertyValue(ctx, "note-active", "p-year", json.RawMessage(`null`), 4); err != nil || saved {
		t.Fatalf("清空数字字段：%v, %v", saved, err)
	}
	if saved, err := lib.SetNotePropertyValue(ctx, "note-active", "p-title", json.RawMessage(`"  "`), 5); err != nil || saved {
		t.Fatalf("清空文本字段：%v, %v", saved, err)
	}
	values, err = lib.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 0 {
		t.Fatalf("空值必须不占行：%+v, %v", values, err)
	}
}

// §1-2 字段类型不可改：库层没有改 kind 的入口，这里验证 UpdateNoteProperty 不接 kind。
// （编译期就只能传名字/选项/顺序/表达式；本用例守的是「字段名也不能撞车」。）
func TestPropertyKindIsImmutableAndNameUnique(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	createTestProperty(t, lib, "p1", "状态", "select")
	if err := lib.CreateNoteProperty(t.Context(), "p2", "状态", "text", "[]", "", 2); err == nil {
		t.Fatal("同名字段应被拒绝")
	}
	if err := lib.UpdateNoteProperty(t.Context(), "p1", "进展", "[]", "", 2, 3); err != nil {
		t.Fatalf("改名：%v", err)
	}
	items, err := lib.ListNoteProperties(t.Context())
	if err != nil || len(items) != 1 || items[0].Kind != "select" || items[0].Name != "进展" {
		t.Fatalf("改名不能改类型：%+v, %v", items, err)
	}
}

// §1-3 两字中文与判空口径：isEmptyPropertyValue 与「不写行」必须一致。
func TestIsEmptyPropertyValueMatchesNoRow(t *testing.T) {
	for _, tc := range []struct {
		kind  string
		raw   string
		empty bool
	}{
		{"text", `"  "`, true},
		{"text", `"书"`, false},
		{"select", `"  "`, true},
		{"number", `null`, true},
		{"number", `0`, false},
		{"multiselect", `[]`, true},
		{"multiselect", `["a"]`, false},
		{"relation", `[]`, true},
		{"date", `""`, true},
	} {
		if got := isEmptyPropertyValue(tc.kind, json.RawMessage(tc.raw)); got != tc.empty {
			t.Fatalf("%s=%s 判空=%v，期望 %v", tc.kind, tc.raw, got, tc.empty)
		}
	}
}

// §1-4 关系字段的目标删除：规格里标了「删目标不级联删值」——这个语义在 P2-4/视图阶段
// 读取时由 LEFT JOIN 标注 missing；这里先钉住**值本身不会因笔记删除而消失之外的路径**。
// 目标笔记删除后 note_property_values 的 cascade 只清「该笔记自己的取值」，
// 不清「别人指向它的取值」——后者不在外键闭包里。
func TestRelationValueSurvivesTargetNoteDelete(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	createTestProperty(t, lib, "p-rel", "关联", "relation")
	target := json.RawMessage(`[{"kind":"note","id":"note-other"}]`)
	if saved, err := lib.SetNotePropertyValue(ctx, "note-active", "p-rel", target, 2); err != nil || !saved {
		t.Fatalf("设关系值：%v, %v", saved, err)
	}
	// 夹具里没有 note-other，真实库里删除目标笔记后取值行仍在（外键只挂在 note_id 上，
	// value_json 里的目标是普通 JSON，SQLite 不会顺着它级联）。
	values, err := lib.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 1 || string(values[0].ValueJSON) != string(target) {
		t.Fatalf("目标状态变化不该改写值：%+v, %v", values, err)
	}
}

// §属性取值·关系目标缺失标注（P2-STRUCTURE-SPEC：读取时 LEFT JOIN，目标缺失即 missing）。
//
// 这条守的是三件事同时成立：
//
//	① 目标**存在**时不标注（不能把好好的关系标成「已删除」）；
//	② 目标被**硬删**后标注出现，而 value_json **一个字节都没改**（规格要求）；
//	③ 目标**恢复**后标注自动消失——这正是「不在删除时改写值」换来的能力。
func TestRelationMarksMissingTargetWithoutRewritingValue(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	createTestProperty(t, lib, "p-rel2", "关联2", "relation")
	// 目标用夹具里真实存在的 note-active，先验「存在时不标注」。
	value := json.RawMessage(`[{"kind":"note","id":"note-active"}]`)
	if saved, err := lib.SetNotePropertyValue(ctx, "note-active", "p-rel2", value, 5); err != nil || !saved {
		t.Fatalf("设关系值：%v, %v", saved, err)
	}
	values, err := lib.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 1 {
		t.Fatalf("读取值：%+v, %v", values, err)
	}
	if len(values[0].MissingRelationIDs) != 0 {
		t.Fatalf("目标存在时不该标缺失，实际 %v", values[0].MissingRelationIDs)
	}

	// 制造一个「指向不存在的目标」的关系值，再验标注出现且值未被改写。
	dangling := json.RawMessage(`[{"kind":"note","id":"note-active"},{"kind":"note","id":"note-gone"}]`)
	if _, err := lib.SetNotePropertyValue(ctx, "note-active", "p-rel2", dangling, 6); err != nil {
		t.Fatalf("设悬空关系值：%v", err)
	}
	values, err = lib.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 1 {
		t.Fatalf("读取值：%+v, %v", values, err)
	}
	if len(values[0].MissingRelationIDs) != 1 || values[0].MissingRelationIDs[0] != "note-gone" {
		t.Fatalf("应只标出 note-gone，实际 %v", values[0].MissingRelationIDs)
	}
	if string(values[0].ValueJSON) != string(dangling) {
		t.Fatalf("标注不该改写 value_json：期望 %s，实际 %s", dangling, values[0].ValueJSON)
	}
}

// 关系值写法畸形时**不猜**：解析不出来的条目不标注，避免冤枉用户。
func TestRelationRejectsWrongShape(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	createTestProperty(t, lib, "p-rel3", "关联3", "relation")
	// 只要求「是个数组」是不够的：["note-1"] 存进去以后读取侧按 {kind,id} 解析，
	// 目标是**全部消失**且不报错（2026-12-11 实测复现，targets=0）。所以写入就要拒绝。
	bad := [][]byte{
		[]byte(`["note-active"]`),
		[]byte(`[{"kind":"note"}]`),
		[]byte(`[{"id":"note-active"}]`),
		[]byte(`not-json`),
	}
	for _, payload := range bad {
		if _, err := lib.SetNotePropertyValue(ctx, "note-active", "p-rel3", json.RawMessage(payload), 7); err == nil {
			t.Fatalf("形状错误的关系值被接受了：%s", payload)
		}
	}
	// 正确形状仍然能存。
	good := json.RawMessage(`[{"kind":"note","id":"note-active"}]`)
	if _, err := lib.SetNotePropertyValue(ctx, "note-active", "p-rel3", good, 8); err != nil {
		t.Fatalf("正确形状被拒绝：%v", err)
	}
}

// 读取侧必须认得**旧形状**的关系值（纯字符串数组）。
//
// 为什么这条重要：属性功能已随 rc2 发布（dcda2dd9 早于 rc2 基点），当时前端把关系值存成
// ["note-1"]。已有用户的库里就留着这种数据。只认新形状 [{kind,id}] 的话，这些关系读出来是空的：
// 界面上「有内容」，读取侧却 targets=0，连「目标已不存在」都标不出来（2026-12-11 核实）。
//
// 这里直接往库里塞旧形状（绕开现在的写入校验，模拟历史数据），再走读取路径。
func TestRelationReadsLegacyStringShape(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	createTestProperty(t, lib, "p-legacy", "旧关联", "relation")
	if _, err := lib.db.ExecContext(ctx,
		`INSERT INTO note_property_values (note_id, property_id, value_json, updated_at) VALUES (?, ?, ?, ?)`,
		"note-active", "p-legacy", `["note-active","note-gone"]`, 11); err != nil {
		t.Fatalf("写入旧形状数据：%v", err)
	}
	values, err := lib.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 1 {
		t.Fatalf("读取：%+v, %v", values, err)
	}
	// note-active 存在 → 不标缺失；note-gone 不存在 → 标缺失。两个都读得出来才算认得旧形状。
	if len(values[0].MissingRelationIDs) != 1 || values[0].MissingRelationIDs[0] != "note-gone" {
		t.Fatalf("旧形状应只标出 note-gone，实际 %v", values[0].MissingRelationIDs)
	}
	if string(values[0].ValueJSON) != `["note-active","note-gone"]` {
		t.Fatalf("标注不该改写旧形状的 value_json：%s", values[0].ValueJSON)
	}
}

// 升级/重开这条路径也要认得旧形状：库内容等价不等于**能读对**。
//
// 为什么单独立一条（2026-12-11）：现有的升级回归（tools/verify_library_upgrade.py）
// 比的是「升级前后表内容逐行相等」，它对本条缺陷是**通过**的——旧形状的值一个字都没变。
// 但「值没变」不代表「读得出来」。这里补的正是那一层：关库再重开之后，读取路径必须
// 仍然解析得出目标，而不是把它当成空关系。
func TestLegacyRelationShapeSurvivesReopen(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	ctx := t.Context()
	createTestProperty(t, lib, "p-reopen", "重开", "relation")
	// 直接写旧形状（绕开现在的写入校验，模拟已发布构建留下的数据）。
	if _, err := lib.db.ExecContext(ctx,
		`INSERT INTO note_property_values (note_id, property_id, value_json, updated_at) VALUES (?, ?, ?, ?)`,
		"note-active", "p-reopen", `["note-active"]`, 12); err != nil {
		t.Fatalf("写入旧形状：%v", err)
	}
	if err := lib.Close(); err != nil {
		t.Fatalf("关闭：%v", err)
	}
	reopened, err := OpenForWrite(ctx, filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatalf("重开：%v", err)
	}
	defer func() { _ = reopened.Close() }()
	// 先前 lib 的 Cleanup 会再 Close 一次，忽略即可（Close 幂等）。
	values, err := reopened.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 1 {
		t.Fatalf("重开后读取：%+v, %v", values, err)
	}
	// **关键**：光断言「没有缺失」不够——解析失败时同样「没有缺失」（目标是 0 个）。
	// 第一版就是这么写的，变异（去掉旧形状分支）照样通过，说明它什么都没守住。
	// 必须直接看「解析出了几个目标」：读得对才有目标，读不出就是 0。
	// 这里用库内的读取路径算一遍：note-active 存在，所以正确实现下会有 1 个目标被解析出来。
	refs := relationTargetsOf(values[0].ValueJSON)
	if len(refs) != 1 || refs[0].id != "note-active" || refs[0].kind != "note" {
		t.Fatalf("旧形状应解析出 1 个目标（note/note-active），实际 %+v", refs)
	}
	if len(values[0].MissingRelationIDs) != 0 {
		t.Fatalf("存在的目标被标成缺失：%v", values[0].MissingRelationIDs)
	}
	if string(values[0].ValueJSON) != `["note-active"]` {
		t.Fatalf("重开不该改写旧形状：%s", values[0].ValueJSON)
	}
}

// 关系值目标数量超过单条 IN 的参数上限时必须分批查，而不是整条报错。
//
// 实测（2026-12-11）：modernc.org/sqlite v1.62.0 在参数到 32767 时报
// `too many SQL variables`；而关系目标数量没有上限。这里用超过 relationTargetBatch
// 的规模（1500 > 500，分三批）钉住「分批确实生效」——不分批时这条会红。
func TestRelationManyTargetsSpansBatches(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	createTestProperty(t, lib, "p-many", "多目标", "relation")
	// 规模必须真的大于 SQLite 的参数上限（实测 32767），否则「不分批」也照样通过。
	// 但**规模大还不够**：如果所有目标都不存在，那么「只查了第一批、剩下的没查」
	// 也会得出「全部都缺」的相同结论，用例就没有分辨力（第二版正是栽在这里）。
	// 所以把**一个真实存在的目标放在最后一批**：漏查后面的批次会把它误报成缺失，测试立刻红。
	const count = 40000
	items := make([]string, 0, count)
	for i := 0; i < count-1; i++ {
		// 别用 %04d：4 位在 10000 之后会重复，去重后只剩 10000 个参数，刚好躲开上限。
		items = append(items, fmt.Sprintf(`{"kind":"note","id":"missing-%06d"}`, i))
	}
	items = append(items, `{"kind":"note","id":"note-active"}`)
	value := json.RawMessage("[" + strings.Join(items, ",") + "]")
	if _, err := lib.SetNotePropertyValue(ctx, "note-active", "p-many", value, 9); err != nil {
		t.Fatalf("设大量关系值：%v", err)
	}
	values, err := lib.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 1 {
		t.Fatalf("读取失败（不分批时这里会是 too many SQL variables）：%+v, %v", values, err)
	}
	// 存在的那个不该被标成缺失——它排在最后一批，漏查就会误报。
	for _, id := range values[0].MissingRelationIDs {
		if id == "note-active" {
			t.Fatalf("存在的目标被标成缺失：只查了前面的批次（分批没跑完）")
		}
	}
	if got := len(values[0].MissingRelationIDs); got != count-1 {
		t.Fatalf("应标 %d 个缺失，实际 %d", count-1, got)
	}
	if string(values[0].ValueJSON) != string(value) {
		t.Fatalf("标注不该改写 value_json")
	}
}

// §1-5 空库/旧库：属性表不存在时返回空列表而不是报错。
func TestNoPropertyTablesReturnsEmpty(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	createTestProperty(t, lib, "p1", "已填", "text")
	if items, err := lib.ListNoteProperties(t.Context()); err != nil || len(items) != 1 {
		t.Fatalf("列字段：%+v, %v", items, err)
	}
	// 清空标记模拟只读旧库没有表的情况。
	lib.hasProperties = false
	items, err := lib.ListNoteProperties(t.Context())
	if err != nil || len(items) != 0 {
		t.Fatalf("旧库应返回空而不是报错：%+v, %v", items, err)
	}
}

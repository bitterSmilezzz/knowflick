package library

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/archive"
	"knowflick.local/workbench-go/internal/mail"
)

// 属性是用户亲手建的：重新识别/重建索引都恢复不出来，必须随 .kfbackup 往返。
func TestPropertyBackupRoundTrip(t *testing.T) {
	source, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := source.CreateNoteProperty(ctx, "p-title", "书名", "text", "[]", "", 1); err != nil {
		t.Fatal(err)
	}
	if err := source.CreateNoteProperty(ctx, "p-year", "年份", "number", "[]", "", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := source.SetNotePropertyValue(ctx, "note-active", "p-title", json.RawMessage(`"深入理解计算机系统"`), 3); err != nil {
		t.Fatal(err)
	}
	if _, err := source.SetNotePropertyValue(ctx, "note-active", "p-year", json.RawMessage(`2026`), 4); err != nil {
		t.Fatal(err)
	}
	backup, err := source.NotePropertyBackup(ctx)
	if err != nil {
		t.Fatalf("采集：%v", err)
	}
	if len(backup.Properties) != 2 || len(backup.Values) != 2 {
		t.Fatalf("采集条数：%+v", backup)
	}
	data, err := json.Marshal(backup)
	if err != nil {
		t.Fatal(err)
	}

	target, _ := newDocumentLibrary(t)
	counts, err := target.RestorePropertyBackup(t.Context(), data)
	if err != nil {
		t.Fatalf("恢复：%v", err)
	}
	if counts.Inserted != 4 || counts.Conflicts != 0 {
		t.Fatalf("恢复计数：%+v", counts)
	}
	props, err := target.ListNoteProperties(t.Context())
	if err != nil || len(props) != 2 {
		t.Fatalf("恢复后字段：%+v, %v", props, err)
	}
	values, err := target.ListNotePropertyValues(t.Context(), "note-active")
	if err != nil || len(values) != 2 {
		t.Fatalf("恢复后取值：%+v, %v", values, err)
	}
}

// 旧备份里的关系值是**裸 id 数组**（早先前端就这么存），恢复必须兼容，不能整包拒绝。
//
// 背景（2026-12-11）：write 侧现在拒绝 ["note-1"] 这种形状（它会让目标静默消失），
// 但如果**恢复路径**也用同一把尺子直接判错，旧备份会恢复不了——用户看到
// 「备份里的字段取值无效」，等于把历史数据判成坏包。
func TestPropertyBackupAcceptsLegacyRelationShape(t *testing.T) {
	target, _ := newDocumentLibrary(t)
	ctx := t.Context()
	// 直接构造一份「旧版本产出的」备份内容：relation 值是 ["note-active"]。
	data := json.RawMessage(`{
        "properties": [{"id":"p-rel","name":"关联","kind":"relation","optionsJson":"[]","formulaJson":""}],
        "values": [{"noteId":"note-active","propertyId":"p-rel","valueJson":"[\"note-active\"]","updatedAt":5}]
    }`)
	counts, err := target.RestorePropertyBackup(ctx, data)
	if err != nil {
		t.Fatalf("旧形状备份应当能恢复，实际报错：%v", err)
	}
	if counts.Inserted == 0 {
		t.Fatalf("旧形状备份没有恢复任何东西：%+v", counts)
	}
	// 恢复后必须是**新形状**，否则读取侧解析不出目标（等于数据仍然坏着）。
	values, err := target.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 1 {
		t.Fatalf("恢复后取值：%+v, %v", values, err)
	}
	if len(values[0].MissingRelationIDs) != 0 {
		t.Fatalf("note-active 是存在的目标，不该标缺失：%v", values[0].MissingRelationIDs)
	}
	var refs []struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	if err := json.Unmarshal(values[0].ValueJSON, &refs); err != nil || len(refs) != 1 || refs[0].ID != "note-active" || refs[0].Kind != "note" {
		t.Fatalf("恢复后应规范成 [{kind:note,id:note-active}]，实际 %s", values[0].ValueJSON)
	}
}

// 真正的坏包仍然要拒绝：混进来的对象缺字段不能被「兼容旧形状」顺手放行。
func TestPropertyBackupStillRejectsBrokenRelationValues(t *testing.T) {
	target, _ := newDocumentLibrary(t)
	data := json.RawMessage(`{
        "properties": [{"id":"p-rel","name":"关联","kind":"relation","optionsJson":"[]","formulaJson":""}],
        "values": [{"noteId":"note-active","propertyId":"p-rel","valueJson":"[{\"kind\":\"note\"}]","updatedAt":5}]
    }`)
	if _, err := target.RestorePropertyBackup(t.Context(), data); err == nil {
		t.Fatalf("缺 id 的关系值应当被拒绝，不能当成旧形状放行")
	}
}

// 冲突时保留目标库已有的值：包里没有权威时间戳，静默覆盖等于删掉用户当前的工作。
func TestPropertyBackupKeepsExistingValueOnConflict(t *testing.T) {
	source, _ := newDocumentLibrary(t)
	target, _ := newDocumentLibrary(t)
	ctx := t.Context()
	for _, lib := range []*Library{source, target} {
		if err := lib.CreateNoteProperty(ctx, "p1", "状态", "select", "[]", "", 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := source.SetNotePropertyValue(ctx, "note-active", "p1", json.RawMessage(`"包里的值"`), 2); err != nil {
		t.Fatal(err)
	}
	if _, err := target.SetNotePropertyValue(ctx, "note-active", "p1", json.RawMessage(`"目标库当前的值"`), 2); err != nil {
		t.Fatal(err)
	}
	backup, err := source.NotePropertyBackup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(backup)
	if err != nil {
		t.Fatal(err)
	}
	counts, err := target.RestorePropertyBackup(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Conflicts != 1 {
		t.Fatalf("冲突应被计数：%+v", counts)
	}
	values, err := target.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 1 || string(values[0].ValueJSON) != `"目标库当前的值"` {
		t.Fatalf("目标库的值不该被覆盖：%+v, %v", values, err)
	}
}

// 悬空取值（目标笔记不存在）不能写进恢复库，否则就造出了永远看不到的孤儿行。
func TestPropertyBackupSkipsDanglingValues(t *testing.T) {
	source, _ := newDocumentLibrary(t)
	target, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := source.CreateNoteProperty(ctx, "p1", "字段", "text", "[]", "", 1); err != nil {
		t.Fatal(err)
	}
	// 正常写入路径会校验笔记存在，造不出孤儿；这里直接构造备份内容，
	// 模拟「被篡改或跨库导出的包」——恢复端必须挡住，否则会写入永远看不到的行。
	data := json.RawMessage(`{"properties":[{"id":"p1","name":"字段","kind":"text","optionsJson":"[]","sortOrder":0,"createdAt":1,"updatedAt":1}],"values":[{"noteId":"note-that-does-not-exist","propertyId":"p1","valueJson":"\"孤儿\"","updatedAt":2}]}`)
	counts, err := target.RestorePropertyBackup(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Inserted != 1 || counts.Skipped != 1 {
		t.Fatalf("字段应恢复、孤儿取值应跳过：%+v", counts)
	}
}

// 端到端：属性 → 写 .kfbackup → 从包里读出 → 恢复到新库。
// 只测「库层往返」还不够——真正会丢数据的地方是采集与写包那一段。
func TestPropertyBackupEndToEndThroughKfBackup(t *testing.T) {
	source, dir := newDocumentLibrary(t)
	ctx := t.Context()
	if err := source.CreateNoteProperty(ctx, "p1", "书名", "text", "[]", "", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := source.SetNotePropertyValue(ctx, "note-active", "p1", json.RawMessage(`"深入理解计算机系统"`), 2); err != nil {
		t.Fatal(err)
	}
	// 夹具里的素材附件文件要在，否则 WriteSystemBackupV4 会因缺媒体字节而拒绝。
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))

	var output bytes.Buffer
	if err := source.WriteSystemBackupV4(ctx, &output, dir, time.UnixMilli(3)); err != nil {
		t.Fatalf("写备份：%v", err)
	}
	backup, err := archive.ReadSystemBackup(output.Bytes())
	if err != nil {
		t.Fatalf("读备份包：%v", err)
	}
	// 版本号只要 >= 14 就说明属性进了包；后续加入的结构数据会把版本继续抬到 15，
	// 用「恰好等于」会在每次加新版本时失效（这正是本仓踩过的坑）。
	if backup.SchemaVersion < 14 || len(backup.NoteProperties) == 0 {
		t.Fatalf("属性应随 v14+ 包写入，得到 v%d", backup.SchemaVersion)
	}
	targetDir := t.TempDir()
	target, err := Create(ctx, filepath.Join(targetDir, "knowflick.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	if err := mail.EnsureSchema(ctx, target.db); err != nil {
		t.Fatal(err)
	}
	counts, err := target.RestoreCoreBackup(ctx, backup, targetDir)
	if err != nil {
		t.Fatalf("恢复属性：%v", err)
	}
	if counts.NoteProperties.Inserted != 2 {
		t.Fatalf("属性恢复计数：%+v", counts.NoteProperties)
	}
	values, err := target.ListNotePropertyValues(t.Context(), "note-active")
	if err != nil || len(values) != 1 || string(values[0].ValueJSON) != `"深入理解计算机系统"` {
		t.Fatalf("端到端恢复后取值不符：%+v, %v（计数 %+v）", values, err, counts)
	}
}

// 同 id 不在、但同名已在（另一个字段）：必须挡住，否则恢复会造出两个同名字段。
func TestPropertyBackupRejectsDuplicateName(t *testing.T) {
	target, _ := newDocumentLibrary(t)
	ctx := t.Context()
	// 目标库已有一个叫「状态」的字段，但 id 不同。
	if err := target.CreateNoteProperty(ctx, "p-existing", "状态", "select", "[]", "", 1); err != nil {
		t.Fatal(err)
	}
	data := json.RawMessage(`{"properties":[{"id":"p-from-backup","name":"状态","kind":"text","optionsJson":"[]","sortOrder":0,"createdAt":1,"updatedAt":1}],"values":[]}`)
	counts, err := target.RestorePropertyBackup(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Conflicts != 1 || counts.Inserted != 0 {
		t.Fatalf("同名应计冲突且不插入：%+v", counts)
	}
	props, err := target.ListNoteProperties(ctx)
	if err != nil || len(props) != 1 || props[0].ID != "p-existing" {
		t.Fatalf("不该造出第二个同名字段：%+v, %v", props, err)
	}
}

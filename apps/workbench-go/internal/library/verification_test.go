package library

import (
	"testing"
)

// 验证与过期（P2-7）验收用例，对应 P2-STRUCTURE-SPEC §7。

// §7-1 设置状态写一条日志；重复设置同状态不重复写。
func TestVerificationSetWritesLog(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if _, err := lib.SetVerification(ctx, Verification{
		TargetKind: "note", TargetID: "note-active", State: "verified", Owner: "我", Note: "核对过口径",
	}, 100); err != nil {
		t.Fatalf("设置核实：%v", err)
	}
	logs, err := lib.VerificationLog(ctx, "note", "note-active", 0)
	if err != nil || len(logs) != 1 {
		t.Fatalf("应写一条日志：%+v, %v", logs, err)
	}
	if logs[0].FromState != "unverified" || logs[0].ToState != "verified" || logs[0].Owner != "我" {
		t.Fatalf("日志内容不符：%+v", logs[0])
	}
	// 同状态再设一次：不写日志（那不是一次确认）。
	changed, err := lib.SetVerification(ctx, Verification{
		TargetKind: "note", TargetID: "note-active", State: "verified", Owner: "我",
	}, 200)
	if err != nil || changed {
		t.Fatalf("同状态不该算一次变更：changed=%v, %v", changed, err)
	}
	logs, err = lib.VerificationLog(ctx, "note", "note-active", 0)
	if err != nil || len(logs) != 1 {
		t.Fatalf("同状态不该新增日志：%+v, %v", logs, err)
	}
	// 状态变化才算，并且 from 是上一条的 to。
	changed, err = lib.SetVerification(ctx, Verification{
		TargetKind: "note", TargetID: "note-active", State: "pending", Owner: "我",
	}, 300)
	if err != nil || !changed {
		t.Fatalf("状态变化应算变更：changed=%v, %v", changed, err)
	}
	logs, err = lib.VerificationLog(ctx, "note", "note-active", 0)
	if err != nil || len(logs) != 2 {
		t.Fatalf("应有两条日志：%+v, %v", logs, err)
	}
	if logs[0].FromState != "verified" || logs[0].ToState != "pending" {
		t.Fatalf("最新一条应从 verified 到 pending：%+v", logs[0])
	}
}

// §7-2 到 due_at 后状态不变、内容不删，只标「该复核了」。
func TestDueVerificationDoesNotAutoChangeState(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	due := int64(1000)
	if _, err := lib.SetVerification(ctx, Verification{
		TargetKind: "note", TargetID: "note-active", State: "verified", DueAt: &due,
	}, 500); err != nil {
		t.Fatal(err)
	}
	// 时间过了 due_at：状态仍是 verified，只是多了派生标记。
	got, err := lib.GetVerification(ctx, "note", "note-active", 2000)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "verified" {
		t.Fatalf("到期不该自动改状态，得到 %s", got.State)
	}
	if !got.DueForReview {
		t.Fatalf("到期应标出来（派生标记）：%+v", got)
	}
	// 内容还在（没有被自动删）。
	var live int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes WHERE id = ? AND is_deleted = 0", "note-active").Scan(&live); err != nil {
		t.Fatal(err)
	}
	if live != 1 {
		t.Fatal("到期不该删内容")
	}
	// 到期列表能查到它，且不改状态。
	dueList, err := lib.DueVerifications(ctx, 2000, 10)
	if err != nil || len(dueList) != 1 || dueList[0].State != "verified" {
		t.Fatalf("到期列表：%+v, %v", dueList, err)
	}
	// 时间没到时不算到期。
	before, err := lib.GetVerification(ctx, "note", "note-active", 900)
	if err != nil || before.DueForReview {
		t.Fatalf("未到期不该标：%+v, %v", before, err)
	}
}

// 回收站里的内容不进到期列表（提醒不该指向已经删掉的东西）。
func TestDueVerificationSkipsDeletedContent(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	due := int64(1000)
	if _, err := lib.SetVerification(ctx, Verification{
		TargetKind: "note", TargetID: "note-active", State: "pending", DueAt: &due,
	}, 500); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.db.ExecContext(ctx, "UPDATE notes SET is_deleted = 1 WHERE id = ?", "note-active"); err != nil {
		t.Fatal(err)
	}
	items, err := lib.DueVerifications(ctx, 2000, 10)
	if err != nil || len(items) != 0 {
		t.Fatalf("回收站内容不该进到期列表：%+v, %v", items, err)
	}
}

// 状态与目标校验：非法状态与未知类型都要被拒绝。
func TestVerificationRejectsBadInput(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if _, err := lib.SetVerification(ctx, Verification{TargetKind: "note", TargetID: "note-active", State: "expired"}, 1); err == nil {
		t.Fatal("非法状态应被拒绝（过期状态由提醒表达，不是状态值）")
	}
	if _, err := lib.SetVerification(ctx, Verification{TargetKind: "card", TargetID: "x", State: "verified"}, 1); err == nil {
		t.Fatal("只支持 note / material")
	}
}

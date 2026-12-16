package learning

import "testing"

func TestSummarizePlan(t *testing.T) {
	if empty := SummarizePlan(Plan{}); empty.TotalTasks != 0 || empty.DonePercent != 0 {
		t.Fatalf("empty plan: %+v", empty)
	}
	plan := Plan{Tasks: []PlanTask{
		{Day: "2026-12-16", Status: TaskDone},
		{Day: "2026-12-16", Status: TaskSkipped},
		{Day: "2026-12-17", Status: TaskDone},
		{Day: "2026-12-17", Status: TaskPending},
		{Day: "2026-12-18", Status: TaskPending},
	}}
	got := SummarizePlan(plan)
	if got.TotalTasks != 5 || got.Done != 2 || got.Skipped != 1 || got.Pending != 2 || got.TotalDays != 3 || got.DoneDays != 1 {
		t.Fatalf("progress counts: %+v", got)
	}
	if got.DonePercent != 60 {
		t.Fatalf("done percent=%d, want 60", got.DonePercent)
	}
	allDone := SummarizePlan(Plan{Tasks: []PlanTask{{Day: "d1", Status: TaskDone}, {Day: "d1", Status: TaskDone}}})
	if allDone.DonePercent != 100 || allDone.DoneDays != 1 {
		t.Fatalf("all done: %+v", allDone)
	}
}

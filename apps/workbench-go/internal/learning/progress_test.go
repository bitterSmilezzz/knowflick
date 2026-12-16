package learning

import "testing"

func TestEstimateReadiness(t *testing.T) {
	nodes := []Node{
		{ID: "n1", Title: "已掌握", Subject: "实务", Weight: 50, Required: true},
		{ID: "n2", Title: "练习过", Subject: "实务", Weight: 30, Required: true},
		{ID: "n3", Title: "未覆盖", Subject: "财管", Weight: 20, Required: true},
		{ID: "n4", Title: "选学", Subject: "财管", Weight: 10, Required: false},
	}
	coverage := map[string]map[string]int{
		"n1": {StateMastered: 1},
		"n2": {StateSaved: 1, StateLearned: 1},
		"n3": {},
		"n4": {StateMastered: 1},
	}
	report := EstimateReadiness(nodes, coverage)
	if report.RequiredCount != 3 || report.CoveredCount != 2 || report.MasteredCount != 1 || !report.HasData {
		t.Fatalf("counts: %+v", report)
	}
	// score = (1.0*50 + 0.5*30 + 0*20) / 100 * 100 = 65
	if report.Score != 65 {
		t.Fatalf("score=%d, want 65", report.Score)
	}
	if len(report.WeakNodes) != 2 || report.WeakNodes[0].NodeID != "n3" || report.WeakNodes[1].NodeID != "n2" {
		t.Fatalf("weak nodes order: %+v", report.WeakNodes)
	}
	if report.Disclaimer == "" || report.WeakNodes[0].Covered {
		t.Fatalf("disclaimer/coverage: %+v", report)
	}
	empty := EstimateReadiness(nil, nil)
	if empty.Score != 0 || empty.RequiredCount != 0 || empty.HasData || empty.Disclaimer == "" {
		t.Fatalf("empty report: %+v", empty)
	}
	// 未知状态不计分；无权重按 1 处理。
	unknown := EstimateReadiness([]Node{{ID: "n1", Required: true}}, map[string]map[string]int{"n1": {"bogus": 2}})
	if unknown.Score != 0 || unknown.MasteredCount != 0 {
		t.Fatalf("unknown state: %+v", unknown)
	}
}

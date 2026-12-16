package learning

import (
	"sort"
	"strings"
)

type NodeProgress struct {
	NodeID   string  `json:"nodeId"`
	Title    string  `json:"title"`
	Subject  string  `json:"subject"`
	Mastery  float64 `json:"mastery"` // 0..1
	Covered  bool    `json:"covered"`
	Mastered bool    `json:"mastered"`
}

type ReadinessReport struct {
	Score         int            `json:"score"` // 0..100 估计值
	RequiredCount int            `json:"requiredCount"`
	CoveredCount  int            `json:"coveredCount"`
	MasteredCount int            `json:"masteredCount"`
	WeakNodes     []NodeProgress `json:"weakNodes"`
	Disclaimer    string         `json:"disclaimer"`
	HasData       bool           `json:"hasData"`
}

const readinessDisclaimer = "就绪度为基于已记录覆盖/练习状态的估计值，不构成通过保证；未记录的状态不代表没有掌握。"

var stateMastery = map[string]float64{
	StateSaved:     0.15,
	StateExtracted: 0.3,
	StateLearned:   0.5,
	StatePracticed: 0.7,
	StateMastered:  1.0,
	StateDue:       0.45,
}

// StateMastery 把单条覆盖状态映射为 0..1 的掌握度权重（未知状态为 0）。
func StateMastery(state string) float64 {
	return stateMastery[state]
}

// EstimateReadiness 按大纲节点的覆盖状态估算整体就绪度（按节点权重加权；无权重时按 1）。
// 同一节点取所有关联内容中最高的掌握度；未覆盖节点计 0。结果仅用于反馈，不保证通过。
func EstimateReadiness(nodes []Node, coverage map[string]map[string]int) ReadinessReport {
	report := ReadinessReport{
		WeakNodes: []NodeProgress{}, Disclaimer: readinessDisclaimer,
	}
	totalWeight := 0.0
	weightedScore := 0.0
	for _, node := range nodes {
		if !node.Required {
			continue
		}
		report.RequiredCount++
		nodeCoverage := coverage[node.ID]
		mastery := 0.0
		for state, count := range nodeCoverage {
			if count <= 0 {
				continue
			}
			if value := StateMastery(state); value > mastery {
				mastery = value
			}
		}
		covered := len(nodeCoverage) > 0
		mastered := mastery >= 0.7
		if covered {
			report.CoveredCount++
			report.HasData = true
		}
		if mastered {
			report.MasteredCount++
		}
		weight := float64(node.Weight)
		if weight <= 0 {
			weight = 1
		}
		totalWeight += weight
		weightedScore += mastery * weight
		if mastery < 0.7 {
			report.WeakNodes = append(report.WeakNodes, NodeProgress{
				NodeID: node.ID, Title: node.Title, Subject: node.Subject, Mastery: mastery, Covered: covered, Mastered: mastered,
			})
		}
	}
	if totalWeight > 0 {
		score := weightedScore / totalWeight * 100
		if score < 0 {
			score = 0
		}
		if score > 100 {
			score = 100
		}
		report.Score = int(score + 0.5)
	}
	sort.SliceStable(report.WeakNodes, func(i, j int) bool {
		if report.WeakNodes[i].Mastery != report.WeakNodes[j].Mastery {
			return report.WeakNodes[i].Mastery < report.WeakNodes[j].Mastery
		}
		if report.WeakNodes[i].Subject != report.WeakNodes[j].Subject {
			return report.WeakNodes[i].Subject < report.WeakNodes[j].Subject
		}
		return strings.Compare(report.WeakNodes[i].NodeID, report.WeakNodes[j].NodeID) < 0
	})
	return report
}

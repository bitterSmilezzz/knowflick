package learning

type PlanProgress struct {
	TotalTasks  int `json:"totalTasks"`
	Done        int `json:"done"`
	Skipped     int `json:"skipped"`
	Pending     int `json:"pending"`
	DonePercent int `json:"donePercent"`
	TotalDays   int `json:"totalDays"`
	DoneDays    int `json:"doneDays"`
}

// SummarizePlan 统计计划任务完成情况与完成天数（当日任务全部完成/跳过才算完成日）。
func SummarizePlan(plan Plan) PlanProgress {
	progress := PlanProgress{TotalTasks: len(plan.Tasks)}
	if len(plan.Tasks) == 0 {
		return progress
	}
	dayTotal := map[string]int{}
	dayOpen := map[string]int{}
	for _, task := range plan.Tasks {
		dayTotal[task.Day]++
		switch task.Status {
		case TaskDone:
			progress.Done++
		case TaskSkipped:
			progress.Skipped++
		default:
			progress.Pending++
			dayOpen[task.Day]++
		}
	}
	progress.TotalDays = len(dayTotal)
	for day := range dayTotal {
		if dayOpen[day] == 0 {
			progress.DoneDays++
		}
	}
	completed := progress.Done + progress.Skipped
	if progress.TotalTasks > 0 {
		progress.DonePercent = (completed*100 + progress.TotalTasks/2) / progress.TotalTasks
	}
	return progress
}

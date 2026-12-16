package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	TaskLearn    = "learn"
	TaskPractice = "practice"
	TaskReview   = "review"

	TaskPending = "pending"
	TaskDone    = "done"
	TaskSkipped = "skipped"

	PhaseBasic     = "基础"
	PhaseReinforce = "强化"
	PhaseSprint    = "冲刺"
)

type PlanPhase struct {
	Name      string `json:"name"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
}

type PlanTaskDraft struct {
	Kind    string   `json:"kind"`
	Title   string   `json:"title"`
	NodeIDs []string `json:"nodeIds"`
}

type PlanDay struct {
	Date  string          `json:"date"`
	Phase string          `json:"phase"`
	Tasks []PlanTaskDraft `json:"tasks"`
}

type PlanDraft struct {
	StartDate string      `json:"startDate"`
	ExamDate  string      `json:"examDate"`
	Phases    []PlanPhase `json:"phases"`
	Days      []PlanDay   `json:"days"`
	NodeCount int         `json:"nodeCount"`
}

type PlanInput struct {
	ExamDate       int64
	From           int64
	Nodes          []Node
	LearnPerDay    int
	PracticePerDay int
	ReviewPerDay   int
}

type PlanTask struct {
	ID        string   `json:"id"`
	PlanID    string   `json:"planId"`
	Day       string   `json:"day"`
	Phase     string   `json:"phase"`
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	NodeIDs   []string `json:"nodeIds"`
	Status    string   `json:"status"`
	SortOrder int      `json:"sortOrder"`
	CreatedAt int64    `json:"createdAt"`
	UpdatedAt int64    `json:"updatedAt"`
}

type Plan struct {
	ID        string      `json:"id"`
	GoalID    string      `json:"goalId"`
	StartDate string      `json:"startDate"`
	ExamDate  string      `json:"examDate"`
	Phases    []PlanPhase `json:"phases"`
	Tasks     []PlanTask  `json:"tasks"`
	CreatedAt int64       `json:"createdAt"`
	UpdatedAt int64       `json:"updatedAt"`
}

type Adjustment struct {
	ID         string `json:"id"`
	PlanID     string `json:"planId"`
	Reason     string `json:"reason"`
	DetailJSON string `json:"detailJson"`
	CreatedAt  int64  `json:"createdAt"`
}

const planSchemaSQL = `
CREATE TABLE IF NOT EXISTS study_plans (
    id          TEXT PRIMARY KEY,
    goal_id     TEXT NOT NULL REFERENCES learning_goals(id) ON DELETE CASCADE,
    start_date  TEXT NOT NULL,
    exam_date   TEXT NOT NULL,
    phases_json TEXT NOT NULL DEFAULT '[]',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS study_plan_tasks (
    id            TEXT PRIMARY KEY,
    plan_id       TEXT NOT NULL REFERENCES study_plans(id) ON DELETE CASCADE,
    day           TEXT NOT NULL,
    phase         TEXT NOT NULL DEFAULT '',
    kind          TEXT NOT NULL,
    title         TEXT NOT NULL,
    node_ids_json TEXT NOT NULL DEFAULT '[]',
    status        TEXT NOT NULL DEFAULT 'pending',
    sort_order    INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_study_plan_tasks_plan ON study_plan_tasks(plan_id, day, sort_order, id);
CREATE TABLE IF NOT EXISTS study_plan_adjustments (
    id          TEXT PRIMARY KEY,
    plan_id     TEXT NOT NULL REFERENCES study_plans(id) ON DELETE CASCADE,
    reason      TEXT NOT NULL DEFAULT '',
    detail_json TEXT NOT NULL DEFAULT '{}',
    created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_study_plan_adjustments_plan ON study_plan_adjustments(plan_id, created_at);
`

func dayStartUTC(ms int64) time.Time {
	t := time.UnixMilli(ms).UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func phaseForDay(dayIndex, totalDays int) string {
	switch {
	case totalDays <= 1:
		return PhaseSprint
	case totalDays == 2:
		if dayIndex == 0 {
			return PhaseBasic
		}
		return PhaseSprint
	}
	basic := totalDays * 5 / 10
	if basic < 1 {
		basic = 1
	}
	reinforce := totalDays * 3 / 10
	if reinforce < 1 {
		reinforce = 1
	}
	for basic+reinforce >= totalDays {
		if reinforce > 1 {
			reinforce--
		} else if basic > 1 {
			basic--
		} else {
			break
		}
	}
	switch {
	case dayIndex < basic:
		return PhaseBasic
	case dayIndex < basic+reinforce:
		return PhaseReinforce
	default:
		return PhaseSprint
	}
}

// BuildPlan 生成考试倒排学习计划草稿：阶段划分 + 每日学习/练习/复习任务，保证必学节点在考试前至少学一遍。
func BuildPlan(in PlanInput) (PlanDraft, error) {
	if in.ExamDate <= 0 || in.From <= 0 {
		return PlanDraft{}, errors.New("考试日期与开始日期无效")
	}
	start := dayStartUTC(in.From)
	exam := dayStartUTC(in.ExamDate)
	if !exam.After(start) {
		return PlanDraft{}, errors.New("考试日期必须晚于开始日期")
	}
	totalDays := int(exam.Sub(start).Hours() / 24)
	if totalDays <= 0 {
		return PlanDraft{}, errors.New("考试日期必须晚于开始日期")
	}
	learnPerDay := in.LearnPerDay
	if learnPerDay <= 0 {
		learnPerDay = 2
	}
	practicePerDay := in.PracticePerDay
	if practicePerDay < 0 {
		practicePerDay = 0
	} else if practicePerDay == 0 {
		practicePerDay = 1
	}
	reviewPerDay := in.ReviewPerDay
	if reviewPerDay < 0 {
		reviewPerDay = 0
	} else if reviewPerDay == 0 {
		reviewPerDay = 1
	}

	nodes := make([]Node, len(in.Nodes))
	copy(nodes, in.Nodes)
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].Required != nodes[j].Required {
			return nodes[i].Required
		}
		if nodes[i].Subject != nodes[j].Subject {
			return nodes[i].Subject < nodes[j].Subject
		}
		if nodes[i].SortOrder != nodes[j].SortOrder {
			return nodes[i].SortOrder < nodes[j].SortOrder
		}
		if nodes[i].CreatedAt != nodes[j].CreatedAt {
			return nodes[i].CreatedAt < nodes[j].CreatedAt
		}
		return nodes[i].ID < nodes[j].ID
	})
	if len(nodes) > 0 {
		needed := (len(nodes) + totalDays - 1) / totalDays
		if needed > learnPerDay {
			learnPerDay = needed
		}
	}

	draft := PlanDraft{StartDate: start.Format("2006-01-02"), ExamDate: exam.Format("2006-01-02"),
		Phases: []PlanPhase{}, Days: make([]PlanDay, 0, totalDays), NodeCount: len(nodes)}
	nextNode := 0
	learned := make([]string, 0, len(nodes))
	for dayIndex := 0; dayIndex < totalDays; dayIndex++ {
		dayDate := start.AddDate(0, 0, dayIndex).Format("2006-01-02")
		phase := phaseForDay(dayIndex, totalDays)
		day := PlanDay{Date: dayDate, Phase: phase, Tasks: []PlanTaskDraft{}}
		for i := 0; i < learnPerDay && nextNode < len(nodes); i++ {
			node := nodes[nextNode]
			nextNode++
			learned = append(learned, node.ID)
			day.Tasks = append(day.Tasks, PlanTaskDraft{
				Kind: TaskLearn, Title: "学习：" + node.Title, NodeIDs: []string{node.ID},
			})
		}
		if dayIndex > 0 && len(learned) > 0 {
			if practicePerDay > 0 {
				recent := learned
				if len(recent) > 5 {
					recent = recent[len(recent)-5:]
				}
				ids := append([]string(nil), recent...)
				day.Tasks = append(day.Tasks, PlanTaskDraft{
					Kind: TaskPractice, Title: "练习：已学知识点", NodeIDs: ids,
				})
			}
			if reviewPerDay > 0 {
				recent := learned
				if len(recent) > 5 {
					recent = recent[len(recent)-5:]
				}
				ids := append([]string(nil), recent...)
				day.Tasks = append(day.Tasks, PlanTaskDraft{
					Kind: TaskReview, Title: "复习：到期卡片与已学知识点", NodeIDs: ids,
				})
			}
		}
		draft.Days = append(draft.Days, day)

		if len(draft.Phases) == 0 || draft.Phases[len(draft.Phases)-1].Name != phase {
			draft.Phases = append(draft.Phases, PlanPhase{Name: phase, StartDate: dayDate, EndDate: dayDate})
		} else {
			draft.Phases[len(draft.Phases)-1].EndDate = dayDate
		}
	}
	return draft, nil
}

func SavePlan(ctx context.Context, db *sql.DB, goalID string, draft PlanDraft, now int64) (Plan, error) {
	goalID = strings.TrimSpace(goalID)
	if goalID == "" {
		return Plan{}, errors.New("学习计划必须属于一个学习目标")
	}
	var exists int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM learning_goals WHERE id = ?", goalID).Scan(&exists); err != nil {
		return Plan{}, err
	}
	if exists == 0 {
		return Plan{}, errors.New("学习目标不存在")
	}
	if len(draft.Days) == 0 {
		return Plan{}, errors.New("学习计划没有每日任务")
	}
	phasesJSON, err := json.Marshal(draft.Phases)
	if err != nil {
		return Plan{}, errors.New("学习阶段序列化失败")
	}
	planID := uuid.NewString()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Plan{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO study_plans (id, goal_id, start_date, exam_date, phases_json, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
		planID, goalID, draft.StartDate, draft.ExamDate, string(phasesJSON), now, now); err != nil {
		return Plan{}, err
	}
	plan := Plan{ID: planID, GoalID: goalID, StartDate: draft.StartDate, ExamDate: draft.ExamDate,
		Phases: draft.Phases, Tasks: []PlanTask{}, CreatedAt: now, UpdatedAt: now}
	for _, day := range draft.Days {
		for order, task := range day.Tasks {
			if !validTaskKind(task.Kind) {
				return Plan{}, errors.New("学习任务类型无效")
			}
			title := strings.TrimSpace(task.Title)
			if title == "" {
				return Plan{}, errors.New("学习任务标题不能为空")
			}
			nodesJSON, err := json.Marshal(task.NodeIDs)
			if err != nil {
				return Plan{}, errors.New("学习任务知识点序列化失败")
			}
			taskID := uuid.NewString()
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO study_plan_tasks (id, plan_id, day, phase, kind, title, node_ids_json, status, sort_order, created_at, updated_at)
				 VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
				taskID, planID, day.Date, day.Phase, task.Kind, title, string(nodesJSON), TaskPending, order, now, now); err != nil {
				return Plan{}, err
			}
			plan.Tasks = append(plan.Tasks, PlanTask{
				ID: taskID, PlanID: planID, Day: day.Date, Phase: day.Phase, Kind: task.Kind, Title: title,
				NodeIDs: task.NodeIDs, Status: TaskPending, SortOrder: order, CreatedAt: now, UpdatedAt: now,
			})
		}
	}
	if err := tx.Commit(); err != nil {
		return Plan{}, err
	}
	return plan, nil
}

func validTaskKind(kind string) bool {
	return kind == TaskLearn || kind == TaskPractice || kind == TaskReview
}

func validTaskStatus(status string) bool {
	return status == TaskPending || status == TaskDone || status == TaskSkipped
}

func scanPlan(s interface{ Scan(...any) error }) (Plan, error) {
	var plan Plan
	var phasesJSON string
	var phases []PlanPhase
	if err := s.Scan(&plan.ID, &plan.GoalID, &plan.StartDate, &plan.ExamDate, &phasesJSON, &plan.CreatedAt, &plan.UpdatedAt); err != nil {
		return Plan{}, err
	}
	plan.Phases = []PlanPhase{}
	if err := json.Unmarshal([]byte(phasesJSON), &phases); err == nil && phases != nil {
		plan.Phases = phases
	}
	plan.Tasks = []PlanTask{}
	return plan, nil
}

func GetPlan(ctx context.Context, db *sql.DB, planID string) (*Plan, error) {
	plan, err := scanPlan(db.QueryRowContext(ctx,
		`SELECT id, goal_id, start_date, exam_date, phases_json, created_at, updated_at FROM study_plans WHERE id = ?`, planID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx,
		`SELECT id, plan_id, day, phase, kind, title, node_ids_json, status, sort_order, created_at, updated_at
		 FROM study_plan_tasks WHERE plan_id = ? ORDER BY day ASC, sort_order ASC, id ASC`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var task PlanTask
		var nodesJSON string
		if err := rows.Scan(&task.ID, &task.PlanID, &task.Day, &task.Phase, &task.Kind, &task.Title,
			&nodesJSON, &task.Status, &task.SortOrder, &task.CreatedAt, &task.UpdatedAt); err != nil {
			return nil, err
		}
		task.NodeIDs = []string{}
		_ = json.Unmarshal([]byte(nodesJSON), &task.NodeIDs)
		if task.NodeIDs == nil {
			task.NodeIDs = []string{}
		}
		plan.Tasks = append(plan.Tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &plan, nil
}

func ListPlansForGoal(ctx context.Context, db *sql.DB, goalID string) ([]Plan, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT id, goal_id, start_date, exam_date, phases_json, created_at, updated_at
		 FROM study_plans WHERE goal_id = ? ORDER BY created_at DESC, id DESC`, goalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Plan, 0)
	for rows.Next() {
		plan, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, plan)
	}
	return out, rows.Err()
}

func SetTaskStatus(ctx context.Context, db *sql.DB, taskID, status string, now int64) (bool, error) {
	if !validTaskStatus(status) {
		return false, errors.New("学习任务状态无效")
	}
	result, err := db.ExecContext(ctx, "UPDATE study_plan_tasks SET status = ?, updated_at = ? WHERE id = ?", status, now, taskID)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// RecordAdjustment 追加一条计划调整记录（只追加，不改写历史任务）。
func RecordAdjustment(ctx context.Context, db *sql.DB, planID, reason, detailJSON string, now int64) error {
	var exists int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM study_plans WHERE id = ?", planID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return errors.New("学习计划不存在")
	}
	detail := strings.TrimSpace(detailJSON)
	if detail == "" {
		detail = "{}"
	}
	if !json.Valid([]byte(detail)) || !strings.HasPrefix(detail, "{") {
		return errors.New("调整记录详情必须是合法 JSON 对象")
	}
	_, err := db.ExecContext(ctx,
		`INSERT INTO study_plan_adjustments (id, plan_id, reason, detail_json, created_at) VALUES (?,?,?,?,?)`,
		uuid.NewString(), planID, strings.TrimSpace(reason), detail, now)
	return err
}

func ListAdjustments(ctx context.Context, db *sql.DB, planID string) ([]Adjustment, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT id, plan_id, reason, detail_json, created_at FROM study_plan_adjustments
		 WHERE plan_id = ? ORDER BY created_at ASC, id ASC`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Adjustment, 0)
	for rows.Next() {
		var item Adjustment
		if err := rows.Scan(&item.ID, &item.PlanID, &item.Reason, &item.DetailJSON, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

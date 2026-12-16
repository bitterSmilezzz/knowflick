package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/taskqueue"
)

const JobKindTutor = "learning.tutor"

type TutorJobPayload struct {
	TutorInput
	Model string `json:"model"`
}

func TutorPayload(in TutorInput, model string) string {
	encoded, _ := json.Marshal(TutorJobPayload{TutorInput: in, Model: model})
	return string(encoded)
}

// TutorHandler 返回 learning.tutor 任务处理器：构建导师提示词 → 调模型 → 保存 tutor_answer 产物。
func TutorHandler(db *sql.DB, complete func(ctx context.Context, system, user string) (string, error), now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if db == nil {
			return errors.New("导师任务需要数据库连接")
		}
		if complete == nil {
			return errors.New("缺少模型调用函数")
		}
		var payload TutorJobPayload
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
			return errors.New("learning.tutor 载荷无效")
		}
		if strings.TrimSpace(payload.Question) == "" {
			return errors.New("导师问题不能为空")
		}
		report(20, "整理导师上下文")
		artifact, err := GenerateTutorAnswer(ctx, db, TutorGenerateInput{
			TutorInput: payload.TutorInput, Model: payload.Model,
			Complete: complete, Now: now().UnixMilli(),
		})
		if err != nil {
			return err
		}
		report(100, "导师回答已生成："+artifact.Title)
		return nil
	}
}

package feeds

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/taskqueue"
)

const JobKindDigest = "feed.digest"

type DigestJobPayload struct {
	Period    string   `json:"period"`
	SourceIDs []string `json:"sourceIds"`
	Model     string   `json:"model"`
}

func DigestPayload(p DigestJobPayload) string {
	encoded, _ := json.Marshal(p)
	return string(encoded)
}

func (p DigestJobPayload) normalizedPeriod() (string, error) {
	period := strings.ToLower(strings.TrimSpace(p.Period))
	if period == "" {
		period = PeriodDaily
	}
	if period != PeriodDaily && period != PeriodWeekly {
		return "", errors.New("摘要周期只支持 daily 或 weekly")
	}
	return period, nil
}

// DigestHandler 返回 feed.digest 任务处理器：读取最新最多 80 条信息流条目 → 生成每日/每周摘要 → 保存带溯源的 artifact。
func DigestHandler(db *sql.DB, complete func(ctx context.Context, system, user string) (string, error), now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if db == nil {
			return errors.New("摘要需要数据库连接")
		}
		if complete == nil {
			return errors.New("缺少模型调用函数")
		}
		var payload DigestJobPayload
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
			return errors.New("feed.digest 载荷无效")
		}
		period, err := payload.normalizedPeriod()
		if err != nil {
			return err
		}
		allowed := map[string]bool{}
		for _, id := range payload.SourceIDs {
			if trimmed := strings.TrimSpace(id); trimmed != "" {
				allowed[trimmed] = true
			}
		}
		report(10, "读取信息流条目")
		filter := ItemFilter{Limit: 80}
		if len(allowed) == 1 {
			for id := range allowed {
				filter.SourceID = id
			}
		}
		items, err := ListItems(ctx, db, filter)
		if err != nil {
			return err
		}
		digestItems := make([]DigestItem, 0, len(items))
		sourceTitles := map[string]string{}
		for _, item := range items {
			if len(allowed) > 0 && !allowed[item.SourceID] {
				continue
			}
			sourceName, ok := sourceTitles[item.SourceID]
			if !ok {
				source, err := GetSource(ctx, db, item.SourceID)
				if err != nil {
					return err
				}
				if source != nil && strings.TrimSpace(source.Title) != "" {
					sourceName = source.Title
				} else {
					sourceName = item.SourceID
				}
				sourceTitles[item.SourceID] = sourceName
			}
			digestItems = append(digestItems, DigestItem{
				Title: item.Title, Source: sourceName, URL: item.URL, Summary: item.Summary, PublishedAt: item.PublishedAt,
			})
			if len(digestItems) >= 80 {
				break
			}
		}
		if len(digestItems) == 0 {
			return errors.New("没有可用于摘要的信息流条目")
		}
		report(40, "生成摘要")
		artifact, err := GenerateDigest(ctx, db, DigestInput{
			Period: period, Items: digestItems, Model: payload.Model,
			Complete: complete, Now: now().UnixMilli(),
		})
		if err != nil {
			return err
		}
		report(100, "摘要已生成："+artifact.Title)
		return nil
	}
}

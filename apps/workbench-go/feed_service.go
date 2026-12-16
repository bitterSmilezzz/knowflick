package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"knowflick.local/workbench-go/internal/creds"
)

// TriggerFeedPoll 手动触发一次订阅源拉取（入队 feed.poll 任务）。
func (s *PreviewService) TriggerFeedPoll(ctx context.Context, generation int, sourceID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.EnqueueFeedPoll(ctx, sourceID)
}

// WriteFeedCredential 保存/更新信息流来源的具名凭据（如 X 的 Bearer Token）。
// 凭据独立文件存储、0600、不进 settings.json/导出/日志；空值表示清空。
func (s *PreviewService) WriteFeedCredential(ctx context.Context, generation int, name, value string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\") {
		return errors.New("凭据名无效（不能为空、不能含路径分隔符、不能以点开头）")
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return errors.New("凭据名只能包含字母、数字、点、下划线与短横线")
		}
	}
	s.mu.RLock()
	dir := ""
	if s.current != nil && s.generation == generation {
		dir = filepath.Dir(s.path)
	}
	s.mu.RUnlock()
	if dir == "" {
		return errors.New("请重新打开资料库")
	}
	if err := creds.Write(dir, name, strings.TrimSpace(value)); err != nil {
		return errors.New("保存信息流凭据失败")
	}
	return nil
}

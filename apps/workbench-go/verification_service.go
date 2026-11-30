package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/library"
)

// 验证与过期（P2-7）服务层：只做守卫；判定规则在 internal/library/verification.go。

func (s *PreviewService) GetVerification(ctx context.Context, generation int, kind, id string) (library.Verification, error) {
	var result library.Verification
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return result, errors.New("请重新打开资料库")
	}
	return s.current.GetVerification(ctx, kind, id, time.Now().UnixMilli())
}

// SetVerification 设置核实状态；返回「是否真的发生状态变化」（同状态重复设置不计）。
func (s *PreviewService) SetVerification(ctx context.Context, generation int, verification library.Verification) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SetVerification(ctx, verification, time.Now().UnixMilli())
}

func (s *PreviewService) VerificationLog(ctx context.Context, generation int, kind, id string, limit int) ([]library.VerificationLogRow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.VerificationLog(ctx, kind, id, limit)
}

// DueVerifications 列出已到期但状态未变的内容（供提醒用，不改任何状态）。
func (s *PreviewService) DueVerifications(ctx context.Context, generation int, limit int) ([]library.Verification, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.DueVerifications(ctx, time.Now().UnixMilli(), limit)
}

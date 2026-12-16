package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/questions"
)

func (s *PreviewService) CreateMockExam(ctx context.Context, generation int, input questions.MockExamInput) (questions.MockExam, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return questions.MockExam{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return questions.MockExam{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.CreateMockExam(ctx, input, time.Now().UnixMilli())
}

func (s *PreviewService) GetMockExam(ctx context.Context, generation int, examID string) (*questions.MockExam, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.GetMockExam(ctx, examID)
}

func (s *PreviewService) ListMockExams(ctx context.Context, generation int, limit int) ([]questions.MockExam, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListMockExams(ctx, limit)
}

func (s *PreviewService) SubmitMockExam(ctx context.Context, generation int, examID string, answers []questions.MockAnswerInput) ([]questions.MockAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return nil, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SubmitMockExam(ctx, examID, answers, time.Now().UnixMilli())
}

func (s *PreviewService) ListMockAnswers(ctx context.Context, generation int, examID string) ([]questions.MockAnswer, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListMockAnswers(ctx, examID)
}

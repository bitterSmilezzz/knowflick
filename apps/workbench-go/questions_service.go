package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/questions"
)

func (s *PreviewService) ListQuestions(ctx context.Context, generation int, filter questions.Filter) ([]questions.Question, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListQuestions(ctx, filter)
}

func (s *PreviewService) GetQuestion(ctx context.Context, generation int, id string) (*questions.Question, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.GetQuestion(ctx, id)
}

func (s *PreviewService) SaveQuestion(ctx context.Context, generation int, input questions.QuestionInput) (questions.Question, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return questions.Question{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return questions.Question{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SaveQuestion(ctx, input, time.Now().UnixMilli())
}

func (s *PreviewService) SaveQuestionAttempt(ctx context.Context, generation int, input questions.AttemptInput) (questions.Attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return questions.Attempt{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return questions.Attempt{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SaveQuestionAttempt(ctx, input, time.Now().UnixMilli())
}

func (s *PreviewService) ListQuestionAttempts(ctx context.Context, generation int, questionID string, limit int) ([]questions.Attempt, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListQuestionAttempts(ctx, questionID, limit)
}

func (s *PreviewService) WrongQuestionIDs(ctx context.Context, generation int, limit int) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.WrongQuestionIDs(ctx, limit)
}

package library

import (
	"context"
	"strings"

	"knowflick.local/workbench-go/internal/questions"
)

func (l *Library) CreateMockExam(ctx context.Context, in questions.MockExamInput, now int64) (questions.MockExam, error) {
	if !l.writable {
		return questions.MockExam{}, ErrReadOnly
	}
	return questions.CreateMockExam(ctx, l.db, in, now)
}

func (l *Library) GetMockExam(ctx context.Context, examID string) (*questions.MockExam, error) {
	return questions.GetMockExam(ctx, l.db, strings.TrimSpace(examID))
}

func (l *Library) ListMockExams(ctx context.Context, limit int) ([]questions.MockExam, error) {
	return questions.ListMockExams(ctx, l.db, limit)
}

func (l *Library) SubmitMockExam(ctx context.Context, examID string, answers []questions.MockAnswerInput, now int64) ([]questions.MockAnswer, error) {
	if !l.writable {
		return nil, ErrReadOnly
	}
	return questions.SubmitMockExam(ctx, l.db, strings.TrimSpace(examID), answers, now)
}

func (l *Library) ListMockAnswers(ctx context.Context, examID string) ([]questions.MockAnswer, error) {
	return questions.ListMockAnswers(ctx, l.db, strings.TrimSpace(examID))
}

package library

import (
	"context"
	"strings"

	"knowflick.local/workbench-go/internal/questions"
)

func (l *Library) ListQuestions(ctx context.Context, filter questions.Filter) ([]questions.Question, error) {
	return questions.ListQuestions(ctx, l.db, filter)
}

func (l *Library) GetQuestion(ctx context.Context, id string) (*questions.Question, error) {
	return questions.GetQuestion(ctx, l.db, strings.TrimSpace(id))
}

func (l *Library) SaveQuestion(ctx context.Context, in questions.QuestionInput, now int64) (questions.Question, error) {
	if !l.writable {
		return questions.Question{}, ErrReadOnly
	}
	return questions.SaveQuestion(ctx, l.db, in, now)
}

func (l *Library) SaveQuestionAttempt(ctx context.Context, in questions.AttemptInput, now int64) (questions.Attempt, error) {
	if !l.writable {
		return questions.Attempt{}, ErrReadOnly
	}
	return questions.SaveAttempt(ctx, l.db, in, now)
}

func (l *Library) ListQuestionAttempts(ctx context.Context, questionID string, limit int) ([]questions.Attempt, error) {
	return questions.ListAttempts(ctx, l.db, strings.TrimSpace(questionID), limit)
}

func (l *Library) WrongQuestionIDs(ctx context.Context, limit int) ([]string, error) {
	return questions.WrongQuestionIDs(ctx, l.db, limit)
}

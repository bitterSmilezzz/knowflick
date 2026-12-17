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
	saved, err := questions.SaveQuestion(ctx, l.db, in, now)
	if err != nil {
		return saved, err
	}
	if _, syncErr := l.TouchSyncState(ctx, SyncKindQuestion, saved.ID, now); syncErr != nil {
		return saved, syncErr
	}
	return saved, nil
}

func (l *Library) SaveQuestionAttempt(ctx context.Context, in questions.AttemptInput, now int64) (questions.Attempt, error) {
	if !l.writable {
		return questions.Attempt{}, ErrReadOnly
	}
	saved, err := questions.SaveAttempt(ctx, l.db, in, now)
	if err != nil {
		return saved, err
	}
	// 作答是学习数据的一部分（FR-SYN-04）：推同步状态，否则另一端永远看不到这次作答。
	if _, syncErr := l.TouchSyncState(ctx, SyncKindAttempt, saved.ID, now); syncErr != nil {
		return saved, syncErr
	}
	return saved, nil
}

func (l *Library) ListQuestionAttempts(ctx context.Context, questionID string, limit int) ([]questions.Attempt, error) {
	return questions.ListAttempts(ctx, l.db, strings.TrimSpace(questionID), limit)
}

func (l *Library) WrongQuestionIDs(ctx context.Context, limit int) ([]string, error) {
	return questions.WrongQuestionIDs(ctx, l.db, limit)
}

package library

import (
	"context"
	"errors"
	"strings"

	"knowflick.local/workbench-go/internal/fragments"
)

func (l *Library) ListFragments(ctx context.Context, filter fragments.Filter) ([]fragments.Fragment, error) {
	return fragments.List(ctx, l.db, filter)
}

// SetFragmentStatus 更新碎片状态（inbox/active/archived），并推进该碎片所在笔记的同步版本。
func (l *Library) SetFragmentStatus(ctx context.Context, noteID, status string, now int64) (fragments.Fragment, error) {
	if !l.writable {
		return fragments.Fragment{}, ErrReadOnly
	}
	noteID = strings.TrimSpace(noteID)
	if noteID == "" {
		return fragments.Fragment{}, errors.New("需要指定碎片笔记")
	}
	value := fragments.Status(strings.TrimSpace(status))
	if value != fragments.StatusInbox && value != fragments.StatusActive && value != fragments.StatusArchived {
		return fragments.Fragment{}, errors.New("碎片状态无效")
	}
	updated, err := fragments.UpdateMeta(ctx, l.db, noteID, fragments.MetaPatch{Status: &value}, now)
	if err != nil {
		return fragments.Fragment{}, err
	}
	if _, syncErr := l.TouchSyncState(ctx, SyncKindNoteFragment, noteID, now); syncErr != nil {
		return updated, syncErr
	}
	return updated, nil
}

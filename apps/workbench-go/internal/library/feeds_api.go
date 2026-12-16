package library

import (
	"context"
	"strings"

	"knowflick.local/workbench-go/internal/feeds"
)

func (l *Library) ListFeedSources(ctx context.Context, includeDisabled bool) ([]feeds.Source, error) {
	return feeds.ListSources(ctx, l.db, includeDisabled)
}

func (l *Library) SaveFeedSource(ctx context.Context, in feeds.SourceInput, now int64) (feeds.Source, error) {
	if !l.writable {
		return feeds.Source{}, ErrReadOnly
	}
	return feeds.SaveSource(ctx, l.db, in, now)
}

func (l *Library) ListFeedItems(ctx context.Context, filter feeds.ItemFilter) ([]feeds.Item, error) {
	return feeds.ListItems(ctx, l.db, filter)
}

func (l *Library) SetFeedItemState(ctx context.Context, itemID, state string, now int64) (bool, error) {
	if !l.writable {
		return false, ErrReadOnly
	}
	changed, err := feeds.SetItemState(ctx, l.db, strings.TrimSpace(itemID), state, now)
	if err != nil || !changed {
		return changed, err
	}
	if state == feeds.ItemSaved || state == feeds.ItemArchived {
		if _, syncErr := l.TouchSyncState(ctx, SyncKindFeedSaved, strings.TrimSpace(itemID), now); syncErr != nil {
			return changed, syncErr
		}
	}
	return changed, nil
}

func (l *Library) FeedItemCounts(ctx context.Context, sourceID string) (map[string]int, error) {
	return feeds.CountsByState(ctx, l.db, strings.TrimSpace(sourceID))
}

// PruneFeedItems 按来源保留天数清理未收藏的旧信息流条目。
func (l *Library) PruneFeedItems(ctx context.Context, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	return feeds.PruneOldItems(ctx, l.db, now)
}

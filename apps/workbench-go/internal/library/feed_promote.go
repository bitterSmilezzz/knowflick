package library

import (
	"context"
	"errors"
	"strings"

	"knowflick.local/workbench-go/internal/feeds"
	"knowflick.local/workbench-go/internal/fragments"
)

// PromoteFeedItem 把一条信息流条目提升为碎片笔记：走正常捕获管线（笔记+碎片+抓取任务），
// 并把条目状态标为 saved。相同 URL 已存在时自动去重合并，不重复建笔记。
func (l *Library) PromoteFeedItem(ctx context.Context, itemID string, now int64) (CaptureFragmentResult, error) {
	if !l.writable {
		return CaptureFragmentResult{}, ErrReadOnly
	}
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return CaptureFragmentResult{}, errors.New("需要信息流条目")
	}
	item, err := feeds.GetItem(ctx, l.db, itemID)
	if err != nil {
		return CaptureFragmentResult{}, err
	}
	if item == nil {
		return CaptureFragmentResult{}, errors.New("信息流条目不存在")
	}
	if strings.TrimSpace(item.URL) == "" {
		return CaptureFragmentResult{}, errors.New("这条信息流条目没有可保存的来源链接")
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return CaptureFragmentResult{}, err
	}
	title := strings.TrimSpace(item.Title)
	intent := ""
	if title != "" {
		intent = "来自信息流收藏"
	}
	res, err := l.CaptureFragment(ctx, queue, CaptureFragmentInput{
		Kind: fragments.KindLink, SourceURL: item.URL, Author: item.Author,
		NoteTitle: title, NoteBody: item.Summary, Intent: intent, CapturedAt: item.PublishedAt,
	}, now)
	if err != nil {
		return CaptureFragmentResult{}, err
	}
	if _, err := feeds.SetItemState(ctx, l.db, item.ID, feeds.ItemSaved, now); err != nil {
		return res, err
	}
	return res, nil
}

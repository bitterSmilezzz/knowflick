package library

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/fragments"
	"knowflick.local/workbench-go/internal/httpx"
	"knowflick.local/workbench-go/internal/taskqueue"
	"knowflick.local/workbench-go/internal/webmeta"
)

// CaptureFetcher 拉取页面 HTML 文本并返回最终地址（默认使用 httpx.FetchClip）。
type CaptureFetcher func(ctx context.Context, targetURL string) (text string, finalURL string, err error)

// CaptureFetchHandler 是 capture.fetch 任务处理器：抓取页面 → 解析元数据 → 补全碎片站点/作者与笔记标题/摘要。
// 用户显式提供的标题不会被覆盖（仅替换自动生成的占位标题）；抓取失败返回错误交由队列退避重试。
func (l *Library) CaptureFetchHandler(fetch CaptureFetcher, now func() time.Time) taskqueue.Handler {
	if fetch == nil {
		fetch = func(ctx context.Context, targetURL string) (string, string, error) {
			page, err := httpx.FetchClip(ctx, targetURL)
			if err != nil {
				return "", "", err
			}
			return page.Text, page.FinalURL, nil
		}
	}
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if !l.writable {
			return ErrReadOnly
		}
		var payload captureFetchPayload
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
			return errors.New("capture.fetch 载荷无效")
		}
		noteID := strings.TrimSpace(payload.NoteID)
		if noteID == "" {
			return errors.New("capture.fetch 需要 noteId")
		}
		rawURL := strings.TrimSpace(payload.URL)
		if rawURL == "" {
			report(100, "没有需要抓取的链接")
			return nil
		}
		report(10, "抓取页面")
		text, finalURL, err := fetch(ctx, rawURL)
		if err != nil {
			return err
		}
		report(50, "解析页面信息")
		meta := webmeta.Extract(text)
		frag, err := fragments.Get(ctx, l.db, noteID)
		if err != nil {
			return err
		}
		if frag == nil {
			return errors.New("碎片不存在")
		}
		at := now().UnixMilli()
		patch := fragments.MetaPatch{}
		changed := false
		site := strings.TrimSpace(meta.SiteName)
		if site == "" {
			if parsed, parseErr := url.Parse(finalURL); parseErr == nil {
				site = strings.TrimSpace(parsed.Hostname())
			}
		}
		if frag.Site == "" && site != "" {
			value := site
			patch.Site = &value
			changed = true
		}
		if frag.Author == "" && meta.Author != "" {
			value := meta.Author
			patch.Author = &value
			changed = true
		}
		if changed {
			if _, err := fragments.UpdateMeta(ctx, l.db, noteID, patch, at); err != nil {
				return err
			}
		}
		note, err := l.get(ctx, noteID)
		if err != nil {
			return err
		}
		if note == nil || note.Deleted {
			return errors.New("笔记不存在或已删除")
		}
		newTitle := note.Title
		newBody := note.Body
		if meta.Title != "" && note.Title == defaultCaptureTitle(rawURL, frag.Intent) {
			newTitle = meta.Title
		}
		if strings.TrimSpace(note.Body) == "" && meta.Description != "" {
			newBody = meta.Description
		}
		if newTitle != note.Title || newBody != note.Body {
			updated := *note
			updated.Title = newTitle
			updated.Body = newBody
			if _, err := l.Upsert(ctx, updated, note.Revision, at); err != nil {
				return err
			}
		}
		report(100, "已补全页面信息")
		return nil
	}
}

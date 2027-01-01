package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"knowflick.local/workbench-go/internal/errtext"
	"log"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"knowflick.local/workbench-go/internal/library"
	"knowflick.local/workbench-go/internal/media"
)

// PreviewService 是预览窗口的后端：默认只读。
// 例外是本应用自己的默认库（initialWritable）——它由本应用创建，首启直接可写，
// 用户不必再点一次「启用编辑」；通过 -library 或「选择资料库」打开的外部库仍只读。
type PreviewService struct {
	app             *application.App
	window          application.Window
	capsuleWindow   application.Window
	initialPath     string
	initialWritable bool
	mu              sync.RWMutex
	current         *library.Library
	path            string
	writable        bool
	generation      int
	mailContext     context.Context
	cancelMail      context.CancelFunc
	onMailChanged   func(int)
	notifier        systemNotificationCenter
	taskRuntime     libraryTaskRuntime

	asrMu        sync.Mutex
	asrDownloads map[string]*AsrDownloadState
}

// LibraryView 是打开资料库后的返回：名称、代号与首页。
type LibraryView struct {
	Name       string       `json:"name"`
	Path       string       `json:"path"`
	Writable   bool         `json:"writable"`
	Generation int          `json:"generation"`
	Page       library.Page `json:"page"`
}

func (s *PreviewService) OpenInitialLibrary(ctx context.Context) (*LibraryView, error) {
	if s.initialPath == "" {
		return nil, nil
	}
	// 默认库由本应用创建（见 main.go 的建库分支），直接以可写打开；
	// 外部库 initialWritable 为假，仍然只读——ADR-0009 的边界不变。
	return s.open(ctx, s.initialPath, s.initialWritable)
}

// ChooseLibrary 打开另一个库：重新选择一律回到只读，避免「顺手」继承了写权限。
func (s *PreviewService) ChooseLibrary(ctx context.Context) (*LibraryView, error) {
	path, err := s.app.Dialog.OpenFile().AttachToWindow(s.window).SetTitle("选择 KnowFlick 资料库").AddFilter("SQLite 资料库", "*.db;*.sqlite;*.sqlite3").PromptForSingleSelection()
	if err != nil || path == "" {
		return nil, err
	}
	return s.open(ctx, path, false)
}

// EnableEditing 以同一路径重新打开为可写。只读打开时写方法会拒绝，
// 所以「能不能写」由这一步显式决定，不是隐式默认。
func (s *PreviewService) EnableEditing(ctx context.Context) (*LibraryView, error) {
	s.mu.RLock()
	path := s.path
	s.mu.RUnlock()
	if path == "" {
		return nil, errors.New("请先打开资料库")
	}
	return s.open(ctx, path, true)
}

func (s *PreviewService) open(ctx context.Context, path string, writable bool) (*LibraryView, error) {
	var (
		next *library.Library
		err  error
	)
	if writable {
		next, err = library.OpenForWrite(ctx, path)
	} else {
		next, err = library.Open(ctx, path)
	}
	if err != nil {
		return nil, errtext.Wrap("打开资料库失败", err)
	}
	page, err := next.List(ctx, 0)
	if err != nil {
		next.Close()
		return nil, errtext.Wrap("读取笔记失败", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.taskRuntime.stop()
	if s.current != nil {
		s.current.Close()
	}
	s.current = next
	s.path = path
	s.writable = writable
	s.generation++
	s.resetMailContext(writable)
	if writable {
		if err := s.taskRuntime.start(next, libraryTaskOptions{
			Logf:             log.Printf,
			PollInterval:     250 * time.Millisecond,
			Concurrency:      1,
			Complete:         meetingCompleteFunc(filepath.Dir(path)),
			Transcribe:       meetingTranscribeFunc(),
			FeedPollInterval: 5 * time.Minute,
		}); err != nil {
			log.Printf("启动后台任务运行器失败：%v", err)
		}
	}
	return &LibraryView{Name: filepath.Base(filepath.Dir(path)) + " / " + filepath.Base(path), Path: path, Writable: writable, Generation: s.generation, Page: page}, nil
}

// ListNotes 分页列笔记；代号不符说明界面拿的是旧库，直接拒绝而不是串库。
func (s *PreviewService) ListNotes(ctx context.Context, generation, offset int) (library.Page, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.Page{}, errors.New("请重新打开资料库")
	}
	if offset < 0 {
		return library.Page{}, errors.New("页码无效")
	}
	return s.current.List(ctx, offset)
}

// ListNotesScoped 按 active / deleted / all 分页；共享笔记页用同一入口读回收站。
func (s *PreviewService) ListNotesScoped(ctx context.Context, generation int, scope string, limit, offset int) (library.Page, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.Page{}, errors.New("请重新打开资料库")
	}
	if offset < 0 {
		return library.Page{}, errors.New("页码无效")
	}
	return s.current.ListScope(ctx, scope, limit, offset)
}

// SearchNotes 检索；空查询退回列表。
func (s *PreviewService) SearchNotes(ctx context.Context, generation int, query string) (library.Page, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.Page{}, errors.New("请重新打开资料库")
	}
	return s.current.Search(ctx, query)
}

// SaveNote 保存一篇笔记。冲突不是错误信息泛化，而是明确说「已被别处改动」。
func (s *PreviewService) SaveNote(ctx context.Context, generation int, note library.Note, baseRevision int64) (library.SaveOutcome, error) {
	// 崩溃取证：写路径是 panic 代价最高的一处（用户刚改完的正文可能丢）。
	// 走统一的 guardValue（与 crashed_report.go 同一套口径），不各自写内联 defer——
	// 内联版本看起来一样，但下次有人改这个函数时很容易漏掉。
	return guardValue("保存笔记", func() (library.SaveOutcome, error) {
		return s.saveNoteLocked(ctx, generation, note, baseRevision)
	})
}

func (s *PreviewService) saveNoteLocked(ctx context.Context, generation int, note library.Note, baseRevision int64) (library.SaveOutcome, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.SaveOutcome{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return library.SaveOutcome{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	if note.ID == "" {
		return library.SaveOutcome{}, errors.New("笔记缺少标识")
	}
	now := time.Now().UnixMilli()
	outcome, upsertErr := s.current.Upsert(ctx, note, baseRevision, now)
	var conflict *library.ConflictError
	if errors.As(upsertErr, &conflict) {
		return library.SaveOutcome{}, fmt.Errorf("这篇笔记已被别处改动（当前修订 %d），已刷新列表，请重试", conflict.CurrentRevision)
	}
	return outcome, upsertErr
}

// DeleteNote 把笔记移进回收站；索引同步移除。
func (s *PreviewService) DeleteNote(ctx context.Context, generation int, id string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.Delete(ctx, id, time.Now().UnixMilli())
}

// resetMailContext 使旧资料库的后台同步失效。调用方持有 s.mu。
func (s *PreviewService) resetMailContext(writable bool) {
	if s.cancelMail != nil {
		s.cancelMail()
	}
	s.mailContext, s.cancelMail = nil, nil
	if writable {
		s.mailContext, s.cancelMail = context.WithCancel(context.Background())
	}
}

func (s *PreviewService) ServiceShutdown() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.taskRuntime.stop()
	s.resetMailContext(false)
	s.writable = false
	if s.current == nil {
		return nil
	}
	current := s.current
	s.current = nil
	return current.Close()
}

// ListDeletedNotes 列出回收站；代号不符直接拒绝。
func (s *PreviewService) ListDeletedNotes(ctx context.Context, generation, offset int) (library.Page, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.Page{}, errors.New("请重新打开资料库")
	}
	return s.current.ListDeleted(ctx, offset)
}

// RestoreNote 恢复一篇回收站笔记；恢复后索引立即回来。
func (s *PreviewService) RestoreNote(ctx context.Context, generation int, id string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.Restore(ctx, id)
}

// SearchChunkHits 检索分块；返回原文偏移，供界面跳回原笔记的具体位置。
func (s *PreviewService) SearchChunkHits(ctx context.Context, generation int, query string, limit int) ([]library.ChunkHit, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.current.SearchChunks(ctx, query, limit)
}

// SaveAttachment 把 IPC 送来的 base64 附件落到库目录旁的 media/ 下，返回相对路径。
func (s *PreviewService) SaveAttachment(ctx context.Context, generation int, kind, mime, dataB64 string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	bytes, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil {
		return "", errors.New("附件数据无效，无法解码")
	}
	return media.Save(filepath.Dir(s.path), kind, mime, bytes)
}

// ListAttachments 列出库里可插入笔记的附件，路径相对资料库目录。
func (s *PreviewService) ListAttachments(ctx context.Context, generation int) ([]media.Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return media.List(filepath.Dir(s.path))
}

// ImportAttachment 把用户选中的本地图片或录音复制进 media/，返回可引用的相对路径。
func (s *PreviewService) ImportAttachment(ctx context.Context, generation int, sourcePath string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	sourcePath = strings.TrimSpace(sourcePath)
	if sourcePath == "" {
		return "", errors.New("没有选择附件")
	}
	info, err := os.Stat(sourcePath)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("附件不是可读取的普通文件")
	}
	if info.Size() > 64*1024*1024 {
		return "", errors.New("附件超过 64 MB 上限")
	}
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		return "", errors.New("附件读取失败")
	}
	ext := strings.ToLower(filepath.Ext(sourcePath))
	kind := ""
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".heic", ".heif":
		kind = "image"
	case ".wav", ".mp3", ".m4a", ".webm", ".ogg":
		kind = "audio"
	default:
		return "", errors.New("只支持图片或录音附件")
	}
	mimeType := mime.TypeByExtension(ext)
	if mimeType == "" {
		return "", errors.New("无法识别附件类型")
	}
	return media.Save(filepath.Dir(s.path), kind, mimeType, data)
}

// ReadAttachment 读回附件；返回 base64，避免 Vec/u8[] 被 JSON 展开成数字数组。
func (s *PreviewService) ReadAttachment(ctx context.Context, generation int, relative string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	bytes, err := media.Read(filepath.Dir(s.path), relative)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(bytes), nil
}

// RestoreAttachment 按备份里的原相对路径恢复附件；同路径已有不同内容时拒绝覆盖。
func (s *PreviewService) RestoreAttachment(ctx context.Context, generation int, relative, dataB64 string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	bytes, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil {
		return "", errors.New("附件数据无效，无法解码")
	}
	return media.Restore(filepath.Dir(s.path), relative, bytes)
}

// SaveMediaCapture 把一段媒体字节存到资料库 media/<kind>/ 下（save_media）。
// 录音/手写/图片导入各自有专用服务（写库+附件事务）；这里是底层入口，
// 供桌面端通用保存路径（如粘贴截图）复用。
func (s *PreviewService) SaveMediaCapture(ctx context.Context, generation int, kind, mime, dataB64 string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	data, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil {
		return "", errors.New("媒体数据无效，无法解码")
	}
	return media.Save(filepath.Dir(s.path), kind, mime, data)
}

// ReadMediaBytes 读回一段媒体（read_media）：返回 base64，避免 JSON 数组放大。
func (s *PreviewService) ReadMediaBytes(ctx context.Context, generation int, relative string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	data, err := media.Read(filepath.Dir(s.path), relative)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

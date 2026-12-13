package main

import (
	"context"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// ShortcutStatus 是全局快捷键的注册状态（与 Rust ShortcutStatus 同形）。
type ShortcutStatus struct {
	Shortcut   string  `json:"shortcut"`
	Registered bool    `json:"registered"`
	Error      *string `json:"error"`
}

const capsuleAccelerator = "Alt+Space"

// GetShortcutStatus 返回当前快捷键注册状态。
// 快捷键在启动时注册；这里只读状态，不重复注册。
func (s *PreviewService) GetShortcutStatus(ctx context.Context) (ShortcutStatus, error) {
	if s.app == nil {
		return ShortcutStatus{Shortcut: capsuleAccelerator, Registered: false, Error: strPtr("应用尚未启动")}, nil
	}
	if s.app.GlobalShortcut.IsRegistered(capsuleAccelerator) {
		return ShortcutStatus{Shortcut: capsuleAccelerator, Registered: true}, nil
	}
	// 文案不能指向不存在的入口：Go 端没有托盘实现，菜单栏里也没有胶囊项
	// （真实菜单：Apple/KnowFlick/文件/编辑/视图/窗口/帮助，文件下只有 记录/导入文件…/导出备份…）。
	// 唯一可靠的去处是设置页那个「打开闪念胶囊」按钮（前端调用 ToggleCapsule）。
	return ShortcutStatus{Shortcut: capsuleAccelerator, Registered: false, Error: strPtr("快捷键可能被其他应用占用。可在设置 → 快速记录里点「打开闪念胶囊」。")}, nil
}

// HideCapsule 隐藏快捷捕捉窗口（hide_capsule）。
func (s *PreviewService) HideCapsule(ctx context.Context) error {
	if s.app == nil {
		return errors.New("应用尚未启动")
	}
	return application.InvokeSyncWithError(func() error {
		if s.capsuleWindow == nil {
			return errors.New("捕捉窗口尚未创建")
		}
		s.capsuleWindow.Hide()
		return nil
	})
}

// ToggleCapsule 显示或隐藏快捷捕捉窗口（toggle_capsule）。
func (s *PreviewService) ToggleCapsule(ctx context.Context) error {
	return s.toggleCapsule()
}

func (s *PreviewService) toggleCapsule() error {
	if s.app == nil {
		return errors.New("应用尚未启动")
	}
	application.InvokeSync(func() {
		if s.capsuleWindow == nil {
			window := s.app.Window.NewWithOptions(application.WebviewWindowOptions{
				Title: "快速捕捉", Width: 480, Height: 220, URL: "/?window=capsule",
			})
			window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
				event.Cancel()
				window.Hide()
			})
			s.capsuleWindow = window
			// **必须显式 Show**（2026-12-13 实测缺陷）：新窗口创建后不会自己出现，
			// 而这里原来直接 return——于是**用户第一次按 ⌥Space 毫无反应**，
			// 要按第二次才走到下面的 Show 分支。首次使用就失灵，正是最容易被当成
			// 「这个功能坏了」的地方。
			window.Show()
			return
		}
		if s.capsuleWindow.IsVisible() {
			s.capsuleWindow.Hide()
		} else {
			s.capsuleWindow.Show()
		}
	})
	return nil
}

func strPtr(value string) *string { return &value }

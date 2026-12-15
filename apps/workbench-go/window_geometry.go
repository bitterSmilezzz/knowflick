package main

import (
	"encoding/json"
	"log"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"knowflick.local/workbench-go/internal/libfiles"
)

// windowGeometry 是 settings.json 里 "window" 一节的形状。
// 单独存一节而不是一份独立文件：settings.json 已经是「界面偏好」的落点，
// 前端的 storePreferences 以 ...raw 开头整份写回，未知键会被带走，两边不会互相冲掉。
type windowGeometry struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
}

const (
	// 与 main.go 里窗口的 MinWidth / MinHeight 保持一致：恢复时不能比这更小。
	windowMinWidth  = 380
	windowMinHeight = 440
	// 「还算在屏幕上」的最小可见面积。只露几像素的窗口等于找不到，
	// 但要求整窗可见又会在小屏或分屏边缘误判，折中取一个够点得到的尺寸。
	minVisibleWidth  = 120
	minVisibleHeight = 60
)

// resolveWindowBounds 决定这次该把窗口放到哪。抽成纯函数是为了能在没有 GUI 的
// 环境里单测——窗口位置错了用户只会觉得「应用打不开」，很难自查。
//
// 规则：
//  1. 没有保存值、或读不到任何屏幕 → fallback；
//  2. 尺寸夹到 [最小尺寸, 最大屏尺寸]；
//  3. 与任何一块工作区的可见重叠不足 → 在主屏工作区居中（拔掉副屏、改分辨率后必须这样）。
func resolveWindowBounds(saved *windowGeometry, workAreas []application.Rect, primary application.Rect, fallback application.Rect) application.Rect {
	// width/height <= 0 说明这一节还没被真正写过（例如前端默认/启动瞬间写下的全零）：
	// 它不算「保存过几何」，否则会被下面的最小尺寸夹到 380×440 —— 应用每次开机都
	// 只有最窄的单栏（2026-12-15 实测 / 用户「布局还是差一点」）。当作没保存走默认居中。
	if saved == nil || saved.Width <= 0 || saved.Height <= 0 || len(workAreas) == 0 {
		return fallback
	}
	width, height := saved.Width, saved.Height
	maxWidth, maxHeight := 0, 0
	for _, area := range workAreas {
		if area.Width > maxWidth {
			maxWidth = area.Width
		}
		if area.Height > maxHeight {
			maxHeight = area.Height
		}
	}
	if width < windowMinWidth {
		width = windowMinWidth
	}
	if height < windowMinHeight {
		height = windowMinHeight
	}
	if maxWidth > 0 && width > maxWidth {
		width = maxWidth
	}
	if maxHeight > 0 && height > maxHeight {
		height = maxHeight
	}
	candidate := application.Rect{X: saved.X, Y: saved.Y, Width: width, Height: height}
	if visibleEnough(candidate, workAreas) {
		return candidate
	}
	if primary.Width <= 0 || primary.Height <= 0 {
		return fallback
	}
	return application.Rect{
		X:      primary.X + (primary.Width-width)/2,
		Y:      primary.Y + (primary.Height-height)/2,
		Width:  width,
		Height: height,
	}
}

// centeredBounds 把窗口放在主屏工作区正中（P2-2「启动窗口居中」）。
// 没有保存过几何、或保存值已不可用时用它；屏幕信息没就绪时退回原点。
func centeredBounds(primary application.Rect, width, height int) application.Rect {
	if primary.Width <= 0 || primary.Height <= 0 {
		return application.Rect{X: 0, Y: 0, Width: width, Height: height}
	}
	w, h := width, height
	if w > primary.Width {
		w = primary.Width
	}
	if h > primary.Height {
		h = primary.Height
	}
	return application.Rect{
		X:      primary.X + (primary.Width-w)/2,
		Y:      primary.Y + (primary.Height-h)/2,
		Width:  w,
		Height: h,
	}
}

// visibleEnough 判断矩形与任意一块工作区是否有足够大的一块重叠。
func visibleEnough(rect application.Rect, workAreas []application.Rect) bool {
	for _, area := range workAreas {
		overlapWidth := min(rect.X+rect.Width, area.X+area.Width) - max(rect.X, area.X)
		overlapHeight := min(rect.Y+rect.Height, area.Y+area.Height) - max(rect.Y, area.Y)
		if overlapWidth >= minVisibleWidth && overlapHeight >= minVisibleHeight {
			return true
		}
	}
	return false
}

// loadWindowGeometry 读 settings.json 的 window 一节。
// 文件缺失、坏掉、没有这一节都返回 nil——窗口按默认位置打开，不因为设置坏了就打不开。
func loadWindowGeometry(dir string) *windowGeometry {
	if dir == "" {
		return nil
	}
	text, err := libfiles.ReadOptional(filepath.Join(dir, "settings.json"))
	if err != nil || text == nil {
		return nil
	}
	var file struct {
		Window *windowGeometry `json:"window"`
	}
	if err := json.Unmarshal([]byte(*text), &file); err != nil || file.Window == nil {
		return nil
	}
	return file.Window
}

// saveWindowGeometry 只替换 settings.json 的 window 一节，其余键原样保留。
//
// **已知竞态（2026-12-14 独立审查发现，未修）**：这里是「读整份 → 改 window 节 →
// 整份写回」，而 SettingsService.SaveSettings 是「把渲染进程传来的整份文本写下去」。
// 两个写入者都做整份覆盖、互不相认，且这条路径**不持 PreviewService.mu**
// （本函数只有 dir，拿不到那把锁）。典型序列：用户拖动窗口（进入 600ms 防抖）→
// 立刻在设置页改主题并保存 → 防抖触发，把**拖动前读到的旧 settings** + 新 window 节
// 写回去，用户刚保存的主题被静默回滚。
//
// 彻底修需要把锁或一个 UpdateSettingsSection 回调注入进来，是服务层改动；
// 或者把窗口状态拆到独立的 window_state.json 与 settings.json 分离。
// 两者都要单独验证，不在发布前夜做。
//
// 文件存在却解析不出来时**放弃写入**：这时候整份重写会把主题、同步地址之类
// 用户设置一起抹掉，远比「窗口位置没记住」严重。
func saveWindowGeometry(dir string, geometry windowGeometry) error {
	if dir == "" {
		return nil
	}
	sections := map[string]json.RawMessage{}
	if text, err := libfiles.ReadOptional(filepath.Join(dir, "settings.json")); err != nil {
		return err
	} else if text != nil {
		if err := json.Unmarshal([]byte(*text), &sections); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(geometry)
	if err != nil {
		return err
	}
	sections["window"] = encoded
	data, err := json.Marshal(sections)
	if err != nil {
		return err
	}
	return libfiles.SaveSettings(dir, string(data)+"\n")
}

// attachWindowGeometry 在窗口创建后恢复上次的位置与尺寸，并在移动/缩放后保存。
// 返回一个「立刻保存」的回调，供退出时兜底调用（防抖计时器可能还没触发）。
//
// 为什么恢复要做两遍：macOS 的屏幕信息在 ApplicationDidFinishLaunching 才缓存，
// 窗口创建时 GetAll() 往往是空的，只有第二遍才真的知道屏幕边界。
func attachWindowGeometry(app *application.App, window application.Window, dir string) func() {
	saved := loadWindowGeometry(dir)

	var (
		restoreMu sync.Mutex
		restored  bool // 只恢复一次：之后用户自己挪的窗口不能被再次覆盖
	)
	// apply 只做一件事：把算好的矩形落到窗口上。判断「要不要恢复」在上面，
	// 副作用集中在这里，两个触发点（启动、屏幕变化）才不会各写一套规则。
	maximised := saved != nil && saved.Maximised // 快照：apply 可能在别的 goroutine 里跑
	apply := func(bounds application.Rect) {
		restoreMu.Lock()
		defer restoreMu.Unlock()
		window.SetBounds(bounds)
		if maximised {
			window.Maximise()
		}
		restored = true
	}
	screensReady := func() ([]application.Rect, application.Rect) {
		workAreas := make([]application.Rect, 0, 4)
		for _, screen := range app.Screen.GetAll() {
			workAreas = append(workAreas, screen.WorkArea)
		}
		primary := application.Rect{}
		if screen := app.Screen.GetPrimary(); screen != nil {
			primary = screen.WorkArea
		}
		return workAreas, primary
	}
	// restoreNow 返回「这次真的恢复了吗」。屏幕信息没就绪时不能瞎设：
	// 实测这时 SetBounds 也落不到窗口上，窗口会停在系统给的位置。
	restoreNow := func() bool {
		restoreMu.Lock()
		done := restored
		restoreMu.Unlock()
		if done {
			return true
		}
		workAreas, primary := screensReady()
		if len(workAreas) == 0 {
			return false
		}
		if saved == nil {
			// 新装（没有保存过几何）居中启动，而不是贴在屏幕左上角。
			apply(centeredBounds(primary, 1080, 720))
			return true
		}
		fallback := centeredBounds(primary, 1080, 720)
		apply(resolveWindowBounds(saved, workAreas, primary, fallback))
		return true
	}
	// 屏幕缓存由 Wails 在 didFinishLaunching 里建；我们注册的监听排在它之后才跑，
	// 但仍可能撞上「还没建好」。所以失败就短轮询重试，最多约 4 秒。
	var retryState sync.Mutex
	retrying := false
	retry := func() {
		retryState.Lock()
		if retrying {
			retryState.Unlock()
			return
		}
		retrying = true
		retryState.Unlock()
		go func() {
			defer func() {
				retryState.Lock()
				retrying = false
				retryState.Unlock()
			}()
			defer guardBackground("窗口几何恢复")
			for attempt := 0; attempt < 40; attempt++ {
				time.Sleep(100 * time.Millisecond)
				if restoreNow() {
					return
				}
			}
			log.Printf("窗口位置恢复放弃：屏幕信息一直没有就绪（保留系统位置）")
		}()
	}
	if !restoreNow() {
		retry()
	}
	app.Event.OnApplicationEvent(events.Mac.ApplicationDidFinishLaunching, func(*application.ApplicationEvent) {
		if !restoreNow() {
			retry()
		}
	})

	var (
		mu       sync.Mutex
		debounce *time.Timer
	)
	save := func() {
		bounds := window.Bounds()
		if bounds.Width <= 0 || bounds.Height <= 0 {
			// 窗口还没拿到真实尺寸就退出了：别把 0 写进 settings（会把下次启动变成最小窗）。
			return
		}
		geometry := windowGeometry{
			X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height,
			Maximised: window.IsMaximised(),
		}
		if geometry.Maximised {
			// 最大化时 Bounds() 给的是屏幕尺寸；直接存会把「普通尺寸」也变成整屏。
			// 保留上次的普通几何，只把 maximised 标为真。
			if previous := loadWindowGeometry(dir); previous != nil {
				geometry.X, geometry.Y = previous.X, previous.Y
				geometry.Width, geometry.Height = previous.Width, previous.Height
			}
		}
		if err := saveWindowGeometry(dir, geometry); err != nil {
			log.Printf("保存窗口位置失败：%v", err)
		}
	}
	queue := func() {
		mu.Lock()
		defer mu.Unlock()
		if debounce != nil {
			debounce.Stop()
		}
		debounce = time.AfterFunc(600*time.Millisecond, save)
	}
	window.OnWindowEvent(events.Common.WindowDidMove, func(*application.WindowEvent) { queue() })
	window.OnWindowEvent(events.Common.WindowDidResize, func(*application.WindowEvent) { queue() })
	return save
}

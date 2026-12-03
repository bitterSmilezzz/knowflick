package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"knowflick.local/workbench-go/internal/cli"
	"knowflick.local/workbench-go/internal/dataroot"
	"knowflick.local/workbench-go/internal/library"
)

//go:embed all:assets
var assets embed.FS

func main() {
	// CLI 只读入口（P3-6）必须在 GUI 之前拦截：它不启窗口、不写库，
	// 而且很多自动化验证需要一条「打开真实库→出 JSON→退出」的通道。
	// 用法：knowflick notes -library <db>
	// 日志文件（P2-1）：CLI 只读入口也要有日志，所以放在拦截之前。
	// 打不开就继续跑——日志写不了不该让应用起不来。
	closeLog, err := setupLogging(logDir(), time.Now())
	if err != nil {
		log.Printf("日志文件不可用，只写 stderr：%v", err)
	}
	defer closeLog()
	if len(os.Args) > 1 && cli.IsCommand(os.Args[1]) {
		if err := cli.Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	path := flag.String("library", "", "open a KnowFlick SQLite library in read-only mode")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "KnowFlick 学习工作台\n\n启动界面：\n  knowflick [-library <db>]\n\n%s\n", cli.Help())
		flag.PrintDefaults()
	}
	flag.Parse()
	// 首次启动与 Rust 时代同语义：默认库在 <data_root>/store/knowflick.db。
	// 真正的建库动作放到单实例锁之后（见 application.New 之后），
	// 否则两个实例同时首启会各自建一次库。Rust 移除后 Go 是唯一建库方（ADR-0042）。
	initialPath := *path
	defaultLibrary := initialPath == ""
	if defaultLibrary {
		initialPath = filepath.Join(dataroot.Dir(), "store", "knowflick.db")
	}
	frontend, err := fs.Sub(assets, "assets/dist")
	if err != nil {
		log.Fatal(err)
	}
	if _, err := fs.Stat(frontend, "index.html"); err != nil {
		log.Fatal("请先运行 tools/build_workbench_go.sh")
	}
	// 只有本应用的默认库在首启时直接可写；-library 指定的外部库保持只读（ADR-0009）。
	notificationService := notifications.New()
	service := &PreviewService{initialPath: initialPath, initialWritable: defaultLibrary, notifier: notificationService}
	// 邮箱服务单独一个：它要写库，只读预览时自己会拒绝。
	mailService := &MailService{preview: service}
	// 订阅服务单独一个：列表只要求库已打开，写操作自己检查可写。
	subscriptionService := &SubscriptionService{preview: service}
	// GUI 单实例交给 Wails 内置实现：锁在 application.New 里取，第二个实例
	// 通知第一个实例后直接退出，不会走到下面的建库。CLI 只读入口在上面已返回，
	// 不参与这把锁，可以和 GUI 并存。
	// window 在 New 之后才创建，回调里先判空（第二个实例只可能在窗口出现后到来）。
	var window application.Window
	// 退出时兜底保存窗口几何：移动/缩放的防抖计时器可能还没触发。
	var flushWindowGeometry func()
	app := application.New(application.Options{
		Name: "KnowFlick",
		Services: []application.Service{
			application.NewService(service),
			application.NewService(mailService),
			application.NewService(subscriptionService),
			application.NewService(&optionalNotificationService{service: notificationService}),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.knowflick.workbench",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window == nil {
					return
				}
				// 与 Wails 官方示例一致：还原最小化并前置已有窗口。
				window.Restore()
				window.Focus()
				log.Printf("第二个实例已启动，已请求前置已有窗口")
			},
		},
		Assets: application.AssetOptions{Handler: application.BundledAssetFileServer(frontend)},
		Mac:    application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		OnShutdown: func() {
			if flushWindowGeometry != nil {
				flushWindowGeometry()
			}
			if err := service.ServiceShutdown(); err != nil {
				log.Printf("关闭资料库失败：%v", err)
			}
			mailService.StopMailAutoSync()
		},
	})
	// 建库在单实例锁之后：两个实例同时首启时，只有拿到锁的那个会走到这里。
	if defaultLibrary {
		if _, err := os.Stat(initialPath); errors.Is(err, os.ErrNotExist) {
			created, err := library.Create(context.Background(), initialPath)
			if err != nil {
				log.Fatalf("首次启动创建资料库失败：%v", err)
			}
			if err := created.Close(); err != nil {
				log.Printf("创建资料库后关闭失败：%v", err)
			}
			log.Printf("已创建资料库：%s", initialPath)
		}
	}
	// 崩溃取证：启动时做一次 quick_check，把结果写进按天日志。
	// 不阻塞启动——能打开就该让用户进去导出备份。
	if err := CheckLibraryIntegrity(initialPath); err != nil {
		log.Printf("资料库完整性检查提示：%v", err)
	}
	service.onMailChanged = func(generation int) {
		_ = app.Event.Emit("knowflick:library-changed", generation)
	}
	// 自动同步按账号间隔在后台检查；库未打开时为空转，不报错。
	mailService.StartBackgroundSync()

	service.app = app
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "KnowFlick", Width: 1080, Height: 720, MinWidth: 380, MinHeight: 440, URL: "/",
		// macOS 拖文件进窗口：原生层要显式开启，否则 WebView 收不到路径。
		// 共享前端有 data-file-drop-target 标记与导入流程，打开后拖 .md/.kfbackup 即可用。
		EnableFileDrop: true,
	})
	service.window = window
	notificationService.OnNotificationResponse(func(result notifications.NotificationResult) {
		if result.Error != nil {
			log.Printf("读取原生通知响应失败：%v", result.Error)
			return
		}
		if shouldOpenReviewNotification(result.Response) {
			app.Event.Emit(notificationEvent, notificationReviewAction)
		}
	})
	// 窗口位置与尺寸记忆（P0-3）：存在资料库目录的 settings.json 里，不进库。
	flushWindowGeometry = attachWindowGeometry(app, window, filepath.Dir(initialPath))
	// macOS 应用菜单栏：中文菜单 + KnowFlick 自己的命令。菜单点击通过
	// knowflick:menu 事件驱动前端，不在 Go 里复刻业务逻辑。
	if menu := buildMacMenu(app, func(action string) {
		app.Event.Emit(menuEvent, action)
	}); menu != nil {
		app.Menu.Set(menu)
	}
	// 原生拖放：macOS 给的是文件路径，这里读出内容后转给前端，
	// 让它走与「导入文件」完全相同的流程。
	service.window.RegisterHook(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		files := event.Context().DroppedFiles()
		if len(files) == 0 {
			return
		}
		dropped := service.collectDroppedFiles(files)
		if len(dropped) == 0 {
			return
		}
		app.Event.Emit(droppedFilesEvent, dropped)
	})
	// 与旧桌面端使用同一快捷键，避免占用输入法的 Control+Space。
	if err := app.GlobalShortcut.Register(capsuleAccelerator, func() {
		if err := service.toggleCapsule(); err != nil {
			log.Printf("无法切换捕捉窗口：%v", err)
		}
	}); err != nil {
		log.Printf("全局快捷键未注册：%v（可从设置打开捕捉窗口）", err)
	}
	// 崩溃取证：顶层兜底。app.Run 内部已经跑在 Wails 自己的 goroutine 里，
	// 这里能抓到的是 Run 启动/收尾阶段穿透出来的 panic——抓到就写日志，
	// 让用户带着这份日志报障，而不是只看到「应用闪退」。
	func() {
		defer guardBackground("应用主循环")
		if err := app.Run(); err != nil {
			log.Fatal(err)
		}
	}()
}

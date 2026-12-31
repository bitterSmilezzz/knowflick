package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// 主窗口的选项集中在 buildMainWindowOptions。
//
// **为什么要抽出来**（2026-12-11）：这些字段里有一条是「一行配置决定一条功能」——
// `EnableFileDrop`。macOS 上原生层不显式开启，WebView 就收不到拖进来的路径，
// 前端那条 `knowflick:dropped-files` 链路**静默失效**：不报错、不写日志、
// 用户拖了没反应。它此前内联在 main 里、零测试覆盖，误删或改成 false 都不会被发现。
//
// 抽成纯函数后可以被断言，同时窗口尺寸也不再散落在两处。
func buildMainWindowOptions() application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title: "KnowFlick", Width: 1080, Height: 720, MinWidth: 380, MinHeight: 440, URL: "/",
		// macOS 拖文件进窗口：原生层要显式开启，否则 WebView 收不到路径。
		// 共享前端有 data-file-drop-target 标记与导入流程，打开后拖 .md/.kfbackup 即可用。
		EnableFileDrop: true,
		// macOS 一体式标题栏：消除原生白条 + Web 顶栏的双重堆叠，红黄绿灯内嵌至 44px 顶栏左侧。
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 44,
		},
	}
}
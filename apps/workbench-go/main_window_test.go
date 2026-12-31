package main

import "testing"

// 主窗口选项里有几条是「漏了就静默失效」的，必须被断言：
//
//	· EnableFileDrop=false → macOS 不给 WebView 拖放路径，前端 dropped-files 永不触发；
//	· 缺 URL 或标题 → 窗口起来但打不开工作台。
//
// 这类退化不会有报错、不会有日志，只能靠测试盯住。
func TestMainWindowOptionsKeepFileDropEnabled(t *testing.T) {
	opts := buildMainWindowOptions()
	if !opts.EnableFileDrop {
		t.Fatal("EnableFileDrop 被关掉了：macOS 上将收不到拖进来的文件，" +
			"前端 knowflick:dropped-files 链路会静默失效（不报错、不写日志）")
	}
	if opts.Title == "" || opts.URL == "" {
		t.Fatalf("窗口标题或 URL 为空：%q / %q", opts.Title, opts.URL)
	}
	if opts.Width <= 0 || opts.Height <= 0 || opts.MinWidth <= 0 || opts.MinHeight <= 0 {
		t.Fatalf("窗口尺寸非法：%d×%d min %d×%d", opts.Width, opts.Height, opts.MinWidth, opts.MinHeight)
	}
	if opts.MinWidth > opts.Width || opts.MinHeight > opts.Height {
		t.Fatalf("最小尺寸大于初始尺寸：min %d×%d > %d×%d",
			opts.MinWidth, opts.MinHeight, opts.Width, opts.Height)
	}
	if !opts.Mac.TitleBar.FullSizeContent || !opts.Mac.TitleBar.HideTitle || opts.Mac.InvisibleTitleBarHeight <= 0 {
		t.Fatalf("macOS 一体式标题栏未正确开启：%+v", opts.Mac)
	}
}

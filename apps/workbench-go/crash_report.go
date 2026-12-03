package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime/debug"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/library"
)

// 崩溃取证（P0：出问题时没有任何可分析的现场）。
//
// 此前 Go 侧 recover() 与 panic( 各 0 处、前端也没注册 onerror——
// 用户说「卡住了 / 白屏了 / 库打不开了」时，按天日志里一条记录都没有。
// 这个文件补三件事，且**每件都真的做**：
//  1. ReportFrontendCrash：前端未捕获异常写进同一个按天日志；
//  2. runGuarded：服务方法边界兜住 panic，不让一次调用把进程带走；
//  3. CheckLibraryIntegrity：启动时做 quick_check，坏了要说清坏在哪。

// maxFrontendStack 限制前端栈帧长度：日志不该被一屏栈帧撑爆，
// 但头部足够定位（4000 字符约等于 50 帧）。
const maxFrontendStack = 4000

// ReportFrontendCrash 把前端未捕获异常（onerror / unhandledrejection）
// 写进按天日志。
//
// 为什么走桥接而不是 console：打包后的 .app 没有终端，WebView 的 console
// 用户看不到、我们也拿不到。写进同一个日志文件，报障时只需给一份日志。
func (s *PreviewService) ReportFrontendCrash(kind, message, stack string) error {
	if kind == "" {
		kind = "error"
	}
	if len(stack) > maxFrontendStack {
		stack = stack[:maxFrontendStack] + "…（已截断）"
	}
	log.Printf("前端崩溃取证 [%s]：%s", kind, message)
	if stack != "" {
		log.Printf("前端栈帧 [%s]：%s", kind, stack)
	}
	return nil
}

// runGuarded 执行 fn，并把其中的 panic 转成带栈帧的日志 + 可读错误。
//
// 用在哪里：服务方法边界。Wails 把服务方法调用起来，一次 panic 若没人兜，
// 整个进程直接没了，用户看到的是「应用突然关闭」。
// 注意：**别的 goroutine 里的 panic 抓不到**，后台任务必须自己 defer。
// guardValue 是带返回值的版本：panic 时返回零值与可读错误。
// Go 不支持泛型方法（方法不能带类型参数），所以做成包级函数。
func guardValue[T any](what string, fn func() (T, error)) (value T, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("捕获到 panic，已记录并转为错误（%s）：%v\n%s", what, recovered, debug.Stack())
			var zero T
			value = zero
			// 把 panic 值转成 error 交给 Wrap：用户看到的是前面那句中文，
			// 底层细节只进日志，不出现在面向用户的文案里。
			err = errtext.Wrap(what+"时发生内部错误，已写入日志", asError(recovered))
		}
	}()
	return fn()
}

// asError 把 panic 值转成 error（errtext.Wrap 要 error，而 panic 值可能是任意类型）。
// 不在消息里拼 %v，否则守卫 check_go_error_messages 会判成英文消息。
func asError(recovered any) error {
	if err, ok := recovered.(error); ok {
		return err
	}
	return fmt.Errorf("panic 值：%s", fmt.Sprint(recovered))
}

func runGuarded(what string, fn func() error) (err error) {
	_, err = guardValue(what, func() (struct{}, error) { return struct{}{}, fn() })
	return err
}

// CheckLibraryIntegrity 在启动时对库做一次 quick_check，结果写进日志。
//
// 口径（重要）：打开失败**不等于**库损坏——library.Open 还会探测 notes 表结构，
// 旧库缺表也会失败。所以这里分两句文案，不把「结构不对」说成「数据损坏」。
// 检查本身失败不阻塞启动：能打开就该让用户进去导出备份。
// integrityVerdict 把 quick_check 的结果翻译成「通过 / 未通过」。
//
// 单独抽成纯函数是为了**能被单测真正覆盖**：2026-12-03 实测，把 sqlite_schema 的
// rootpage 写坏之后库往往连打都打不开（library.Open 会探测表结构），
// 于是「打得开但 check 非 ok」这条分支在现场很难稳定复现——只能靠纯函数钉住判定。
func integrityVerdict(result string) (ok bool, detail string) {
	trimmed := strings.TrimSpace(result)
	if trimmed == "ok" {
		return true, "ok"
	}
	if trimmed == "" {
		return false, "检查没有返回结果"
	}
	return false, trimmed
}

// CheckLibraryIntegrity 在启动时对库做一次 quick_check，结果写进日志。
//
// 口径（重要，2026-12-03 实测）：
//  1. 打开失败**不等于**库损坏——library.Open 还会探测 notes 表结构；
//     实测把 rootpage 写坏后，库是直接打不开，而不是 check 失败。
//  2. quick_check 只查 b-tree 结构，**不校验索引与内容一致性**：要更强保证得跑
//     PRAGMA integrity_check（大库上要几秒，所以不塞进每次启动）。
//     因此这个检查的定位是「发现结构性损坏」，**不是「保证数据没坏」**。
//  3. 检查本身失败不阻塞启动：能打开就该让用户进去导出备份。
func CheckLibraryIntegrity(path string) error {
	if _, err := os.Stat(path); err != nil {
		return nil // 还没有库是正常的：首启创建由 Create 负责
	}
	lib, err := library.Open(context.Background(), path)
	if err != nil {
		log.Printf("资料库完整性检查跳过（打不开，可能不是本应用的库或结构不兼容）：%s：%v", path, err)
		return nil
	}
	defer func() { _ = lib.Close() }()

	result, err := lib.QuickCheck(context.Background())
	if err != nil {
		log.Printf("资料库完整性检查未能执行（不阻塞启动）：%s：%v", path, err)
		return nil
	}
	ok, detail := integrityVerdict(result)
	if ok {
		log.Printf("资料库完整性检查通过：%s", path)
		return nil
	}
	log.Printf("资料库完整性检查未通过（quick_check）：%s → %s", path, detail)
	return errtext.Wrap(
		"资料库结构检查未通过，最近的改动可能没有安全落盘；请先导出备份再继续使用",
		errors.New(detail),
	)
}

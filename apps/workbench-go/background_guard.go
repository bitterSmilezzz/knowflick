package main

import (
	"log"
	"runtime/debug"
)

// guardBackground 给后台 goroutine 装上 panic 兜底。
//
// 为什么必须单独做：调用方的 recover **抓不到别的 goroutine 的 panic**。
// 邮件自动同步、日程循环、ASR 下载、窗口几何重试都在自己的 goroutine 里跑，
// 其中任何一个 panic，默认行为是打一份 stderr 然后整个进程退出——
// 而打包后的 .app 没有终端，那份 stderr 用户看不到、我们也拿不到。
// 这里统一写进按天日志，并让**该 goroutine 结束**而不是带走整个应用。
func guardBackground(what string) {
	if recovered := recover(); recovered != nil {
		log.Printf("后台任务 panic（%s）：%v\n%s", what, recovered, debug.Stack())
	}
}

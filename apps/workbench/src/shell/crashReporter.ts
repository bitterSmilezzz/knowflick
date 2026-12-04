/** 崩溃取证：把未捕获异常写进后端的按天日志。
 *
 * 为什么：打包后的 .app 没有终端，WebView 的 console 用户看不到、我们也拿不到。
 * 用户报「白屏了」时，日志文件里至少有一条带栈帧的记录。
 *
 * 两条硬约束：
 * 1. 只在桌面壳里启用（inShell）。浏览器体验没有后端，注册了只会产生未捕获 rejection，
 *    19 套浏览器冒烟也会跟着红。
 * 2. 处理器自身出错必须吞掉——上报失败的递归进 onerror 会变成死循环。
 */
import { invoke } from "./bridge/invoke";
import { inShell } from "./platform";

const MAX_STACK = 2000;

function report(kind: string, message: string, stack: string): void {
  try {
    void invoke("report_frontend_crash", {
      kind,
      message: message.slice(0, 500),
      stack: stack.slice(0, MAX_STACK),
    }).catch(() => {
      // 上报失败就是失败：绝不再抛，否则会绕回 onerror。
    });
  } catch {
    // 同上：吞掉一切同步异常。
  }
}

/** 幂等安装：重复调用不会重复注册（StrictMode 会跑两次 effect）。 */
let installed = false;

export function installFrontendCrashReporter(): void {
  if (installed || typeof window === "undefined" || !inShell()) return;
  installed = true;
  window.addEventListener("error", (event) => {
    const err = event.error as Error | undefined;
    report("error", err?.message ?? event.message ?? "未知脚本错误", err?.stack ?? "");
  });
  window.addEventListener("unhandledrejection", (event) => {
    const reason = event.reason as { message?: string; stack?: string } | undefined;
    const text = typeof event.reason === "string" ? event.reason : (reason?.message ?? "未处理的 Promise 拒绝");
    report("unhandledrejection", text, reason?.stack ?? "");
  });
}

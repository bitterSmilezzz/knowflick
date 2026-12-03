/** 系统通知：桌面走 Go 的原生通知中心；浏览器使用 Web Notification。 */
import { call, isDesktopShell } from "./wails";

export async function isPermissionGranted(): Promise<boolean> {
  if (isDesktopShell()) {
    return call<boolean>("main.PreviewService.CheckSystemNotificationPermission");
  }
  return typeof Notification !== "undefined" && Notification.permission === "granted";
}

export async function requestPermission(): Promise<"granted" | "denied" | "default"> {
  if (isDesktopShell()) {
    return (await call<boolean>("main.PreviewService.RequestSystemNotificationPermission")) ? "granted" : "denied";
  }
  if (typeof Notification === "undefined") return "denied";
  return Notification.requestPermission();
}

export async function sendNotification(options?: { title?: string; body?: string }): Promise<void> {
  const title = options?.title ?? "KnowFlick";
  const body = options?.body ?? "该回顾一下了";
  if (isDesktopShell()) {
    // 原生失败就交给调用方显示错误；不能再发一条浏览器通知冒充成功。
    await call("main.PreviewService.SendSystemNotification", title, body);
    return;
  }
  if (typeof Notification === "undefined" || Notification.permission !== "granted") return;
  const notification = new Notification(title, { body });
  notification.onclick = () => {
    window.focus();
    window.dispatchEvent(new CustomEvent("knowflick:notification-action", { detail: "review" }));
    notification.close();
  };
}

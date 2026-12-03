import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { call, isDesktopShell } from "./wails";
import { isPermissionGranted, requestPermission, sendNotification } from "./notifications";

vi.mock("./wails", () => ({ call: vi.fn(), isDesktopShell: vi.fn() }));

beforeEach(() => vi.resetAllMocks());
afterEach(() => vi.unstubAllGlobals());

describe("系统通知桥接", () => {
  it("桌面权限状态来自原生通知中心，不假装已授权", async () => {
    vi.mocked(isDesktopShell).mockReturnValue(true);
    vi.mocked(call).mockResolvedValue(false);
    expect(await isPermissionGranted()).toBe(false);
    expect(call).toHaveBeenCalledWith("main.PreviewService.CheckSystemNotificationPermission");
  });

  it("桌面请求权限按原生结果返回", async () => {
    vi.mocked(isDesktopShell).mockReturnValue(true);
    vi.mocked(call).mockResolvedValueOnce(false).mockResolvedValueOnce(true);
    expect(await requestPermission()).toBe("denied");
    expect(await requestPermission()).toBe("granted");
    expect(call).toHaveBeenNthCalledWith(1, "main.PreviewService.RequestSystemNotificationPermission");
    expect(call).toHaveBeenNthCalledWith(2, "main.PreviewService.RequestSystemNotificationPermission");
  });

  it("浏览器权限状态读取 Notification.permission", async () => {
    vi.mocked(isDesktopShell).mockReturnValue(false);
    vi.stubGlobal("Notification", class { static permission = "denied"; });
    expect(await isPermissionGranted()).toBe(false);
  });

  it("浏览器请求权限使用 Web Notification API", async () => {
    vi.mocked(isDesktopShell).mockReturnValue(false);
    const request = vi.fn().mockResolvedValue("granted");
    vi.stubGlobal("Notification", class { static permission = "default"; static requestPermission = request; });
    expect(await requestPermission()).toBe("granted");
    expect(request).toHaveBeenCalledTimes(1);
  });

  it("桌面发送失败不降级成浏览器通知", async () => {
    vi.mocked(isDesktopShell).mockReturnValue(true);
    vi.mocked(call).mockRejectedValue(new Error("native failed"));
    const browserNotification = vi.fn();
    vi.stubGlobal("Notification", class { static permission = "granted"; constructor(...args: unknown[]) { browserNotification(...args); } });
    await expect(sendNotification({ title: "标题", body: "正文" })).rejects.toThrow("native failed");
    expect(browserNotification).not.toHaveBeenCalled();
  });

  it("浏览器通知点击后发出复盘跳转事件", async () => {
    vi.mocked(isDesktopShell).mockReturnValue(false);
    const target = Object.assign(new EventTarget(), { focus: vi.fn() });
    vi.stubGlobal("window", target);
    const opened = vi.fn();
    target.addEventListener("knowflick:notification-action", opened);
    let instance: { onclick: ((event: Event) => void) | null; close: () => void } | undefined;
    vi.stubGlobal("Notification", class {
      static permission = "granted";
      onclick: ((event: Event) => void) | null = null;
      close = vi.fn();
      constructor(_title: string, _options: NotificationOptions) { instance = this; }
    });
    await sendNotification({ title: "回顾提醒", body: "打开复盘" });
    expect(instance).toBeDefined();
    instance?.onclick?.(new Event("click"));
    expect(opened).toHaveBeenCalledTimes(1);
    expect((opened.mock.calls[0][0] as CustomEvent).detail).toBe("review");
    expect(instance?.close).toHaveBeenCalledTimes(1);
  });
});

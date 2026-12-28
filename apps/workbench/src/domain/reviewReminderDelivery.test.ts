import { describe, expect, it } from "vitest";
import { shouldDeliverSystemReviewNotification } from "./reviewReminder";
import type { ReviewSchedule } from "./reviewReminder";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

/**
 * 通知投递的完整前置判定。
 *
 * 为什么要这组用例：这四条此前写在 Workspace 的 effect 里、**零测试覆盖**，
 * 而验收单第 1 项「切到后台才会弹」正依赖它们。抽出来后每一条都能单独钉住。
 */

const enabled: ReviewSchedule = {
  frequency: "daily",
  paused: false,
  systemNotificationsEnabled: true,
  quietHours: { start: 22, end: 8 },
  lastRemindedAt: 0,
  lastNotificationAt: 0,
} as unknown as ReviewSchedule;

/**
 * 用**本地日历**构造时间戳，不用固定毫秒数：固定时间戳换到 Asia/Shanghai 正好是早上 6 点，
 * 落在 quietHours 22→8 里，会把「四条都满足」那条用例误判成被安静时段拦下。
 * 本地日历构造对任何时区都落在同一个钟点，用例才不会随机器时区漂。
 */
const noonLocal = (): number => new Date(2023, 10, 14, 12, 0, 0, 0).getTime();
const lateNightLocal = (): number => new Date(2023, 10, 14, 23, 0, 0, 0).getTime();

const base = { inShell: true, documentVisible: false, reminders: 3, schedule: enabled, now: noonLocal() };

describe("系统通知投递的完整判定", () => {
  it("不在桌面壳时不投递（浏览器模式没有系统横幅）", () => {
    expect(shouldDeliverSystemReviewNotification({ ...base, inShell: false })).toBe(false);
  });

  it("页面可见时不投递（这是「前台不弹」的实际判据）", () => {
    expect(shouldDeliverSystemReviewNotification({ ...base, documentVisible: true })).toBe(false);
  });

  it("没有可处理提醒时不投递（空库不该提醒）", () => {
    expect(shouldDeliverSystemReviewNotification({ ...base, reminders: 0 })).toBe(false);
  });

  it("四条都满足时投递", () => {
    expect(shouldDeliverSystemReviewNotification(base)).toBe(true);
  });

  it("配置侧的否决（频率关 / 暂停 / 未启用）仍然生效", () => {
    for (const patch of [{ frequency: "off" }, { paused: true }, { systemNotificationsEnabled: false }]) {
      expect(shouldDeliverSystemReviewNotification({ ...base, schedule: { ...enabled, ...patch } as ReviewSchedule }))
        .toBe(false);
    }
  });

  it("安静时段内不投递（即便其余四条都满足）", () => {
    expect(shouldDeliverSystemReviewNotification({ ...base, now: lateNightLocal() })).toBe(false);
  });

  it("同一周期内已投递过就不再投递", () => {
    const sent = { ...base, schedule: { ...enabled, lastNotificationAt: base.now - 1000 } as ReviewSchedule };
    expect(shouldDeliverSystemReviewNotification(sent)).toBe(false);
  });
});
/**
 * 静态契约：轮询 effect 里不许再内联环境判定。
 *
 * 抽函数的意义不只是「能测」，还要保证调用点真的走它。此前这三条内联在
 * effect 里，改一条漏一条的回归没人拦得住——所以这里对着真实文件逐条看。
 */
describe("useReviewNotifications 通知轮询走统一判定", () => {
  const hookSource = readFileSync(
    // __dirname 是 apps/workbench/src/domain，上四层到仓库根。
    resolve(__dirname, "../../../../apps/workbench/src/ui/workspace/useReviewNotifications.ts"),
    "utf8",
  );
  const effect = (() => {
    const start = hookSource.indexOf("useEffect(() => {\n    let active = true;\n    const isDocumentVisible");
    const end = hookSource.indexOf("}, [inShell]);", start);
    return hookSource.slice(start, end);
  })();

  it("找不到轮询 effect 时直接失败（避免空切片假通过）", () => {
    expect(effect.length).toBeGreaterThan(500);
    expect(effect).toContain("setInterval");
  });

  it("两处投递判定都走 shouldDeliverSystemReviewNotification", () => {
    const calls = effect.match(/shouldDeliverSystemReviewNotification\(/g) ?? [];
    expect(calls).toHaveLength(2);
  });

  it("不再内联「可见就返回」与「不在壳就返回」", () => {
    // 内联短路的原样文本（早期实现），用纯字符串比对，不用正则——正则里的
    // 括号与竖线转义极易写错，一写错整个套件连 transform 都过不去。
    // 只钉「壳」这一段短路：单独的 `isDocumentVisible() return;` 在 await 之后
    // 还有三处**合法**的复查（拿到权限、写完闩锁后都要再看一次），不能一刀切。
    expect(effect).not.toContain("|| !inShell()) return;");
    expect(effect).not.toContain("isDocumentVisible() || !inShell()");
    expect(effect).toContain("documentVisible: isDocumentVisible()");
    expect(effect).toContain("inShell: inShell()");
    expect(effect).toContain("reminders: initial.reminders.length");
  });
});

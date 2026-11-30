import { describe, expect, it } from "vitest";
import { defaultReviewSchedule, type ReviewSchedule } from "./reviewReminder";
import { dueVerificationReminder, type DueItem } from "./verificationReminder";

const items: DueItem[] = [
  { targetKind: "note", targetId: "n1", dueAt: 1000, state: "verified" },
  { targetKind: "note", targetId: "n2", dueAt: 2000, state: "pending" },
];

// 固定一个「不在安静时段」的时刻：本地时间 12 点。
const noon = new Date(2026, 10, 30, 12, 0, 0).getTime();
// 固定一个「在安静时段」的时刻：默认安静时段是 22→8，取 23 点。
const night = new Date(2026, 10, 30, 23, 0, 0).getTime();

function scheduleWith(over: Partial<ReviewSchedule>): ReviewSchedule {
  return { ...defaultReviewSchedule, ...over };
}

describe("到期复核提醒", () => {
  it("没有到期项时不说话", () => {
    const result = dueVerificationReminder([], defaultReviewSchedule, noon);
    expect(result.active).toHaveLength(0);
    expect(result.message).toBe("");
  });

  it("不在安静时段就提示，并说明状态没被改", () => {
    const result = dueVerificationReminder(items, scheduleWith({ quietHours: null }), noon);
    expect(result.active).toHaveLength(2);
    expect(result.message).toContain("2 条");
    // 「改不改由你决定」是这条功能的核心承诺：系统不替用户下判断。
    expect(result.message).toContain("改不改由你决定");
  });

  it.each([
    ["安静时段", scheduleWith({}), night],
    ["退订", scheduleWith({ frequency: "off", quietHours: null }), noon],
    ["暂停", scheduleWith({ paused: true, quietHours: null }), noon],
])("%s 内不弹提醒，但仍如实说明原因", (_label, schedule, now) => {
    const result = dueVerificationReminder(items, schedule, now);
    expect(result.active).toHaveLength(0);
    expect(result.message).not.toBe("");
  });

  it("安静时段说的是「被挡着」而不是「没有到期项」", () => {
    const result = dueVerificationReminder(items, scheduleWith({}), night);
    expect(result.quietCount).toBe(2);
    expect(result.message).toContain("安静时段");
    expect(result.message).not.toContain("没有");
  });
});

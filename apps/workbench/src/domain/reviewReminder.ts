import type { Goal, RawMaterial } from "../shell/store";
import type { Note } from "./note";

/**
 * 主动回顾的提醒策略（R4/D09）。
 *
 * 路线图口径：用户选频率与项目范围，安静时段、暂停和退订；
 * **只提醒可处理事项**，避免把每次收集变成通知。
 *
 * 两条硬约束：
 * - 不产评价：「没有记录」不是失败，提醒里不能说「你落后了」——
 *   只列用户**能动手做**的事（确认达成、复核过期引用、整理收件箱）。
 * - 不打扰：安静时段内不提醒；暂停与退订（频率设为「关闭」）都真的闭嘴。
 *
 * 这份是纯函数：策略判定不依赖宿主，界面只消费结果。
 */

/** 提醒频率。`off` 就是退订。 */
export type ReviewFrequency = "off" | "daily" | "weekly" | "monthly";

export interface ReviewSchedule {
  frequency: ReviewFrequency;
  /** 安静时段（本地小时，闭区间起点含、终点不含）。null = 不设安静时段。 */
  quietHours: { start: number; end: number } | null;
  /** 暂停：临时闭嘴（与退订不同——暂停可以随时回来）。 */
  paused: boolean;
  /** 项目范围：空数组 = 全部项目。 */
  projectScope: string[];
  /** 上次提醒的时间戳（0 = 从未提醒过）。 */
  lastRemindedAt: number;
  /** 是否允许操作系统通知；默认关闭，必须由用户主动开启。 */
  systemNotificationsEnabled: boolean;
  /** 上次系统通知投递尝试时间；不代表用户已完成回顾。 */
  lastNotificationAt: number;
}

export const defaultReviewSchedule: ReviewSchedule = {
  frequency: "weekly",
  quietHours: { start: 22, end: 8 },
  paused: false,
  projectScope: [],
  lastRemindedAt: 0,
  systemNotificationsEnabled: false,
  lastNotificationAt: 0,
};

/** 可处理事项的种类。 */
export type ReminderKind =
  | "goal-achieve" // 有达成证据但还没确认
  | "reference-stale" // 引用过期或失效，需要复核
  | "inbox-backlog" // 收件箱堆积未整理
  | "note-unfiled"; // 笔记没有归入任何知识库

export interface ReviewReminder {
  kind: ReminderKind;
  title: string;
  /** 该做什么——只说动作，不下评价。 */
  action: string;
  /** 指向具体对象（目标 id / 笔记 id / 数量）。 */
  targetId?: string;
  count?: number;
  /**
   * 这条事项归属的项目 id。
   *
   * 没有归属 = 不属于任何项目（收件箱堆积、未归库笔记这类全局事项）。
   * 限定项目范围时它们**不出现**——不能说一条不属于任何项目的事
   * 属于「项目 A 的回顾」。
   */
  projectId?: string;
  /** 一篇笔记可以同时属于多个项目。 */
  projectIds?: readonly string[];
}

/** 把桌面返回的成员关系转为可用于范围筛选的多值索引。 */
export function indexNoteProjects(pairs: ReadonlyArray<readonly [string, string]>): Map<string, string[]> {
  const index = new Map<string, string[]>();
  for (const [noteId, projectId] of pairs) {
    const existing = index.get(noteId);
    if (!existing) index.set(noteId, [projectId]);
    else if (!existing.includes(projectId)) existing.push(projectId);
  }
  return index;
}

/** 判定现在该不该出声。 */
export function shouldRemindNow(schedule: ReviewSchedule, now: number): boolean {
  if (schedule.frequency === "off") return false;
  if (schedule.paused) return false;
  if (inQuietHours(schedule, now)) return false;
  return isDue(schedule, now);
}

/**
 * 系统通知按所选频率限频。通知投递与用户回顾分开计时：未回顾时，
 * 每个频率周期最多投递一次；用户完成回顾后，从回顾时间重新计时。
 */
export function shouldSendSystemReviewNotification(schedule: ReviewSchedule, now: number): boolean {
  if (!schedule.systemNotificationsEnabled || schedule.frequency === "off" || schedule.paused) return false;
  if (inQuietHours(schedule, now)) return false;
  const anchor = Math.max(schedule.lastRemindedAt, schedule.lastNotificationAt);
  return anchor === 0 || now - anchor >= reminderPeriodMs(schedule.frequency);
}

/**
 * 一次系统通知投递的**完整前置判定**（含环境与可见性）。
 *
 * 为什么单独成函数（2026-12-12）：`shouldSendSystemReviewNotification` 只管
 * 「配置允许 + 周期到了」，而调用点还要判「在桌面壳里」「页面不可见」「有可处理提醒」。
 * 那三条此前**写在 Workspace 的 effect 里、零测试覆盖**——而验收单第 1 项恰恰依赖
 * 「窗口不在前台才弹」这条行为。抽出来后整条链可测。
 *
 * `documentVisible` 用的是 `document.visibilityState === "visible"` 的语义，
 * 它与「窗口是否在前台」**不完全等价**：被别的应用遮挡时页面通常仍算可见。
 * 所以验收时若等不到横幅，先试最小化而不是继续点别的应用。
 */
export function shouldDeliverSystemReviewNotification(input: {
  inShell: boolean;
  documentVisible: boolean;
  reminders: number;
  schedule: ReviewSchedule;
  now: number;
}): boolean {
  if (!input.inShell) return false;
  if (input.documentVisible) return false;
  if (input.reminders <= 0) return false;
  return shouldSendSystemReviewNotification(input.schedule, input.now);
}

/** 记录通知投递尝试，不修改 `lastRemindedAt`。 */
export function markSystemReviewNotificationAttempted(schedule: ReviewSchedule, now: number): ReviewSchedule {
  if (!shouldSendSystemReviewNotification(schedule, now)) return schedule;
  return { ...schedule, lastNotificationAt: now };
}

/**
 * 是否「已到期但被安静时段挡着」。
 *
 * 为什么单独判：安静时段内的到期状态如果什么都不显示，用户会以为
 * 「计划没生效」——实际上只是这个时刻不方便出声。把这两种状态分开说，
 * 用户才知道该等还是该改设置。
 */
export function isDueButQuiet(schedule: ReviewSchedule, now: number): boolean {
  if (schedule.frequency === "off" || schedule.paused) return false;
  if (!inQuietHours(schedule, now)) return false;
  return isDue(schedule, now);
}

/**
 * 提醒过一次之后，把计划推进到下一个周期。
 *
 * **为什么要显式推进**：`isDue` 只看 `lastRemindedAt`，不写它就永远是「到期」——
 * 界面每次进复盘页都说「现在可以回顾一次」，但用户回顾过了它也不记得，
 * 于是这句话变成噪音。真正提醒出去的那一刻必须写回时间戳。
 *
 * 安静时段内的提醒**不算已提醒**：那个时刻用户听不到，写回等于吞掉一次周期。
 */
export function markReminded(schedule: ReviewSchedule, now: number): ReviewSchedule {
  if (schedule.frequency === "off" || schedule.paused) return schedule;
  if (inQuietHours(schedule, now)) return schedule;
  return { ...schedule, lastRemindedAt: now };
}

/** 是否落在安静时段（跨午夜也成立：22→8）。 */
export function inQuietHours(schedule: ReviewSchedule, now: number): boolean {
  const q = schedule.quietHours;
  if (!q) return false;
  const hour = new Date(now).getHours();
  if (q.start === q.end) return false;
  if (q.start < q.end) return hour >= q.start && hour < q.end;
  // 跨午夜
  return hour >= q.start || hour < q.end;
}

/** 按频率看「到点了没」：上次提醒距今是否已过一个周期。 */
export function isDue(schedule: ReviewSchedule, now: number): boolean {
  const periodMs = reminderPeriodMs(schedule.frequency);
  if (schedule.lastRemindedAt === 0) return true;
  return now - schedule.lastRemindedAt >= periodMs;
}

function reminderPeriodMs(frequency: ReviewFrequency): number {
  return frequency === "daily"
    ? 24 * 3600 * 1000
    : frequency === "weekly"
      ? 7 * 24 * 3600 * 1000
      : 30 * 24 * 3600 * 1000;
}

/** 下次提醒时间（用于界面显示「下次回顾」）。 */
export function nextReminderAt(schedule: ReviewSchedule, now: number): number | null {
  if (schedule.frequency === "off" || schedule.paused) return null;
  const periodMs =
    schedule.frequency === "daily"
      ? 24 * 3600 * 1000
      : schedule.frequency === "weekly"
        ? 7 * 24 * 3600 * 1000
        : 30 * 24 * 3600 * 1000;
  // 从未提醒或已到期时，下一次机会就是现在；若处在安静时段则等到结束。
  let next = schedule.lastRemindedAt === 0 ? now : Math.max(now, schedule.lastRemindedAt + periodMs);
  const q = schedule.quietHours;
  if (q && inQuietHours(schedule, next)) {
    const end = new Date(next);
    // 跨午夜且当前在起点之后，结束时间属于第二天。用本地日历运算兼容夏令时。
    if (q.start > q.end && end.getHours() >= q.start) end.setDate(end.getDate() + 1);
    end.setHours(q.end, 0, 0, 0);
    next = end.getTime();
  }
  return next;
}

export interface ReminderInput {
  goals: Goal[];
  notes: Array<Pick<Note, "id" | "isDeleted">>;
  /** 已加入知识库的笔记 id；未提供时不推断归属。 */
  filedNoteIds?: ReadonlySet<string>;
  materials: RawMaterial[];
  /** 引用过期/失效的条目（由 noteReference.referenceStatus 判定）。 */
  staleReferences: Array<{ noteId: string; title: string; status: "changed" | "missing" }>;
  /** 项目范围：空 = 全部。存的是**项目 id**。 */
  projectScope?: string[];
  /**
   * 笔记 → 项目归属。限定项目范围时据此判断一条引用/笔记提醒属于哪个项目。
   * 未提供时不推断归属（宁可漏掉也不乱归）。
   */
  noteProject?: ReadonlyMap<string, readonly string[]>;
  /** 已知的活跃项目；缺省表示调用方没有提供项目状态。 */
  activeProjectIds?: ReadonlySet<string>;
  /** 收件箱堆积多少条才算值得提醒（低于这个数不打扰）。 */
  inboxThreshold?: number;
}

/**
 * 算出**可处理事项**。
 *
 * 只列用户能动手做的事；「没有记录」不产生提醒（那不是失败，是没到）。
 */
export function reviewReminders(input: ReminderInput): ReviewReminder[] {
  const out: ReviewReminder[] = [];
  const inboxThreshold = input.inboxThreshold ?? 5;

  // 1. 有达成证据但还没确认的目标 —— 需要用户确认（系统不替他判定）
  for (const goal of input.goals) {
    if (goal.achievedAt !== null || goal.abandonedAt !== null) continue;
    if (goal.scope && input.activeProjectIds && !input.activeProjectIds.has(goal.scope)) continue;
    if (goal.evidenceCount > 0) {
      out.push({
        kind: "goal-achieve",
        title: goal.title,
        action: `已关联 ${goal.evidenceCount} 条证据——确认是否达成，或补充完成条件`,
        targetId: goal.id,
        count: goal.evidenceCount,
        // 目标自己声明的范围就是它的项目归属。
        projectId: goal.scope ?? undefined,
      });
    }
  }

  // 2. 过期 / 失效的引用 —— 需要复核
  for (const ref of input.staleReferences) {
    out.push({
      kind: "reference-stale",
      title: ref.title,
      action: ref.status === "missing" ? "来源已不在库里——这条引用已失效" : "来源内容改过了——这条引用可能已过期",
      targetId: ref.noteId,
      projectIds: input.noteProject?.get(ref.noteId),
    });
  }

  // 3. 收件箱堆积 —— 需要整理（全局事项，不属于任何项目）
  const inbox = input.materials.filter((m) => m.inboxStatus === "inbox").length;
  if (inbox >= inboxThreshold) {
    out.push({
      kind: "inbox-backlog",
      title: `收件箱里有 ${inbox} 条待整理`,
      action: "挑几条转成笔记或知识卡，其余归档",
      count: inbox,
    });
  }

  // 4. 仅依据明确的知识库成员关系判断；笔记本字段不是知识库归属。
  const filedNoteIds = input.filedNoteIds;
  if (filedNoteIds !== undefined) {
    const unfiled = input.notes.filter((n) => !n.isDeleted && !filedNoteIds.has(n.id));
    if (unfiled.length >= 3) {
      out.push({
        kind: "note-unfiled",
        title: `${unfiled.length} 篇笔记还没有归入知识库`,
        action: "可以按需要将笔记加入知识库，方便按范围整理。",
        count: unfiled.length,
      });
    }
  }

  return filterByProjectScope(out, input.projectScope ?? []);
}

/**
 * 按项目范围过滤。
 *
 * 范围里的项目 id 必须与提醒的**项目归属**比对，不是与提醒指向的对象 id 比。
 * 目标提醒的项目归属是 `goal.scope`（目标自己声明的项目）——
 * 早期版本拿目标 id 去比项目 id，两者是不同命名空间，永远匹配不上：
 * 一设范围就把目标提醒全滤掉了，而这不是用户要的。
 */
export function filterByProjectScope(reminders: ReviewReminder[], scope: string[]): ReviewReminder[] {
  if (scope.length === 0) return reminders;
  return reminders.filter((r) => (r.projectId !== undefined && scope.includes(r.projectId)) || r.projectIds?.some((id) => scope.includes(id)));
}

/** 读取设置里的回顾计划（settings.json 的 raw.reviewSchedule）。 */
export function readReviewSchedule(raw: Record<string, unknown>): ReviewSchedule {
  const value = raw?.reviewSchedule;
  if (!value || typeof value !== "object" || Array.isArray(value)) return { ...defaultReviewSchedule };
  const v = value as Record<string, unknown>;
  const freq = v.frequency;
  const frequency: ReviewFrequency =
    freq === "off" || freq === "daily" || freq === "weekly" || freq === "monthly" ? freq : defaultReviewSchedule.frequency;
  const q = v.quietHours;
  const quietHours =
    q === null
      ? null
      : q && typeof q === "object" && !Array.isArray(q)
      ? (() => {
          const qh = q as Record<string, unknown>;
          const start = Number(qh.start);
          const end = Number(qh.end);
          if (!Number.isInteger(start) || !Number.isInteger(end)) return defaultReviewSchedule.quietHours;
          if (start < 0 || start > 23 || end < 0 || end > 23) return defaultReviewSchedule.quietHours;
          return { start, end };
        })()
      : defaultReviewSchedule.quietHours;
  const scope = Array.isArray(v.projectScope) ? v.projectScope.map(String) : [];
  const last = Number(v.lastRemindedAt);
  const lastNotification = Number(v.lastNotificationAt);
  return {
    frequency,
    quietHours,
    paused: v.paused === true,
    projectScope: scope,
    lastRemindedAt: Number.isFinite(last) ? last : 0,
    systemNotificationsEnabled: v.systemNotificationsEnabled === true,
    lastNotificationAt: Number.isFinite(lastNotification) && lastNotification > 0 ? lastNotification : 0,
  };
}

/** 写回设置里的回顾计划。 */
export function writeReviewSchedule(
  raw: Record<string, unknown>,
  schedule: ReviewSchedule
): Record<string, unknown> {
  return { ...raw, reviewSchedule: schedule };
}

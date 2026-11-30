/**
 * 到期复核的提醒规则（P2-7.2）。
 *
 * 与回顾提醒（reviewReminder）的关系：**共用安静时段**，不共用频率。
 * 回顾有「每周一次」的节奏；到期复核是「到日子就该看见」，两者节奏不同。
 * 所以这里只借 inQuietHours 与 paused/off 两个开关，不借 isDue。
 *
 * 两条硬约束：
 * - 安静时段内不弹，但**要说清是被安静时段挡着**——否则用户会以为没生效；
 * - 提醒**不改状态**：到期只是「该复核了」，状态仍由用户决定（P2-7.3）。
 */
import { inQuietHours, type ReviewSchedule } from "./reviewReminder";

export interface DueItem {
  targetKind: "note" | "material";
  targetId: string;
  dueAt: number | null;
  state: string;
}

export interface DueReminder {
  /** 可以现在提醒的条目。 */
  active: DueItem[];
  /** 已到期但被安静时段挡着的条数。 */
  quietCount: number;
  /** 一句话说明当前状态；没有到期项时为空串。 */
  message: string;
}

/**
 * 按提醒计划算出「现在该不该提、提几条」。
 *
 * 退订（frequency=off）与暂停都真的闭嘴——这不是隐藏提示，是不打扰的承诺。
 */
export function dueVerificationReminder(
  items: readonly DueItem[],
  schedule: ReviewSchedule,
  now: number,
): DueReminder {
  if (items.length === 0) return { active: [], quietCount: 0, message: "" };
  if (schedule.frequency === "off") {
    return { active: [], quietCount: 0, message: "到期复核提醒已关闭（回顾频率设为「关闭」）。" };
  }
  if (schedule.paused) {
    return { active: [], quietCount: 0, message: "提醒已暂停；到期复核项仍在，恢复后会再提示。" };
  }
  if (inQuietHours(schedule, now)) {
    return {
      active: [],
      quietCount: items.length,
      // 说清是被安静时段挡着，而不是「没有到期项」。
      message: `安静时段内不提醒；有 ${items.length} 条到期复核等你方便时看。`,
    };
  }
  return {
    active: [...items],
    quietCount: 0,
    message: `有 ${items.length} 条内容到了复核时间（状态未变，改不改由你决定）。`,
  };
}

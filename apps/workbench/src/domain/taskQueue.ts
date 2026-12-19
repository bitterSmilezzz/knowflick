import {
  pauseTaskKind,
  resumeTaskKind,
  retryTask,
  taskQueueSummary,
  type TaskQueueJobInfo,
  type TaskQueueSummaryInfo,
} from "../shell/store";

export type { TaskQueueJobInfo, TaskQueueSummaryInfo };

/** 任务队列各状态的展示顺序与中文标签（诊断面板用）。 */
export const TASK_STATE_LABELS: Array<[string, string]> = [
  ["queued", "排队中"],
  ["running", "运行中"],
  ["succeeded", "已完成"],
  ["dead", "失败待重试"],
  ["canceled", "已取消"],
];

/** 可在看板里按模块暂停/恢复的任务类型（与后端注册的处理器同名）。 */
export const TASK_KINDS: string[] = [
  "capture.fetch",
  "feed.poll",
  "feed.digest",
  "media.transcode",
  "meeting.transcribe",
  "meeting.minutes",
  "meeting.selection_assist",
  "learning.tutor",
  "learning.authority_candidates",
];

/** 把一条失败任务的任务类型转成中文名；未知类型原样返回。 */
export function taskKindLabel(kind: string): string {
  switch (kind) {
    case "capture.fetch": return "网页抓取";
    case "feed.poll": return "订阅拉取";
    case "feed.digest": return "信息流摘要";
    case "media.transcode": return "媒体转码";
    case "meeting.transcribe": return "会议转写";
    case "meeting.minutes": return "会议纪要";
    case "meeting.selection_assist": return "选区 AI";
    case "learning.tutor": return "学习导师";
    case "learning.authority_candidates": return "权威候选";
    default: return kind;
  }
}

export function loadTaskQueueSummary(dir?: string): Promise<TaskQueueSummaryInfo> {
  return taskQueueSummary(dir);
}

export function retryDeadTask(id: string, dir?: string): Promise<boolean> {
  return retryTask(id, dir);
}

export function pauseTaskType(kind: string, dir?: string): Promise<void> {
  return pauseTaskKind(kind, dir);
}

export function resumeTaskType(kind: string, dir?: string): Promise<boolean> {
  return resumeTaskKind(kind, dir);
}

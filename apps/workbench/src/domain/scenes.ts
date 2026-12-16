/** 信息流 / 备考 / 会议场景共用的展示纯函数（无 React、无 I/O，便于单测）。 */

export function feedStatusLabel(status: string): string {
  switch (status) {
    case "ok": return "已同步";
    case "partial": return "部分成功";
    case "unauthorized": return "未授权";
    case "rate_limited": return "限流";
    case "error": return "失败";
    case "idle": return "未拉取";
    default: return status || "未知";
  }
}

export function feedSourceKindLabel(kind: string): string {
  switch (kind) {
    case "rss": return "RSS/Atom";
    case "x": return "X 官方 API";
    case "finance": return "金融公开源";
    default: return "其它来源";
  }
}

export function meetingTemplateLabel(id: string): string {
  switch (id) {
    case "minutes.structured": return "结构化摘要";
    case "minutes.decisions_todos": return "决策与待办";
    case "minutes.segment_digest": return "逐段精要";
    default: return id;
  }
}

export const MEETING_TEMPLATES: ReadonlyArray<{ id: string; label: string }> = [
  { id: "minutes.structured", label: "结构化摘要" },
  { id: "minutes.decisions_todos", label: "决策与待办" },
  { id: "minutes.segment_digest", label: "逐段精要" },
];

export function candidateStatusLabel(status: string): string {
  switch (status) {
    case "pending": return "待确认";
    case "confirmed": return "已导入";
    case "dismissed": return "已忽略";
    default: return status || "未知";
  }
}

export function readinessSummary(report: { score: number; requiredCount: number; coveredCount: number; weakNodes: unknown[]; hasData: boolean; disclaimer?: string }): string {
  if (!report.hasData) return "暂无覆盖数据：先建立大纲并记录学习覆盖";
  const weak = report.weakNodes.length;
  return `就绪度 ${Math.round(report.score)}%（必需节点 ${report.requiredCount}，已覆盖 ${report.coveredCount}，薄弱 ${weak} 个）`;
}

export function formatTimestamp(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return "—";
  const date = new Date(ms);
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

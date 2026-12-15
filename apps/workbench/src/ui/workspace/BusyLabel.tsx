/**
 * 宽度锁定的 loading 标签（Tone UI · Width-Locked Loading）。
 *
 * 做法：空闲文案与忙碌文案叠在同一格里；隐藏的一方用 visibility:hidden 仍占宽，
 * 于是按钮在 idle ↔ loading 切换时宽度 = 两者较宽者，不会把旁边的按钮顶走。
 * 隐藏的一方同时 aria-hidden，读屏只会读到当前状态。
 *
 * 用法：<button disabled={busy}><BusyLabel busy={busy} idle="保存设置" busyText="正在保存…" /></button>
 */
export interface BusyLabelProps {
  busy: boolean;
  idle: string;
  busyText: string;
}

export function BusyLabel({ busy, idle, busyText }: BusyLabelProps) {
  return (
    <span className="ws-busy-label">
      <span aria-hidden={busy || undefined}>{idle}</span>
      <span aria-hidden={!busy || undefined}>{busyText}</span>
    </span>
  );
}

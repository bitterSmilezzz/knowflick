/**
 * 内容核实面板（P2-7.1 入口）。
 *
 * 只改核实状态，**不改内容、不删内容**；到期只标「该复核了」，状态仍由用户决定。
 * 只在桌面壳渲染：浏览器体验没有核实存储。
 */
import { useCallback, useEffect, useState } from "react";
import {
  getVerification, setVerification, verificationLog,
  type Verification, type VerificationState, type VerificationLogRow,
} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { userError } from "./userError";

const STATE_LABEL: Record<VerificationState, string> = {
  unverified: "未核实",
  pending: "待核实",
  verified: "已核实",
};

interface Props {
  targetKind: "note" | "material";
  targetId: string;
}

export function VerificationPanel({ targetKind, targetId }: Props) {
  const [current, setCurrent] = useState<Verification | null>(null);
  const [logs, setLogs] = useState<VerificationLogRow[]>([]);
  const [owner, setOwner] = useState("");
  const [note, setNote] = useState("");
  const [dueText, setDueText] = useState("");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const desktop = inShell();

  const load = useCallback(async () => {
    if (!desktop) return;
    try {
      const [next, history] = await Promise.all([
        getVerification(targetKind, targetId),
        verificationLog(targetKind, targetId),
      ]);
      setCurrent(next);
      setOwner(next.owner);
      setNote(next.note);
      setDueText(next.dueAt ? toDateInput(next.dueAt) : "");
      setLogs(history);
    } catch (err) { setError("读取核实状态失败：" + userError(err)); }
  }, [desktop, targetKind, targetId]);

  useEffect(() => { void load(); }, [load]);

  if (!desktop) return null;

  const save = async (state: VerificationState) => {
    setError("");
    setMessage("");
    const dueAt = dueText ? fromDateInput(dueText) : null;
    try {
      const changed = await setVerification({
        targetKind, targetId, state, owner: owner.trim(), note: note.trim(),
        dueAt, updatedAt: 0, dueForReview: false,
      });
      // changed=false 表示只是重复点了同一个状态：要如实说「没有变化」，
      // 否则用户会以为又留下了一条复核记录。
      setMessage(changed
        ? "已记下这次核实（" + STATE_LABEL[state] + "），并留了一条复核记录。"
        : "状态没有变化；重复确认不会新增复核记录。");
      await load();
    } catch (err) { setError("保存核实状态失败：" + userError(err)); }
  };

  return (
    <section data-group="verification" style={{ marginTop: 12 }}>
      <h3>核实状态</h3>
      <p className="ws-hint" style={{ margin: 0 }}>
        标记这份内容核过没过。<strong>到期只是提醒</strong>——系统不会把状态改成「已过期」，
        也不会替你删内容。复核记录只增不改，用来回答「谁在何时确认过什么」。
      </p>
      {current ? (
        <p className="ws-hint" role="status" data-verification-state>
          当前：{STATE_LABEL[current.state]}
          {current.dueForReview ? "（已到期，该复核了；状态未变）" : ""}
        </p>
      ) : null}
      <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
        <input aria-label="责任人" placeholder="谁核的（自由填写）" value={owner} onChange={(e) => setOwner(e.target.value)} />
        <input aria-label="下次复核日期" type="date" value={dueText} onChange={(e) => setDueText(e.target.value)} />
        <input aria-label="复核说明" placeholder="复核说明（可选）" value={note} onChange={(e) => setNote(e.target.value)} />
      </div>
      <div style={{ display: "flex", gap: 8, marginTop: 6 }}>
        {(Object.keys(STATE_LABEL) as VerificationState[]).map((state) => (
          <button key={state} type="button" className="ws-bordered" data-action={"verification-" + state}
            aria-pressed={current?.state === state}
            onClick={() => void save(state)}>
            {STATE_LABEL[state]}
          </button>
        ))}
      </div>
      {logs.length > 0 ? (
        <ul className="ws-hint" aria-label="复核记录" style={{ margin: 0, paddingInlineStart: 18 }}>
          {logs.map((row) => (
            <li key={row.id}>
              {new Date(row.changedAt).toLocaleString("zh-CN")}：
              {STATE_LABEL[row.fromState as VerificationState] ?? row.fromState} → 
              {STATE_LABEL[row.toState as VerificationState] ?? row.toState}
              {row.owner ? "（" + row.owner + "）" : ""}
            </li>
          ))}
        </ul>
      ) : (
        <p className="ws-hint">还没有复核记录。</p>
      )}
      {error ? <p className="ws-hint" role="status">{error}</p> : null}
      {message ? <p className="ws-hint" role="status">{message}</p> : null}
    </section>
  );
}

/** 毫秒 → date input 的 YYYY-MM-DD（本地时区）。 */
export function toDateInput(ms: number): string {
  const d = new Date(ms);
  const pad = (n: number) => String(n).padStart(2, "0");
  return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate());
}

/** date input 的 YYYY-MM-DD → 本地午夜毫秒；非法返回 null。 */
export function fromDateInput(text: string): number | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(text.trim());
  if (!match) return null;
  const [, y, m, d] = match;
  const value = new Date(Number(y), Number(m) - 1, Number(d)).getTime();
  return Number.isFinite(value) ? value : null;
}

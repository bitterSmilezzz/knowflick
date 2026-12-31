import { useCallback, useEffect, useState } from "react";
import { inShell } from "../../shell/platform";
import type { FragmentKind, FragmentRecord, FragmentStatus } from "../../domain/fragment";
import { FRAGMENT_KIND_OPTIONS, fragmentKindLabel } from "../../domain/fragment";
import { formatTimestamp } from "../../domain/scenes";
import { batchSetFragmentStatusAction, loadFragmentsAction, setFragmentStatusAction } from "./repository";
import { Icon } from "./Icon";
import { VirtualizedList } from "./VirtualizedList";

export { batchSetFragmentStatusAction, loadFragmentsAction, setFragmentStatusAction } from "./repository";

const STATUS_LABELS: Record<string, string> = { inbox: "收件箱", active: "活跃", archived: "已归档" };

export interface FragmentsInboxPanelProps {
  fragments: FragmentRecord[];
  filterKind: string;
  filterStatus: string;
  selected: Record<string, boolean>;
  busy: boolean;
  error: string;
  notice: string;
  onFilterKindChange: (value: string) => void;
  onFilterStatusChange: (value: string) => void;
  onToggleSelect: (noteId: string) => void;
  onToggleAll: () => void;
  onSetStatus: (noteId: string, status: FragmentStatus) => void;
  onBatchStatus: (status: FragmentStatus) => void;
  onRefresh: () => void;
}

export function FragmentsInboxPanel(props: FragmentsInboxPanelProps) {
  const { fragments, selected, busy, error, notice } = props;
  const selectedCount = fragments.filter((item) => selected[item.noteId]).length;
  return (
    <div className="ws-flow" aria-label="碎片收件箱">
      <div className="ws-flow-head">
        <h2>碎片收件箱</h2>
        <p className="ws-hint">所有剪藏与捕获碎片集中在这里，可按类型/状态筛选并批量归档。</p>
      </div>
      {!inShell() ? <div className="ws-desktop-banner">桌面客户端专属功能：浏览器体验模式不读取本地碎片库，请打开桌面客户端查看与批量整理。</div> : null}
      {notice ? <div role="status" className="ws-flow-status">{notice}</div> : null}
      {error ? <div role="alert" className="ws-flow-alert">{error}</div> : null}
      <section className="ws-panel ws-fragments-card" aria-label="碎片筛选与列表">
        <div className="ws-toolbar-inline ws-fragments-toolbar">
          <div className="ws-fragments-filters">
            <select aria-label="碎片类型筛选" value={props.filterKind} onChange={(e) => props.onFilterKindChange(e.target.value)}>
              <option value="">全部类型</option>
              {FRAGMENT_KIND_OPTIONS.map((item) => <option key={item.value} value={item.value}>{item.label}</option>)}
            </select>
            <select aria-label="碎片状态筛选" value={props.filterStatus} onChange={(e) => props.onFilterStatusChange(e.target.value)}>
              <option value="">全部状态</option>
              <option value="inbox">收件箱</option>
              <option value="active">活跃</option>
              <option value="archived">已归档</option>
            </select>
          </div>
          <div className="ws-fragments-actions">
            <button type="button" onClick={props.onRefresh} disabled={busy}>刷新</button>
            <button type="button" onClick={props.onToggleAll} disabled={busy || fragments.length === 0}>{selectedCount === fragments.length && fragments.length > 0 ? "取消全选" : "全选"}</button>
            <button type="button" onClick={() => props.onBatchStatus("archived")} disabled={busy || selectedCount === 0}>批量归档</button>
            <button type="button" onClick={() => props.onBatchStatus("active")} disabled={busy || selectedCount === 0}>批量设为活跃</button>
          </div>
        </div>
        <div className="ws-fragments-meta">
          <span>共 {fragments.length} 个碎片，已选 {selectedCount} 个。</span>
        </div>
        {fragments.length === 0 ? (
          <div className="ws-fragments-empty">
            <span className="ws-empty-icon" aria-hidden="true">
              <Icon name="card" size={20} />
            </span>
            <p className="ws-fragments-empty-title">没有符合条件的碎片</p>
            <p className="ws-fragments-empty-sub">可先在右上角「记录 ▾ → 存碎片」里捕获浏览内容。</p>
          </div>
        ) : (
          <div className="ws-fragments-body">
            <VirtualizedList
              items={fragments}
              rowHeight={64}
              ariaLabel="碎片列表"
              itemKey={(item) => item.noteId}
              renderItem={(item) => (
                <div className="ws-fragment-row">
                  <input type="checkbox" aria-label={`选择碎片 ${item.noteId}`} checked={!!selected[item.noteId]} onChange={() => props.onToggleSelect(item.noteId)} />
                  <div className="ws-fragment-row-main">
                    <span className="ws-fragment-row-title">【{fragmentKindLabel(item.kind)}】{item.site || item.sourceUrl || "本地碎片"}</span>
                    <span className="ws-fragment-row-sub"> · {item.intent || "未填写意图"} · {STATUS_LABELS[item.status] ?? item.status} · {formatTimestamp(item.capturedAt)}</span>
                  </div>
                  {item.status !== "archived" ? <button className="ws-bordered" type="button" onClick={() => props.onSetStatus(item.noteId, "archived")} disabled={busy}>归档</button> : <button className="ws-bordered" type="button" onClick={() => props.onSetStatus(item.noteId, "inbox")} disabled={busy}>移回收件箱</button>}
                </div>
              )}
            />
          </div>
        )}
      </section>
    </div>
  );
}

export function FragmentsInboxView({ dir, onNotice, onError }: { dir?: string; onNotice?: (message: string) => void; onError?: (message: string) => void }) {
  const [fragments, setFragments] = useState<FragmentRecord[]>([]);
  const [filterKind, setFilterKind] = useState("");
  const [filterStatus, setFilterStatus] = useState("");
  const [selected, setSelected] = useState<Record<string, boolean>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const reportNotice = (message: string) => { setNotice(message); onNotice?.(message); };
  const reportError = useCallback((err: unknown) => {
    const message = err instanceof Error ? err.message : String(err);
    setError(message);
    onError?.(message);
  }, [onError]);
  const refresh = useCallback(async () => {
    if (!inShell()) return;
    try {
      const list = await loadFragmentsAction({ kind: filterKind as FragmentKind | "", status: filterStatus as FragmentStatus | "" }, dir);
      setFragments(list);
      setSelected({});
      setError("");
    } catch (err) { reportError(err); }
  }, [dir, filterKind, filterStatus, reportError]);
  useEffect(() => { void refresh(); }, [refresh]);
  const run = async (action: () => Promise<string>) => {
    setBusy(true);
    try { reportNotice(await action()); await refresh(); } catch (err) { reportError(err); } finally { setBusy(false); }
  };
  const selectedIds = fragments.filter((item) => selected[item.noteId]).map((item) => item.noteId);
  return (
    <FragmentsInboxPanel
      fragments={fragments} filterKind={filterKind} filterStatus={filterStatus} selected={selected}
      busy={busy} error={error} notice={notice}
      onFilterKindChange={setFilterKind} onFilterStatusChange={setFilterStatus}
      onToggleSelect={(noteId) => setSelected((current) => ({ ...current, [noteId]: !current[noteId] }))}
      onToggleAll={() => setSelected(selectedIds.length === fragments.length ? {} : Object.fromEntries(fragments.map((item) => [item.noteId, true])))}
      onSetStatus={(noteId, status) => void run(() => setFragmentStatusAction(noteId, status, dir))}
      onBatchStatus={(status) => void run(() => batchSetFragmentStatusAction(selectedIds, status, dir))}
      onRefresh={() => void refresh()}
    />
  );
}

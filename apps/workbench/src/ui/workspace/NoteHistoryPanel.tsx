import type { NoteRevision, NoteRevisionSummary } from "../../domain/note";

export interface NoteHistoryPanelProps {
  historyEntries: NoteRevisionSummary[] | null;
  historyBusy: boolean;
  historyUnavailable: boolean;
  previewRevision: NoteRevision | null;
  restoreArmed: number | null;
  onLoadHistory: () => void;
  onOpenRevision: (revision: number) => void;
  onRestoreRevision: (revision: number) => void;
}

/** 笔记修订历史折叠面板（只读预览 + 二次确认恢复）。 */
export function NoteHistoryPanel({
  historyEntries,
  historyBusy,
  historyUnavailable,
  previewRevision,
  restoreArmed,
  onLoadHistory,
  onOpenRevision,
  onRestoreRevision,
}: NoteHistoryPanelProps) {
  return (
    <details
      className="nv-history"
      aria-label="修订历史"
      onToggle={(e) => {
        if (e.currentTarget.open && historyEntries === null && !historyBusy) onLoadHistory();
      }}
    >
      <summary>
        修订历史
        {historyEntries && historyEntries.length > 0 ? `（${historyEntries.length} 版）` : ""}
      </summary>
      {historyBusy ? <p className="ws-hint">正在读修订历史…</p> : null}
      {historyUnavailable ? (
        <p className="ws-hint">浏览器体验不保存修订历史；桌面客户端能看到这篇笔记的每一版。</p>
      ) : null}
      {!historyUnavailable && historyEntries && historyEntries.length === 0 ? (
        <p className="ws-hint">这篇笔记还没有历史版本（保存过一次之后才会有）。</p>
      ) : null}
      {historyEntries && historyEntries.length > 0 ? (
        <ul className="nv-history-list">
          {historyEntries.map((entry: NoteRevisionSummary) => (
            <li key={entry.revision}>
              <button
                type="button"
                className="nv-history-open"
                aria-pressed={previewRevision?.revision === entry.revision}
                onClick={() => onOpenRevision(entry.revision)}
              >
                {`第 ${entry.revision} 版`}
              </button>
              <span className="nv-history-meta">
                {new Date(entry.savedAt).toLocaleString("zh-CN", { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit" })}
                {` · ${entry.chars} 字 · ${entry.title || "(无标题)"}`}
              </span>
            </li>
          ))}
        </ul>
      ) : null}
      {previewRevision ? (
        <div className="nv-history-preview">
          <p className="ws-hint">{`第 ${previewRevision.revision} 版的内容（只读）：`}</p>
          <pre className="nv-history-body">{previewRevision.bodyMd || "(这一版是空的)"}</pre>
          <button
            type="button"
            className={restoreArmed === previewRevision.revision ? "ws-primary" : "ws-bordered"}
            onClick={() => onRestoreRevision(previewRevision.revision)}
          >
            {restoreArmed === previewRevision.revision
              ? "确认恢复：当前内容会存为一版新的历史"
              : `恢复到第 ${previewRevision.revision} 版`}
          </button>
        </div>
      ) : null}
    </details>
  );
}

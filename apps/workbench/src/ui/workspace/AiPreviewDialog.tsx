import type { RefObject } from "react";
import type { KnowledgeCard } from "../../domain/card";

export interface AiPreviewDialogProps {
  dialogRef: RefObject<HTMLDialogElement | null>;
  preview: KnowledgeCard[];
  selectedIds: ReadonlySet<string>;
  busy: boolean;
  onToggleId: (id: string, checked: boolean) => void;
  onToggleAll: () => void;
  onCancel: () => void;
  onConfirmSave: () => void;
}

/** AI 提炼卡片入库前的检查与勾选弹窗。 */
export function AiPreviewDialog({
  dialogRef,
  preview,
  selectedIds,
  busy,
  onToggleId,
  onToggleAll,
  onCancel,
  onConfirmSave,
}: AiPreviewDialogProps) {
  return (
    <dialog
      ref={dialogRef}
      className="ws-dialog"
      style={{ maxWidth: 640 }}
      aria-label="检查 AI 提炼结果"
      onCancel={(e) => {
        if (busy) e.preventDefault();
        else onCancel();
      }}
    >
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
        <h2>检查 AI 提炼卡片</h2>
        <span style={{ fontSize: 12, color: "var(--muted)" }}>
          已勾选 {selectedIds.size} / {preview.length} 张
        </span>
      </div>
      <p style={{ fontSize: 12, color: "var(--muted)", margin: "4px 0 12px" }}>
        勾选需要保留的原子知识卡，确认后写入知识库；原始素材会完整保留。
      </p>
      <div style={{ maxHeight: "55vh", overflowY: "auto", display: "grid", gap: 10 }}>
        {preview.map((c) => {
          const isChecked = selectedIds.has(c.id);
          return (
            <label
              key={c.id}
              style={{
                display: "flex",
                gap: 12,
                alignItems: "flex-start",
                padding: 12,
                border: `1px solid ${isChecked ? "var(--accent)" : "var(--line)"}`,
                borderRadius: 6,
                background: isChecked ? "var(--sunken)" : "var(--surface)",
                cursor: "pointer",
              }}
            >
              <input
                type="checkbox"
                checked={isChecked}
                onChange={(e) => onToggleId(c.id, e.target.checked)}
                style={{ marginTop: 3 }}
              />
              <div style={{ flex: 1, minWidth: 0 }}>
                <div style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 4 }}>
                  <span className="ws-tag-chip" style={{ fontSize: "var(--text-meta)", padding: "1px 6px" }}>
                    {c.category}
                  </span>
                  <strong style={{ fontSize: 14 }}>{c.headline}</strong>
                </div>
                <p style={{ fontSize: "var(--text-meta)", color: "var(--muted)", margin: "0 0 4px" }}>
                  {c.summary}
                </p>
                <p style={{ fontSize: "var(--text-meta)", margin: 0, opacity: 0.85, whiteSpace: "pre-wrap" }}>
                  {c.details}
                </p>
                {c.tags && c.tags.length > 0 ? (
                  <div style={{ display: "flex", gap: 6, marginTop: 6 }}>
                    {c.tags.map((t) => (
                      <span key={t} style={{ fontSize: "var(--text-meta)", color: "var(--muted)" }}>
                        #{t}
                      </span>
                    ))}
                  </div>
                ) : null}
              </div>
            </label>
          );
        })}
      </div>
      <div className="ws-actions" style={{ marginTop: 14, display: "flex", justifyContent: "space-between" }}>
        <button type="button" className="ws-bordered" onClick={onToggleAll}>
          {selectedIds.size === preview.length ? "取消全选" : "全选"}
        </button>
        <div style={{ display: "flex", gap: 8 }}>
          <button disabled={busy} onClick={onCancel}>
            取消
          </button>
          <button
            className="ws-primary"
            disabled={busy || selectedIds.size === 0}
            onClick={onConfirmSave}
          >
            确认保存 ({selectedIds.size} 张)
          </button>
        </div>
      </div>
    </dialog>
  );
}

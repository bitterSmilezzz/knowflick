import {
  useState,
  useEffect,
  useRef,
  type FormEvent,
  type KeyboardEvent,
  type MouseEvent,
} from "react";
import { Icon } from "./Icon";
import {
  FRAGMENT_KIND_OPTIONS,
  validateCaptureFragmentInput,
  type CaptureFragmentInput,
  type FragmentKind,
} from "../../domain/fragment";

export interface FragmentCaptureDialogProps {
  onClose: () => void;
  onSave: (input: CaptureFragmentInput) => Promise<unknown>;
}

export function FragmentCaptureDialog({ onClose, onSave }: FragmentCaptureDialogProps) {
  const [kind, setKind] = useState<FragmentKind>("link");
  const [url, setUrl] = useState("");
  const [intent, setIntent] = useState("");
  const [title, setTitle] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const dialogRef = useRef<HTMLDialogElement>(null);
  const urlRef = useRef<HTMLInputElement>(null);
  const stateRef = useRef({ saving, onClose });
  stateRef.current = { saving, onClose };

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (!dialog.open) {
      try {
        dialog.showModal();
      } catch {
        // 已在 open 状态时忽略
      }
    }
    const timer = setTimeout(() => urlRef.current?.focus(), 30);
    const handleCancel = (e: Event) => {
      if (stateRef.current.saving) {
        e.preventDefault();
        return;
      }
      stateRef.current.onClose();
    };
    dialog.addEventListener("cancel", handleCancel);
    return () => {
      clearTimeout(timer);
      dialog.removeEventListener("cancel", handleCancel);
      if (dialog.open) dialog.close();
    };
  }, []);

  const handleSave = async (e?: FormEvent) => {
    e?.preventDefault();
    if (saving) return;
    const input: CaptureFragmentInput = {
      kind,
      sourceUrl: url.trim(),
      intent: intent.trim(),
      noteTitle: title.trim(),
    };
    const validation = validateCaptureFragmentInput(input);
    if (validation) {
      setError(validation);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await onSave(input);
      onClose();
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err) || "保存失败，请重试";
      setError(msg);
    } finally {
      setSaving(false);
    }
  };

  const handleKeyDown = (e: KeyboardEvent) => {
    if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
      e.preventDefault();
      void handleSave();
    }
  };

  const handleBackdropClick = (e: MouseEvent<HTMLDialogElement>) => {
    if (e.target === dialogRef.current && !saving) onClose();
  };

  return (
    <dialog
      ref={dialogRef}
      className="ws-dialog"
      aria-labelledby="ws-fragment-capture-title"
      onClick={handleBackdropClick}
      onKeyDown={handleKeyDown}
      data-state={saving ? "saving" : "idle"}
    >
      <header className="ws-dialog-head">
        <h2 id="ws-fragment-capture-title">保存碎片</h2>
        <button
          className="ws-icon-button"
          type="button"
          onClick={onClose}
          disabled={saving}
          aria-label="取消并关闭"
        >
          <Icon name="close" />
        </button>
      </header>

      {error && (
        <div role="alert" className="ws-feedback" data-error="true" style={{ border: 0, padding: "6px 0" }}>
          <span>{error}</span>
        </div>
      )}

      <form noValidate onSubmit={(e) => void handleSave(e)}>
        <label className="ws-field">
          <span>类型</span>
          <select value={kind} onChange={(e) => setKind(e.target.value as FragmentKind)} disabled={saving}>
            {FRAGMENT_KIND_OPTIONS.map((option) => (
              <option key={option.value} value={option.value}>{option.label}</option>
            ))}
          </select>
        </label>

        <label className="ws-field">
          <span>来源链接{kind === "link" ? "" : "（可选）"}</span>
          <input
            ref={urlRef}
            type="url"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            disabled={saving}
            placeholder="https://..."
          />
        </label>

        <label className="ws-field">
          <span>保存意图（可选）</span>
          <textarea
            value={intent}
            onChange={(e) => setIntent(e.target.value)}
            disabled={saving}
            placeholder="为什么存下它？例如：参考这个前端风格"
          />
        </label>

        <label className="ws-field">
          <span>标题（可选）</span>
          <input
            type="text"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            disabled={saving}
            placeholder="留空则使用站点名或首句意图"
          />
        </label>

        <div className="ws-actions">
          <button type="button" onClick={onClose} disabled={saving}>
            取消
          </button>
          <button type="submit" className="ws-primary" disabled={saving}>
            {saving ? "正在保存…" : "保存碎片"}
          </button>
        </div>
      </form>
    </dialog>
  );
}

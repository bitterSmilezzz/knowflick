import { useEffect, useRef, useState } from "react";

export interface ConfirmDialogOptions {
  /** 可选标题；省略时以首句说明直接展示。 */
  title?: string;
  /** 正文说明；支持按 `\n` 拆成多段/列表行（如备份恢复预览）。 */
  message: string;
  /** 确认按钮文案，默认「确定」。 */
  confirmLabel?: string;
  /** 取消按钮文案，默认「取消」。 */
  cancelLabel?: string;
  /** 是否为不可逆/破坏性操作；为真时使用危险色并默认聚焦取消按钮。 */
  destructive?: boolean;
}

export interface PromptDialogOptions {
  /** 弹窗标题。 */
  title: string;
  /** 可选补充说明。 */
  message?: string;
  /** 输入框初始值。 */
  defaultValue?: string;
  /** 输入框占位文案。 */
  placeholder?: string;
  /** 确认按钮文案，默认「确定」。 */
  confirmLabel?: string;
  /** 取消按钮文案，默认「取消」。 */
  cancelLabel?: string;
  /** 输入长度上限。 */
  maxLength?: number;
}

export type AppDialogRequest =
  | {
      id: number;
      kind: "confirm";
      options: ConfirmDialogOptions;
      resolve: (confirmed: boolean) => void;
    }
  | {
      id: number;
      kind: "prompt";
      options: PromptDialogOptions;
      resolve: (value: string | null) => void;
    };

let nextDialogId = 1;
let queue: AppDialogRequest[] = [];
const listeners = new Set<() => void>();

function notifyListeners() {
  for (const listener of listeners) listener();
}

export function getActiveAppDialog(): AppDialogRequest | null {
  return queue[0] ?? null;
}

export function subscribeAppDialog(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function enqueue(request: AppDialogRequest) {
  queue = [...queue, request];
  notifyListeners();
}

export function settleActiveAppDialog(result: boolean | string | null) {
  const active = queue[0];
  if (!active) return;
  queue = queue.slice(1);
  notifyListeners();
  if (active.kind === "confirm") {
    active.resolve(result === true);
  } else {
    active.resolve(typeof result === "string" ? result : null);
  }
}

export function cancelAllAppDialogs() {
  if (queue.length === 0) return;
  const pending = queue;
  queue = [];
  notifyListeners();
  for (const req of pending) {
    if (req.kind === "confirm") req.resolve(false);
    else req.resolve(null);
  }
}

/** 将多行说明拆成非空行，便于结构化展示恢复预览等长确认文案。 */
export function splitDialogMessage(message: string): string[] {
  return message
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
}

/**
 * 发起应用内二次确认（替代 `window.confirm`）。
 *
 * 未挂载 `AppDialogHost`（例如 SSR 或纯逻辑单测）时安全拒绝（返回 `false`），
 * 绝不让不可撤销操作静默放行。
 */
export function confirmDialog(input: string | ConfirmDialogOptions): Promise<boolean> {
  const options: ConfirmDialogOptions = typeof input === "string" ? { message: input } : input;
  if (typeof document === "undefined" || listeners.size === 0) {
    return Promise.resolve(false);
  }
  return new Promise<boolean>((resolve) => {
    enqueue({
      id: nextDialogId++,
      kind: "confirm",
      options,
      resolve,
    });
  });
}

/**
 * 发起应用内单行输入对话框（替代 `window.prompt`）。
 *
 * 取消或关闭时返回 `null`；未挂载 `AppDialogHost` 时返回 `null`。
 */
export function promptDialog(options: PromptDialogOptions): Promise<string | null> {
  if (typeof document === "undefined" || listeners.size === 0) {
    return Promise.resolve(null);
  }
  return new Promise<string | null>((resolve) => {
    enqueue({
      id: nextDialogId++,
      kind: "prompt",
      options,
      resolve,
    });
  });
}

/**
 * 全局应用内对话框宿主：挂载在工作台根部一次即可。
 *
 * 基于原生 `<dialog>` + `showModal()`，自带顶层堆叠、焦点陷阱、Escape 关闭与背景遮罩。
 */
export function AppDialogHost() {
  const [active, setActive] = useState<AppDialogRequest | null>(() => getActiveAppDialog());
  const [promptValue, setPromptValue] = useState("");
  const dialogRef = useRef<HTMLDialogElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const confirmBtnRef = useRef<HTMLButtonElement>(null);
  const cancelBtnRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const sync = () => setActive(getActiveAppDialog());
    const unsubscribe = subscribeAppDialog(sync);
    sync();
    return () => {
      unsubscribe();
      if (listeners.size === 0) cancelAllAppDialogs();
    };
  }, []);

  useEffect(() => {
    const el = dialogRef.current;
    if (!active) {
      if (el?.open) el.close();
      return;
    }
    if (active.kind === "prompt") {
      setPromptValue(active.options.defaultValue ?? "");
    }
    if (el && el.isConnected && !el.open) {
      el.showModal();
    }
    queueMicrotask(() => {
      if (active.kind === "prompt") {
        inputRef.current?.focus();
        inputRef.current?.select();
      } else if (active.options.destructive) {
        cancelBtnRef.current?.focus();
      } else {
        confirmBtnRef.current?.focus();
      }
    });
  }, [active]);

  if (!active) return null;

  const lines = splitDialogMessage(active.options.message ?? "");
  const isPrompt = active.kind === "prompt";
  const isDestructive = !isPrompt && Boolean(active.options.destructive);
  const titleText = active.options.title ?? (isPrompt ? "输入" : "请确认");
  const confirmLabel = active.options.confirmLabel ?? "确定";
  const cancelLabel = active.options.cancelLabel ?? "取消";
  const cancel = () => settleActiveAppDialog(isPrompt ? null : false);

  return (
    <dialog
      ref={dialogRef}
      className="ws-dialog ws-app-dialog"
      data-dialog={active.kind}
      data-destructive={isDestructive ? "true" : undefined}
      aria-modal="true"
      aria-labelledby={`ws-app-dialog-title-${active.id}`}
      onCancel={(e) => {
        e.preventDefault();
        cancel();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) cancel();
      }}
    >
      <div className="ws-dialog-head">
        <h2 id={`ws-app-dialog-title-${active.id}`}>{titleText}</h2>
      </div>
      {isPrompt ? (
        <form
          className="ws-app-dialog-form"
          onSubmit={(e) => {
            e.preventDefault();
            settleActiveAppDialog(promptValue);
          }}
        >
          {lines.length > 0 ? (
            <div className="ws-app-dialog-body">
              {lines.map((line, idx) => (
                <p key={idx}>{line}</p>
              ))}
            </div>
          ) : null}
          <input
            ref={inputRef}
            type="text"
            className="ws-app-dialog-input"
            aria-label={titleText}
            value={promptValue}
            placeholder={active.options.placeholder}
            maxLength={active.options.maxLength}
            onChange={(e) => setPromptValue(e.target.value)}
          />
          <div className="ws-actions">
            <button
              ref={cancelBtnRef}
              type="button"
              className="ws-bordered"
              data-dialog-action="cancel"
              onClick={cancel}
            >
              {cancelLabel}
            </button>
            <button
              ref={confirmBtnRef}
              type="submit"
              className="ws-primary"
              data-dialog-action="confirm"
            >
              {confirmLabel}
            </button>
          </div>
        </form>
      ) : (
        <div className="ws-app-dialog-form">
          <div className="ws-app-dialog-body">
            {lines.map((line, idx) => (
              <p key={idx}>{line}</p>
            ))}
          </div>
          <div className="ws-actions">
            <button
              ref={cancelBtnRef}
              type="button"
              className="ws-bordered"
              data-dialog-action="cancel"
              onClick={cancel}
            >
              {cancelLabel}
            </button>
            <button
              ref={confirmBtnRef}
              type="button"
              className={isDestructive ? "ws-app-dialog-danger" : "ws-primary"}
              data-dialog-action="confirm"
              onClick={() => settleActiveAppDialog(true)}
            >
              {confirmLabel}
            </button>
          </div>
        </div>
      )}
    </dialog>
  );
}

import { useEffect, useRef, useState, type RefObject } from "react";
import { Icon } from "./Icon";
import { RecordModesList } from "./RecordModes";

export interface WorkspaceHeaderProps {
  compact: boolean;
  navToggleRef: RefObject<HTMLButtonElement | null>;
  addRef: RefObject<HTMLButtonElement | null>;
  navAction: string;
  navShown: boolean;
  listAction: string;
  listShown: boolean;
  showListToggle: boolean;
  listControlsId: string;
  showCrumb: boolean;
  pageTitle: string;
  captureShortcut: string;
  disabled: boolean;
  asrEnabled: boolean;
  onToggleNavigation: () => void;
  onToggleList: () => void;
  onOpenCapture: () => void;
  onOpenInk: () => void;
  onOpenVoice: () => void;
  onTranscribe: () => void;
  onPickNotesFile: () => void;
  onOpenFragment: () => void;
  onPickImportFile: () => void;
  onNotice: (message: string) => void;
  onExportBackup: () => void;
}

/** 工作台顶部标题栏：面板折叠开关、面包屑、记录拆分菜单（收拢所有录入与导入方式）与导出备份。 */
export function WorkspaceHeader({
  compact,
  navToggleRef,
  addRef,
  navAction,
  navShown,
  listAction,
  listShown,
  showListToggle,
  listControlsId,
  showCrumb,
  pageTitle,
  captureShortcut,
  disabled,
  asrEnabled,
  onToggleNavigation,
  onToggleList,
  onOpenCapture,
  onOpenInk,
  onOpenVoice,
  onTranscribe,
  onPickNotesFile,
  onOpenFragment,
  onPickImportFile,
  onNotice,
  onExportBackup,
}: WorkspaceHeaderProps) {
  const [menuOpen, setMenuOpen] = useState(false);
  const splitRef = useRef<HTMLDivElement>(null);
  const moreRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!menuOpen) return;
    const onPointerDown = (event: PointerEvent) => {
      if (!splitRef.current?.contains(event.target as Node | null)) setMenuOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        setMenuOpen(false);
        moreRef.current?.focus();
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [menuOpen]);

  const runAndClose = (fn: () => void) => () => {
    setMenuOpen(false);
    fn();
  };

  return (
    <header className="ws-header" data-tauri-drag-region="">
      {compact && (!navShown || showListToggle) ? (
        <div className="ws-pane-controls">
          {!navShown ? (
            <button
              type="button"
              ref={navToggleRef}
              className="ws-icon-button"
              aria-label={navAction}
              title={navAction}
              aria-controls="workspace-nav"
              aria-expanded={navShown}
              onClick={onToggleNavigation}
            >
              <Icon name="panel" size={14} />
            </button>
          ) : null}
          {showListToggle ? (
            <button
              type="button"
              className="ws-icon-button"
              aria-label={listAction}
              title={listAction}
              aria-controls={listControlsId}
              aria-expanded={listShown}
              onClick={onToggleList}
            >
              <Icon name="list" size={14} />
            </button>
          ) : null}
        </div>
      ) : null}
      {showCrumb ? <span className="ws-crumb">{pageTitle}</span> : null}
      <div className="ws-toolbar-actions">
        <div
          className="ws-capture-split"
          ref={splitRef}
          onBlur={(event) => {
            if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setMenuOpen(false);
          }}
        >
          <button
            type="button"
            ref={addRef}
            className="ws-capture"
            title={`记录（${captureShortcut}）`}
            aria-keyshortcuts={captureShortcut === "⌘N" ? "Meta+N" : "Control+N"}
            disabled={disabled}
            onClick={runAndClose(onOpenCapture)}
          >
            <Icon name="plus" />
            记录
          </button>
          <button
            type="button"
            ref={moreRef}
            className="ws-capture ws-capture-more"
            aria-label="更多记录方式"
            title="更多记录方式与导入"
            aria-haspopup="menu"
            aria-expanded={menuOpen}
            disabled={disabled}
            onClick={() => setMenuOpen((prev) => !prev)}
          >
            <span className="ws-capture-chevron" aria-hidden="true" />
          </button>
          {menuOpen ? (
            <div className="ws-record-menu" role="menu" aria-label="记录与导入方式">
              <button
                type="button"
                role="menuitem"
                className="ws-record-menu-item"
                disabled={disabled}
                onClick={runAndClose(onOpenCapture)}
              >
                <Icon name="plus" size={14} />
                <span>记录闪念</span>
                <kbd>{captureShortcut}</kbd>
              </button>
              <div className="ws-record-menu-sep" role="separator" />
              <RecordModesList
                className="ws-record-menu-modes"
                loading={false}
                busy={disabled}
                asrEnabled={asrEnabled}
                onInk={runAndClose(onOpenInk)}
                onVoice={runAndClose(onOpenVoice)}
                onTranscribe={runAndClose(onTranscribe)}
                onPickNotesFile={runAndClose(onPickNotesFile)}
                onFragment={runAndClose(onOpenFragment)}
                explain={(message) => {
                  setMenuOpen(false);
                  onNotice(message);
                }}
              />
              <div className="ws-record-menu-sep" role="separator" />
              <button
                type="button"
                role="menuitem"
                className="ws-record-menu-item ws-record-menu-import"
                disabled={disabled}
                onClick={runAndClose(onPickImportFile)}
              >
                <Icon name="upload" size={14} />
                <span>导入文件</span>
              </button>
              <button
                type="button"
                role="menuitem"
                className="ws-record-menu-item"
                aria-label="导出备份"
                title="导出备份包 (.kfbackup)"
                disabled={disabled}
                onClick={runAndClose(onExportBackup)}
              >
                <Icon name="download" size={14} />
                <span>导出备份</span>
              </button>
            </div>
          ) : null}
        </div>
      </div>
    </header>
  );
}

export interface WorkspaceFeedbackHostProps {
  notice: string;
  stickyNotice: string;
  error: string;
  errorIsReloadable: boolean;
  busy: boolean;
  onDismissNotice: () => void;
  onCopyStickyNotice: () => void;
  onDismissStickyNotice: () => void;
  onReload: () => void;
  onDismissError: () => void;
}

/**
 * 常驻 live region 反馈条：容器始终挂载以保证屏幕阅读器播报内容变化。
 */
export function WorkspaceFeedbackHost({
  notice,
  stickyNotice,
  error,
  errorIsReloadable,
  busy,
  onDismissNotice,
  onCopyStickyNotice,
  onDismissStickyNotice,
  onReload,
  onDismissError,
}: WorkspaceFeedbackHostProps) {
  return (
    <div className="ws-feedback-host" aria-live="polite" aria-atomic="true">
      <div className="ws-feedback" role="status" hidden={!notice}>
        <Icon name="check" />
        <span>{notice}</span>
        <button aria-label="关闭提示" onClick={onDismissNotice}>
          <Icon name="close" />
        </button>
      </div>
      {stickyNotice ? (
        <div className="ws-feedback ws-feedback-sticky" role="status" aria-label="操作回执">
          <Icon name="check" />
          <span>{stickyNotice}</span>
          <button type="button" aria-label="复制回执" onClick={onCopyStickyNotice}>
            复制
          </button>
          <button type="button" aria-label="关闭持久回执" onClick={onDismissStickyNotice}>
            <Icon name="close" />
          </button>
        </div>
      ) : null}
      {error ? (
        <div className="ws-feedback" role="alert">
          <span>{error}</span>
          {errorIsReloadable ? (
            <button onClick={onReload} disabled={busy}>
              重新读取
            </button>
          ) : null}
          <button aria-label="关闭提示" onClick={onDismissError}>
            <Icon name="close" />
          </button>
        </div>
      ) : null}
    </div>
  );
}

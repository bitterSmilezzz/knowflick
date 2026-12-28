import type { RefObject } from "react";
import { Icon } from "./Icon";

export interface WorkspaceHeaderProps {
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
  onToggleNavigation: () => void;
  onToggleList: () => void;
  onOpenCapture: () => void;
  onExportBackup: () => void;
}

/** 工作台顶部标题栏：面板折叠开关、面包屑、记录与导出备份入口。 */
export function WorkspaceHeader({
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
  onToggleNavigation,
  onToggleList,
  onOpenCapture,
  onExportBackup,
}: WorkspaceHeaderProps) {
  return (
    <header className="ws-header" data-tauri-drag-region="">
      <div className="ws-pane-controls">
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
          <Icon name="panel" />
        </button>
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
            <Icon name="list" />
          </button>
        ) : null}
      </div>
      {showCrumb ? <span className="ws-crumb">{pageTitle}</span> : null}
      <div className="ws-toolbar-actions">
        <button
          type="button"
          ref={addRef}
          className="ws-capture"
          title={`记录（${captureShortcut}）`}
          aria-keyshortcuts={captureShortcut === "⌘N" ? "Meta+N" : "Control+N"}
          disabled={disabled}
          onClick={onOpenCapture}
        >
          <Icon name="plus" />
          记录
        </button>
        <button
          className="ws-icon-button"
          aria-label="导出备份"
          title="导出备份包 (.kfbackup)"
          disabled={disabled}
          onClick={onExportBackup}
        >
          <Icon name="download" />
        </button>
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

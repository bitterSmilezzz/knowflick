import type { PointerEvent as ReactPointerEvent, RefObject } from "react";
import { Icon } from "./Icon";
import { NavRow } from "./NavRow";
import { NavResizer } from "./NavResizer";
import { APPS_SUBPAGES, type WorkspacePage } from "./workspaceRoutes";

export interface WorkspaceSidebarCounts {
  notes: number;
  inbox: number;
  library: number;
}

export interface WorkspaceSidebarProps {
  navRef: RefObject<HTMLElement | null>;
  navToggleRef: RefObject<HTMLButtonElement | null>;
  navMode: string;
  navAction: string;
  onToggleNavigation: () => void;
  onCloseNavOverlay: () => void;
  reviewEnabled: boolean;
  page: WorkspacePage;
  tag: string;
  counts: WorkspaceSidebarCounts;
  navWidth: number;
  onNavigate: (page: WorkspacePage) => void;
  onStartResize: (e: ReactPointerEvent<HTMLDivElement>) => void;
  onResetWidth: () => void;
  onNudgeWidth: (delta: number) => void;
}

/**
 * 极简侧边栏：只保留 4 个一级扁平入口（+ 按需启用的温故复习）与底部设置，
 * 零折叠三角、零组标题、零嵌套树。
 * - 记录方式 / 导入文件 → 顶栏「记录 ▾」菜单
 * - 收藏 / 已归档 / 分类标签 → 「知识库」列表内筛选
 * - 15 个应用工具与邮箱 / 订阅源 → 「应用」中心页
 */
export function WorkspaceSidebar({
  navRef,
  navToggleRef,
  navMode,
  navAction,
  onToggleNavigation,
  onCloseNavOverlay,
  reviewEnabled,
  page,
  tag,
  counts,
  navWidth,
  onNavigate,
  onStartResize,
  onResetWidth,
  onNudgeWidth,
}: WorkspaceSidebarProps) {
  const inLibrary = page === "library" || page === "favorites" || page === "archive" || Boolean(tag);
  const inApps = page === "apps" || APPS_SUBPAGES.includes(page);

  return (
    <aside
      id="workspace-nav"
      ref={navRef}
      tabIndex={-1}
      className="ws-nav"
      data-workspace-pane="sidebar"
      aria-label="主导航"
      onBlur={(event) => {
        const next = event.relatedTarget;
        if (navMode === "overlay" && next && next !== navToggleRef.current && !event.currentTarget.contains(next)) {
          onCloseNavOverlay();
        }
      }}
    >
      <div className="ws-nav-scroll">
        <nav className="ws-nav-group" aria-label="主导航">
          <NavRow
            icon="inbox"
            label="收件箱"
            current={page === "inbox" || page === "fragments"}
            count={counts.inbox}
            onClick={() => onNavigate("inbox")}
          />
          <NavRow
            icon="edit"
            label="笔记"
            current={page === "notes"}
            count={counts.notes}
            onClick={() => onNavigate("notes")}
          />
          <NavRow
            icon="library"
            label="知识库"
            current={inLibrary}
            count={counts.library}
            onClick={() => onNavigate("library")}
          />
          <NavRow
            icon="sparkles"
            label="应用"
            current={inApps}
            onClick={() => onNavigate("apps")}
          />
          {reviewEnabled ? (
            <NavRow
              icon="layers"
              label="温故复习"
              current={page === "review"}
              onClick={() => onNavigate("review")}
            />
          ) : null}
        </nav>
      </div>

      <div className="ws-nav-bottom">
        <NavRow
          icon="settings"
          label="设置"
          current={page === "settings"}
          onClick={() => onNavigate("settings")}
        />
        <button
          type="button"
          className="ws-icon-button ws-nav-collapse"
          aria-label={navAction}
          title={navAction}
          aria-controls="workspace-nav"
          aria-expanded={navMode !== "collapsed"}
          onClick={onToggleNavigation}
        >
          <Icon name="panel" size={14} />
        </button>
      </div>
      <NavResizer
        width={navWidth}
        min={160}
        max={360}
        onStartResize={onStartResize}
        onResetWidth={onResetWidth}
        onNudge={onNudgeWidth}
      />
    </aside>
  );
}

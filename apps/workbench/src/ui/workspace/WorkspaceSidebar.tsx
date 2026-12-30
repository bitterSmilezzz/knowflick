import type { PointerEvent as ReactPointerEvent, RefObject } from "react";
import { reportLines, type ImportReport } from "../../domain/importReport";
import { NavCount, NavRow } from "./NavRow";
import { NavResizer } from "./NavResizer";
import { RecordModes } from "./RecordModes";
import { APP_NAV_GROUPS, APP_PAGES, type WorkspacePage } from "./workspaceRoutes";

export interface WorkspaceSidebarCounts {
  notes: number;
  inbox: number;
  mailInbox: number;
  subscriptions: number;
  library: number;
  favorites: number;
  archive: number;
}

export interface WorkspaceSidebarProps {
  navRef: RefObject<HTMLElement | null>;
  navToggleRef: RefObject<HTMLButtonElement | null>;
  navMode: string;
  onCloseNavOverlay: () => void;
  loading: boolean;
  busy: boolean;
  asrEnabled: boolean;
  reviewEnabled: boolean;
  page: WorkspacePage;
  tag: string;
  tags: string[];
  tagCounts: Map<string, number>;
  counts: WorkspaceSidebarCounts;
  lastImportReport: ImportReport | null;
  navWidth: number;
  onOpenInk: () => void;
  onOpenVoice: () => void;
  onTranscribe: () => void;
  onPickNotesFile: () => void;
  onOpenFragment: () => void;
  onPickImportFile: () => void;
  onNotice: (message: string) => void;
  onNavigate: (page: WorkspacePage) => void;
  onSelectTag: (tag: string) => void;
  onStartResize: (e: ReactPointerEvent<HTMLDivElement>) => void;
  onResetWidth: () => void;
  onNudgeWidth: (delta: number) => void;
}

export function WorkspaceSidebar({
  navRef,
  navToggleRef,
  navMode,
  onCloseNavOverlay,
  loading,
  busy,
  asrEnabled,
  reviewEnabled,
  page,
  tag,
  tags,
  tagCounts,
  counts,
  lastImportReport,
  navWidth,
  onOpenInk,
  onOpenVoice,
  onTranscribe,
  onPickNotesFile,
  onOpenFragment,
  onPickImportFile,
  onNotice,
  onNavigate,
  onSelectTag,
  onStartResize,
  onResetWidth,
  onNudgeWidth,
}: WorkspaceSidebarProps) {
  return (
    <aside
      id="workspace-nav"
      ref={navRef}
      tabIndex={-1}
      className="ws-nav"
      data-workspace-pane="sidebar"
      aria-label="知识库导航"
      onBlur={(event) => {
        const next = event.relatedTarget;
        if (navMode === "overlay" && next && next !== navToggleRef.current && !event.currentTarget.contains(next)) {
          onCloseNavOverlay();
        }
      }}
    >
      <div className="ws-nav-scroll">
        <RecordModes
          loading={loading}
          busy={busy}
          asrEnabled={asrEnabled}
          onInk={onOpenInk}
          onVoice={onOpenVoice}
          onTranscribe={onTranscribe}
          onPickNotesFile={onPickNotesFile}
          onFragment={onOpenFragment}
          explain={onNotice}
        />

        <nav className="ws-nav-group" aria-label="笔记">
          <p className="ws-group-label">笔记</p>
          {/* 徽标数要与列表一致：归档的笔记不显示在列表里，就不该算进这个数。 */}
          <NavRow
            icon="edit"
            label="全部笔记"
            current={page === "notes"}
            count={counts.notes}
            onClick={() => onNavigate("notes")}
          />
          <NavRow
            icon="inbox"
            label="收件箱"
            current={page === "inbox" || page === "fragments"}
            count={counts.inbox}
            onClick={() => onNavigate("inbox")}
          />
          {/* 导入是动作不是目的地；样式区别于导航行。 */}
          <NavRow
            action
            icon="upload"
            label="导入文件"
            disabled={loading || busy}
            onClick={onPickImportFile}
          />
          {/* 外部流入管道收进可折叠「来源」，避免与核心工作面并列堆满首屏；
              碎片收件箱已收敛到「收件箱」页内的细条入口，不再双收件箱并列。 */}
          <details className="ws-nav-details" open={page === "mail" || page === "subscriptions"}>
            <summary className="ws-nav-summary">
              来源
              <NavCount count={counts.mailInbox + counts.subscriptions} />
            </summary>
            <NavRow
              icon="mail"
              label="邮箱"
              current={page === "mail"}
              count={counts.mailInbox}
              onClick={() => onNavigate("mail")}
            />
            <NavRow
              icon="rss"
              label="订阅源"
              current={page === "subscriptions"}
              count={counts.subscriptions}
              onClick={() => onNavigate("subscriptions")}
            />
          </details>
          {lastImportReport ? (
            <details className="ws-nav-details nv-import-report">
              <summary className="ws-nav-summary">上次导入报告<NavCount count={lastImportReport.ok.length + lastImportReport.skipped.length + lastImportReport.failed.length} /></summary>
              {reportLines(lastImportReport).map((line, i) => (
                <p key={i} className={`nv-report-line nv-report-${line.kind}`}>{line.text}</p>
              ))}
              <p className="ws-hint">{new Date(lastImportReport.at).toLocaleString("zh-CN")}</p>
            </details>
          ) : null}
        </nav>

        <nav className="ws-nav-group" aria-label="知识库">
          <p className="ws-group-label">知识库</p>
          <NavRow icon="library" label="全部知识" current={page === "library"} count={counts.library} onClick={() => onNavigate("library")} />
          {/* 收藏与归档是「库」的筛选，不是并列的一级目的地。 */}
          <details className="ws-nav-details" open={page === "favorites" || page === "archive"}>
            <summary className="ws-nav-summary">
              筛选
              <NavCount count={counts.favorites + counts.archive} />
            </summary>
            <NavRow icon="star" label="收藏" current={page === "favorites"} count={counts.favorites} onClick={() => onNavigate("favorites")} />
            <NavRow icon="archive" label="已归档" current={page === "archive"} count={counts.archive} onClick={() => onNavigate("archive")} />
          </details>
          {tags.length ? (
            <details className="ws-nav-details">
              <summary className="ws-nav-summary">分类<NavCount count={tags.length} /></summary>
              {tags.slice(0, 8).map((t) => (
                <NavRow
                  key={t}
                  icon="folder"
                  iconSize={14}
                  ellipsis
                  label={t}
                  current={tag === t}
                  count={tagCounts.get(t) ?? 0}
                  onClick={() => onSelectTag(t)}
                />
              ))}
            </details>
          ) : null}
        </nav>

        {/* 「应用」是产品主线（对知识做应用），不能被滚动藏起来：
            侧栏空间不够时，多出来的那一行会正好把「知识测验」挤出可视区，
            用户根本看不到这个功能。放在滚动区之外，来源/收件箱/知识库
            那些流入管道仍然可以滚动。 */}
        <nav className="ws-nav-group" aria-label="应用">
          {/* 「应用」段收进可折叠区：一级入口（各组里直接可见的行）要控制在六个
              以内（见 17834ea 的四段收敛），我新增「统计」「知识测验」后一度到 9。
              但**当前就在应用页时自动展开**——折叠着的「知识问答」会让用户
              以为自己没在那一段。
              summary 带 ws-group-label 类：它同时就是这一段的组标签。 */}
          <details
            className="ws-nav-details"
            open={APP_PAGES.includes(page)}
          >
            <summary className="ws-nav-summary ws-group-label">应用</summary>
            {/* 第一层只看到四组（学习 / 洞察 / 记忆 / 产出）；具体入口在组内。
                当前页所在组自动展开——否则用户会以为自己没在「应用」这一段。 */}
            {APP_NAV_GROUPS.map((group) => {
              const currentGroup = group.items.some((item) => item.page === page);
              return (
                <details
                  key={group.label}
                  className="ws-nav-details ws-nav-subgroup"
                  open={currentGroup}
                >
                  <summary
                    className={"ws-nav-summary ws-subgroup-summary" + (currentGroup ? " is-current" : "")}
                  >
                    {group.label}
                  </summary>
                  {group.items.map((item) => (
                    <NavRow
                      key={item.page}
                      icon={item.icon}
                      label={item.label}
                      current={page === item.page}
                      onClick={() => onNavigate(item.page)}
                    />
                  ))}
                </details>
              );
            })}
          </details>
          {/* 温故复习是**高频入口**（每天都要用），不跟着「应用」一起折叠——
              折叠起来用户就找不到每天要点开的那个按钮了。 */}
          {reviewEnabled ? (
            <NavRow icon="layers" label="温故复习" current={page === "review"} onClick={() => onNavigate("review")} />
          ) : null}
        </nav>

        {/* 内容超过可视高度时，底部渐隐提示「还能往下滚」——
            否则最后一行被硬切一半，看起来像布局坏了。 */}
        <div className="ws-nav-fade" aria-hidden="true" />
      </div>

      <div className="ws-nav-bottom">
        <NavRow icon="settings" label="设置" current={page === "settings"} onClick={() => onNavigate("settings")} />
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

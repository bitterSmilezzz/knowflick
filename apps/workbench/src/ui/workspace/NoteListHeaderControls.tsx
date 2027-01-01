import { useEffect, useId, useRef, useState, type RefObject } from "react";
import type { DueTodoItem } from "../../domain/dueInbox";
import type { Note } from "../../domain/note";
import { NOTE_SORT_LABELS, type NoteSortMode } from "../../domain/noteSort";
import { NOTE_TEMPLATES, type NoteTemplateId } from "../../domain/noteTemplate";
import type { ReferenceIssue } from "../../domain/referenceAudit";
import type { VerifyInboxItem } from "../../domain/verifyInbox";
import { DueInbox } from "./DueInbox";
import { Icon } from "./Icon";
import { ReferenceAuditControls } from "./ReferenceAuditControls";
import { TagAdmin } from "./TagAdmin";
import { VerifyInbox } from "./VerifyInbox";

export interface NoteListHeaderControlsProps {
  dir: string;
  loaded: boolean;
  notesReady: boolean;
  notes: Note[];
  activeNotes: Note[];
  trashedCount: number;
  archivedCount: number;
  importInputRef: RefObject<HTMLInputElement | null>;
  verifyInbox: VerifyInboxItem[];
  dueInbox: DueTodoItem[];
  ignoredDueItems: DueTodoItem[];
  allAuditIssues: ReferenceIssue[];
  listQuery: string;
  tagOptions: Array<{ tag: string; count: number }>;
  tagFilter: string;
  sortMode: NoteSortMode;
  notebookFilter: string;
  showTrash: boolean;
  showArchived: boolean;
  viewError: string;
  viewNotice: string;
  hasBulkUndo: boolean;
  hasBulkRedo: boolean;
  onCreateNote: (templateId?: NoteTemplateId) => void;
  onImportMarkdown: (file: File) => void;
  onOpenNoteById: (noteId: string) => void;
  onMarkVerified: (item: VerifyInboxItem) => void;
  onSetDueIgnored: (item: DueTodoItem, ignored: boolean) => void;
  onApplyDueAction: (item: DueTodoItem, action: "done" | "snooze") => void;
  onRescheduleDue: (item: DueTodoItem, date: string) => void;
  onRemoveAuditIssue: (issue: ReferenceIssue) => void;
  onNotice: (message: string) => void;
  onListQueryChange: (value: string) => void;
  onRenameTag: (from: string, to: string) => void;
  onDeleteTag: (tag: string) => void;
  onTagFilterChange: (value: string) => void;
  onSortModeChange: (mode: NoteSortMode) => void;
  onNotebookFilterChange: (value: string) => void;
  onToggleTrash: () => void;
  onToggleArchived: () => void;
  onUndoBulkReplace: () => void;
  onRedoBulkReplace: () => void;
}

/** 笔记列表头部（极简）：拆分新建菜单（模板/导入）+ 搜索框 + 筛选与视图叠层。 */
export function NoteListHeaderControls({
  dir,
  loaded,
  notesReady,
  activeNotes,
  trashedCount,
  archivedCount,
  importInputRef,
  verifyInbox,
  dueInbox,
  ignoredDueItems,
  allAuditIssues,
  listQuery,
  tagOptions,
  tagFilter,
  sortMode,
  notebookFilter,
  showTrash,
  showArchived,
  viewError,
  viewNotice,
  hasBulkUndo,
  hasBulkRedo,
  onCreateNote,
  onImportMarkdown,
  onOpenNoteById,
  onMarkVerified,
  onSetDueIgnored,
  onApplyDueAction,
  onRescheduleDue,
  onRemoveAuditIssue,
  onNotice,
  onListQueryChange,
  onRenameTag,
  onDeleteTag,
  onTagFilterChange,
  onSortModeChange,
  onNotebookFilterChange,
  onToggleTrash,
  onToggleArchived,
  onUndoBulkReplace,
  onRedoBulkReplace,
}: NoteListHeaderControlsProps) {
  const [createMenuOpen, setCreateMenuOpen] = useState(false);
  const [filterOpen, setFilterOpen] = useState(false);
  const filterPopoverId = useId();
  const createRootRef = useRef<HTMLDivElement>(null);
  const createMoreRef = useRef<HTMLButtonElement>(null);
  const filterRootRef = useRef<HTMLDivElement>(null);
  const filterTriggerRef = useRef<HTMLButtonElement>(null);

  const notebookOptions = [...new Set(activeNotes.map((n) => n.notebook).filter(Boolean))];
  const activeFilterCount =
    (sortMode !== "recent" ? 1 : 0) +
    (notebookFilter ? 1 : 0) +
    (tagFilter ? 1 : 0) +
    (showTrash ? 1 : 0) +
    (showArchived ? 1 : 0);

  useEffect(() => {
    if (!createMenuOpen) return;
    const onPointerDown = (event: PointerEvent) => {
      if (!createRootRef.current?.contains(event.target as Node | null)) setCreateMenuOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        setCreateMenuOpen(false);
        createMoreRef.current?.focus();
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [createMenuOpen]);

  useEffect(() => {
    if (!filterOpen) return;
    const onPointerDown = (event: PointerEvent) => {
      if (!filterRootRef.current?.contains(event.target as Node | null)) setFilterOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        setFilterOpen(false);
        filterTriggerRef.current?.focus();
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [filterOpen]);

  const resetFilters = () => {
    if (showTrash) onToggleTrash();
    if (showArchived) onToggleArchived();
    if (sortMode !== "recent") onSortModeChange("recent");
    if (notebookFilter) onNotebookFilterChange("");
    if (tagFilter) onTagFilterChange("");
  };

  return (
    <>
      <div className="nv-list-head">
        <h1>笔记</h1>
        <input
          ref={importInputRef}
          type="file"
          className="nv-import-input"
          aria-label="导入 Markdown 文件"
          accept=".md,.markdown,.txt,text/markdown,text/plain"
          onChange={(e) => {
            const file = e.target.files?.[0];
            // 先取文件再清空 input：同一个文件连导两次也要能触发 change。
            if (file) onImportMarkdown(file);
            e.target.value = "";
          }}
        />
        <div
          className="ws-capture-split nv-create-split"
          ref={createRootRef}
          onBlur={(event) => {
            if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setCreateMenuOpen(false);
          }}
        >
          <button
            className="ws-capture"
            type="button"
            onClick={() => {
              setCreateMenuOpen(false);
              onCreateNote();
            }}
            disabled={!loaded}
          >
            <Icon name="plus" size={14} /> 新建笔记
          </button>
          <button
            type="button"
            ref={createMoreRef}
            className="ws-capture ws-capture-more"
            aria-label="更多新建与导入"
            title="从模板新建或导入 Markdown"
            aria-haspopup="menu"
            aria-expanded={createMenuOpen}
            disabled={!loaded}
            onClick={() => setCreateMenuOpen((prev) => !prev)}
          >
            <span className="ws-capture-chevron" aria-hidden="true" />
          </button>
          <div
            className="ws-record-menu nv-create-menu"
            role="menu"
            aria-label="模板与导入"
            hidden={!createMenuOpen}
          >
            {NOTE_TEMPLATES.filter((t) => t.id !== "blank").map((t) => (
              <button
                key={t.id}
                type="button"
                role="menuitem"
                className="ws-record-menu-item"
                disabled={!loaded}
                onClick={() => {
                  setCreateMenuOpen(false);
                  onCreateNote(t.id);
                }}
              >
                <Icon name="note" size={14} />
                <span>{t.label}</span>
              </button>
            ))}
            <div className="ws-record-menu-sep" role="separator" />
            <button
              type="button"
              role="menuitem"
              className="ws-record-menu-item"
              disabled={!loaded}
              title="把 .md / .txt 文件当作笔记导入"
              onClick={() => {
                setCreateMenuOpen(false);
                importInputRef.current?.click();
              }}
            >
              <Icon name="upload" size={14} />
              <span>导入 Markdown</span>
            </button>
          </div>
        </div>
      </div>
      <VerifyInbox
        items={verifyInbox}
        onOpen={(item) => onOpenNoteById(item.noteId)}
        onVerified={onMarkVerified}
      />
      <DueInbox
        items={dueInbox}
        ignored={ignoredDueItems}
        onIgnore={(item) => onSetDueIgnored(item, true)}
        onUnignore={(item) => onSetDueIgnored(item, false)}
        onOpen={onOpenNoteById}
        onDone={(item) => onApplyDueAction(item, "done")}
        onSnooze={(item) => onApplyDueAction(item, "snooze")}
        onReschedule={onRescheduleDue}
      />
      <ReferenceAuditControls
        key={dir}
        scope={dir}
        ready={notesReady}
        issues={allAuditIssues}
        onOpen={onOpenNoteById}
        onRemove={onRemoveAuditIssue}
        onNotice={onNotice}
      />
      <label className="ws-search">
        <Icon name="search" />
        <input
          aria-label="搜索笔记"
          placeholder="搜索标题或正文"
          value={listQuery}
          onChange={(e) => onListQueryChange(e.target.value)}
        />
      </label>
      <div className="nv-controls-row">
        <div className="ws-filter-root" ref={filterRootRef}>
          <button
            type="button"
            ref={filterTriggerRef}
            className={`ws-filter-trigger${activeFilterCount > 0 ? " is-filtered" : ""}`}
            aria-label="筛选"
            aria-haspopup="dialog"
            aria-expanded={filterOpen}
            aria-controls={filterPopoverId}
            onClick={() => setFilterOpen((prev) => !prev)}
          >
            <Icon name="filter" size={13} />
            <span>筛选</span>
            {activeFilterCount > 0 ? (
              <span className="ws-filter-badge" aria-label={`已启用 ${activeFilterCount} 项筛选`}>
                {activeFilterCount}
              </span>
            ) : null}
            <Icon name="down" size={11} />
          </button>

          <div
            id={filterPopoverId}
            className="ws-filter-popover nv-filter-popover"
            role="dialog"
            aria-label="笔记筛选与视图"
            hidden={!filterOpen}
          >
            <div className="ws-filter-popover-head">
              <div className="ws-filter-popover-meta">
                <span className="ws-filter-popover-title">筛选与视图</span>
                <span className="ws-filter-popover-sub">
                  {activeFilterCount > 0 ? `已启用 ${activeFilterCount} 项` : "默认视图"}
                </span>
              </div>
              {activeFilterCount > 0 ? (
                <button type="button" className="ws-filter-reset" onClick={resetFilters}>
                  重置
                </button>
              ) : null}
            </div>

            <div className="ws-filter-popover-sep" role="separator" />
            <div className="nv-view-toggles" role="group" aria-label="笔记视图">
              <button
                type="button"
                className="nv-trash-toggle"
                aria-pressed={showTrash}
                onClick={onToggleTrash}
              >
                {showTrash ? `回收站（${trashedCount}）· 点回笔记` : `回收站（${trashedCount}）`}
              </button>
              <button
                type="button"
                className="nv-archive-toggle"
                aria-pressed={showArchived}
                onClick={onToggleArchived}
              >
                {showArchived ? `已归档（${archivedCount}）· 点回笔记` : `已归档（${archivedCount}）`}
              </button>
            </div>

            <div className="ws-filter-popover-sep" role="separator" />
            <div className="ws-filter-popover-selects">
              <label className="ws-kb-scope nv-sort">
                <span>排序</span>
                <select
                  aria-label="排序方式"
                  value={sortMode}
                  onChange={(e) => onSortModeChange(e.target.value as NoteSortMode)}
                >
                  {(Object.keys(NOTE_SORT_LABELS) as NoteSortMode[]).map((mode) => (
                    <option key={mode} value={mode}>{NOTE_SORT_LABELS[mode]}</option>
                  ))}
                </select>
              </label>
              <label className="ws-kb-scope">
                <span>笔记本</span>
                <select
                  className="nv-notebook-filter"
                  aria-label="按笔记本筛选"
                  value={notebookFilter}
                  onChange={(e) => onNotebookFilterChange(e.target.value)}
                >
                  <option value="">全部笔记本</option>
                  {notebookOptions.map((nb) => (
                    <option key={nb} value={nb ?? ""}>{nb}</option>
                  ))}
                </select>
              </label>
              {tagOptions.length > 0 ? (
                <label className="ws-kb-scope">
                  <span>标签</span>
                  <select
                    className="nv-tag-filter"
                    aria-label="按标签筛选"
                    value={tagFilter}
                    onChange={(e) => onTagFilterChange(e.target.value)}
                  >
                    <option value="">全部标签</option>
                    {tagOptions.map((t) => (
                      <option key={t.tag} value={t.tag}>{`#${t.tag}（${t.count}）`}</option>
                    ))}
                  </select>
                </label>
              ) : null}
            </div>

            {tagOptions.length > 0 ? (
              <>
                <div className="ws-filter-popover-sep" role="separator" />
                <TagAdmin
                  tags={tagOptions}
                  onRename={onRenameTag}
                  onDelete={onDeleteTag}
                />
              </>
            ) : null}
          </div>
        </div>

        {showTrash ? (
          <button type="button" className="nv-view-exit" onClick={onToggleTrash}>
            返回列表
          </button>
        ) : showArchived ? (
          <button type="button" className="nv-view-exit" onClick={onToggleArchived}>
            返回列表
          </button>
        ) : (
          <span className="nv-sort-summary">{NOTE_SORT_LABELS[sortMode]}</span>
        )}
      </div>
      {viewError ? <p className="nv-error" role="alert">{viewError}</p> : null}
      {viewNotice || hasBulkUndo || hasBulkRedo ? (
        <p className="nv-notice" role="status">
          {viewNotice}
          {hasBulkUndo ? (
            <button
              type="button"
              className="nv-undo-replace"
              aria-label="撤销上一次批量替换"
              onClick={onUndoBulkReplace}
            >
              撤销替换
            </button>
          ) : null}
          {hasBulkRedo ? (
            <button
              type="button"
              className="nv-undo-replace"
              aria-label="重做上一次批量替换"
              onClick={onRedoBulkReplace}
            >
              重做替换
            </button>
          ) : null}
        </p>
      ) : null}
    </>
  );
}

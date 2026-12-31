import type { RefObject } from "react";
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

/** 笔记列表头部：新建/导入、模板、核实/到期/体检入口、筛选排序与视图切换。 */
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
  return (
    <>
      <div className="nv-list-head">
        <h1>笔记</h1>
        <button className="ws-primary" type="button" onClick={() => onCreateNote()} disabled={!loaded}>
          <Icon name="plus" size={14} /> 新建笔记
        </button>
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
        <button
          className="ws-bordered"
          type="button"
          onClick={() => importInputRef.current?.click()}
          disabled={!loaded}
          title="把 .md / .txt 文件当作笔记导入"
        >
          导入 Markdown
        </button>
      </div>
      <label className="nv-template">
        <span className="ws-hint">从模板新建</span>
        <select
          aria-label="从模板新建笔记"
          value=""
          disabled={!loaded}
          onChange={(e) => { if (e.target.value) onCreateNote(e.target.value as NoteTemplateId); }}
        >
          <option value="">选择模板…</option>
          {NOTE_TEMPLATES.filter((t) => t.id !== "blank").map((t) => (
            <option key={t.id} value={t.id}>{t.label}</option>
          ))}
        </select>
      </label>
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
      {tagOptions.length > 0 ? (
        <TagAdmin
          tags={tagOptions}
          onRename={onRenameTag}
          onDelete={onDeleteTag}
        />
      ) : null}
      {tagOptions.length > 0 ? (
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
      ) : null}
      <div className="nv-filter-grid">
        <label className="nv-sort">
          <span className="ws-hint">排序</span>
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
        <select
          className="nv-notebook-filter"
          aria-label="按笔记本筛选"
          value={notebookFilter}
          onChange={(e) => onNotebookFilterChange(e.target.value)}
        >
          <option value="">全部笔记本</option>
          {[...new Set(activeNotes.map((n) => n.notebook).filter(Boolean))].map((nb) => (
            <option key={nb} value={nb ?? ""}>{nb}</option>
          ))}
        </select>
      </div>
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

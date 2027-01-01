import { createRef } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { NoteListHeaderControls } from "./NoteListHeaderControls";

const baseProps = {
  dir: "/tmp/notes-test",
  loaded: true,
  notesReady: true,
  notes: [],
  activeNotes: [],
  trashedCount: 1,
  archivedCount: 2,
  importInputRef: createRef<HTMLInputElement>(),
  verifyInbox: [],
  dueInbox: [],
  ignoredDueItems: [],
  allAuditIssues: [],
  listQuery: "",
  tagOptions: [{ tag: "复盘", count: 3 }],
  tagFilter: "",
  sortMode: "recent" as const,
  notebookFilter: "",
  showTrash: false,
  showArchived: false,
  viewError: "",
  viewNotice: "",
  hasBulkUndo: false,
  hasBulkRedo: false,
  onCreateNote: () => {},
  onImportMarkdown: () => {},
  onOpenNoteById: () => {},
  onMarkVerified: () => {},
  onSetDueIgnored: () => {},
  onApplyDueAction: () => {},
  onRescheduleDue: () => {},
  onRemoveAuditIssue: () => {},
  onNotice: () => {},
  onListQueryChange: () => {},
  onRenameTag: () => {},
  onDeleteTag: () => {},
  onTagFilterChange: () => {},
  onSortModeChange: () => {},
  onNotebookFilterChange: () => {},
  onToggleTrash: () => {},
  onToggleArchived: () => {},
  onUndoBulkReplace: () => {},
  onRedoBulkReplace: () => {},
};

describe("NoteListHeaderControls 极简列表头", () => {
  it("模板与导入收纳进新建拆分菜单，默认 hidden", () => {
    const html = renderToStaticMarkup(<NoteListHeaderControls {...baseProps} />);
    expect(html).toContain("新建笔记");
    expect(html).toContain('aria-label="更多新建与导入"');
    expect(html).toMatch(/class="ws-record-menu nv-create-menu"[^>]*hidden/);
    expect(html).toContain("日记");
    expect(html).toContain("导入 Markdown");
    expect(html).toContain('aria-label="导入 Markdown 文件"');
    expect(html).not.toContain('aria-label="从模板新建笔记"');
  });

  it("筛选、排序、回收站/已归档与标签整理收进筛选叠层", () => {
    const html = renderToStaticMarkup(<NoteListHeaderControls {...baseProps} />);
    expect(html).toContain('aria-label="筛选"');
    expect(html).toContain('aria-expanded="false"');
    expect(html).toMatch(/class="ws-filter-popover nv-filter-popover"[^>]*hidden/);
    expect(html).toContain("回收站（1）");
    expect(html).toContain("已归档（2）");
    expect(html).toContain('aria-label="排序方式"');
    expect(html).toContain('aria-label="按笔记本筛选"');
    expect(html).toContain("整理标签（1 个）");
    expect(html).toContain("最近编辑");
  });

  it("启用视图或筛选条件时显示计数徽标、重置与返回列表入口", () => {
    const html = renderToStaticMarkup(
      <NoteListHeaderControls
        {...baseProps}
        sortMode="title"
        tagFilter="复盘"
        showArchived
      />,
    );
    expect(html).toContain('aria-label="已启用 3 项筛选"');
    expect(html).toContain(">重置</button>");
    expect(html).toContain(">返回列表</button>");
  });
});

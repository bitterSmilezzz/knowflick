import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  addNoteToKnowledgeBase,
  createKnowledgeBaseNamed,
  readNoteMedia,
  deleteNoteById,
  duplicateNoteById,
  exportNoteMarkdown,
  exportNotesBundle,
  bulkReplaceInNotes,
  bulkUndoInNotes,
  writeNoteBodies,
  addTagsToNotesById,
  removeTagsFromNotesById,
  renameTagInNotes,
  deleteTagInNotes,
  moveNotesToNotebookById,
  readNoteHistory,
  readNoteRevision,
  readIgnoredDue,
  readNotes,
  removeNoteFromKnowledgeBase,
  restoreNoteById,
  saveNote,
  writeIgnoredDue,
} from "./repository";
import {
  archivedNotes,
  createNoteDraft,
  listNotes,
  noteKbIds,
  searchNotes,
  type KnowledgeBase,
  type Note,
  type NoteRevision,
  type NoteRevisionSummary,
  type NotesState,
} from "../../domain/note";
import { emptyNotesState } from "../../domain/note";
import { noteImagePaths } from "../../domain/noteImages";
import {
  NoteSession,
  clearDraftMirror,
  persistDraftMirror,
  readDraftMirror,
  type SessionIo,
} from "./noteSession";
import { registerNotesDraftFlusher } from "./backupCollect";
import { OCRPanel } from "./OCRPanel";
import { NoteAliasesPanel } from "./NoteAliasesPanel";
import { VerificationPanel } from "./VerificationPanel";
import { LocalGraphPanel } from "./LocalGraphPanel";
import { enqueueOCR, type RawMaterial } from "../../shell/store";
import { userError } from "./userError";
import {
  applyNoteReference,
  excerptOf,
  type ReferenceSource,
  type ReferenceSourceKind,
} from "../../domain/noteReference";
import { MARKDOWN_ACTIONS, applyMarkdownAction, type MarkdownAction } from "../../domain/markdownEdit";
import { findBacklinks } from "../../domain/noteBacklink";
import { auditReferences, referenceIssueText, removeReferenceFromBody, type ReferenceIssue } from "../../domain/referenceAudit";
import { NOTE_SORT_LABELS, sortNotes, type NoteSortMode } from "../../domain/noteSort";
import { insertLink, insertTable, type TextSelection } from "../../domain/markdownBlocks";
import { noteFromMarkdown } from "../../domain/noteImport";
import { collectNoteTags, filterByTag } from "../../domain/noteTags";
import { TagAdmin } from "./TagAdmin";
import { countNoteText, findMatches, replaceAllMatches } from "../../domain/noteFind";
import { bulkReplaceTotals, planBulkReplace, type BulkReplaceHit } from "../../domain/noteBulkReplace";
import { bulkRedoTotals, bulkUndoTotals, planBulkRedo, planBulkUndo } from "../../domain/noteBulkUndo";
import { countNoteTodos, parseNoteTodos, toggleNoteTodo } from "../../domain/noteTodo";
import { dueStateOf, dueSummary, todoTextWithoutDue, todosWithDue } from "../../domain/noteDue";
import { collectDueTodos, type DueTodoItem } from "../../domain/dueInbox";
import { rescheduleTodoInBody, snoozeTodoInBody } from "../../domain/noteDueAction";
import { addIgnoredDue, pruneIgnoredDue, removeIgnoredDue, splitIgnoredDue } from "../../domain/dueIgnore";
import { attachmentKindOf } from "../../domain/attachmentKind";
import { insertAttachmentRef, insertMarkdownBlock } from "../../domain/noteAttachmentInsert";
import {
  blockReferenceLine,
  blockSelection,
  pastedBlockReference,
  rebindBlockReference,
  resolveBlockReference,
  setBlockReferenceEmbed,
} from "../../domain/blockReference";
import { canRedo, canUndo, emptyHistory, recordEdit, redoEdit, undoEdit, type EditHistory } from "../../domain/editHistory";
import { deleteTableColumn, deleteTableRow, findTableAt, insertTableColumn, insertTableRow, setTableCell, setTableColumnAlign, tableCellAt } from "../../domain/tableOps";
import { parseInk, type InkDocument } from "../../domain/ink";
import {
  NOTE_TEMPLATES,
  findNoteTemplate,
  instantiateTemplate,
  type NoteTemplateId,
} from "../../domain/noteTemplate";
import { Icon } from "./Icon";
import { useDeleteConfirm } from "./useDeleteConfirm";
import { MarkdownRenderer } from "./MarkdownRenderer";
import { NoteBacklinks } from "./NoteBacklinks";
import { ReferenceAuditControls } from "./ReferenceAuditControls";
import { DueInbox } from "./DueInbox";
import { NoteSearchPreview } from "./NoteSearchPreview";
import { BulkReplacePreview } from "./BulkReplacePreview";
import { VerifyInbox } from "./VerifyInbox";
import { collectVerifyItems, type VerifyInboxItem } from "../../domain/verifyInbox";
import { markLineVerified } from "../../domain/noteVerify";

/**
 * 笔记工作面（R1 首个纵向切片）——契约见 docs/NOTES_MODEL.md「界面契约」：
 * 新建直接可写、停止输入自动保存、重启后内容在、可加入知识库、
 * 全文搜索命中正文、删除进回收站。不需要 AI。
 *
 * 保存并发由每篇笔记一个 NoteSession 拥有（T01）：修订基线、草稿、
 * 元数据补丁、冲突态都收敛在会话里——编辑器只显示会话快照，
 * 冲突时不自动覆盖（KF-002），属性与正文同一份组合状态（KF-004）。
 */

/** 首屏渲染行数。与 Workspace 的 visibleCount 同步：两处都是「一页 60 行 + 加载更多」。 */
const NOTES_PAGE = 60;

type SaveStatus = "clean" | "dirty" | "saving" | "conflict" | "error";

/** data-save-status 对外的值是稳定契约（冒烟测试断言 `saved`）。 */
const STATUS_ATTR: Record<SaveStatus, string> = {
  clean: "saved",
  saving: "saving",
  dirty: "dirty",
  conflict: "conflict",
  error: "error",
};
const STATUS_LABEL: Record<SaveStatus, string> = {
  clean: "已保存",
  saving: "保存中…",
  dirty: "未保存",
  conflict: "内容冲突",
  error: "保存失败",
};

interface AttachableMedia {
  /** 库内相对路径（media/...），正文引用用的就是它。 */
  path: string;
  /** 界面选择列表里显示的标题。 */
  label: string;
}

interface Props {
  dir: string;
  /** 有媒体附件的素材（库内路径+标题）：「插入附件引用」的选项来源。 */
  attachableMedia: AttachableMedia[];
  /** Workspace 用最新快照来导出备份；笔记状态由本视图自治加载。 */
  onStateChange?: (state: NotesState) => void;
  /** T13/G01：外部（如全局搜索命中）要求打开的笔记 id。 */
  openNoteId?: string | null;
  /** 素材列表：引用可以指向素材（多来源引用），过期判定也要看素材正文。 */
  materials?: RawMaterial[];
  onOpenMaterial?: (id: string) => void;
  /** 选择并保存图片，返回库内相对路径。 */
  onAddAttachment?: () => Promise<string | null>;
  listShown?: boolean;
  onOpenEditor?: () => void;
  /** 识别模块开关（official-image-ocr）：关闭时笔记图片的识别面板说明去哪里开。 */
  ocrEnabled?: boolean;
}

export function NotesView({ dir, attachableMedia, onStateChange, openNoteId, materials = [], onOpenMaterial, onAddAttachment, listShown = true, onOpenEditor, ocrEnabled = false }: Props) {
  const [state, setState] = useState<NotesState>(emptyNotesState);
  const [loaded, setLoaded] = useState(false);
  const [notesReadFor, setNotesReadFor] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  // 多选（Cmd/Ctrl/Shift + 点击）与「全部知识」列表同一套手势；批量移动是 B03 的最后一块。
  const [batchIds, setBatchIds] = useState<ReadonlySet<string>>(() => new Set());
  const [batchNotebook, setBatchNotebook] = useState("");
  const [batchTags, setBatchTags] = useState("");
  const [tableCellValue, setTableCellValue] = useState("");
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  // 待办清单从正文现算：正文是唯一真相，待办状态跟着保存、跟着备份、跟着导出。
  const [status, setStatus] = useState<SaveStatus>("clean");
  const [statusNote, setStatusNote] = useState("");
  const [metaValues, setMetaValues] = useState<{ notebook: string | null; tags: string[]; excludeFromProfile: boolean }>({
    notebook: null,
    tags: [],
    excludeFromProfile: false,
  });
  const [listQuery, setListQuery] = useState("");
  const [notebookFilter, setNotebookFilter] = useState("");
  const [showTrash, setShowTrash] = useState(false);
  // 归档是「收起来但不删」，与回收站并列但语义不同（B03）。
  const [showArchived, setShowArchived] = useState(false);
  const [kbFormOpen, setKbFormOpen] = useState(false);
  // T13/G01：应用引用——从别的笔记选一段，插进当前笔记（可回原件）。
  const [refPickerOpen, setRefPickerOpen] = useState(false);
  const [refQuery, setRefQuery] = useState("");
  const [kbName, setKbName] = useState("");
  const [viewError, setViewError] = useState("");
  // 成功回执（复制/导出）：与错误分开，别把做成的事显示成红色告警。
  const [viewNotice, setViewNotice] = useState("");
  // 修订历史：null=还没读；[]=读了但是没有（或不支持）。两者不能混为一谈。
  // `null` 只表示「还没读」；读不到（浏览器体验没有修订表）另用一个标记，
  // 否则桌面端在读完之前会短暂显示「浏览器体验不保存修订历史」这句假话。
  const [historyEntries, setHistoryEntries] = useState<NoteRevisionSummary[] | null>(null);
  const [historyUnavailable, setHistoryUnavailable] = useState(false);
  const [historyBusy, setHistoryBusy] = useState(false);
  const [previewRevision, setPreviewRevision] = useState<NoteRevision | null>(null);
  // 两段式恢复：先点「恢复」，按钮变成「确认恢复」，再点才真的覆盖当前内容。
  const [restoreArmed, setRestoreArmed] = useState<number | null>(null);
  // 查找替换（B01）：在正文里找得到、跳得到、改得掉，比「自己按 Ctrl+F 找浏览器搜索」强。
  const [findOpen, setFindOpen] = useState(false);
  const [findQuery, setFindQuery] = useState("");
  const [replaceText, setReplaceText] = useState("");
  const [findIndex, setFindIndex] = useState(0);
  // 首屏只渲染一页：几千篇笔记时把每一行都挂到 DOM 上，光是建节点就够卡住界面了。
  // 与「全部知识」列表同一口径（那里是 60），改口径时两处一起改。
  const [visibleCount, setVisibleCount] = useState(NOTES_PAGE);
  // 排序只影响列表顺序，不动库里的内容；默认保持原来的「置顶 + 最近编辑」。
  const [sortMode, setSortMode] = useState<NoteSortMode>("recent");
  const importInputRef = useRef<HTMLInputElement | null>(null);
  // 表格列名与链接网址：插到正文里的两处输入。
  const [tableColumns, setTableColumns] = useState("");
  const [linkUrl, setLinkUrl] = useState("");
  // 批量替换的预览清单：非空时覆盖在编辑区上方，确认后才写库。
  const [bulkPreview, setBulkPreview] = useState<{ hits: BulkReplaceHit[]; query: string } | null>(null);
  // 上一次批量替换的撤销凭据（替换前的正文）：有它才显示「撤销替换」。
  const [bulkUndo, setBulkUndo] = useState<{ id: string; previousBody: string }[] | null>(null);
  // 撤销之后才有的重做凭据：`undoBody` 是替换后的正文，`restoredBody` 是撤销写回的正文。
  const [bulkRedo, setBulkRedo] = useState<{ id: string; undoBody: string; restoredBody: string }[] | null>(null);
  // 标签筛选：与笔记本筛选并列，两个维度可以叠加。
  const [tagFilter, setTagFilter] = useState("");
  const tagOptions = useMemo(() => collectNoteTags(listNotes(state)), [state]);

  // 正文 textarea 的引用：查找定位要在这里设置选区。
  const bodyRef = useRef<HTMLTextAreaElement | null>(null);
  const findInputRef = useRef<HTMLInputElement | null>(null);
  const sessionsRef = useRef<Map<string, NoteSession>>(new Map());
  const dirRef = useRef(dir);
  dirRef.current = dir;
  const selectedIdRef = useRef<string | null>(null);
  /** 会话 io：仓储绑定当前 dir；草稿镜像走 localStorage（尽力而为）。 */
  const ioRef = useRef<SessionIo>({
    save: (note, base) => saveNote(note, base, dirRef.current),
    persistDraft: persistDraftMirror,
    clearDraft: clearDraftMirror,
  });

  // 换筛选/换查询就回到第一页：否则「加载更多」之后换个词搜索，会莫名其妙地渲染一大截。
  useEffect(() => {
    setVisibleCount(NOTES_PAGE);
  }, [listQuery, showTrash, showArchived, notebookFilter]);

  const activeNotes = useMemo(() => listNotes(state), [state]);
  const referenceNotes = useMemo(
    () => new Map(state.notes.filter((note) => !note.isDeleted).map((note) => [note.id, note])),
    [state.notes],
  );
  // 待办（B10）从正文现算：正文是唯一真相，不另存一份勾选状态。
  const todos = useMemo(() => parseNoteTodos(body), [body]);
  // 到期概览（B10）：日期写在正文里，这里只算「逾期/今天」并列出最近几件。
  const due = useMemo(() => dueSummary(body), [body]);
  const dueItems = useMemo(() => todosWithDue(todos).slice(0, 5), [todos]);
  const todoCount = useMemo(() => countNoteTodos(todos), [todos]);
  // 勾选一条待办：只改那一行，其余正文不动。
  const toggleTodo = (line: number) => {
    const out = toggleNoteTodo(body, line);
    if (!out.changed) return;
    onEdit(title, out.body);
  };
  const trashedNotes = useMemo(
    // 归档过的笔记删掉也要能进回收站恢复：两个维度是独立的。
    () => listNotes(state, { includeDeleted: true, includeArchived: true }).filter((n) => n.isDeleted),
    [state]
  );
  const archivedList = useMemo(() => archivedNotes(state), [state]);
  const visible = useMemo(() => {
    const base = listQuery.trim()
      ? searchNotes(state, listQuery)
      : showTrash
        ? trashedNotes
        : showArchived
          ? archivedList
          : activeNotes;
    const byNotebook = notebookFilter ? base.filter((n) => n.notebook === notebookFilter) : base;
    const filtered = tagFilter ? filterByTag(byNotebook, tagFilter) : byNotebook;
    // 排序在过滤之后：切换排序不会改变「有哪些笔记」，只改顺序。
    return sortMode === "recent" ? filtered : sortNotes(filtered, sortMode);
  }, [state, listQuery, showTrash, showArchived, activeNotes, trashedNotes, archivedList, notebookFilter, sortMode, tagFilter]);
  const selected = state.notes.find((n) => n.id === selectedId) ?? null;

  const refresh = useCallback(async () => {
    try {
      const snapshotDir = dirRef.current;
      const next = await readNotes(snapshotDir);
      setState(next);
      setNotesReadFor(snapshotDir);
      onStateChange?.(next);
      return next;
    } catch (e) {
      setViewError(`读取笔记失败：${String(e)}`);
      return null;
    } finally {
      setLoaded(true);
    }
  }, [onStateChange]);
  const refreshRef = useRef(refresh);
  refreshRef.current = refresh;

  const currentSession = useCallback(
    () => (selectedIdRef.current ? sessionsRef.current.get(selectedIdRef.current) ?? null : null),
    []
  );

  /**
   * 把所有未落库的会话冲一遍，返回「是否全部干净」（2026-12-15 审查）。
   *
   * 为什么需要：批量替换 / 撤销 / 重做 / 导出备份原先只看当前会话或直接清空
   * `sessionsRef`。后台还开着别的脏会话时，清空就是**静默丢稿**（只剩 localStorage
   * 镜像那条恢复线索）；而用列表快照写库会把刚改的内容冲掉。
   * 冲刷失败的（冲突 / 保存失败）不硬写：返回 false，由调用方如实拒绝。
   */
  const flushAllDirtySessions = useCallback(async () => {
    const dirty = [...sessionsRef.current.values()].filter((s) => s.isDirty);
    for (const s of dirty) {
      try {
        await s.flush();
      } catch {
        // 失败原因留在会话相态里（conflict / error），下面按 isDirty 统一判断。
      }
    }
    return [...sessionsRef.current.values()].every((s) => !s.isDirty);
  }, []);

  // 笔记内图片的识别面板用它：当前会话的 id 与正文里的图片引用。
  const noteSession = currentSession();
  const noteImages = useMemo(() => noteImagePaths(body), [body]);

  /** 会话相态 → 状态条。只对当前选中的会话生效（后台会话的状态留在会话里）。 */
  const syncFromSession = useCallback((s: NoteSession) => {
    const snap = s.snapshot();
    setStatus(snap.phase);
    if (snap.phase === "conflict") {
      setStatusNote(
        `内容已在别处更新（当前修订 ${snap.conflictRevision}）。本地草稿仍保留，继续输入不会自动覆盖。`
      );
    } else if (snap.phase === "error") {
      setStatusNote(`保存失败：${snap.errorMessage ?? "未知错误"}。内容还在，稍后重试即可。`);
    } else {
      setStatusNote("");
    }
  }, []);

  /** 会话相态变化：当前编辑中的同步状态条；有会话落库完成就刷新列表。 */
  const attachSession = useCallback(
    (s: NoteSession) => {
      s.onChange = () => {
        if (selectedIdRef.current === s.noteId) syncFromSession(s);
        if (s.snapshot().phase === "clean") void refreshRef.current();
      };
    },
    [syncFromSession]
  );

  useEffect(() => {
    setLoaded(false);
    setSelectedId(null);
    selectedIdRef.current = null;
    for (const s of sessionsRef.current.values()) s.disposeTimer();
    sessionsRef.current.clear();
    void refresh();
  }, [refresh]);


  // 外部改动（MCP、备份恢复、另一窗口）——只在编辑器干净时同步列表：
  // 脏草稿不打扰，等保存时由修订冲突兜底（会话负责拦住，不静默覆盖）。
  useEffect(() => {
    const onChange = () => {
      const s = currentSession();
      if (!s || !s.isDirty) void refresh();
    };
    window.addEventListener("knowflick:library-changed", onChange);
    return () => window.removeEventListener("knowflick:library-changed", onChange);
  }, [currentSession]);

  // 卸载 / 关窗前尽力冲一次未保存的改动。beforeunload 里的异步保存不是
  // 已持久化证明——每次编辑都已写 localStorage 草稿镜像，意外退出后
  // 重新打开这篇笔记会恢复镜像（「已恢复上次未保存的草稿」）。
  useEffect(() => {
    const flush = () => {
      const s = currentSession();
      if (s && s.isDirty) void s.flush();
    };
    window.addEventListener("beforeunload", flush);
    return () => {
      window.removeEventListener("beforeunload", flush);
      flush();
    };
  }, [currentSession]);

  // 导出备份前的草稿处置（T03）：把当前脏会话的冲刷权交给备份采集——
  // 冲刷结果如实上报，保存失败/冲突时回执不得声称「完整备份」。
  useEffect(() => {
    registerNotesDraftFlusher(async () => {
      // 备份采集读的是库：**所有**脏会话都要先落库，不只是当前打开的那篇。
      // 只冲当前会话时，后台会话的草稿不会进备份，回执却仍说「完整备份」（2026-12-15 审查）。
      const dirty = [...sessionsRef.current.values()].filter((s) => s.isDirty);
      if (dirty.length === 0) return { attempted: false, saved: true };
      let saved = true;
      for (const s of dirty) {
        try {
          const snap = await s.flush();
          if (snap.dirty || snap.phase === "error") saved = false;
        } catch {
          saved = false;
        }
      }
      return { attempted: true, saved };
    });
    return () => registerNotesDraftFlusher(null);
  }, []);

  const openNote = useCallback(
    (note: Note) => {
      onOpenEditor?.();
      // 点的是正打开的这篇：什么都不动——重置会把未保存的草稿盖回旧内容。
      if (note.id === selectedIdRef.current) return;
      // 切走前冲掉上一篇的脏草稿（后台冲刷；结果与冲突都留在那个会话里）。
      const prev = currentSession();
      if (prev && prev.isDirty && prev.snapshot().phase !== "conflict") void prev.flush();

      let s = sessionsRef.current.get(note.id) ?? null;
      if (
        s &&
        s.snapshot().phase === "clean" &&
        note.currentRevision !== s.snapshot().note.currentRevision
      ) {
        // 会话干净而列表已更新（外部改过）：旧会话没有要保留的东西，换成新基线。
        s.disposeTimer();
        sessionsRef.current.delete(note.id);
        s = null;
      }
      let restoredHint = "";
      if (!s) {
        s = new NoteSession(note, ioRef.current);
        sessionsRef.current.set(note.id, s);
        attachSession(s);
        // 崩溃/意外退出留下的草稿镜像 ≠ 服务器内容 → 恢复成脏草稿（自动保存接力）。
        const mirror = readDraftMirror(note.id);
        if (mirror && (mirror.title !== note.title || mirror.bodyMd !== note.bodyMd)) {
          s.restoreDraft(mirror.title, mirror.bodyMd);
          restoredHint = "已恢复上次未保存的草稿";
        }
      }
      const snap = s.snapshot();
      selectedIdRef.current = note.id;
      setSelectedId(note.id);
      setTitle(snap.draft.title);
      setBody(snap.draft.bodyMd);
      setMetaValues({ notebook: snap.note.notebook, tags: [...snap.note.tags], excludeFromProfile: snap.note.excludeFromProfile });
      syncFromSession(s);
      if (restoredHint) setStatusNote(restoredHint);
      setViewError("");
    },
    [attachSession, currentSession, onOpenEditor, syncFromSession]
  );

  // T13/G01：全局搜索命中笔记后跳到笔记页——按 id 定位并打开那篇。
  const pendingOpenRef = useRef<string | null>(null);
  useEffect(() => {
    if (!openNoteId) return;
    pendingOpenRef.current = openNoteId;
  }, [openNoteId]);
  useEffect(() => {
    if (!loaded || !pendingOpenRef.current) return;
    const target = state.notes.find((n) => n.id === pendingOpenRef.current);
    if (!target) return;
    pendingOpenRef.current = null;
    openNote(target);
  }, [loaded, state.notes, openNote]);

  /**
   * 新建笔记；给了模板就先摆好标题与骨架。
   *
   * 模板只在用户点选那一刻起作用：**没有定时任务、不会自动堆积空笔记**。
   * 模板内容通过 `session.edit` 走正常编辑路径，因此照常自动保存、推进修订。
   */
  const createNote = useCallback((templateId: NoteTemplateId = "blank", preset?: { title: string; body: string }) => {
    const prev = currentSession();
    if (prev && prev.isDirty && prev.snapshot().phase !== "conflict") void prev.flush();
    onOpenEditor?.();
    const draft = createNoteDraft();
    const s = new NoteSession(draft, ioRef.current);
    sessionsRef.current.set(draft.id, s);
    attachSession(s);
    selectedIdRef.current = draft.id;
    setSelectedId(draft.id);
    setMetaValues({ notebook: null, tags: [], excludeFromProfile: false });
    setStatusNote("");
    setViewError("");
    const tpl = preset ?? instantiateTemplate(templateId);
    if (templateId === "blank" && !preset) {
      setTitle("");
      setBody("");
      setStatus("dirty");
    } else {
      // 模板内容进会话：照常自动保存，不是「先写进 local state 再假装保存过」。
      s.edit(tpl.title, tpl.body);
      setTitle(tpl.title);
      setBody(tpl.body);
      setStatus("dirty");
      setViewNotice(preset ? "已导入文件" : `已按「${findNoteTemplate(templateId).label}」模板新建`);
    }
    // 空笔记先不落库：等第一段内容进来再保存，避免堆积空笔记。
  }, [attachSession, currentSession, onOpenEditor]);

  /** 导入 Markdown：读文件 → 变成「标题 + 正文」→ 走新建笔记的同一条路径（自动保存）。 */
  const importMarkdown = useCallback(async (file: File) => {
    try {
      const text = await file.text();
      const { title: importedTitle, body: importedBody } = noteFromMarkdown(text, file.name);
      createNote("blank", { title: importedTitle, body: importedBody });
      setViewNotice(`已导入「${file.name}」`);
    } catch (e) {
      setViewError(`导入失败：${String(e)}`);
    }
  }, [createNote]);

  /**
   * 正文的撤销/重做栈（B01）。
   *
   * 为什么要自己做：**浏览器原生撤销在受控 textarea 上不可靠**——React 每次把 value 写回，
   * 原生 undo 栈会与它打架，用户按 Ctrl+Z 有时撤销了、有时什么都没发生。
   * 自己维护一份历史：行为稳定，也能断言。
   */
  const [editHistory, setEditHistory] = useState<EditHistory>(emptyHistory());
  const historyRef = useRef<EditHistory>(emptyHistory());
  /**
   * 正文改动的**唯一入口**。
   *
   * 所有编辑动作（打字、加粗、插表格、改待办…）都走这里，所以历史只需要在这一处记。
   * `skipHistory` 给撤销/重做自己用——它们不该再往历史里记一笔。
   */
  const onEdit = (nextTitle: string, nextBody: string, options?: { skipHistory?: boolean }) => {
    const s = currentSession();
    if (!s) return;
    const draft = s.snapshot().draft;
    if (!options?.skipHistory && (nextTitle !== draft.title || nextBody !== draft.bodyMd)) {
      const next = recordEdit(historyRef.current, { body: draft.bodyMd, title: draft.title });
      historyRef.current = next;
      setEditHistory(next);
    }
    setTitle(nextTitle);
    setBody(nextBody);
    s.edit(nextTitle, nextBody);
  };

  /** 撤销一步：把历史里的上一版写回（不记历史）。 */
  const undoEditStep = () => {
    const out = undoEdit(historyRef.current, { body, title });
    if (!out) return;
    historyRef.current = out.history;
    setEditHistory(out.history);
    onEdit(out.snapshot.title, out.snapshot.body, { skipHistory: true });
  };

  /** 重做一步：与撤销对称。 */
  const redoEditStep = () => {
    const out = redoEdit(historyRef.current, { body, title });
    if (!out) return;
    historyRef.current = out.history;
    setEditHistory(out.history);
    onEdit(out.snapshot.title, out.snapshot.body, { skipHistory: true });
  };

  const del = useDeleteConfirm(async (target: string) => {
    try {
      await deleteNoteById(target, dirRef.current);
      const s = sessionsRef.current.get(target);
      if (s) {
        s.discard();
        sessionsRef.current.delete(target);
      }
      if (selectedIdRef.current === target) {
        selectedIdRef.current = null;
        setSelectedId(null);
      }
      await refresh();
    } catch (e) {
      setViewError(`移入回收站失败：${String(e)}`);
    }
  });

  const doRestore = async (id: string) => {
    try {
      await restoreNoteById(id, dirRef.current);
      await refresh();
    } catch (e) {
      setViewError(`恢复失败：${String(e)}`);
    }
  };

  /**
   * 置顶 / 归档都是**元数据**：契约上不追加修订（docs/NOTES_MODEL.md）。
   *
   * 这篇笔记正开着就用会话补丁（保存队列与状态条一起走）；没开着（列表行上的动作）
   * 就直接按当前修订保存一次——两条路都经由同一个 upsert 语义，不额外发明入口。
   */
  /**
   * 引用体检的「就地删除」：把指向目标的那一段引用从正文里拿掉。
   *
   * 打开的笔记走会话（正常自动保存 + 推进修订）；没打开的走 `saveNote`，同样产生新修订——
   * 删除是可回退的：旧内容仍在修订历史里。
   */
  const removeAuditIssue = async (issue: ReferenceIssue) => {
    const note = state.notes.find((n) => n.id === issue.noteId);
    if (!note) return;
    const { body: nextBody, removed } = removeReferenceFromBody(note.bodyMd, issue.targetId, issue.referenceKey);
    if (removed === 0) {
      setViewError("没有找到这条引用——可能已经被删掉了。");
      return;
    }
    const session = sessionsRef.current.get(note.id);
    if (session) {
      session.edit(note.title, nextBody);
      if (selectedId === note.id) {
        setTitle(note.title);
        setBody(nextBody);
      }
      return;
    }
    try {
      await saveNote({ ...note, bodyMd: nextBody }, note.currentRevision, dirRef.current);
      await refresh();
    } catch (e) {
      setViewError(`删除这条引用失败：${String(e)}`);
    }
  };

  const patchNoteMeta = async (id: string, patch: { isPinned?: boolean; archivedAt?: number | null }) => {
    const session = sessionsRef.current.get(id);
    if (session) {
      session.patchMeta(patch);
      return;
    }
    const note = state.notes.find((n) => n.id === id);
    if (!note) return;
    try {
      await saveNote({ ...note, ...patch }, note.currentRevision, dirRef.current);
      await refresh();
    } catch (e) {
      setViewError(`更新笔记属性失败：${String(e)}`);
    }
  };
  /** 当前选区（textarea 没有就按光标在末尾）。 */
  const currentSelection = (): TextSelection => {
    const el = bodyRef.current;
    const text = currentSession()?.snapshot().draft.bodyMd ?? body;
    const start = el?.selectionStart ?? text.length;
    const end = el?.selectionEnd ?? start;
    return { text, start, end };
  };

  /** 插入一段块内容（表格 / 链接）：改完照常自动保存，选区落在新内容上。 */
  const applyBlock = (next: TextSelection) => {
    const session = currentSession();
    if (!session) return;
    const draft = session.snapshot().draft;
    if (next.text === draft.bodyMd) return;
    onEdit(draft.title, next.text);
    window.requestAnimationFrame(() => {
      const target = bodyRef.current;
      if (!target || currentSession() !== session) return;
      target.focus();
      target.setSelectionRange(next.start, next.end);
    });
  };

  const copyBlockReference = async () => {
    if (!selectedId) return;
    const line = blockReferenceLine({ id: selectedId, title, bodyMd: body, kind: "note" }, currentSelection());
    setViewNotice("");
    if (!line) {
      setViewError("请选择同一个正文块内的文字，再复制块引用。");
      return;
    }
    setViewError("");
    try {
      await navigator.clipboard.writeText(line);
      setViewNotice("已复制块引用，可粘贴到另一篇笔记的正文。");
    } catch {
      setViewError("无法访问剪贴板，块引用未复制。");
    }
  };

  /**
   * 改光标所在单元格的文字（B01）。
   *
   * 输入框的值来自 `tableCellAt`（预填当前内容），改完写回那一格；
   * 分隔行不能改——如实说明原因，而不是静默不动。
   */
  const editTableCell = () => {
    const selection = currentSelection();
    const cell = tableCellAt(selection);
    if (!cell) {
      setViewError("光标不在表格的某个格子里（分隔行不能编辑）。");
      return;
    }
    setViewError("");
    applyBlock(setTableCell(selection, tableCellValue));
  };

  /**
   * 表格行列增删（B01）：光标必须先在表格里，否则如实说没找到表格。
   *
   * 与插入表格走同一条 applyBlock 路径（自动保存 + 光标定位），
   * 所以增删之后光标还在刚才那一带，可以连续操作。
   */
  const tableOp = (op: "rowAbove" | "rowBelow" | "rowDelete" | "colLeft" | "colRight" | "colDelete") => {
    const selection = currentSelection();
    const table = findTableAt(selection.text, selection.start);
    if (!table) {
      setViewError("光标不在表格里。把光标放进表格的某一行再试。");
      return;
    }
    setViewError("");
    if (op === "rowAbove") applyBlock(insertTableRow(selection, "above"));
    else if (op === "rowBelow") applyBlock(insertTableRow(selection, "below"));
    else if (op === "rowDelete") {
      const next = deleteTableRow(selection);
      if (next.text === selection.text) {
        setViewError("表头与分隔行不能删——删了这张表就不成立了。");
        return;
      }
      applyBlock(next);
    } else if (op === "colLeft") applyBlock(insertTableColumn(selection, "left"));
    else if (op === "colRight") applyBlock(insertTableColumn(selection, "right"));
    else {
      const next = deleteTableColumn(selection);
      if (next.text === selection.text) {
        setViewError("只剩一列了，不能再删。");
        return;
      }
      applyBlock(next);
    }
  };

  /** 插入表格：列名用逗号分隔，至少两列。 */
  const insertTableBlock = (columnsRaw: string) => {
    const columns = columnsRaw.split(/[,，]/).map((c) => c.trim()).filter(Boolean);
    if (columns.length < 2) {
      setViewError("表格至少要两列——用逗号把列名分开。");
      return;
    }
    applyBlock(insertTable(currentSelection(), columns));
  };

  /** 插入链接：URL 必填；文字用选区里的内容（没选中就用 URL）。 */
  const insertLinkBlock = (url: string) => {
    const trimmed = url.trim();
    if (!trimmed) {
      setViewError("链接要填网址。");
      return;
    }
    applyBlock(insertLink(currentSelection(), trimmed));
  };

  /** 编辑动作：按当前选区加/去 Markdown 标记，走同一条 onEdit 保存路径。 */
  const applyMarkdownButton = (action: MarkdownAction) => {
    const el = bodyRef.current;
    const next = applyMarkdownAction(
      { text: body, start: el?.selectionStart ?? body.length, end: el?.selectionEnd ?? body.length },
      action
    );
    if (next.text === body) return;
    onEdit(title, next.text);
    // 受控组件重渲染后选区会丢，下一帧再设回去（用户接着敲就行）。
    window.requestAnimationFrame(() => {
      const target = bodyRef.current;
      if (!target) return;
      target.focus();
      target.setSelectionRange(next.start, next.end);
    });
  };

  /** 正文里的查找与替换：定位用 textarea 的选区，替换走同一条 onEdit 保存路径。 */
  const selectMatch = (at: number) => {
    const el = bodyRef.current;
    if (!el) return;
    el.focus();
    el.setSelectionRange(at, at + findQuery.length);
  };

  const gotoMatch = (delta: number) => {
    const hits = findMatches(body, findQuery);
    if (hits.length === 0) return;
    const next = (findIndex + delta + hits.length) % hits.length;
    setFindIndex(next);
    selectMatch(hits[next]);
  };

  const replaceOne = () => {
    const hits = findMatches(body, findQuery);
    if (hits.length === 0) return;
    const at = hits[Math.min(findIndex, hits.length - 1)];
    onEdit(title, `${body.slice(0, at)}${replaceText}${body.slice(at + findQuery.length)}`);
    setFindIndex(0);
  };

  const replaceEvery = () => {
    const result = replaceAllMatches(body, findQuery, replaceText);
    if (result.count === 0) {
      setViewNotice("没有找到可替换的内容");
      return;
    }
    onEdit(title, result.text);
    setFindIndex(0);
    setViewNotice(`已替换 ${result.count} 处`);
  };

/** 批量移动：只改笔记本，不追加修订；结果如实说清移动了几篇、几篇没找到。 */
  /** 批量导出为一份 Markdown 合集（B02）：顺序就是列表当前顺序。 */
  const exportSelected = async () => {
    // 当前这篇有未保存草稿时用草稿导出：列表快照是上次保存的内容，
    // 导出它等于把用户刚写的东西静默丢掉（2026-12-15 审查）。
    const session = currentSession();
    const picked = visible
      .filter((n) => batchIds.has(n.id))
      .map((n) => (session && n.id === session.noteId ? session.effectiveNote() : n));
    if (picked.length === 0) return;
    try {
      const where = await exportNotesBundle(picked);
      if (where) setViewNotice(`已导出一份合集（${picked.length} 篇）`);
    } catch (e) {
      setViewError(`导出合集失败：${String(e)}`);
    }
  };

  /**
   * 跨笔记批量替换（B01）：先算，再把命中摊成清单让用户过目，确认后才写库。
   *
   * 为什么不直接用 `confirm`：确认框只有「改 12 篇 37 处」这一个数字，用户没法判断搜的是不是
   * 自己想的那个词，也没机会在写库前逐篇看一眼。清单里每篇带第一处上下文与高亮。
   */
  const replaceAcrossNotes = async () => {
    const q = findQuery.trim();
    if (!q) {
      setViewError("先在查找框里填要替换的词。");
      return;
    }
    // 预览必须建立在**已落库的正文**上：脏草稿没冲掉时，预览是旧内容，
    // 用户看到的「会改 N 处」和实际写回的不是同一份（2026-12-15 审查）。
    if (!(await flushAllDirtySessions())) {
      setViewError("有笔记没能保存（冲突或保存失败），先处理那条笔记再预览替换。");
      return;
    }
    const fresh = await refresh();
    if (!fresh) return;
    const hits = planBulkReplace(fresh.notes, q, replaceText);
    if (hits.length === 0) {
      setViewNotice(`没有笔记包含「${q}」，什么都没改。`);
      return;
    }
    setBulkPreview({ hits, query: q });
  };

  /** 用户在清单里点了「确认替换」才真正写库；成功后留一份撤销凭据。 */
  const applyBulkReplace = async () => {
    const pending = bulkPreview;
    if (!pending) return;
    // 预览到确认之间用户可能又改过正文：先落草稿，再按**当前正文**重算命中。
    // 用预览时的旧正文写回，会把这几分钟内新写的内容冲掉（2026-12-15 审查）。
    if (!(await flushAllDirtySessions())) {
      setViewError("有笔记没能保存（冲突或保存失败），先处理那条笔记再替换——直接替换会丢掉未保存的内容。");
      return;
    }
    const fresh = await refresh();
    if (!fresh) return;
    setBulkPreview(null);
    const hits = planBulkReplace(fresh.notes, pending.query, replaceText);
    if (hits.length === 0) {
      setViewNotice(`这些笔记里已经没有「${pending.query}」，什么都没改。`);
      return;
    }
    const totals = bulkReplaceTotals(hits);
    // 撤销凭据要在写库**之前**取：写完之后正文已经是新内容了。
    const undoEntries = hits.map((hit) => {
      const before = fresh.notes.find((n) => n.id === hit.id);
      return { id: hit.id, previousBody: before?.bodyMd ?? "" };
    });
    try {
      const result = await bulkReplaceInNotes(hits, fresh.notes, dirRef.current);
      // 打开的这篇可能也被改了：重读库并让会话以新基线重开，避免编辑器里还是旧正文。
      sessionsRef.current.forEach((s) => s.disposeTimer());
      sessionsRef.current.clear();
      selectedIdRef.current = null;
      setSelectedId(null);
      await refresh();
      const tail = result.failed > 0 ? `，${result.failed} 篇失败` : "";
      setViewNotice(`已在 ${result.saved} 篇笔记里替换 ${totals.matches} 处${tail}。可以点「撤销替换」恢复`);
      if (result.saved > 0) setBulkUndo(undoEntries);
    } catch (e) {
      setViewError(`批量替换失败：${String(e)}`);
    }
  };

  /** 撤销上一次批量替换：把每篇写回替换前的正文（又形成一条修订，可再撤销）。 */
  const undoBulkReplace = async () => {
    const entries = bulkUndo;
    if (!entries) return;
    if (!(await flushAllDirtySessions())) {
      setViewError("有笔记没能保存（冲突或保存失败），先处理那条笔记再撤销——直接撤销会丢掉未保存的内容。");
      return;
    }
    const fresh = await refresh();
    if (!fresh) return;
    const plans = planBulkUndo(fresh.notes, entries);
    const totals = bulkUndoTotals(entries, plans);
    if (plans.length === 0) {
      setBulkUndo(null);
      setViewNotice(`这 ${totals.skipped} 篇已经不在原状（改过或删了），没有可撤销的内容。`);
      return;
    }
    // 重做凭据要在写库**之前**取：撤销之后就只剩「撤销结果」了，替换后的正文没处拿。
    const redoEntries = plans.map((plan) => {
      const before = fresh.notes.find((n) => n.id === plan.id);
      return { id: plan.id, undoBody: before?.bodyMd ?? "", restoredBody: plan.body };
    });
    try {
      const result = await bulkUndoInNotes(plans, fresh.notes, dirRef.current);
      sessionsRef.current.forEach((s) => s.disposeTimer());
      sessionsRef.current.clear();
      selectedIdRef.current = null;
      setSelectedId(null);
      await refresh();
      setBulkUndo(null);
      setBulkRedo(redoEntries);
      const tail = result.failed > 0 ? `，${result.failed} 篇失败` : "";
      const skipped = totals.skipped > 0 ? `，${totals.skipped} 篇已不在原状` : "";
      setViewNotice(`已撤销 ${result.saved} 篇${tail}${skipped}。可以点「重做替换」恢复`);
    } catch (e) {
      setViewError(`撤销替换失败：${String(e)}`);
    }
  };

  /**
   * 重做上一次批量替换（B01）：把撤销写回的那一版再换回替换后的正文。
   *
   * 只对**还停在撤销结果上**的笔记生效。撤销之后用户又改过这篇，再写回替换后的正文
   * 会把他刚写的东西冲掉——那比不能重做更糟。
   */
  const redoBulkReplace = async () => {
    const entries = bulkRedo;
    if (!entries) return;
    if (!(await flushAllDirtySessions())) {
      setViewError("有笔记没能保存（冲突或保存失败），先处理那条笔记再重做——直接重做会丢掉未保存的内容。");
      return;
    }
    const fresh = await refresh();
    if (!fresh) return;
    const plans = planBulkRedo(fresh.notes, entries);
    const totals = bulkRedoTotals(entries, plans);
    if (plans.length === 0) {
      setBulkRedo(null);
      setViewNotice(`这 ${totals.skipped} 篇已经不在撤销结果上（改过或删了），没有可重做的内容。`);
      return;
    }
    // 重做也要能再撤销：凭据同样在写库之前取。
    const undoEntries = plans.map((plan) => {
      const before = fresh.notes.find((n) => n.id === plan.id);
      return { id: plan.id, previousBody: before?.bodyMd ?? "" };
    });
    try {
      const result = await bulkUndoInNotes(plans, fresh.notes, dirRef.current);
      sessionsRef.current.forEach((s) => s.disposeTimer());
      sessionsRef.current.clear();
      selectedIdRef.current = null;
      setSelectedId(null);
      await refresh();
      setBulkRedo(null);
      setBulkUndo(undoEntries);
      const tail = result.failed > 0 ? `，${result.failed} 篇失败` : "";
      const skipped = totals.skipped > 0 ? `，${totals.skipped} 篇已不在撤销结果上` : "";
      setViewNotice(`已重做 ${result.saved} 篇${tail}${skipped}`);
    } catch (e) {
      setViewError(`重做替换失败：${String(e)}`);
    }
  };

  /**
   * 到期待办的就地处理（B10）：完成、推迟三天，都**写回正文那一行**。
   *
   * 两条写入路径各用其所：这篇正开着就走编辑会话（会话里有未保存的输入，直接写盘会被覆盖），
   * 没开着就走批量写正文——与批量替换同一条路，一篇一次修订。
   */
  /**
   * 把某条断言标为「已核实」（C05）：只去掉那一行的 `❓`，正文其余一个字符不动。
   *
   * 写入路径与待办处理同一条：这篇正开着走 onEdit（同时更新会话与编辑器），
   * 后台开着只写会话，没开着走 writeNoteBodies——一篇一次修订。
   */
  const markVerified = async (item: VerifyInboxItem) => {
    const note = state.notes.find((n) => n.id === item.noteId);
    if (!note) {
      setViewError("这篇笔记已经不在列表里了。");
      return;
    }
    const out = markLineVerified(note.bodyMd, item.line);
    if (!out.changed) {
      setViewError("这一行的待验证标记已经没了，刷新后再试。");
      return;
    }
    setViewError("");
    try {
      const session = sessionsRef.current.get(note.id);
      if (session && selectedIdRef.current === note.id) {
        onEdit(title, out.body);
        await session.flush();
      } else if (session) {
        session.edit(note.title, out.body);
        await session.flush();
      } else {
        await writeNoteBodies([{ id: note.id, body: out.body }], state.notes, dirRef.current);
      }
      await refresh();
      setViewNotice(`已核实：${item.text.slice(0, 40)}${item.text.length > 40 ? "…" : ""}`);
    } catch (e) {
      setViewError(`标记已核实失败：${String(e)}`);
    }
  };

  /**
   * 把某条待办改到指定日期（B10）：只改那一行的 `📅` 标记，其余不动。
   *
   * 写入路径与「完成 / 推迟」一致：正开着的走 onEdit，后台开着只写会话，
   * 没开着走 writeNoteBodies——一篇一次修订。
   */
  /**
   * 忽略 / 撤销忽略一条到期提醒（B10）。
   *
   * 只改本地偏好，**不动正文**：忽略是「看的人」的选择，不是这条待办的属性。
   * 写进正文会把「我不想看」变成对内容的修改，备份与导出都会被污染。
   */
  const setDueIgnored = (item: DueTodoItem, ignored: boolean) => {
    const next = ignored
      ? addIgnoredDue(ignoredDueRef.current, item)
      : removeIgnoredDue(ignoredDueRef.current, item);
    ignoredDueRef.current = next;
    setIgnoredDue(next);
    if (!writeIgnoredDue(next, dirRef.current)) {
      setViewError("忽略记录存不下（浏览器存储不可用或已满），这次只在本次会话有效。");
      return;
    }
    setViewNotice(ignored ? `已忽略：${item.text}` : `已恢复提醒：${item.text}`);
  };

  const rescheduleDue = async (item: DueTodoItem, date: string) => {
    const note = state.notes.find((n) => n.id === item.noteId);
    if (!note) {
      setViewError("这篇笔记已经不在列表里了。");
      return;
    }
    const out = rescheduleTodoInBody(note.bodyMd, item.line, date);
    if (!out.changed) {
      // 静默失败最糟：用户以为改好了，清单里那条却不再出现。
      setViewError(out.reason === "invalid" ? `${date} 不是有效日期，没改。` : "日期没变，没有改动。");
      return;
    }
    setViewError("");
    try {
      const session = sessionsRef.current.get(note.id);
      if (session && selectedIdRef.current === note.id) {
        onEdit(title, out.body);
        await session.flush();
      } else if (session) {
        session.edit(note.title, out.body);
        await session.flush();
      } else {
        await writeNoteBodies([{ id: note.id, body: out.body }], state.notes, dirRef.current);
      }
      await refresh();
      setViewNotice(`已改到 ${out.due}：${item.text}`);
    } catch (e) {
      setViewError(`改截止日期失败：${String(e)}`);
    }
  };

  const applyDueAction = async (item: DueTodoItem, action: "done" | "snooze") => {
    const note = state.notes.find((n) => n.id === item.noteId);
    if (!note) {
      setViewError("这篇笔记已经不在列表里了。");
      return;
    }
    const out = action === "done"
      ? toggleNoteTodo(note.bodyMd, item.line)
      : snoozeTodoInBody(note.bodyMd, item.line, 3);
    if (!out.changed) {
      setViewError("这一行已经变了，刷新后再试。");
      return;
    }
    setViewError("");
    try {
      const session = sessionsRef.current.get(note.id);
      if (session && selectedIdRef.current === note.id) {
        // 这篇正开着：走 onEdit——它同时更新会话与编辑器里的正文。
        // 只调 session.edit 不动 React 状态的话，库已经改了、屏幕上还是旧日期，
        // 用户会以为没生效（冒烟当场抓到过）。
        onEdit(title, out.body);
        await session.flush();
      } else if (session) {
        // 在后台开着（不是当前这篇）：只写会话，不碰编辑器状态。
        session.edit(note.title, out.body);
        await session.flush();
      } else {
        await writeNoteBodies([{ id: note.id, body: out.body }], state.notes, dirRef.current);
      }
      await refresh();
      const where = action === "done"
        ? `已完成：${item.text}`
        : `已推迟到 ${"due" in out && out.due ? out.due : "三天后"}：${item.text}`;
      setViewNotice(where);
    } catch (e) {
      setViewError(`处理待办失败：${String(e)}`);
    }
  };

  /**
   * 批量给选中的笔记加标签（B03）。
   *
   * 与批量移动并列：同样只动元数据、不追加修订；清空选择后就收工。
   * 一篇都没有新增标签时如实说「没有变化」，而不是笼统的「已完成」——
   * 用户打的标签本来就都在，他该知道这一点。
   */
  /**
   * 批量去掉标签（B03）。与加标签对称：只动元数据，一篇都没变就如实说没有改动。
   */
  const untagSelected = async () => {
    if (batchIds.size === 0) return;
    const count = batchIds.size;
    setViewError("");
    try {
      const result = await removeTagsFromNotesById([...batchIds], batchTags, dirRef.current);
      await refresh();
      setBatchIds(new Set());
      setBatchTags("");
      if (result.changed === 0) {
        setViewNotice(`这 ${count} 篇里没有可去掉的标签，没有改动。`);
        return;
      }
      const list = result.removed.length ? `（${result.removed.join("、")}）` : "";
      const tail = result.missing ? `，另有 ${result.missing} 篇没找到` : "";
      setViewNotice(`已从 ${result.changed} 篇去掉标签${list}${tail}`);
    } catch (e) {
      setViewError(`批量去标签失败：${String(e)}`);
    }
  };

  /**
   * 重命名一个标签（B03）：库里所有带这个标签的笔记一起改。
   *
   * 改写后筛选里的旧名字要跟着换成新的，否则用户还停在旧值上、列表看起来是空的。
   */
  const renameTagNow = async (from: string, to: string) => {
    setViewError("");
    try {
      const result = await renameTagInNotes(from, to, dirRef.current);
      if (result.reason === "invalid") {
        setViewError("新名字不能是空的。");
        return;
      }
      if (result.changed === 0) {
        setViewNotice(`库里没有「${from}」这个标签，没有改动。`);
        return;
      }
      const nextTag = to.trim().replace(/^#/, "").trim();
      if (tagFilter === from) setTagFilter(nextTag);
      await refresh();
      const merged = result.merged > 0 ? `，其中 ${result.merged} 篇与原标签合并` : "";
      setViewNotice(`已把「${from}」改成「${nextTag}」：${result.changed} 篇${merged}`);
    } catch (e) {
      setViewError(`重命名标签失败：${String(e)}`);
    }
  };

  /**
   * 删除一个标签（B03）：库里所有带它的笔记一起摘掉。
   *
   * 不弹二次确认：这是批量改标签，不是删笔记——笔记一个字都没少，撤销成本只是重新打一遍标签。
   * 但如果筛选正停在这个标签上，要复位到「全部标签」，否则列表会变成空的。
   */
  const deleteTagNow = async (tag: string) => {
    setViewError("");
    try {
      const result = await deleteTagInNotes(tag, dirRef.current);
      if (result.reason === "invalid") {
        setViewError("没有选中要删除的标签。");
        return;
      }
      if (result.changed === 0) {
        setViewNotice(`库里没有笔记带「${tag}」这个标签，没有改动。`);
        return;
      }
      if (tagFilter === tag) setTagFilter("");
      await refresh();
      setViewNotice(`已删除标签「${tag}」：${result.changed} 篇摘掉了它`);
    } catch (e) {
      setViewError(`删除标签失败：${String(e)}`);
    }
  };

  const tagSelected = async () => {
    if (batchIds.size === 0) return;
    // 先取总数：下面 `setBatchIds` 之后这个闭包里的 size 仍是旧值，读它容易写错。
    const count = batchIds.size;
    setViewError("");
    try {
      const result = await addTagsToNotesById([...batchIds], batchTags, dirRef.current);
      await refresh();
      setBatchIds(new Set());
      setBatchTags("");
      if (result.tagged === 0) {
        setViewNotice(`这 ${count} 篇里没有需要新增的标签，没有改动。`);
        return;
      }
      const list = result.added.length ? `（${result.added.join("、")}）` : "";
      const tail = result.missing ? `，另有 ${result.missing} 篇没找到` : "";
      setViewNotice(`已给 ${result.tagged} 篇加上标签${list}${tail}`);
    } catch (e) {
      setViewError(`批量加标签失败：${String(e)}`);
    }
  };

  const moveSelected = async () => {
    if (batchIds.size === 0) return;
    setViewError("");
    try {
      const result = await moveNotesToNotebookById([...batchIds], batchNotebook, dirRef.current);
      await refresh();
      setBatchIds(new Set());
      const where = result.notebook ? `「${result.notebook}」` : "未分组";
      const tail = result.missing ? `，另有 ${result.missing} 篇没找到` : "";
      setViewNotice(`已把 ${result.moved} 篇移到${where}${tail}`);
    } catch (e) {
      setViewError(`批量移动失败：${String(e)}`);
    }
  };

/** 展开历史时再读：不给每次进笔记都加一次 IPC。 */
  const loadHistory = async () => {
    if (!selected) return;
    setHistoryBusy(true);
    try {
      const entries = await readNoteHistory(dirRef.current, selected.id);
      setHistoryUnavailable(entries === null);
      setHistoryEntries(entries ?? []);
      setPreviewRevision(null);
      setRestoreArmed(null);
    } catch (e) {
      setViewError(`读取修订历史失败：${String(e)}`);
    } finally {
      setHistoryBusy(false);
    }
  };

  const openRevision = async (revision: number) => {
    if (!selected) return;
    try {
      const full = await readNoteRevision(dirRef.current, selected.id, revision);
      setPreviewRevision(full);
      setRestoreArmed(null);
      if (!full) setViewError(`第 ${revision} 版的内容读不到了`);
    } catch (e) {
      setViewError(`读取修订内容失败：${String(e)}`);
    }
  };

  /**
   * 恢复到某一版。
   *
   * 不是「把历史改回去」，而是**把那一版的内容再存一次**：修订号继续往前走，
   * 被覆盖的当前内容仍然是历史里的一版，随时能再回来——所以这条路不需要危险操作确认，
   * 只需要两步点击让人看清「现在这版会被覆盖」。
   */
  const restoreRevision = async (revision: number) => {
    if (!selected || !previewRevision) return;
    if (restoreArmed !== revision) { setRestoreArmed(revision); return; }
    const session = sessionsRef.current.get(selected.id);
    if (!session) { setViewError("这篇笔记没有打开的编辑会话，请先点开它再恢复历史版本"); return; }
    session.edit(previewRevision.title, previewRevision.bodyMd);
    await session.flush();
    setRestoreArmed(null);
    setPreviewRevision(null);
    setViewNotice(`已恢复到第 ${revision} 版（当前内容仍保留在历史里）`);
    await refresh();
    await loadHistory();
  };

  /** 复制当前笔记：落库走正常 upsert（新 id、修订 1），随后打开副本继续写。 */
  const duplicateCurrent = async () => {
    if (!selected) return;
    setViewError("");
    try {
      const draft = await duplicateNoteById(selected.id, dirRef.current);
      await refresh();
      setViewNotice(`已复制为「${draft.title}」`);
      // 复制完直接把副本打开：只 setSelectedId 不会建会话，编辑器会继续绑在原文上，
      // 接着输入就写进了原文——那样「复制」看起来成功、实际是原地继续编辑。
      openNote(draft);
    } catch (e) {
      setViewError(`复制笔记失败：${String(e)}`);
    }
  };

  /** 导出当前笔记为 Markdown：正文原样落盘（契约），文件名用标题。 */
  const exportCurrent = async () => {
    if (!selected) return;
    setViewError("");
    // 导出的是**用户眼前的内容**：有未保存草稿就导草稿，而不是列表里的旧正文。
    const target = currentSession()?.effectiveNote() ?? selected;
    try {
      const where = await exportNoteMarkdown(target);
      setViewNotice(where ? `已导出 Markdown：${where}` : "已取消导出");
    } catch (e) {
      setViewError(`导出 Markdown 失败：${String(e)}`);
    }
  };

  const toggleFavorite = () => {
    const s = currentSession();
    if (!s) return;
    s.patchMeta({ isFavorite: !s.effectiveNote().isFavorite });
  };

  /** 笔记本/标签等元数据编辑：进同一保存队列（内容不变 → 不追加修订）。 */
  const saveMeta = (patch: Partial<Pick<Note, "notebook" | "tags" | "excludeFromProfile">>) => {
    const s = currentSession();
    if (!s) return;
    setMetaValues((prev) => ({ ...prev, ...patch }));
    s.patchMeta(patch);
  };

  const doCreateKb = async () => {
    const name = kbName.trim();
    if (!name) return;
    try {
      await createKnowledgeBaseNamed(crypto.randomUUID(), name, "", dirRef.current);
      setKbName("");
      setKbFormOpen(false);
      await refresh();
    } catch (e) {
      setViewError(`创建知识库失败：${e instanceof Error ? e.message : String(e)}`);
    }
  };

  const doAddToKb = async (kbId: string) => {
    if (!selected) return;
    try {
      await addNoteToKnowledgeBase(kbId, selected.id, dirRef.current);
      await refresh();
    } catch (e) {
      setViewError(`加入知识库失败：${String(e)}`);
    }
  };

  const doRemoveFromKb = async (kbId: string) => {
    if (!selected) return;
    try {
      await removeNoteFromKnowledgeBase(kbId, selected.id, dirRef.current);
      await refresh();
    } catch (e) {
      setViewError(`移出知识库失败：${String(e)}`);
    }
  };

  /** 引用另一篇笔记的一段到当前笔记（可回原件：knowflick://note/<id>）。 */
  const insertNoteReference = (source: ReferenceSource) => {
    const s = currentSession();
    if (!s) return;
    const excerpt = excerptOf(source);
    const nextBody = applyNoteReference(body, source, excerpt);
    setRefPickerOpen(false);
    setRefQuery("");
    onEdit(title, nextBody);
    setStatusNote(`已引用《${source.title || "无标题笔记"}》——引用块里可点「回原件」跳回来源。`);
  };

  const referenceIssues = useMemo(
    () => selectedId ? auditReferences(state.notes, materials, [{ id: selectedId, title, bodyMd: body }]) : [],
    [selectedId, title, body, state.notes, materials],
  );

  /** 取某篇笔记的当前正文：正在编辑的那篇以编辑器为准（可能还没保存）。 */
  const sourceBodyOf = (noteId: string): string | undefined =>
    noteId === selectedId ? body : referenceNotes.get(noteId)?.bodyMd;

  const openReference = (id: string, kind: ReferenceSourceKind, fingerprint?: string) => {
    if (kind === "material") {
      if (onOpenMaterial && materials.some((material) => material.id === id)) onOpenMaterial(id);
      else setStatusNote("引用的原始素材不可用，这条引用已失效。");
      return;
    }
    const target = referenceNotes.get(id);
    if (!target) {
      setStatusNote("引用的原笔记已不在库里，这条引用已失效。");
      return;
    }
    openNote(target);
    if (!fingerprint) {
      setStatusNote(`已跳到《${target.title || "无标题笔记"}》。`);
      return;
    }
    window.requestAnimationFrame(() => {
      const editor = bodyRef.current;
      if (!editor || selectedIdRef.current !== id) return;
      const sourceBody = currentSession()?.snapshot().draft.bodyMd ?? editor.value;
      const resolved = resolveBlockReference(sourceBody, fingerprint);
      if (resolved.status !== "ok") {
        setStatusNote("已打开来源笔记，请复核原块。");
        return;
      }
      const range = blockSelection(sourceBody, resolved.block);
      editor.focus();
      editor.setSelectionRange(range.start, range.end);
      setStatusNote("已定位到引用的原块。");
    });
  };

  // 到期待办（B10）：全库汇总「逾期 / 今天到期」，打开工作台就能看见。
  // 忽略记录按库目录分开存在本地：它是「看的人」的偏好，不写进正文。
  const [ignoredDue, setIgnoredDue] = useState<string[]>([]);
  const ignoredDueRef = useRef<string[]>([]);
  useEffect(() => {
    // 按库目录重新读；读到之后按**当前存在的待办**剪一遍，避免越积越多。
    const keys = readIgnoredDue(dirRef.current);
    ignoredDueRef.current = keys;
    setIgnoredDue(keys);
  }, [dir]);
  const dueAll = useMemo(() => collectDueTodos(state.notes), [state.notes]);
  const dueSplit = useMemo(() => splitIgnoredDue(dueAll, ignoredDue), [dueAll, ignoredDue]);
  // 剪枝在数据变化后做一次：待办被完成/删掉之后，它的忽略记录就是垃圾。
  useEffect(() => {
    if (ignoredDueRef.current.length === 0) return;
    const pruned = pruneIgnoredDue(ignoredDueRef.current, dueAll);
    if (pruned.length === ignoredDueRef.current.length) return;
    ignoredDueRef.current = pruned;
    setIgnoredDue(pruned);
    writeIgnoredDue(pruned, dirRef.current);
  }, [dueAll]);
  const dueInbox = dueSplit.active;

  // 待验证清单（C05）：全库标了 `❓` 的断言。标记是正文的一部分，跟着保存与备份走。
  const verifyInbox = useMemo(() => collectVerifyItems(state.notes), [state.notes]);

  // 引用体检（C05）：全库扫一遍失效/过期的引用，不只是打开着的那篇。
  const allAuditIssues = useMemo(() => auditReferences(state.notes, materials), [state.notes, materials]);

  // 反向链接（B04）：谁引用了当前这篇。
  const backlinks = useMemo(
    () => (selectedId ? findBacklinks(state.notes, selectedId) : []),
    [state.notes, selectedId]
  );

  const referenceCandidates = useMemo(() => {
    const q = refQuery.trim().toLowerCase();
    const fromNotes: ReferenceSource[] = state.notes
      .filter((n) => !n.isDeleted && n.id !== selectedId)
      .filter((n) => !q || `${n.title}\n${n.bodyMd}`.toLowerCase().includes(q))
      .map((n) => ({ id: n.id, title: n.title, bodyMd: n.bodyMd, kind: "note" as const }));
    const fromMaterials: ReferenceSource[] = materials
      .filter((m) => !q || `${m.title}\n${m.rawText}`.toLowerCase().includes(q))
      .map((m) => ({ id: m.id, title: m.title, bodyMd: m.rawText, kind: "material" as const }));
    return [...fromNotes, ...fromMaterials].slice(0, 12);
  }, [state.notes, materials, refQuery, selectedId]);

  /**
   * 在光标处插入一条附件引用（B06）。
   *
   * 此前一律追加到正文末尾，且说明文字固定写「附件」——用户把光标放在某段后面想插图，
   * 图却跑到最下面；读者与屏幕阅读器也只看到一堆「附件」。现在插在选区处、用素材标题当说明。
   */
  const insertAttachment = (path: string) => {
    if (!currentSession()) return;
    const label = attachableMedia.find((m) => m.path === path)?.label ?? "附件";
    applyBlock(insertAttachmentRef(currentSelection(), path, label));
  };

  const addImageAttachment = async () => {
    const session = currentSession();
    if (!session || !onAddAttachment) return;
    const libraryDir = dirRef.current;
    try {
      const path = await onAddAttachment();
      if (!path || dirRef.current !== libraryDir) return;
      if (currentSession() !== session) {
        setViewNotice("已切换笔记，本次图片未插入正文。");
        return;
      }
      insertAttachment(path);
      if (!ocrEnabled) return;
      const saved = await session.flush();
      if (dirRef.current === libraryDir && saved.phase === "clean" && noteImagePaths(saved.note.bodyMd).includes(path)) {
        await enqueueOCR("note", session.noteId, path, 1);
      }
    } catch (error) {
      if (currentSession() === session) setViewError(`处理图片附件失败：${userError(error)}`);
    }
  };

  /** 重新从仓储拉权威状态（外部更新 / 冲突处置后）。 */
  const fetchFreshState = async (): Promise<NotesState> => {
    const fresh = await readNotes(dirRef.current);
    setState(fresh);
    onStateChange?.(fresh);
    return fresh;
  };

  // ---------- 冲突处置（三选一，都不自动发生） ----------

  const keepConflictCopy = async () => {
    const s = currentSession();
    if (!s) return;
    const snap = s.snapshot();
    try {
      const copy = createNoteDraft();
      copy.title = snap.draft.title ? `${snap.draft.title}（冲突副本）` : "（冲突副本）";
      copy.bodyMd = snap.draft.bodyMd;
      copy.notebook = snap.note.notebook;
      copy.tags = [...snap.note.tags];
      await saveNote(copy, 0, dirRef.current);
      const fresh = await fetchFreshState();
      const remote = fresh.notes.find((n) => n.id === s.noteId) ?? null;
      if (remote) {
        s.adoptRemote(remote);
        setTitle(s.snapshot().draft.title);
        setBody(s.snapshot().draft.bodyMd);
        setMetaValues({ notebook: s.snapshot().note.notebook, tags: [...s.snapshot().note.tags], excludeFromProfile: s.snapshot().note.excludeFromProfile });
        syncFromSession(s);
        setStatusNote("本地草稿已另存为新笔记；编辑器已加载远端最新内容。");
      } else {
        setStatusNote("本地草稿已另存为新笔记；远端这篇已被删除，列表不再显示它。");
      }
    } catch (e) {
      setStatusNote(`另存副本失败：${e instanceof Error ? e.message : String(e)}。本地草稿未受影响。`);
    }
  };

  const loadRemoteLatest = async () => {
    const s = currentSession();
    if (!s) return;
    try {
      const fresh = await fetchFreshState();
      const remote = fresh.notes.find((n) => n.id === s.noteId) ?? null;
      if (!remote) {
        setStatusNote("远端已找不到这篇笔记（可能已被删除）。本地草稿仍在编辑器里。");
        return;
      }
      s.adoptRemote(remote);
      setTitle(s.snapshot().draft.title);
      setBody(s.snapshot().draft.bodyMd);
        setMetaValues({ notebook: s.snapshot().note.notebook, tags: [...s.snapshot().note.tags], excludeFromProfile: s.snapshot().note.excludeFromProfile });
      syncFromSession(s);
      setStatusNote("已加载最新内容（本地草稿被替换）。");
    } catch (e) {
      setStatusNote(`读取远端内容失败：${String(e)}。本地草稿未受影响。`);
    }
  };

  // 正文里引用的库内附件 → objectURL。按内容路径缓存，卸载统一释放；
  // resolver 只认这份缓存：拿不到说明附件缺失，渲染「附件缺失」文案。
  const [objectUrls, setObjectUrls] = useState<Map<string, string | null>>(new Map());
  // 手写笔迹是 JSON：渲染成 SVG 前要先解析出笔画。附件缺失或结构坏了都当没有。
  const [inkDocs, setInkDocs] = useState<Map<string, InkDocument>>(new Map());
  const inkDocsRef = useRef<Map<string, InkDocument>>(new Map());
  const mediaRefs = useMemo(
    () => [...new Set([...body.matchAll(/!\[[^\]]*\]\((media\/(?:audio|image|ink)\/[A-Za-z0-9._-]+)\)/g)].map((m) => m[1]))],
    [body]
  );
  useEffect(() => {
    let disposed = false;
    const created: string[] = [];
    void (async () => {
      const next = new Map<string, string | null>();
      for (const ref of mediaRefs) {
        if (objectUrls.has(ref)) next.set(ref, objectUrls.get(ref) ?? null);
        else {
          try {
            const bytes = await readNoteMedia(ref, dirRef.current);
            if (!bytes) next.set(ref, null);
            else if (ref.startsWith("media/ink/")) {
              // 笔迹是 JSON：按 JSON 解析，解析失败或没有笔画当缺失（一张坏涂鸦不该让整条笔记打不开）。
              let doc: InkDocument | null = null;
              try {
                doc = parseInk(JSON.parse(new TextDecoder().decode(bytes as Uint8Array<ArrayBuffer>)));
              } catch {
                doc = null;
              }
              if (doc && doc.strokes.length > 0) inkDocsRef.current.set(ref, doc);
              else next.set(ref, null);
            }
            else {
              const url = URL.createObjectURL(new Blob([bytes as Uint8Array<ArrayBuffer>], { type: ref.endsWith(".json") ? "image/svg+xml" : "application/octet-stream" }));
              created.push(url);
              next.set(ref, url);
            }
          } catch {
            next.set(ref, null);
          }
        }
      }
      if (disposed) { for (const u of created) URL.revokeObjectURL(u); return; }
      for (const [old, url] of objectUrls) if (!next.has(old) && url) URL.revokeObjectURL(url);
      setObjectUrls(next);
      setInkDocs(new Map(inkDocsRef.current));
    })();
    return () => { disposed = true; };
    // objectUrls 只作为缓存读取（避免重复加载），不作为触发器
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mediaRefs]);

  const selectedKbIds = selected ? noteKbIds(state, selected.id) : [];
  const notInKbs = state.knowledgeBases.filter((k) => !selectedKbIds.includes(k.id));

  return (
    <div className="nv-root" data-page="notes" data-notes-list={listShown ? "expanded" : "collapsed"}>
      <section id="notes-list" className="nv-list" aria-label="笔记列表">
        <div className="nv-list-head">
          <h1>笔记</h1>
          <button className="ws-primary" type="button" onClick={() => createNote()} disabled={!loaded}>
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
              if (file) void importMarkdown(file);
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
            onChange={(e) => { if (e.target.value) createNote(e.target.value as NoteTemplateId); }}
          >
            <option value="">选择模板…</option>
            {NOTE_TEMPLATES.filter((t) => t.id !== "blank").map((t) => (
              <option key={t.id} value={t.id}>{t.label}</option>
            ))}
          </select>
        </label>
        <VerifyInbox
          items={verifyInbox}
          onOpen={(item) => {
            const target = state.notes.find((n) => n.id === item.noteId);
            if (target) openNote(target);
          }}
          onVerified={(item) => void markVerified(item)}
        />
        <DueInbox
          items={dueInbox}
          ignored={dueSplit.ignored}
          onIgnore={(item) => setDueIgnored(item, true)}
          onUnignore={(item) => setDueIgnored(item, false)}
          onOpen={(noteId) => {
            const target = state.notes.find((n) => n.id === noteId);
            if (target) openNote(target);
          }}
          onDone={(item) => void applyDueAction(item, "done")}
          onSnooze={(item) => void applyDueAction(item, "snooze")}
          onReschedule={(item, date) => void rescheduleDue(item, date)}
        />
        <ReferenceAuditControls
          key={dir}
          scope={dir}
          ready={notesReadFor === dir}
          issues={allAuditIssues}
          onOpen={(noteId) => {
            const target = state.notes.find((n) => n.id === noteId);
            if (target) openNote(target);
          }}
          onRemove={(issue) => void removeAuditIssue(issue)}
          onNotice={setViewNotice}
        />
        <label className="ws-search">
          <Icon name="search" />
          <input
            aria-label="搜索笔记"
            placeholder="搜索标题或正文"
            value={listQuery}
            onChange={(e) => setListQuery(e.target.value)}
          />
        </label>
        {tagOptions.length > 0 ? (
          <TagAdmin
            tags={tagOptions}
            onRename={(from, to) => void renameTagNow(from, to)}
            onDelete={(tag) => void deleteTagNow(tag)}
          />
        ) : null}
        {tagOptions.length > 0 ? (
          <select
            className="nv-tag-filter"
            aria-label="按标签筛选"
            value={tagFilter}
            onChange={(e) => setTagFilter(e.target.value)}
          >
            <option value="">全部标签</option>
            {tagOptions.map((t) => (
              <option key={t.tag} value={t.tag}>{`#${t.tag}（${t.count}）`}</option>
            ))}
          </select>
        ) : null}
        <label className="nv-sort">
          <span className="ws-hint">排序</span>
          <select
            aria-label="排序方式"
            value={sortMode}
            onChange={(e) => setSortMode(e.target.value as NoteSortMode)}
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
          onChange={(e) => setNotebookFilter(e.target.value)}
        >
          <option value="">全部笔记本</option>
          {[...new Set(activeNotes.map((n) => n.notebook).filter(Boolean))].map((nb) => (
            <option key={nb} value={nb ?? ""}>{nb}</option>
          ))}
        </select>
        <div className="nv-view-toggles" role="group" aria-label="笔记视图">
          <button
            type="button"
            className="nv-trash-toggle"
            aria-pressed={showTrash}
            onClick={() => { setShowTrash(!showTrash); setShowArchived(false); setListQuery(""); }}
          >
            {showTrash ? `回收站（${trashedNotes.length}）· 点回笔记` : `回收站（${trashedNotes.length}）`}
          </button>
          <button
            type="button"
            className="nv-archive-toggle"
            aria-pressed={showArchived}
            onClick={() => { setShowArchived(!showArchived); setShowTrash(false); setListQuery(""); }}
          >
            {showArchived ? `已归档（${archivedList.length}）· 点回笔记` : `已归档（${archivedList.length}）`}
          </button>
        </div>
        {viewError ? <p className="nv-error" role="alert">{viewError}</p> : null}
        {viewNotice || bulkUndo || bulkRedo ? (
          <p className="nv-notice" role="status">
            {viewNotice}
            {/* 撤销入口放在**常驻的通知行**里，不放在查找条里：
                批量替换后编辑器会被关掉（会话重开），查找条随之消失——
                撤销按钮跟着一起没，用户就再也点不到了。 */}
            {bulkUndo ? (
              <button
                type="button"
                className="nv-undo-replace"
                aria-label="撤销上一次批量替换"
                onClick={() => void undoBulkReplace()}
              >
                撤销替换
              </button>
            ) : null}
            {/* 重做与撤销并列：撤销点错了也能回来，不用把替换手动再做一遍（往往跨几十篇）。 */}
            {bulkRedo ? (
              <button
                type="button"
                className="nv-undo-replace"
                aria-label="重做上一次批量替换"
                onClick={() => void redoBulkReplace()}
              >
                重做替换
              </button>
            ) : null}
          </p>
        ) : null}
        {batchIds.size > 0 ? (
          <div className="nv-batch-bar" role="group" aria-label="批量操作">
            <span className="nv-batch-count">{`已选 ${batchIds.size} 篇`}</span>
            <input
              className="nv-batch-notebook"
              aria-label="批量移动到笔记本"
              placeholder="笔记本名称（留空 = 移出笔记本）"
              value={batchNotebook}
              onChange={(e) => setBatchNotebook(e.target.value)}
              onKeyDown={(e) => { if (e.key === "Enter") void moveSelected(); }}
            />
            <button type="button" className="ws-primary" onClick={() => void moveSelected()}>移动</button>
            <input
              className="nv-batch-notebook"
              aria-label="批量加标签"
              list="nv-batch-tags"
              placeholder="加标签，逗号分隔"
              value={batchTags}
              onChange={(e) => setBatchTags(e.target.value)}
              onKeyDown={(e) => { if (e.key === "Enter") void tagSelected(); }}
            />
            <button type="button" className="ws-bordered" aria-label="给选中的笔记加标签" onClick={() => void tagSelected()}>加标签</button>
            <button type="button" className="ws-bordered" aria-label="去掉选中的笔记上的标签" onClick={() => void untagSelected()}>去标签</button>
            {/* 已有的标签做成候选：用户不必记住拼写，「工作」和「工作流」也就不会写错。 */}
            <datalist id="nv-batch-tags">
              {tagOptions.map((t) => (
                <option key={t.tag} value={t.tag} />
              ))}
            </datalist>
            <button type="button" className="ws-bordered" aria-label="导出选中为合集" onClick={() => void exportSelected()}>导出合集</button>
            <button type="button" className="ws-bordered" onClick={() => setBatchIds(new Set())}>取消</button>
          </div>
        ) : null}
        <div className="nv-entries" role="listbox" aria-label="笔记条目">
          {!loaded ? (
            <p className="ws-hint">正在读取笔记…</p>
          ) : visible.length === 0 ? (
            <div className="ws-list-empty">
              <h2>{showTrash ? "回收站是空的" : showArchived ? "没有已归档的笔记" : listQuery ? "没有匹配的笔记" : "还没有笔记"}</h2>
              <p>{
                listQuery
                  ? "换个关键词试试。"
                  : showArchived
                    ? "归档只是把手头的笔记收起来：不删除、不丢修订，随时能移回列表。"
                    : "点上面的「新建笔记」开始写。保存后即可全文搜索。"
              }</p>
            </div>
          ) : (
            visible.slice(0, visibleCount).map((n) => {
              // 回收站与「已归档」的行都不是可点开的笔记，而是一个带动作按钮的普通行——
              // 按钮嵌按钮是无效 HTML（嵌套交互元素），读屏与键盘都会出问题。
              if (showTrash || showArchived) {
                return (
                  <div
                    key={n.id}
                    className={showTrash ? "nv-entry nv-entry-trash" : "nv-entry nv-entry-archived"}
                    role="option"
                    aria-selected={n.id === selectedId}
                  >
                    <span className="nv-entry-title">
                      {n.notebook ? <span className="nv-notebook-badge">{n.notebook}</span> : null}
                      {n.title || "(无标题)"}
                    </span>
                    <span className="nv-entry-preview">
                      {n.tags.length ? <span className="nv-tags-line">{n.tags.map((tg) => `#${tg}`).join(" ")}</span> : null}
                      <NoteSearchPreview body={n.bodyMd} query={listQuery} />
                    </span>
                    <span className="nv-entry-meta">
                      {showTrash ? (
                        <button type="button" className="nv-restore" onClick={() => void doRestore(n.id)}>恢复</button>
                      ) : (
                        <button type="button" className="nv-unarchive" onClick={() => void patchNoteMeta(n.id, { archivedAt: null })}>移出归档</button>
                      )}
                    </span>
                  </div>
                );
              }
              return (
                <button
                  key={n.id}
                  className={batchIds.has(n.id) ? "nv-entry nv-entry-picked" : "nv-entry"}
                  data-picked={batchIds.has(n.id) ? "true" : undefined}
                  role="option"
                  aria-selected={n.id === selectedId}
                  onClick={(event) => {
                    // Cmd/Ctrl/Shift + 点击 = 多选（与「全部知识」列表同一套手势）。
                    if (event.metaKey || event.ctrlKey || event.shiftKey) {
                      const next = new Set(batchIds);
                      if (next.has(n.id)) next.delete(n.id); else next.add(n.id);
                      setBatchIds(next);
                      return;
                    }
                    setBatchIds(new Set());
                    openNote(n);
                  }}
                >
                  <span className="nv-entry-title">
                    {n.isPinned ? <span className="nv-pin-badge">置顶</span> : null}
                    {n.notebook ? <span className="nv-notebook-badge">{n.notebook}</span> : null}
                    {n.title || "(无标题)"}
                  </span>
                  <span className="nv-entry-preview">
                    {n.tags.length ? <span className="nv-tags-line">{n.tags.map((tg) => `#${tg}`).join(" ")}</span> : null}
                    <NoteSearchPreview body={n.bodyMd} query={listQuery} />
                  </span>
                  <span className="nv-entry-meta">
                    {new Date(n.updatedAt).toLocaleString("zh-CN", { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit" })}
                  </span>
                </button>
              );
            })
          )}
          {loaded && visible.length > visibleCount ? (
            <button
              type="button"
              className="nv-load-more"
              onClick={() => setVisibleCount((n) => n + NOTES_PAGE)}
            >
              {`加载更多（还有 ${visible.length - visibleCount} 篇）`}
            </button>
          ) : null}
        </div>
      </section>

      <section className="nv-editor" aria-label="笔记编辑器">
        {!selectedId ? (
          <div className="ws-empty-guide">
            <p style={{ fontWeight: 500 }}>选一篇笔记，或新建一篇</p>
            <span style={{ fontSize: 12 }}>写下的内容会自动保存；断网、不配模型也都能保存与搜索。</span>
          </div>
        ) : (
          <>
            <div className="nv-editor-head">
              <input
                className="nv-title"
                aria-label="笔记标题"
                placeholder="标题"
                value={title}
                onChange={(e) => onEdit(e.target.value, body)}
              />
              <span className={`nv-status nv-status-${STATUS_ATTR[status]}`} role="status" data-save-status={STATUS_ATTR[status]}>
                {STATUS_LABEL[status]}
              </span>
              <div className="nv-actions">
                {selected ? (
                  <>
                    <button
                      type="button"
                      className={`ws-icon-button${selected.isPinned ? " nv-is-active" : ""}`}
                      aria-label={selected.isPinned ? "取消置顶" : "置顶笔记"}
                      aria-pressed={selected.isPinned}
                      title={selected.isPinned ? "取消置顶" : "置顶笔记（始终排在列表最前）"}
                      onClick={() => void patchNoteMeta(selected.id, { isPinned: !selected.isPinned })}
                    >
                      <Icon name="pin" />
                    </button>
                    <button
                      type="button"
                      className={`ws-icon-button${selected.isFavorite ? " nv-is-active" : ""}`}
                      aria-label={selected.isFavorite ? "取消收藏" : "收藏笔记"}
                      aria-pressed={selected.isFavorite}
                      title={selected.isFavorite ? "取消收藏" : "收藏笔记"}
                      onClick={toggleFavorite}
                    >
                      <Icon name="star" />
                    </button>
                    <button
                      type="button"
                      className="ws-bordered"
                      aria-label="复制这篇笔记"
                      title="复制成一篇新笔记（新修订号，保留正文、笔记本与标签）"
                      onClick={() => void duplicateCurrent()}
                    >
                      复制
                    </button>
                    <button
                      type="button"
                      className="ws-bordered"
                      aria-label="导出为 Markdown"
                      title="导出正文原样为 .md 文件"
                      onClick={() => void exportCurrent()}
                    >
                      导出
                    </button>
                    <button
                      type="button"
                      className="ws-bordered"
                      aria-label={selected.archivedAt !== null ? "移出归档" : "归档这篇笔记"}
                      aria-pressed={selected.archivedAt !== null}
                      title="归档只是收起来：不删除、不丢修订，随时能在「已归档」里移回"
                      onClick={() => void patchNoteMeta(selected.id, { archivedAt: selected.archivedAt !== null ? null : Date.now() })}
                    >
                      {selected.archivedAt !== null ? "移出归档" : "归档"}
                    </button>
                    <button
                      type="button"
                      className={`ws-bordered${del.isArmed(selected.id) ? " nv-confirm" : ""}`}
                      onClick={() => del.request(selected.id)}
                    >
                      {del.isArmed(selected.id) ? "再点一次移入回收站" : "移入回收站"}
                    </button>
                  </>
                ) : null}
              </div>
            </div>
            {referenceIssues.length > 0 ? (
              <div className="nv-ref-issues" role="status" aria-label="引用状态">
                {referenceIssues.map((issue) => (
                  <span key={issue.referenceKey} className="nv-ref-issue">
                    {referenceIssueText(issue)}
                  </span>
                ))}
              </div>
            ) : null}
            {statusNote ? (
              <p className={`nv-status-note${status === "conflict" || status === "error" ? " nv-error" : ""}`} role="status">
                {statusNote}
              </p>
            ) : null}
            {status === "conflict" ? (
              <div className="nv-conflict-actions" role="group" aria-label="冲突处理">
                <button type="button" className="ws-bordered" onClick={() => currentSession()?.resolveOverwrite()}>
                  用我的版本覆盖
                </button>
                <button type="button" className="ws-bordered" onClick={() => void keepConflictCopy()}>
                  本地另存副本
                </button>
                <button type="button" className="ws-bordered" onClick={() => void loadRemoteLatest()}>
                  加载远端内容
                </button>
              </div>
            ) : null}
            {findOpen ? (
              <div className="nv-find" role="group" aria-label="正文查找替换">
                <input
                  ref={findInputRef}
                  className="nv-find-input"
                  aria-label="查找正文"
                  placeholder="查找"
                  value={findQuery}
                  onChange={(e) => { setFindQuery(e.target.value); setFindIndex(0); }}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") { e.preventDefault(); gotoMatch(e.shiftKey ? -1 : 1); }
                    if (e.key === "Escape") { e.preventDefault(); setFindOpen(false); }
                  }}
                />
                <span className="nv-find-count" aria-live="polite">
                  {findQuery
                    ? (() => {
                        const total = findMatches(body, findQuery).length;
                        return total === 0 ? "没有匹配" : `第 ${Math.min(findIndex + 1, total)} / ${total} 处`;
                      })()
                    : ""}
                </span>
                <button type="button" className="ws-bordered" aria-label="上一处" onClick={() => gotoMatch(-1)}>上一个</button>
                <button type="button" className="ws-bordered" aria-label="下一处" onClick={() => gotoMatch(1)}>下一个</button>
                <input
                  className="nv-find-input"
                  aria-label="替换为"
                  placeholder="替换为"
                  value={replaceText}
                  onChange={(e) => setReplaceText(e.target.value)}
                />
                <button type="button" className="ws-bordered" aria-label="替换当前" onClick={() => replaceOne()}>替换</button>
                <button type="button" className="ws-bordered" aria-label="全部替换" onClick={() => replaceEvery()}>全部替换</button>
                <button
                  type="button"
                  className="ws-bordered"
                  aria-label="跨笔记全部替换"
                  title="把「查找 / 替换为」应用到所有笔记（每篇生成一次修订）"
                  onClick={() => replaceAcrossNotes()}
                >
                  全部笔记
                </button>

                <button type="button" className="ws-icon-button" aria-label="关闭查找" onClick={() => setFindOpen(false)}>
                  <Icon name="close" size={12} />
                </button>
              </div>
            ) : null}
            <BulkReplacePreview
              hits={bulkPreview?.hits ?? []}
              query={bulkPreview?.query ?? ""}
              onConfirm={() => void applyBulkReplace()}
              onCancel={() => setBulkPreview(null)}
            />
            <div className="nv-format-row" role="group" aria-label="正文格式">
              {MARKDOWN_ACTIONS.map((action) => (
                <button
                  key={action.id}
                  type="button"
                  className="nv-format"
                  aria-label={`插入${action.label}`}
                  title={`${action.label}（再点一次取消）`}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => applyMarkdownButton(action)}
                >
                  {action.label}
                </button>
              ))}
            </div>
            <div className="nv-format-row" role="group" aria-label="插入块">
              <input
                className="nv-block-input"
                aria-label="表格列名"
                placeholder="表格列名（逗号分隔）"
                value={tableColumns}
                onChange={(e) => setTableColumns(e.target.value)}
              />
              <button
                type="button"
                className="nv-format"
                aria-label="插入表格"
                title="插入表格骨架（列名用逗号分隔）"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => insertTableBlock(tableColumns)}
              >
                表格
              </button>
              {/* 表格增删：光标先在表格里，否则按钮点了会如实说没找到表格。 */}
              <button type="button" className="nv-format" aria-label="在上面插一行" title="在光标所在行上面插一行" onMouseDown={(e) => e.preventDefault()} onClick={() => tableOp("rowAbove")}>+行↑</button>
              <button type="button" className="nv-format" aria-label="在下面插一行" title="在光标所在行下面插一行" onMouseDown={(e) => e.preventDefault()} onClick={() => tableOp("rowBelow")}>+行↓</button>
              <button type="button" className="nv-format" aria-label="删除这一行" title="删除光标所在行（表头与分隔行不能删）" onMouseDown={(e) => e.preventDefault()} onClick={() => tableOp("rowDelete")}>-行</button>
              <button type="button" className="nv-format" aria-label="在左边插一列" title="在光标所在列左边插一列" onMouseDown={(e) => e.preventDefault()} onClick={() => tableOp("colLeft")}>+列←</button>
              <button type="button" className="nv-format" aria-label="在右边插一列" title="在光标所在列右边插一列" onMouseDown={(e) => e.preventDefault()} onClick={() => tableOp("colRight")}>+列→</button>
              <button type="button" className="nv-format" aria-label="删除这一列" title="删除光标所在列（至少保留一列）" onMouseDown={(e) => e.preventDefault()} onClick={() => tableOp("colDelete")}>-列</button>
              {/* 单元格编辑：预填当前内容，改完写回那一格；分隔行不能改。 */}
              <input
                className="nv-block-input"
                aria-label="单元格内容"
                placeholder="单元格内容"
                value={tableCellValue}
                onChange={(e) => setTableCellValue(e.target.value)}
                onKeyDown={(e) => { if (e.key === "Enter") editTableCell(); }}
              />
              <button
                type="button"
                className="nv-format"
                aria-label="把光标所在格子改成这个内容"
                title="改光标所在格子（分隔行不能改）"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => editTableCell()}
              >
                改格子
              </button>
              {/* 列对齐：只改分隔行里那一格，数据行不动。 */}
              <select
                className="nv-block-input"
                aria-label="这一列的对齐方式"
                value=""
                onChange={(e) => {
                  if (!e.target.value) return;
                  const selection = currentSelection();
                  if (!findTableAt(selection.text, selection.start)) {
                    setViewError("光标不在表格里。把光标放进表格的某一行再试。");
                    return;
                  }
                  setViewError("");
                  const value = e.target.value;
                  const align = value === "default" ? null : (value as "left" | "center" | "right");
                  applyBlock(setTableColumnAlign(selection, align));
                }}
              >
                <option value="">列对齐…</option>
                <option value="default">默认</option>
                <option value="left">左对齐</option>
                <option value="center">居中</option>
                <option value="right">右对齐</option>
              </select>
              <button
                type="button"
                className="nv-format"
                aria-label="读入光标所在格子的内容"
                title="把光标所在格子的当前内容填进输入框"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  const cell = tableCellAt(currentSelection());
                  if (!cell) { setViewError("光标不在表格的某个格子里（分隔行不能编辑）。"); return; }
                  setViewError("");
                  setTableCellValue(cell.value);
                }}
              >
                读格子
              </button>
              <input
                className="nv-block-input"
                aria-label="链接网址"
                placeholder="链接网址"
                value={linkUrl}
                onChange={(e) => setLinkUrl(e.target.value)}
              />
              <button
                type="button"
                className="nv-format"
                aria-label="插入链接"
                title="把选中的文字变成链接（没选中就用网址当文字）"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => insertLinkBlock(linkUrl)}
              >
                链接
              </button>
              <button
                type="button"
                className="nv-format"
                title="选中同一个正文块内的文字，再复制引用"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => void copyBlockReference()}
              >
                复制块引用
              </button>
            </div>
            <textarea
              ref={bodyRef}
              className="nv-body"
              aria-label="笔记正文"
              placeholder="开始写…（Markdown：# 标题、- 列表、- [ ] 待办、> 引用、``` 代码）"
              value={body}
              onChange={(e) => onEdit(title, e.target.value)}
              onPaste={(e) => {
                const snippet = pastedBlockReference(e.clipboardData.getData("text/plain"));
                if (!snippet) return;
                e.preventDefault();
                const { value: text, selectionStart: start, selectionEnd: end } = e.currentTarget;
                applyBlock(insertMarkdownBlock({ text, start, end }, snippet));
              }}
              onKeyDown={(e) => {
                if (e.key === "Escape") e.currentTarget.blur();
                // Ctrl/Cmd+Z 撤销、Ctrl/Cmd+Shift+Z 或 Ctrl+Y 重做。
                // 自己接管而不是交给浏览器：受控 textarea 上的原生 undo 与 React 写回会打架。
                if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "z") {
                  e.preventDefault();
                  if (e.shiftKey) redoEditStep();
                  else undoEditStep();
                  return;
                }
                if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "y") {
                  e.preventDefault();
                  redoEditStep();
                  return;
                }
                // Ctrl/Cmd+F：打开正文查找（不用再去浏览器搜索里绕一圈）。
                if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "f") {
                  e.preventDefault();
                  setFindOpen(true);
                  window.setTimeout(() => findInputRef.current?.focus(), 0);
                }
              }}
            />
            {(() => {
              const c = countNoteText(body);
              return (
                <p className="nv-count" aria-label="正文字数">
                  {`字数 ${c.chars} · 段落 ${c.paragraphs}`}
                  {/* 撤销/重做入口：键盘可用，但看得见才有人知道能用。 */}
                  {canUndo(editHistory) ? (
                    <button
                      type="button"
                      className="nv-undo-replace"
                      aria-label="撤销正文改动"
                      title="撤销（Ctrl/Cmd+Z）"
                      onMouseDown={(e) => e.preventDefault()}
                      onClick={() => undoEditStep()}
                    >
                      撤销
                    </button>
                  ) : null}
                  {canRedo(editHistory) ? (
                    <button
                      type="button"
                      className="nv-undo-replace"
                      aria-label="重做正文改动"
                      title="重做（Ctrl/Cmd+Shift+Z）"
                      onMouseDown={(e) => e.preventDefault()}
                      onClick={() => redoEditStep()}
                    >
                      重做
                    </button>
                  ) : null}
                </p>
              );
            })()}
            {todoCount.total > 0 ? (
              <p className="nv-count" aria-label="待办进度">
                {`待办 ${todoCount.done} / ${todoCount.total} 已完成`}
              </p>
            ) : null}
            {due.overdue > 0 || due.today > 0 ? (
                <div className="nv-due" aria-label="到期提醒">
                  <span className="nv-due-count">
                    {[
                      due.overdue > 0 ? `逾期 ${due.overdue} 件` : "",
                      due.today > 0 ? `今天到期 ${due.today} 件` : "",
                    ].filter(Boolean).join(" · ")}
                  </span>
                  <ul className="nv-due-list">
                    {dueItems.map((item) => {
                      const state = dueStateOf(item.due);
                      if (state === "upcoming") return null;
                      return (
                        <li key={`${item.todo.line}-${item.due}`} className={`nv-due-item nv-due-${state}`}>
                          {`${state === "overdue" ? "逾期" : "今天"} · ${todoTextWithoutDue(item.todo.text)} · ${item.due}`}
                        </li>
                      );
                    })}
                  </ul>
                </div>
            ) : null}
            <div className="nv-insert-row" aria-label="引用其它笔记">
              <span className="nv-kbs-label">引用：</span>
              <button
                type="button"
                className="ws-bordered"
                onClick={() => setRefPickerOpen(!refPickerOpen)}
              >
                {refPickerOpen ? "收起引用列表" : "引用另一篇笔记"}
              </button>
              {refPickerOpen ? (
                <span className="nv-ref-picker">
                  <input
                    aria-label="搜索要引用的笔记"
                    placeholder="搜索笔记标题或正文…"
                    value={refQuery}
                    onChange={(e) => setRefQuery(e.target.value)}
                  />
                  {referenceCandidates.length === 0 ? (
                    <span className="ws-hint">没有可引用的笔记（库里只有这一篇，或没有匹配）。</span>
                  ) : (
                    referenceCandidates.map((n) => (
                      <button
                        key={`${n.kind}-${n.id}`}
                        type="button"
                        className="nv-ref-item"
                        onClick={() => insertNoteReference(n)}
                      >
                        《{n.title || (n.kind === "material" ? "无标题素材" : "无标题笔记")}》
                        <span className="ws-hint">{n.kind === "material" ? "素材" : "笔记"}</span>
                        <span className="ws-hint">{excerptOf(n, 40)}</span>
                      </button>
                    ))
                  )}
                </span>
              ) : null}
            </div>
            <NoteBacklinks
              links={backlinks}
              onOpen={(noteId) => {
                const target = state.notes.find((n) => n.id === noteId);
                if (target) openNote(target);
              }}
            />
            {attachableMedia.length > 0 || onAddAttachment ? (
              <div className="nv-insert-row" aria-label="插入附件引用">
                <span className="nv-kbs-label">插入附件引用：</span>
                {attachableMedia.length > 0 ? (
                  <select
                    className="nv-kb-select"
                    aria-label="选择要引用的附件"
                    value=""
                    onChange={(e) => { if (e.target.value) { insertAttachment(e.target.value); } }}
                  >
                    <option value="">选择素材附件…</option>
                    {attachableMedia.map((m) => (
                      <option key={m.path} value={m.path}>{m.label}</option>
                    ))}
                  </select>
                ) : null}
                {onAddAttachment ? (
                  <button
                    type="button"
                    className="ws-bordered"
                    onClick={() => void addImageAttachment()}
                  >
                    添加图片
                  </button>
                ) : null}
                <span className="ws-hint">插入后以 `![附件](media/…)` 引用，保存即随笔记全文可搜。</span>
              </div>
            ) : null}
            {/* 笔记内图片的识别（P1-1）：归属当前笔记，图片取正文里的 media/image 引用。
                关掉模块时面板只说「去哪开」，不给点了没反应的按钮。 */}
            {noteSession && noteImages.length > 0 ? (
              <OCRPanel key={noteSession.noteId} ownerKind="note" ownerID={noteSession.noteId} attachments={noteImages} enabled={ocrEnabled} />
            ) : null}
            {/* 别名与图片无关：只要有打开的笔记会话就该能加别名。 */}
            {noteSession ? <NoteAliasesPanel key={noteSession.noteId} noteId={noteSession.noteId} /> : null}
            {/* 核实状态与别名无关，同样只守「有笔记会话」这一个条件。 */}
            {noteSession ? <VerificationPanel key={"verify-" + noteSession.noteId} targetKind="note" targetId={noteSession.noteId} /> : null}
            {/* 关联与核实无关，同样只守「有笔记会话」这一个条件。 */}
            {noteSession ? <LocalGraphPanel key={"graph-" + noteSession.noteId} noteId={noteSession.noteId} /> : null}
            <details className="nv-preview" aria-label="正文预览">
              <summary>预览</summary>
              <MarkdownRenderer
                text={body}
                onToggleTodo={(line) => toggleTodo(line)}
                resolveAttachment={(p) => {
                  const kind = attachmentKindOf(p);
                  if (!kind) return null;
                  if (kind === "document") return { kind, path: p, dir: dirRef.current };
                  if (kind === "ink") {
                    const doc = inkDocs.get(p);
                    return doc ? { kind: "ink" as const, doc } : null;
                  }
                  const url = objectUrls.get(p);
                  return url ? { kind, url } : null;
                }}
                onOpenReference={openReference}
                blockRef={{
                  resolve: (ref) => resolveBlockReference(sourceBodyOf(ref.noteId), ref.blockFingerprint ?? "", ref.excerpt),
                  onOpen: (ref) => openReference(ref.noteId, ref.kind, ref.blockFingerprint),
                  content: (noteId) => sourceBodyOf(noteId),
                  onRebind: (ref, candidate) => {
                    const next = rebindBlockReference(body, ref, candidate.block);
                    if (!next) {
                      setStatusNote("这条引用已不在当前正文里，没有改动。");
                      return;
                    }
                    onEdit(title, next);
                    setStatusNote(`已重绑到第 ${candidate.block.index + 1} 块，引用现在指向改后的内容。`);
                  },
                  onToggleEmbed: (ref, embed) => {
                    const next = setBlockReferenceEmbed(body, ref, embed);
                    if (!next) {
                      setStatusNote("这条引用已不在当前正文里，没有改动。");
                      return;
                    }
                    onEdit(title, next);
                    setStatusNote(embed ? "已改为嵌入显示，源块更新后这里跟着变。" : "已改回只显示引用时的摘录。");
                  },
                }}
              />
            </details>
            {selected ? (
              <div className="nv-meta-row" aria-label="笔记属性">
                <label className="nv-meta-field">
                  <span>笔记本</span>
                  <input
                    list="nv-notebooks"
                    aria-label="笔记本名称"
                    placeholder="未分组"
                    value={metaValues.notebook ?? ""}
                    onChange={(e) => saveMeta({ notebook: e.target.value.trim() || null })}
                  />
                  <datalist id="nv-notebooks">
                    {[...new Set(activeNotes.map((n) => n.notebook).filter(Boolean))].map((nb) => (
                      <option key={nb} value={nb ?? ""} />
                    ))}
                  </datalist>
                </label>
                <label className="nv-meta-field">
                  <span>标签</span>
                  <input
                    aria-label="笔记标签，逗号分隔"
                    placeholder="用逗号分隔，如：工作, 灵感"
                    value={metaValues.tags.join(", ")}
                    onChange={(e) =>
                      saveMeta({ tags: e.target.value.split(/[,，]/).map(s => s.trim()).filter(Boolean) })
                    }
                  />
                </label>
                <label className="nv-profile-exclude">
                  <input
                    type="checkbox"
                    aria-label="排除于个人画像学习"
                    checked={metaValues.excludeFromProfile}
                    onChange={(event) => saveMeta({ excludeFromProfile: event.currentTarget.checked })}
                  />
                  <span>
                    <strong>排除于个人画像</strong>
                    <small>不用于生成个人记忆建议；不影响笔记搜索或其他 AI 功能。</small>
                  </span>
                </label>
              </div>
            ) : null}
            {selected ? (
              <details
                className="nv-history"
                aria-label="修订历史"
                onToggle={(e) => {
                  if (e.currentTarget.open && historyEntries === null && !historyBusy) void loadHistory();
                }}
              >
                <summary>
                  修订历史
                  {historyEntries && historyEntries.length > 0 ? `（${historyEntries.length} 版）` : ""}
                </summary>
                {historyBusy ? <p className="ws-hint">正在读修订历史…</p> : null}
                {historyUnavailable ? (
                  <p className="ws-hint">浏览器体验不保存修订历史；桌面客户端能看到这篇笔记的每一版。</p>
                ) : null}
                {!historyUnavailable && historyEntries && historyEntries.length === 0 ? (
                  <p className="ws-hint">这篇笔记还没有历史版本（保存过一次之后才会有）。</p>
                ) : null}
                {historyEntries && historyEntries.length > 0 ? (
                  <ul className="nv-history-list">
                    {historyEntries.map((entry: NoteRevisionSummary) => (
                      <li key={entry.revision}>
                        <button
                          type="button"
                          className="nv-history-open"
                          aria-pressed={previewRevision?.revision === entry.revision}
                          onClick={() => void openRevision(entry.revision)}
                        >
                          {`第 ${entry.revision} 版`}
                        </button>
                        <span className="nv-history-meta">
                          {new Date(entry.savedAt).toLocaleString("zh-CN", { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit" })}
                          {` · ${entry.chars} 字 · ${entry.title || "(无标题)"}`}
                        </span>
                      </li>
                    ))}
                  </ul>
                ) : null}
                {previewRevision ? (
                  <div className="nv-history-preview">
                    <p className="ws-hint">{`第 ${previewRevision.revision} 版的内容（只读）：`}</p>
                    <pre className="nv-history-body">{previewRevision.bodyMd || "(这一版是空的)"}</pre>
                    <button
                      type="button"
                      className={restoreArmed === previewRevision.revision ? "ws-primary" : "ws-bordered"}
                      onClick={() => void restoreRevision(previewRevision.revision)}
                    >
                      {restoreArmed === previewRevision.revision
                        ? "确认恢复：当前内容会存为一版新的历史"
                        : `恢复到第 ${previewRevision.revision} 版`}
                    </button>
                  </div>
                ) : null}
              </details>
            ) : null}

            {selected ? (
              <div className="nv-kbs" aria-label="所属知识库">
                <span className="nv-kbs-label">知识库：</span>
                {selectedKbIds.length === 0 ? <span className="ws-hint">未加入任何库</span> : null}
                {selectedKbIds.map((kbId) => {
                  const kb = state.knowledgeBases.find((k) => k.id === kbId);
                  return (
                    <span key={kbId} className="nv-kb-chip">
                      {kb?.name ?? kbId}
                      <button type="button" aria-label={`移出 ${kb?.name ?? kbId}`} onClick={() => void doRemoveFromKb(kbId)}>
                        <Icon name="close" size={12} />
                      </button>
                    </span>
                  );
                })}
                {notInKbs.length > 0 ? (
                  <select
                    className="nv-kb-select"
                    aria-label="加入知识库"
                    value=""
                    onChange={(e) => { if (e.target.value) void doAddToKb(e.target.value); }}
                  >
                    <option value="">加入…</option>
                    {notInKbs.map((k: KnowledgeBase) => (
                      <option key={k.id} value={k.id}>{k.name}</option>
                    ))}
                  </select>
                ) : null}
                <button type="button" className="ws-bordered" onClick={() => setKbFormOpen(!kbFormOpen)}>新建库</button>
                {kbFormOpen ? (
                  <span className="nv-kb-form">
                    <input
                      autoFocus
                      aria-label="知识库名称"
                      placeholder="例如：项目 A"
                      value={kbName}
                      onChange={(e) => setKbName(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") { e.preventDefault(); void doCreateKb(); }
                        if (e.key === "Escape") setKbFormOpen(false);
                      }}
                    />
                    <button type="button" className="ws-primary" disabled={!kbName.trim()} onClick={() => void doCreateKb()}>创建</button>
                  </span>
                ) : null}
              </div>
            ) : (
              <p className="ws-hint">这篇还没保存过——写下第一段内容会自动保存并出现在列表里。</p>
            )}
          </>
        )}
      </section>
    </div>
  );
}

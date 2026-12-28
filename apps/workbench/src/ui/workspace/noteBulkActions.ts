import type { Note, NotesState } from "../../domain/note";
import { bulkReplaceTotals, planBulkReplace, type BulkReplaceHit } from "../../domain/noteBulkReplace";
import { bulkRedoTotals, bulkUndoTotals, planBulkRedo, planBulkUndo } from "../../domain/noteBulkUndo";
import type { NoteSession } from "./noteSession";
import { noteForExport } from "./notesEditorGuards";
import {
  addTagsToNotesById,
  bulkReplaceInNotes,
  bulkUndoInNotes,
  deleteTagInNotes,
  exportNotesBundle,
  moveNotesToNotebookById,
  removeTagsFromNotesById,
  renameTagInNotes,
} from "./repository";

export type BulkUndoEntry = { id: string; previousBody: string };
export type BulkRedoEntry = { id: string; undoBody: string; restoredBody: string };

/** 导出多选笔记合集（当前正在编辑的这篇使用实时草稿而非旧快照）。 */
export async function exportSelectedNotesAction(params: {
  visible: Note[];
  batchIds: ReadonlySet<string>;
  currentSession: NoteSession | null;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}): Promise<void> {
  const picked = params.visible
    .filter((n) => params.batchIds.has(n.id))
    .map((n) => noteForExport(n, n.id === params.currentSession?.noteId ? params.currentSession : null));
  if (picked.length === 0) return;
  try {
    const where = await exportNotesBundle(picked);
    if (where) params.setViewNotice(`已导出一份合集（${picked.length} 篇）`);
  } catch (e) {
    params.setViewError(`导出合集失败：${String(e)}`);
  }
}

/** 跨笔记批量替换（预览阶段）：先落脏草稿，再按已落库正文计算命中清单。 */
export async function previewBulkReplaceAction(params: {
  findQuery: string;
  replaceText: string;
  flushAllDirtySessions: () => Promise<boolean>;
  refresh: () => Promise<NotesState | null>;
  setBulkPreview: (preview: { hits: BulkReplaceHit[]; query: string } | null) => void;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}): Promise<void> {
  const q = params.findQuery.trim();
  if (!q) {
    params.setViewError("先在查找框里填要替换的词。");
    return;
  }
  if (!(await params.flushAllDirtySessions())) {
    params.setViewError("有笔记没能保存（冲突或保存失败），先处理那条笔记再预览替换。");
    return;
  }
  const fresh = await params.refresh();
  if (!fresh) return;
  const hits = planBulkReplace(fresh.notes, q, params.replaceText);
  if (hits.length === 0) {
    params.setViewNotice(`没有笔记包含「${q}」，什么都没改。`);
    return;
  }
  params.setBulkPreview({ hits, query: q });
}

/** 跨笔记批量替换（确认写入阶段）：重新落草稿并重算命中，写入前留存撤销凭据。 */
export async function applyBulkReplaceAction(params: {
  pending: { hits: BulkReplaceHit[]; query: string } | null;
  replaceText: string;
  dir: string;
  flushAllDirtySessions: () => Promise<boolean>;
  refresh: () => Promise<NotesState | null>;
  resetSessions: () => void;
  setBulkPreview: (preview: { hits: BulkReplaceHit[]; query: string } | null) => void;
  setBulkUndo: (entries: BulkUndoEntry[] | null) => void;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}): Promise<void> {
  if (!params.pending) return;
  if (!(await params.flushAllDirtySessions())) {
    params.setViewError("有笔记没能保存（冲突或保存失败），先处理那条笔记再替换——直接替换会丢掉未保存的内容。");
    return;
  }
  const fresh = await params.refresh();
  if (!fresh) return;
  params.setBulkPreview(null);
  const hits = planBulkReplace(fresh.notes, params.pending.query, params.replaceText);
  if (hits.length === 0) {
    params.setViewNotice(`这些笔记里已经没有「${params.pending.query}」，什么都没改。`);
    return;
  }
  const totals = bulkReplaceTotals(hits);
  const undoEntries = hits.map((hit) => {
    const before = fresh.notes.find((n) => n.id === hit.id);
    return { id: hit.id, previousBody: before?.bodyMd ?? "" };
  });
  try {
    const result = await bulkReplaceInNotes(hits, fresh.notes, params.dir);
    params.resetSessions();
    await params.refresh();
    const tail = result.failed > 0 ? `，${result.failed} 篇失败` : "";
    params.setViewNotice(`已在 ${result.saved} 篇笔记里替换 ${totals.matches} 处${tail}。可以点「撤销替换」恢复`);
    if (result.saved > 0) params.setBulkUndo(undoEntries);
  } catch (e) {
    params.setViewError(`批量替换失败：${String(e)}`);
  }
}

/** 撤销上一次跨笔记批量替换，并留存重做凭据。 */
export async function undoBulkReplaceAction(params: {
  entries: BulkUndoEntry[] | null;
  dir: string;
  flushAllDirtySessions: () => Promise<boolean>;
  refresh: () => Promise<NotesState | null>;
  resetSessions: () => void;
  setBulkUndo: (entries: BulkUndoEntry[] | null) => void;
  setBulkRedo: (entries: BulkRedoEntry[] | null) => void;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}): Promise<void> {
  if (!params.entries) return;
  if (!(await params.flushAllDirtySessions())) {
    params.setViewError("有笔记没能保存（冲突或保存失败），先处理那条笔记再撤销——直接撤销会丢掉未保存的内容。");
    return;
  }
  const fresh = await params.refresh();
  if (!fresh) return;
  const plans = planBulkUndo(fresh.notes, params.entries);
  const totals = bulkUndoTotals(params.entries, plans);
  if (plans.length === 0) {
    params.setBulkUndo(null);
    params.setViewNotice(`这 ${totals.skipped} 篇已经不在原状（改过或删了），没有可撤销的内容。`);
    return;
  }
  const redoEntries = plans.map((plan) => {
    const before = fresh.notes.find((n) => n.id === plan.id);
    return { id: plan.id, undoBody: before?.bodyMd ?? "", restoredBody: plan.body };
  });
  try {
    const result = await bulkUndoInNotes(plans, fresh.notes, params.dir);
    params.resetSessions();
    await params.refresh();
    params.setBulkUndo(null);
    params.setBulkRedo(redoEntries);
    const tail = result.failed > 0 ? `，${result.failed} 篇失败` : "";
    const skipped = totals.skipped > 0 ? `，${totals.skipped} 篇已不在原状` : "";
    params.setViewNotice(`已撤销 ${result.saved} 篇${tail}${skipped}。可以点「重做替换」恢复`);
  } catch (e) {
    params.setViewError(`撤销替换失败：${String(e)}`);
  }
}

/** 重做上一次已撤销的跨笔记批量替换，只作用于仍停留在撤销结果上的笔记。 */
export async function redoBulkReplaceAction(params: {
  entries: BulkRedoEntry[] | null;
  dir: string;
  flushAllDirtySessions: () => Promise<boolean>;
  refresh: () => Promise<NotesState | null>;
  resetSessions: () => void;
  setBulkUndo: (entries: BulkUndoEntry[] | null) => void;
  setBulkRedo: (entries: BulkRedoEntry[] | null) => void;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}): Promise<void> {
  if (!params.entries) return;
  if (!(await params.flushAllDirtySessions())) {
    params.setViewError("有笔记没能保存（冲突或保存失败），先处理那条笔记再重做——直接重做会丢掉未保存的内容。");
    return;
  }
  const fresh = await params.refresh();
  if (!fresh) return;
  const plans = planBulkRedo(fresh.notes, params.entries);
  const totals = bulkRedoTotals(params.entries, plans);
  if (plans.length === 0) {
    params.setBulkRedo(null);
    params.setViewNotice(`这 ${totals.skipped} 篇已经不在撤销结果上（改过或删了），没有可重做的内容。`);
    return;
  }
  const undoEntries = plans.map((plan) => {
    const before = fresh.notes.find((n) => n.id === plan.id);
    return { id: plan.id, previousBody: before?.bodyMd ?? "" };
  });
  try {
    const result = await bulkUndoInNotes(plans, fresh.notes, params.dir);
    params.resetSessions();
    await params.refresh();
    params.setBulkRedo(null);
    params.setBulkUndo(undoEntries);
    const tail = result.failed > 0 ? `，${result.failed} 篇失败` : "";
    const skipped = totals.skipped > 0 ? `，${totals.skipped} 篇已不在撤销结果上` : "";
    params.setViewNotice(`已重做 ${result.saved} 篇${tail}${skipped}`);
  } catch (e) {
    params.setViewError(`重做替换失败：${String(e)}`);
  }
}

export async function untagSelectedNotesAction(params: {
  batchIds: ReadonlySet<string>;
  batchTags: string;
  dir: string;
  refresh: () => Promise<NotesState | null>;
  clearBatch: () => void;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}): Promise<void> {
  if (params.batchIds.size === 0) return;
  const count = params.batchIds.size;
  params.setViewError("");
  try {
    const result = await removeTagsFromNotesById([...params.batchIds], params.batchTags, params.dir);
    await params.refresh();
    params.clearBatch();
    if (result.changed === 0) {
      params.setViewNotice(`这 ${count} 篇里没有可去掉的标签，没有改动。`);
      return;
    }
    const list = result.removed.length ? `（${result.removed.join("、")}）` : "";
    const tail = result.missing ? `，另有 ${result.missing} 篇没找到` : "";
    params.setViewNotice(`已从 ${result.changed} 篇去掉标签${list}${tail}`);
  } catch (e) {
    params.setViewError(`批量去标签失败：${String(e)}`);
  }
}

export async function renameTagInNotesAction(params: {
  from: string;
  to: string;
  tagFilter: string;
  dir: string;
  setTagFilter: (tag: string) => void;
  refresh: () => Promise<NotesState | null>;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}): Promise<void> {
  params.setViewError("");
  try {
    const result = await renameTagInNotes(params.from, params.to, params.dir);
    if (result.reason === "invalid") {
      params.setViewError("新名字不能是空的。");
      return;
    }
    if (result.changed === 0) {
      params.setViewNotice(`库里没有「${params.from}」这个标签，没有改动。`);
      return;
    }
    const nextTag = params.to.trim().replace(/^#/, "").trim();
    if (params.tagFilter === params.from) params.setTagFilter(nextTag);
    await params.refresh();
    const merged = result.merged > 0 ? `，其中 ${result.merged} 篇与原标签合并` : "";
    params.setViewNotice(`已把「${params.from}」改成「${nextTag}」：${result.changed} 篇${merged}`);
  } catch (e) {
    params.setViewError(`重命名标签失败：${String(e)}`);
  }
}

export async function deleteTagInNotesAction(params: {
  tag: string;
  tagFilter: string;
  dir: string;
  setTagFilter: (tag: string) => void;
  refresh: () => Promise<NotesState | null>;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}): Promise<void> {
  params.setViewError("");
  try {
    const result = await deleteTagInNotes(params.tag, params.dir);
    if (result.reason === "invalid") {
      params.setViewError("没有选中要删除的标签。");
      return;
    }
    if (result.changed === 0) {
      params.setViewNotice(`库里没有笔记带「${params.tag}」这个标签，没有改动。`);
      return;
    }
    if (params.tagFilter === params.tag) params.setTagFilter("");
    await params.refresh();
    params.setViewNotice(`已删除标签「${params.tag}」：${result.changed} 篇摘掉了它`);
  } catch (e) {
    params.setViewError(`删除标签失败：${String(e)}`);
  }
}

export async function tagSelectedNotesAction(params: {
  batchIds: ReadonlySet<string>;
  batchTags: string;
  dir: string;
  refresh: () => Promise<NotesState | null>;
  clearBatch: () => void;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}): Promise<void> {
  if (params.batchIds.size === 0) return;
  const count = params.batchIds.size;
  params.setViewError("");
  try {
    const result = await addTagsToNotesById([...params.batchIds], params.batchTags, params.dir);
    await params.refresh();
    params.clearBatch();
    if (result.tagged === 0) {
      params.setViewNotice(`这 ${count} 篇里没有需要新增的标签，没有改动。`);
      return;
    }
    const list = result.added.length ? `（${result.added.join("、")}）` : "";
    const tail = result.missing ? `，另有 ${result.missing} 篇没找到` : "";
    params.setViewNotice(`已给 ${result.tagged} 篇加上标签${list}${tail}`);
  } catch (e) {
    params.setViewError(`批量加标签失败：${String(e)}`);
  }
}

export async function moveSelectedNotesAction(params: {
  batchIds: ReadonlySet<string>;
  batchNotebook: string;
  dir: string;
  refresh: () => Promise<NotesState | null>;
  clearBatchIds: () => void;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}): Promise<void> {
  if (params.batchIds.size === 0) return;
  params.setViewError("");
  try {
    const result = await moveNotesToNotebookById([...params.batchIds], params.batchNotebook, params.dir);
    await params.refresh();
    params.clearBatchIds();
    const where = result.notebook ? `「${result.notebook}」` : "未分组";
    const tail = result.missing ? `，另有 ${result.missing} 篇没找到` : "";
    params.setViewNotice(`已把 ${result.moved} 篇移到${where}${tail}`);
  } catch (e) {
    params.setViewError(`批量移动失败：${String(e)}`);
  }
}

import { IGNORED_REF_LIMIT } from "../../../domain/referenceIgnore";
import {
  NoteConflictError,
  addTagsToNotes,
  removeTagsFromNotes,
  renameTag,
  deleteTag,
  addNoteToKb as domainAddToKb,
  createKnowledgeBase as domainCreateKb,
  deleteNote as domainDeleteNote,
  createNoteDraft,
  duplicateNoteDraft,
  emptyNotesState,
  moveNotesToNotebook,
  noteToMarkdown,
  restoreNote as domainRestoreNote,
  restoreNoteRaw as domainRestoreNoteRaw,
  noteFromJson,
  removeNoteFromKb as domainRemoveFromKb,
  upsertNote as domainUpsert,
} from "../../../domain/note";
import type { KnowledgeBase, Note, NoteRestoreAction, NoteRevision, NoteRevisionSummary, NoteSaveOutcome, NotesState } from "../../../domain/note";
import { inShell } from "../../../shell/platform";
import { goalListActive, kbAddNote, kbCreate, kbList, kbMembership, kbRemoveNote, kbRestoreMembership, noteDelete, noteEnsureFromMaterial, noteHistoryList, noteHistoryRead, noteListScope, noteRestore, noteRestoreUpsert, noteUpsert, pickMarkdownSavePath, readImportReport, readMedia, saveImportReport, writeTextFile } from "../../../shell/store";
import type { Goal } from "../../../shell/store";
import { IGNORED_DUE_LIMIT } from "../../../domain/dueIgnore";
import { combineNotesForExport, exportBundleFileName } from "../../../domain/noteExport";
import { parseImportReport, serializeImportReport } from "../../../domain/importReport";
import type { ImportReport } from "../../../domain/importReport";

// ---------- 笔记与知识库（R1）：桌面走 SQLite 命令，浏览器体验走领域纯函数 + localStorage ----------
const notesKey = "knowflick.notes.v1";

const notesCorruptedKey = "knowflick.notes.corrupted";

/**
 * 引用体检里「已忽略」的那些（C05）。
 *
 * 存 localStorage 而不是笔记库：忽略是**本机的界面决定**，不改正文、不进修订、
 * 也不该跟着备份跑到另一台机器上去（那边可能正想处理这几条）。
 */
function ignoredRefsKey(scope: string): string {
  return `knowflick.audit.ignored.v1:${encodeURIComponent(scope)}`;
}

/** 读忽略表。存储不可用或内容坏了都当空表——忽略表丢了顶多清单长一点，不该挡住页面。 */
export function readIgnoredRefs(scope: string): string[] {
  try {
    const raw = localStorage.getItem(ignoredRefsKey(scope));
    if (!raw) return [];
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return [...new Set(parsed.filter((k): k is string => typeof k === "string"))].slice(-IGNORED_REF_LIMIT);
  } catch {
    return [];
  }
}

/** 写忽略表。写失败只影响「这次忽略没记住」，界面照常工作。 */
export function writeIgnoredRefs(keys: readonly string[], scope: string): boolean {
  try {
    localStorage.setItem(ignoredRefsKey(scope), JSON.stringify(keys.slice(-IGNORED_REF_LIMIT)));
    return true;
  } catch {
    return false; // 调用方保留会话状态，并说明这次未能记住偏好。
  }
}

/**
 * 浏览器笔记存储损坏异常（T07，收口审计 KF-010）。
 * 携带损坏的原始字符串与原因，阻止任何后续写操作静默覆盖原始数据。
 */
export class BrowserNotesCorruptError extends Error {
  constructor(readonly rawData: string, readonly reason: string) {
    super(`浏览器笔记存储损坏（${reason}）。已锁定写操作并隔离备份原始数据，请先导出备份或恢复后再进行修改。`);
    this.name = "BrowserNotesCorruptError";
  }
}

let isNotesCorruptedLocked = false;

export function readCorruptedNotesBackup(): string | null {
  try {
    return localStorage.getItem(notesCorruptedKey);
  } catch {
    return null;
  }
}

export function clearCorruptedNotesLockAndReset(): void {
  isNotesCorruptedLocked = false;
  try {
    localStorage.removeItem(notesCorruptedKey);
  } catch {
    /* 忽略 */
  }
}

function preserveCorruptedRaw(raw: string, reason: string): never {
  isNotesCorruptedLocked = true;
  try {
    localStorage.setItem(notesCorruptedKey, raw);
  } catch {
    // 若 localStorage 配额超限无法写入备份 key，依然保持锁定保护，不吞原始 raw
  }
  throw new BrowserNotesCorruptError(raw, reason);
}

function browserNotes(): NotesState {
  if (isNotesCorruptedLocked) {
    const backup = readCorruptedNotesBackup() || localStorage.getItem(notesKey) || "";
    throw new BrowserNotesCorruptError(backup, "存储处于损坏锁定保护状态");
  }
  const raw = localStorage.getItem(notesKey);
  if (!raw || !raw.trim()) return emptyNotesState();

  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch (e) {
    preserveCorruptedRaw(raw, `JSON 解析失败: ${e instanceof Error ? e.message : String(e)}`);
  }

  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    preserveCorruptedRaw(raw, "根结构不是有效的对象");
  }

  const p = parsed as Partial<NotesState>;
  if (p.notes !== undefined && !Array.isArray(p.notes)) {
    preserveCorruptedRaw(raw, "notes 字段不是数组");
  }
  if (p.knowledgeBases !== undefined && !Array.isArray(p.knowledgeBases)) {
    preserveCorruptedRaw(raw, "knowledgeBases 字段不是数组");
  }
  if (p.membership !== undefined && (typeof p.membership !== "object" || p.membership === null || Array.isArray(p.membership))) {
    preserveCorruptedRaw(raw, "membership 字段不是键值映射");
  }

  const notesList = p.notes ?? [];
  for (const item of notesList) {
    if (typeof item !== "object" || item === null || !("id" in item) || typeof (item as { id: unknown }).id !== "string") {
      preserveCorruptedRaw(raw, "notes 数组中包含缺少 id 或非对象的条目");
    }
  }

  return {
    notes: notesList,
    knowledgeBases: p.knowledgeBases ?? [],
    membership: p.membership ?? {},
  };
}

function browserNotesWrite(state: NotesState) {
  if (isNotesCorruptedLocked) {
    throw new Error("浏览器笔记数据已损坏且已锁定写入保护。为防止覆盖残留数据，禁止写入。");
  }
  try {
    localStorage.setItem(notesKey, JSON.stringify(state));
  } catch (err) {
    if (err instanceof DOMException && err.name === "QuotaExceededError") {
      throw new Error("浏览器存储已满，这次改动没能保存。导出备份后清理内容，或改用桌面客户端。");
    }
    throw err;
  }
}

/**
 * 复制一篇笔记（B02）。
 *
 * 两份实现同一语义：都只构造草稿，再走各自的 upsert（base=0）——修订号、时间与冲突
 * 判定都留在那一处，复制不自己拼「已保存」的记录。
 */
/** 笔记对象 → 宿主命令入参（原 Rust 命令入参，迁 Go 后结构未变）。两条写入路径（保存、复制）共用一份。 */
function notePayload(note: Note) {
  return {
    id: note.id,
    title: note.title,
    bodyMd: note.bodyMd,
    notebook: note.notebook,
    tagsJson: JSON.stringify(note.tags),
    isPinned: note.isPinned,
    isFavorite: note.isFavorite,
    archivedAt: note.archivedAt,
    sourceMaterialId: note.sourceMaterialId,
    currentRevision: note.currentRevision,
    createdAt: note.createdAt,
    updatedAt: note.updatedAt,
    isDeleted: note.isDeleted,
    deletedAt: note.deletedAt,
    excludeFromProfile: note.excludeFromProfile,
  };
}

export async function duplicateNoteById(id: string, dir: string): Promise<Note> {
  // 返回**落库后**的那条记录，不是草稿：草稿的 currentRevision 还是 0，
  // 拿它去开编辑器会让下一次保存的 base 与库里的修订对不上（表现为一编辑就冲突）。
  if (inShell()) {
    const state = await readNotes(dir);
    const draft = duplicateNoteDraft(state, id);
    await noteUpsert(notePayload(draft), 0, dir);
    const after = await readNotes(dir);
    return after.notes.find((n) => n.id === draft.id) ?? draft;
  }
  const state = browserNotes();
  const draft = duplicateNoteDraft(state, id);
  const { state: next } = domainUpsert(state, draft, 0);
  browserNotesWrite(next);
  return next.notes.find((n) => n.id === draft.id) ?? draft;
}

/**
 * 批量把笔记移到某个笔记本（空串 = 移出笔记本）。
 *
 * 元数据变化，不追加修订：两条写入路径都走 upsert（base = 当前修订），语义与单篇改本一致。
 * 返回实际移动的篇数与「找不到的 id」数——界面据此说「N 篇已移动、M 篇没找到」，
 * 而不是笼统的「操作完成」。
 */
/**
 * 批量给笔记加标签（B03）。
 *
 * 与批量移动对称：元数据变化、不追加修订；桌面端逐篇 upsert（base = 当前修订），
 * 浏览器端一次写回。返回值带上「真的打了几篇」与「几篇没找到」，界面才能如实说。
 */
/**
 * 批量去掉标签（B03）。与加标签完全对称：元数据变化、不追加修订、没有真变化就不写。
 */
/**
 * 重命名一个标签（B03）。改的是库里的所有笔记，与批量标签同一口径：元数据、不追加修订。
 */
/**
 * 删除一个标签（B03）：库里的所有笔记一起摘掉。与批量标签同一口径——元数据、不追加修订。
 */
/** 忽略记录的作用域键：按库目录分开，两个库互不影响。 */
export function ignoredDueKey(scope: string): string {
  return `knowflick.due.ignored.v1:${encodeURIComponent(scope)}`;
}

/**
 * 读忽略记录。任何异常都当空——一个坏掉的偏好不该让笔记页打不开。
 * 去重后只保留最后 LIMIT 条（与写入时同一口径）。
 */
export function readIgnoredDue(scope: string): string[] {
  try {
    const raw = localStorage.getItem(ignoredDueKey(scope));
    if (!raw) return [];
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    const keys = parsed.filter((item): item is string => typeof item === "string" && item.length > 0);
    return [...new Set(keys)].slice(-IGNORED_DUE_LIMIT);
  } catch {
    return [];
  }
}

/** 写忽略记录；存储不可用（隐私模式/配额满）时返回 false，界面据此如实说明。 */
export function writeIgnoredDue(keys: readonly string[], scope: string): boolean {
  try {
    localStorage.setItem(ignoredDueKey(scope), JSON.stringify(keys.slice(-IGNORED_DUE_LIMIT)));
    return true;
  } catch {
    return false;
  }
}

export async function deleteTagInNotes(
  tag: string,
  dir: string
): Promise<{ changed: number; reason?: "invalid" }> {
  const now = Date.now();
  if (inShell()) {
    const state = await readNotes(dir);
    const plan = deleteTag(state, tag, now);
    for (const id of plan.changed) {
      const note = plan.state.notes.find((n) => n.id === id);
      if (!note) continue;
      await noteUpsert(notePayload(note), note.currentRevision, dir);
    }
    return { changed: plan.changed.length, reason: plan.reason };
  }
  const state = browserNotes();
  const plan = deleteTag(state, tag, now);
  if (plan.changed.length > 0) browserNotesWrite(plan.state);
  return { changed: plan.changed.length, reason: plan.reason };
}

export async function renameTagInNotes(
  from: string,
  to: string,
  dir: string
): Promise<{ changed: number; merged: number; reason?: "invalid" | "unchanged" }> {
  const now = Date.now();
  if (inShell()) {
    const state = await readNotes(dir);
    const plan = renameTag(state, from, to, now);
    for (const id of plan.changed) {
      const note = plan.state.notes.find((n) => n.id === id);
      if (!note) continue;
      await noteUpsert(notePayload(note), note.currentRevision, dir);
    }
    return { changed: plan.changed.length, merged: plan.merged, reason: plan.reason };
  }
  const state = browserNotes();
  const plan = renameTag(state, from, to, now);
  if (plan.changed.length > 0) browserNotesWrite(plan.state);
  return { changed: plan.changed.length, merged: plan.merged, reason: plan.reason };
}

export async function removeTagsFromNotesById(
  ids: readonly string[],
  rawTags: string,
  dir: string
): Promise<{ changed: number; missing: number; removed: string[] }> {
  const now = Date.now();
  if (inShell()) {
    const state = await readNotes(dir);
    const plan = removeTagsFromNotes(state, ids, rawTags, now);
    for (const id of plan.changed) {
      const note = plan.state.notes.find((n) => n.id === id);
      if (!note) continue;
      await noteUpsert(notePayload(note), note.currentRevision, dir);
    }
    return { changed: plan.changed.length, missing: plan.missing.length, removed: plan.removed };
  }
  const state = browserNotes();
  const plan = removeTagsFromNotes(state, ids, rawTags, now);
  if (plan.changed.length > 0) browserNotesWrite(plan.state);
  return { changed: plan.changed.length, missing: plan.missing.length, removed: plan.removed };
}

export async function addTagsToNotesById(
  ids: readonly string[],
  rawTags: string,
  dir: string
): Promise<{ tagged: number; missing: number; added: string[] }> {
  const now = Date.now();
  if (inShell()) {
    const state = await readNotes(dir);
    const plan = addTagsToNotes(state, ids, rawTags, now);
    for (const id of plan.tagged) {
      const note = plan.state.notes.find((n) => n.id === id);
      if (!note) continue;
      await noteUpsert(notePayload(note), note.currentRevision, dir);
    }
    return { tagged: plan.tagged.length, missing: plan.missing.length, added: plan.added };
  }
  const state = browserNotes();
  const plan = addTagsToNotes(state, ids, rawTags, now);
  // 一篇都没变就不写：白写一次等于无谓地动一遍存储。
  if (plan.tagged.length > 0) browserNotesWrite(plan.state);
  return { tagged: plan.tagged.length, missing: plan.missing.length, added: plan.added };
}

export async function moveNotesToNotebookById(
  ids: readonly string[],
  notebook: string,
  dir: string
): Promise<{ moved: number; missing: number; notebook: string | null }> {
  const now = Date.now();
  if (inShell()) {
    const state = await readNotes(dir);
    const plan = moveNotesToNotebook(state, ids, notebook, now);
    for (const id of plan.moved) {
      const before = state.notes.find((n) => n.id === id);
      const note = plan.state.notes.find((n) => n.id === id);
      if (!before || !note) continue;
      // 已经是目标笔记本的不再写一次（省一次 IPC，也不白改 updatedAt）。
      if (before.notebook === note.notebook) continue;
      await noteUpsert(notePayload(note), note.currentRevision, dir);
    }
    return { moved: plan.moved.length, missing: plan.missing.length, notebook: plan.notebook };
  }
  const state = browserNotes();
  const plan = moveNotesToNotebook(state, ids, notebook, now);
  browserNotesWrite(plan.state);
  return { moved: plan.moved.length, missing: plan.missing.length, notebook: plan.notebook };
}

/**
 * 一篇笔记的修订历史。
 *
 * 浏览器体验没有修订表（localStorage 只存当前态），返回 `null` 表示「这里读不到」，
 * 与「读了但是空的」区分开——界面据此说真话，而不是显示「暂无历史」骗人。
 */
export async function readNoteHistory(dir: string, id: string): Promise<NoteRevisionSummary[] | null> {
  if (!inShell()) return null;
  return await noteHistoryList(dir, id);
}

/** 读某一版完整内容；浏览器体验返回 null。 */
export async function readNoteRevision(dir: string, id: string, revision: number): Promise<NoteRevision | null> {
  if (!inShell()) return null;
  return await noteHistoryRead(dir, id, revision);
}

/** 导出文件名：去掉路径分隔与控制字符，空标题给个可读的兜底。 */
export function noteExportFileName(note: Note): string {
  const raw = (note.title || "无标题笔记").replace(/[\\/:*?"<>|\u0000-\u001f]+/g, " ").trim();
  const base = raw.slice(0, 80) || "无标题笔记";
  return `${base}.md`;
}

/**
 * 单篇笔记导出为 Markdown（B02）。
 *
 * 桌面端走原生保存对话框 + `write_text_file`；浏览器体验用下载（同样落成 .md 文件）。
 * 返回实际写到的位置或文件名，取消则返回 null——界面据此决定是否说「已导出」。
 */
/**
 * 批量导出为一份 Markdown 合集（B02）。
 *
 * 与单篇导出同一套落盘方式：桌面端走原生保存对话框，浏览器体验用下载。
 * 返回实际写到的位置或文件名，取消则返回 null。
 */
/**
 * 跨笔记批量替换（B01 收尾）。
 *
 * 每篇都走**正常保存路径**（`saveNote` 带当前修订号）：批量替换不是「一把梭写盘」，
 * 而是一篇一次修订——用户能在修订历史里逐篇回退。
 *
 * 单篇失败不打断其余：结果里分 `saved` 与 `failed`，界面才能如实说「改了 N 篇，M 篇失败」。
 */
/**
 * 批量替换的一键撤销（B01）：把每篇写回替换前的正文。
 *
 * 与批量替换对称：每篇一次修订，历史只增不改——撤销本身也能再被撤销。
 * 单篇失败不打断其余，结果分 saved / failed。
 */
export async function bulkUndoInNotes(
  plans: readonly { id: string; body: string }[],
  notes: readonly Note[],
  dir: string,
): Promise<{ saved: number; failed: number }> {
  return writeNoteBodies(plans, notes, dir);
}

/**
 * 按 id 批量写正文：批量替换、撤销替换、到期待办的就地处理都走这一条。
 *
 * 为什么合并成一个：这三处要的语义完全一样——「拿当前修订号写回某几篇的正文，
 * 单篇失败不打断其余」。各写一份只会让「修订号怎么传」「失败怎么算」逐渐分叉。
 */
export async function writeNoteBodies(
  plans: readonly { id: string; body: string }[],
  notes: readonly Note[],
  dir: string,
): Promise<{ saved: number; failed: number }> {
  let saved = 0;
  let failed = 0;
  for (const plan of plans) {
    const note = notes.find((n) => n.id === plan.id);
    if (!note) { failed += 1; continue; }
    try {
      await saveNote({ ...note, bodyMd: plan.body }, note.currentRevision, dir);
      saved += 1;
    } catch {
      failed += 1;
    }
  }
  return { saved, failed };
}

/** 跨笔记批量替换（B01）：每篇走正常保存路径，一篇一次修订。 */
export async function bulkReplaceInNotes(
  hits: readonly { id: string; body: string }[],
  notes: readonly Note[],
  dir: string,
): Promise<{ saved: number; failed: number }> {
  return writeNoteBodies(hits, notes, dir);
}

export async function exportNotesBundle(
  notes: readonly Note[],
  title = "笔记合集",
): Promise<string | null> {
  const markdown = combineNotesForExport(notes, title);
  const fileName = exportBundleFileName(title);
  if (inShell()) {
    const dest = await pickMarkdownSavePath(fileName);
    if (!dest) return null;
    await writeTextFile(dest, markdown);
    return dest;
  }
  const blob = new Blob([markdown], { type: "text/markdown;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = fileName;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 0);
  return fileName;
}

export async function exportNoteMarkdown(note: Note): Promise<string | null> {
  const markdown = noteToMarkdown(note);
  const fileName = noteExportFileName(note);
  if (inShell()) {
    const dest = await pickMarkdownSavePath(fileName);
    if (!dest) return null;
    await writeTextFile(dest, markdown);
    return dest;
  }
  const blob = new Blob([markdown], { type: "text/markdown;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = fileName;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 0);
  return fileName;
}

/** 读库内附件字节；浏览器体验没有 media/ 文件，返回 null（界面显示「附件缺失」）。 */
export async function readNoteMedia(relative: string, dir: string): Promise<Uint8Array | null> {
  if (!inShell()) return null;
  return await readMedia(relative, dir);
}

export type NoteListScope = "active" | "deleted" | "all";

/**
 * 桌面端按范围分页读笔记（T02，审计 KF-005）。
 *
 * 旧的 `noteList(false, …)` 只列正常笔记，布尔 true 又「只列回收站」——
 * 调用方把它当「包含全部」用，桌面回收站因此一直是空的。现在范围显式
 * 三段，分页走完不设 10000 隐含上限；浏览器仓储本来就是全量数组。
 */
export async function readNotesPage(
  dir: string,
  scope: NoteListScope,
  limit: number,
  offset: number
): Promise<Note[]> {
  if (!inShell()) {
    const all = browserNotes().notes;
    const filtered = scope === "active" ? all.filter((n) => !n.isDeleted) : scope === "deleted" ? all.filter((n) => n.isDeleted) : all;
    return filtered.slice(offset, offset + limit);
  }
  const page = await noteListScope(dir, scope, limit, offset);
  return page.map(noteFromJson);
}

export async function readNotes(dir: string): Promise<NotesState> {
  if (!inShell()) return browserNotes();
  const pageSize = 500;
  const notes: Note[] = [];
  for (let offset = 0; ; offset += pageSize) {
    const page = await readNotesPage(dir, "all", pageSize, offset);
    notes.push(...page);
    if (page.length < pageSize) break;
  }
  const [kbs, membership] = await Promise.all([kbList(dir), kbMembership(dir)]);
  return {
    notes,
    knowledgeBases: kbs as KnowledgeBase[],
    membership,
  };
}

/** 保存笔记：修订冲突统一抛 NoteConflictError（两种实现同一语义）。 */
export async function saveNote(note: Note, baseRevision: number, dir: string): Promise<NoteSaveOutcome> {
  if (inShell()) {
    try {
      return await noteUpsert(notePayload(note), baseRevision, dir);
    } catch (err) {
      // 宿主侧（Go 的 errtext）冲突消息带「当前修订 N」——还原成带结构的错误，界面才能给出
      // 「内容已在别处更新」而不是一句英文异常。
      const message = err instanceof Error ? err.message : String(err);
      const m = message.match(/当前修订 (\d+)/);
      if (m) throw new NoteConflictError(Number(m[1]));
      throw err;
    }
  }
  const { state, outcome } = domainUpsert(browserNotes(), note, baseRevision);
  browserNotesWrite(state);
  return outcome;
}

export async function ensureNoteFromMaterial(
  material: { id: string; title: string; rawText: string; cleanedMarkdown?: string | null },
  dir: string
): Promise<NoteSaveOutcome> {
  if (inShell()) return noteEnsureFromMaterial(material.id, dir);
  const state = browserNotes();
  const existing = state.notes.find((n) => n.sourceMaterialId === material.id && !n.isDeleted);
  if (existing) return { id: existing.id, revision: existing.currentRevision, created: false };
  const note: Note = {
    ...createNoteDraft(Date.now()),
    title: material.title,
    bodyMd: (material.cleanedMarkdown && material.cleanedMarkdown.trim()) || material.rawText,
    sourceMaterialId: material.id,
  };
  const { state: next, outcome } = domainUpsert(state, note, 0);
  browserNotesWrite(next);
  return outcome;
}

// ---------- 导入转换报告（R2 导入向导；桌面 meta 文件，浏览器 localStorage） ----------
const reportKey = "knowflick.importReport.v1";

export async function readLastImportReport(dir: string) {
  const raw = inShell() ? await readImportReport(dir) : localStorage.getItem(reportKey);
  return parseImportReport(raw);
}

export async function saveLastImportReport(report: ImportReport, dir: string): Promise<void> {
  const text = serializeImportReport(report);
  if (inShell()) { await saveImportReport(text, dir); return; }
  localStorage.setItem(reportKey, text);
}

export async function activeGoals(dir: string): Promise<Goal[]> {
  if (inShell()) return goalListActive(dir);
  // 浏览器模式：项目记忆数据层在 R4 尚无浏览器实现——如实返回空
  return [];
}

export async function deleteNoteById(id: string, dir: string): Promise<void> {
  if (inShell()) { await noteDelete(id, dir); return; }
  browserNotesWrite(domainDeleteNote(browserNotes(), id));
}

export async function restoreNoteById(id: string, dir: string): Promise<void> {
  if (inShell()) { await noteRestore(id, dir); return; }
  browserNotesWrite(domainRestoreNote(browserNotes(), id));
}

/**
 * 备份恢复专用写入（T04，审计 KF-003）：按包内当前态原样落库，
 * 修订号/时间/删除态保留，处置结果逐条上报，不与普通编辑混用。
 */
export async function restoreNoteFromBackup(
  note: Note,
  dir: string
): Promise<NoteRestoreAction> {
  if (inShell()) return noteRestoreUpsert({ ...note, tagsJson: JSON.stringify(note.tags) }, dir);
  const { state, action } = domainRestoreNoteRaw(browserNotes(), note);
  if (action !== "skippedLocalNewer" && action !== "skippedDivergent" && action !== "current") {
    browserNotesWrite(state);
  }
  return action;
}

export async function createKnowledgeBaseNamed(id: string, name: string, description: string, dir: string): Promise<void> {
  if (inShell()) { await kbCreate(id, name, description, dir); return; }
  browserNotesWrite(domainCreateKb(browserNotes(), { id, name, description }));
}

export async function addNoteToKnowledgeBase(kbId: string, noteId: string, dir: string): Promise<void> {
  if (inShell()) { await kbAddNote(kbId, noteId, dir); return; }
  browserNotesWrite(domainAddToKb(browserNotes(), kbId, noteId));
}

export async function removeNoteFromKnowledgeBase(kbId: string, noteId: string, dir: string): Promise<void> {
  if (inShell()) { await kbRemoveNote(kbId, noteId, dir); return; }
  browserNotesWrite(domainRemoveFromKb(browserNotes(), kbId, noteId));
}

export interface MembershipRestoreEntry { kbId: string; noteId: string; addedAt: number }

export interface MembershipRestoreOutcome { kbId: string; noteId: string; action: "added" | "existing" | "failed"; error: string | null }

/**
 * 备份恢复专用：按包内 addedAt 挂成员关系（T04，审计 KF-006）。
 * 逐条处置上报；浏览器路径先确认库与笔记都存在（与原 Rust 层同语义），再幂等写入。
 */
export async function restoreMembershipFromBackup(
  entries: MembershipRestoreEntry[],
  dir: string
): Promise<MembershipRestoreOutcome[]> {
  if (inShell()) {
    const outcomes = await kbRestoreMembership(
      entries.map((e) => ({ kbId: e.kbId, noteId: e.noteId, addedAt: e.addedAt })),
      dir
    );
    return outcomes.map((o) => ({
      kbId: o.kbId,
      noteId: o.noteId,
      action: (["added", "existing", "failed"].includes(o.action) ? o.action : "failed") as MembershipRestoreOutcome["action"],
      error: o.error,
    }));
  }
  const state = browserNotes();
  let next = state;
  let mutated = false;
  const results: MembershipRestoreOutcome[] = [];
  for (const e of entries) {
    if (!next.knowledgeBases.some((k) => k.id === e.kbId)) {
      results.push({ kbId: e.kbId, noteId: e.noteId, action: "failed", error: "知识库不存在" });
      continue;
    }
    if (!next.notes.some((n) => n.id === e.noteId)) {
      results.push({ kbId: e.kbId, noteId: e.noteId, action: "failed", error: "笔记不存在" });
      continue;
    }
    const key = `${e.kbId}\n${e.noteId}`;
    if (next.membership[key] !== undefined) {
      results.push({ kbId: e.kbId, noteId: e.noteId, action: "existing", error: null });
      continue;
    }
    next = domainAddToKb(next, e.kbId, e.noteId, e.addedAt);
    mutated = true;
    results.push({ kbId: e.kbId, noteId: e.noteId, action: "added", error: null });
  }
  if (mutated) browserNotesWrite(next);
  return results;
}

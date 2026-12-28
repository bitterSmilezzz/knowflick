import type { Note, NotesState } from "../../domain/note";
import type { DueTodoItem } from "../../domain/dueInbox";
import { rescheduleTodoInBody, snoozeTodoInBody } from "../../domain/noteDueAction";
import { toggleNoteTodo } from "../../domain/noteTodo";
import { removeReferenceFromBody, type ReferenceIssue } from "../../domain/referenceAudit";
import { markLineVerified } from "../../domain/noteVerify";
import type { VerifyInboxItem } from "../../domain/verifyInbox";
import type { NoteSession } from "./noteSession";
import { saveNote, writeNoteBodies } from "./repository";

export interface NoteLineWritePorts {
  notes: Note[];
  dir: string;
  sessions: Map<string, NoteSession>;
  selectedId: string | null;
  editorTitle: string;
  onEdit: (nextTitle: string, nextBody: string) => void;
  refresh: () => Promise<NotesState | null>;
  setViewNotice: (msg: string) => void;
  setViewError: (msg: string) => void;
}

/**
 * 把单篇笔记的正文变更安全写回：
 * - 当前打开的笔记走 `onEdit` + `session.flush()`（同步编辑器状态，避免库变了屏幕还是旧文）；
 * - 后台会话只写会话并 flush；
 * - 未打开的笔记走 `writeNoteBodies`（一次修订）。
 */
export async function writeNoteBodyViaSessionOrDisk(
  note: Note,
  nextBody: string,
  ports: NoteLineWritePorts,
): Promise<void> {
  const session = ports.sessions.get(note.id);
  if (session && ports.selectedId === note.id) {
    ports.onEdit(ports.editorTitle, nextBody);
    await session.flush();
  } else if (session) {
    session.edit(note.title, nextBody);
    await session.flush();
  } else {
    await writeNoteBodies([{ id: note.id, body: nextBody }], ports.notes, ports.dir);
  }
  await ports.refresh();
}

/** 从引用体检结果中移除单条失效引用。 */
export async function removeAuditIssueAction(params: {
  issue: ReferenceIssue;
  notes: Note[];
  dir: string;
  sessions: Map<string, NoteSession>;
  selectedId: string | null;
  setTitle: (title: string) => void;
  setBody: (body: string) => void;
  refresh: () => Promise<NotesState | null>;
  setViewError: (msg: string) => void;
}): Promise<void> {
  const note = params.notes.find((n) => n.id === params.issue.noteId);
  if (!note) return;
  const { body: nextBody, removed } = removeReferenceFromBody(
    note.bodyMd,
    params.issue.targetId,
    params.issue.referenceKey,
  );
  if (removed === 0) {
    params.setViewError("没有找到这条引用——可能已经被删掉了。");
    return;
  }
  const session = params.sessions.get(note.id);
  if (session) {
    session.edit(note.title, nextBody);
    if (params.selectedId === note.id) {
      params.setTitle(note.title);
      params.setBody(nextBody);
    }
    return;
  }
  try {
    await saveNote({ ...note, bodyMd: nextBody }, note.currentRevision, params.dir);
    await params.refresh();
  } catch (e) {
    params.setViewError(`删除这条引用失败：${String(e)}`);
  }
}

/** 将某条待核实断言标记为已核实（仅去掉该行 `❓`）。 */
export async function markVerifiedItemAction(
  item: VerifyInboxItem,
  ports: NoteLineWritePorts,
): Promise<void> {
  const note = ports.notes.find((n) => n.id === item.noteId);
  if (!note) {
    ports.setViewError("这篇笔记已经不在列表里了。");
    return;
  }
  const out = markLineVerified(note.bodyMd, item.line);
  if (!out.changed) {
    ports.setViewError("这一行的待验证标记已经没了，刷新后再试。");
    return;
  }
  ports.setViewError("");
  try {
    await writeNoteBodyViaSessionOrDisk(note, out.body, ports);
    ports.setViewNotice(`已核实：${item.text.slice(0, 40)}${item.text.length > 40 ? "…" : ""}`);
  } catch (e) {
    ports.setViewError(`标记已核实失败：${String(e)}`);
  }
}

/** 将某条到期待办改期到指定日期。 */
export async function rescheduleDueItemAction(
  item: DueTodoItem,
  date: string,
  ports: NoteLineWritePorts,
): Promise<void> {
  const note = ports.notes.find((n) => n.id === item.noteId);
  if (!note) {
    ports.setViewError("这篇笔记已经不在列表里了。");
    return;
  }
  const out = rescheduleTodoInBody(note.bodyMd, item.line, date);
  if (!out.changed) {
    ports.setViewError(out.reason === "invalid" ? `${date} 不是有效日期，没改。` : "日期没变，没有改动。");
    return;
  }
  ports.setViewError("");
  try {
    await writeNoteBodyViaSessionOrDisk(note, out.body, ports);
    ports.setViewNotice(`已改到 ${out.due}：${item.text}`);
  } catch (e) {
    ports.setViewError(`改截止日期失败：${String(e)}`);
  }
}

/** 在到期汇总里就地完成或推迟三天一条待办。 */
export async function applyDueItemAction(
  item: DueTodoItem,
  action: "done" | "snooze",
  ports: NoteLineWritePorts,
): Promise<void> {
  const note = ports.notes.find((n) => n.id === item.noteId);
  if (!note) {
    ports.setViewError("这篇笔记已经不在列表里了。");
    return;
  }
  const out = action === "done"
    ? toggleNoteTodo(note.bodyMd, item.line)
    : snoozeTodoInBody(note.bodyMd, item.line, 3);
  if (!out.changed) {
    ports.setViewError("这一行已经变了，刷新后再试。");
    return;
  }
  ports.setViewError("");
  try {
    await writeNoteBodyViaSessionOrDisk(note, out.body, ports);
    const where = action === "done"
      ? `已完成：${item.text}`
      : `已推迟到 ${"due" in out && out.due ? out.due : "三天后"}：${item.text}`;
    ports.setViewNotice(where);
  } catch (e) {
    ports.setViewError(`处理待办失败：${String(e)}`);
  }
}

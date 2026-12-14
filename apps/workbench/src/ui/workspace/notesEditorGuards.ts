import type { Note } from "../../domain/note";
import type { NoteSession } from "./noteSession";

/**
 * 导出 Markdown / 合集时用哪一份 Note（2026-12-15 审查）。
 *
 * 列表快照是上次保存的内容；编辑器里未落库的草稿才是用户要导出的东西。
 */
export function noteForExport(selected: Note, session: NoteSession | null): Note {
  if (session && session.noteId === selected.id) {
    return session.effectiveNote();
  }
  return selected;
}

/**
 * 写库类操作前冲刷**全部**脏会话；任一仍脏（冲突 / 保存失败）则返回 false。
 *
 * 批量替换、撤销、重做原先直接清空 sessions，会静默丢掉后台会话里的草稿。
 */
export async function flushAllDirtySessions(
  sessions: Iterable<NoteSession>,
): Promise<boolean> {
  const list = [...sessions];
  for (const s of list.filter((x) => x.isDirty)) {
    try {
      await s.flush();
    } catch {
      // 失败原因留在会话相态（conflict / error），下面统一判断。
    }
  }
  return list.every((s) => !s.isDirty);
}

/** 备份采集：冲刷全部脏会话并如实报告是否都落库成功。 */
export async function flushDirtySessionsForBackup(
  sessions: Iterable<NoteSession>,
): Promise<{ attempted: boolean; saved: boolean }> {
  const dirty = [...sessions].filter((s) => s.isDirty);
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
}

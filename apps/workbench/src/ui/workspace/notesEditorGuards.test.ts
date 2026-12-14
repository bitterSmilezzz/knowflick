import { describe, expect, it } from "vitest";
import {
  NoteConflictError,
  upsertNote,
  type Note,
  type NotesState,
} from "../../domain/note";
import { NoteSession, type SessionIo } from "./noteSession";
import {
  flushAllDirtySessions,
  flushDirtySessionsForBackup,
  noteForExport,
} from "./notesEditorGuards";

function makeIo(seed: Note): { io: SessionIo; state: NotesState } {
  let state = { notes: [seed], notebooks: [], knowledgeBases: [] } as NotesState;
  return {
    state,
    io: {
      async save(note, baseRevision) {
        const r = upsertNote(state, note, baseRevision, 1000);
        state = r.state;
        return r.outcome;
      },
    },
  };
}

const baseNote = (): Note => ({
  id: "n1",
  title: "标题",
  bodyMd: "已保存正文",
  notebook: null,
  tags: [],
  isPinned: false,
  isFavorite: false,
  archivedAt: null,
  sourceMaterialId: null,
  currentRevision: 1,
  createdAt: 1,
  updatedAt: 1,
  isDeleted: false,
  deletedAt: null,
  excludeFromProfile: false,
});

describe("noteForExport", () => {
  it("uses draft when session matches selected", () => {
    const seed = baseNote();
    const { io } = makeIo(seed);
    const session = new NoteSession(seed, io);
    session.edit("标题", "草稿正文");
    const out = noteForExport(seed, session);
    expect(out.bodyMd).toBe("草稿正文");
  });

  it("keeps list snapshot when session is another note", () => {
    const seed = baseNote();
    const other = { ...baseNote(), id: "n2", bodyMd: "别的" };
    const { io } = makeIo(seed);
    const session = new NoteSession(other, io);
    session.edit("标题", "草稿");
    expect(noteForExport(seed, session).bodyMd).toBe("已保存正文");
  });
});

describe("flushAllDirtySessions", () => {
  it("returns true when every dirty session flushes clean", async () => {
    const seed = baseNote();
    const { io } = makeIo(seed);
    const s1 = new NoteSession(seed, io);
    s1.edit("标题", "新正文");
    const s2 = new NoteSession({ ...baseNote(), id: "n2", currentRevision: 1 }, io);
    expect(await flushAllDirtySessions([s1, s2])).toBe(true);
    expect(s1.isDirty).toBe(false);
  });

  it("returns false when a session stays dirty after conflict", async () => {
    const seed = baseNote();
    const io: SessionIo = {
      async save() {
        throw new NoteConflictError(2);
      },
    };
    const s = new NoteSession(seed, io);
    s.edit("标题", "冲突草稿");
    expect(await flushAllDirtySessions([s])).toBe(false);
  });
});

describe("flushDirtySessionsForBackup", () => {
  it("reports not attempted when nothing is dirty", async () => {
    const seed = baseNote();
    const { io } = makeIo(seed);
    const s = new NoteSession(seed, io);
    expect(await flushDirtySessionsForBackup([s])).toEqual({ attempted: false, saved: true });
  });

  it("reports saved false when flush leaves error", async () => {
    const seed = baseNote();
    const io: SessionIo = {
      async save() {
        throw new Error("磁盘满");
      },
    };
    const s = new NoteSession(seed, io);
    s.edit("标题", "写不进去");
    const r = await flushDirtySessionsForBackup([s]);
    expect(r).toEqual({ attempted: true, saved: false });
  });
});

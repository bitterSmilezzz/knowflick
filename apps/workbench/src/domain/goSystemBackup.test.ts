import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { createZipArchive } from "./markdownExport";
import { restoreKfBackup, unpackZipStoreBinary } from "./systemBackup";

describe("Go 生成的 v4 备份包", () => {
  const fixture = process.env.KF_GO_SYSTEM_BACKUP_FIXTURE;

  it.skipIf(!fixture)("使用现有恢复器读取清单、主数据和二进制附件", () => {
    if (!fixture) throw new Error("缺少 Go 备份测试文件");
    const data = new Uint8Array(readFileSync(fixture));
    const restored = restoreKfBackup(data);
    expect(restored.manifest.schemaVersion).toBe(4);
    expect(restored.manifest.exportedAtIso).toBe("2023-11-14T22:13:20.123Z");
    expect(restored.manifest.stats).toEqual({ cards: 1, materials: 1, artifacts: 1, notes: 1, knowledgeBases: 1, media: 1 });
    expect(restored.cards.map(card => card.id)).toEqual(["card-1"]);
    expect(restored.materials.map(material => material.id)).toEqual(["material-1"]);
    expect(restored.artifacts.map(artifact => artifact.id)).toEqual(["artifact-1"]);
    expect(restored.notes.map(note => note.bodyMd)).toEqual(["正文"]);
    expect(restored.knowledgeBases.map(kb => kb.id)).toEqual(["kb-1"]);
    expect(restored.kbMembership).toEqual({ "kb-1\nnote-1": 1700000000000 });
    expect(restored.settings?.raw).toEqual({ ui: { theme: "dark" }, sync: { username: "demo" } });
    expect(restored.media.get("media/image/test.png")).toEqual(new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0, 0xff, 0x80]));
    const files = unpackZipStoreBinary(data);
    files.set("media/image/test.png", new Uint8Array([0]));
    const tampered = createZipArchive([...files].map(([path, data]) => ({ path, data })));
    expect(() => restoreKfBackup(tampered)).toThrow(/校验和不匹配/);
  });
});

describe("Go 从 SQLite 导出的 v15 备份包", () => {
  // 反向互通：前端恢复器必须能读 Go 出的包。两条管线（界面 kfBackupBytes 与
  // 服务层 WriteSystemBackupV4）此前只在前端这一侧认到 v14，这个用例就是那道闸门。
  // 独立变量：既有 v11 用例被 CI 钉在固定样本上，共用变量会把它们连带弄红。
  const fixture = process.env.KF_GO_V15_BACKUP_FIXTURE;

  it.skipIf(!fixture)("前端恢复器认得 v15，并读回标签/别名/视图/类型/核实记录", () => {
    if (!fixture) throw new Error("缺少 Go 备份测试文件");
    const restored = restoreKfBackup(new Uint8Array(readFileSync(fixture)));
    // 断言必须无条件写在最外层：包在这个 if 里就成了伪证据——版本不是 15 时
    // 一条断言都不跑，用例照样绿（本仓已经被这种形态骗过一次）。
    expect(restored.manifest.schemaVersion, "这份夹具必须是 Go 真实出的 v15 包").toBe(15);
    expect(restored.noteMeta, "v15 包必须带结构数据").toBeDefined();
    const meta = restored.noteMeta as Record<string, unknown[]>;
    // 空集合也必须是数组而不是 null：Go 侧 nil 编成 null 会让恢复器判格式无效。
    for (const key of ["tags", "noteTags", "aliases", "views", "types", "typeMembers", "verifications", "verificationLog"]) {
      expect(Array.isArray(meta[key]), `${key} 必须是数组`).toBe(true);
    }
    // 夹具库有标签关联，所以这八类之和不可能是 0——为 0 说明采集或写包漏了一整块。
    expect(restored.manifest.stats.noteMeta).toBeGreaterThan(0);
    expect(meta.tags.length, "夹具必须带标签，否则这条用例证明不了结构数据真的进了包").toBeGreaterThan(0);
    expect(meta.noteTags.length, "夹具必须带标签关联").toBeGreaterThan(0);
  });
});

// 与上面那条**解耦**的版本：同一份语义，但不依赖数组顺序与具体时间戳。
//
// 为什么另起一条（2026-12-11）：上面那条写死 `restored.notes` 的下标与
// `deletedAt: 1700000000004`，等于绑定某一份特定夹具；换成 BuildFixtureLibrary
// 导出的包就会红——于是它只能靠 skipIf 常驻跳过，在 CI 上等于零覆盖。
// 这一条按 id 查找、只断言「语义存在且正确」，因此换成任何等价夹具都成立。
describe("Go 从当前夹具导出的 v4 备份包（按 id 断言，不绑顺序）", () => {
  const fixture = process.env.KF_GO_SQLITE_BACKUP_FIXTURE;

  const byId = <T extends { id?: string }>(rows: readonly T[], id: string): T => {
    const hit = rows.find((row) => row.id === id);
    if (!hit) throw new Error(`恢复结果里应当有 ${id}`);
    return hit;
  };

  it.skipIf(!fixture)("回收站笔记、成员关系、附件字节与修订都要读得回来", () => {
    if (!fixture) throw new Error("缺少 SQLite 备份测试文件");
    const restored = restoreKfBackup(new Uint8Array(readFileSync(fixture)));
    // 版本号是契约的一部分，与夹具无关。
    expect(restored.manifest.schemaVersion).toBe(11);

    // 回收站里的笔记必须仍标成已删除，且正文保留 —— 这是「不丢数据」的核心。
    const deleted = byId(restored.notes, "note-deleted");
    expect(deleted.isDeleted).toBe(true);
    // 正文随夹具而变（这份是「删除的笔记正文（改）」），所以只断言非空——
    // 要验的是「回收站笔记的正文没丢」，不是「正文恰好是哪一句」。
    expect(deleted.bodyMd.length).toBeGreaterThan(0);

    const active = byId(restored.notes, "note-active");
    expect(active.isDeleted).toBe(false);
    expect(active.sourceMaterialId).toBe("material-active");

    // 成员关系用「kb\nnote」作键：两个键都要在，值可以是任意时间戳（不绑具体数字）。
    const membershipKeys = Object.keys(restored.kbMembership ?? {});
    // 键形如 "kbId\nnoteId"：只要求两条笔记都在成员关系里，不绑具体 kb id。
    expect(membershipKeys.some((key) => key.endsWith("\nnote-active"))).toBe(true);
    expect(membershipKeys.some((key) => key.endsWith("\nnote-deleted"))).toBe(true);

    // 附件字节必须逐字节回来 —— 这条最容易在打包/解包环节被悄悄改坏。
    expect(restored.media.get("media/image/material.png")).toEqual(new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0xff]));
    expect(new TextDecoder().decode(restored.media.get("media/ink/note.json"))).toBe('{"strokes":[]}');

    // 修订按 (noteId, revision) 找，不按下标。
    expect(restored.noteRevisions?.some((item) => item.noteId === "note-active")).toBe(true);
    expect(restored.noteRevisions?.some((item) => item.noteId === "note-deleted")).toBe(true);
    // 修订正文里带附件引用——这才是「附件引用没丢」的证据（笔记正文里没有它）。
    const withAttachment = restored.noteRevisions?.find((item) => typeof item.bodyMd === "string" && item.bodyMd.includes("media/"));
    expect(withAttachment).toBeDefined();
  });
});

// **这条绑定特定夹具，不要拿 BuildFixtureLibrary 的包喂它**（2026-12-11 实测）：
// 它按下标断言 `restored.notes[0] === note-deleted`、写死 `deletedAt: 1700000000004` 与
// `subscriptionsExcluded: 1`，而当前夹具造出的顺序/时间戳/订阅数都不同，喂进去必红。
// 上面那条「按 id 断言」的用例覆盖同一份语义且不绑顺序——**新夹具请用那条**。
// 这一条保留原样，因为它是当时对着那份 Rust 时代夹具写的，改它等于改历史证据。
describe("Go 从 SQLite 导出的 v4 备份包（绑定特定夹具，见上方说明）", () => {
  const fixture = process.env.KF_GO_SQLITE_BACKUP_FIXTURE;

  it.skipIf(!fixture)("恢复回收站笔记、成员关系和未重复打包的引用附件", () => {
    if (!fixture) throw new Error("缺少 SQLite 备份测试文件");
    const restored = restoreKfBackup(new Uint8Array(readFileSync(fixture)));
    expect(restored.manifest.schemaVersion).toBe(11);
    expect(restored.manifest.stats).toEqual({ cards: 1, materials: 1, artifacts: 1, notes: 2, knowledgeBases: 1, noteRevisions: 3, media: 2, r4: { projects: 1, goals: 1, profile_claims: 1, profile_denials: 0, project_members: 1, goal_evidence: 1 }, subscriptions: 2, subscriptionsExcluded: 1, mailAccounts: 1, mailSyncStates: 1, mailImports: 1, mailRejected: 1, reviewEvents: 1, searchHistory: 2, deletedMaterials: 1, deletedCards: 1, deletedArtifacts: 1 });
    expect(restored.cards[0]).toMatchObject({ id: "card-active", tags: ["标签"] });
    expect(restored.materials[0]).toMatchObject({ id: "material-active", mediaPath: "media/image/material.png" });
    expect(restored.artifacts[0]).toMatchObject({ id: "artifact-active", sourceCardIds: ["card-active"], sourceNoteIds: ["note-active"] });
    expect(restored.notes).toMatchObject([
      { id: "note-deleted", isDeleted: true, deletedAt: 1700000000004, bodyMd: "![笔迹](media/ink/note.json)" },
      { id: "note-active", isDeleted: false, excludeFromProfile: true, tags: ["备份"], sourceMaterialId: "material-active" },
    ]);
    expect(restored.kbMembership).toEqual({ "kb-1\nnote-active": 1700000000000, "kb-1\nnote-deleted": 1700000000004 });
    expect(restored.settings?.raw).toEqual({ ui: { theme: "dark" }, sync: { username: "demo" } });
    expect(restored.media.get("media/image/material.png")).toEqual(new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0xff]));
    expect(new TextDecoder().decode(restored.media.get("media/ink/note.json"))).toBe('{"strokes":[]}');
    expect(restored.noteRevisions).toMatchObject([
      { noteId: "note-active", revision: 1, title: "初稿", bodyMd: "只读旧正文" },
      { noteId: "note-active", revision: 2, title: "当前笔记", bodyMd: "![素材](media/image/material.png)" },
      { noteId: "note-deleted", revision: 1, title: "回收站笔记", bodyMd: "![笔迹](media/ink/note.json)" },
    ]);
  });
});

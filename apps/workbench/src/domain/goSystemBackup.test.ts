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

describe("Go 从 SQLite 导出的 v4 备份包", () => {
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

import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { openExternalUrl } from "../platform";
import {
  backupCopyToDirectory,
  backupRestoreMaterial,
  backupRestoreNote,
  backupRestoreNoteHistory,
  dbSaveCardEmbedding,
  dbSaveCardEmbeddingsBatch,
  dbSaveSubscription,
  dbSearchCardsFts,
  dbSearchCardsHybrid,
  dbSearchCardsVector,
  exportCardsJson,
  goalReviewSnapshot,
  noteRestoreUpsert,
  noteSaveChunkEmbeddings,
  profileClaimAdd,
  profileClaimsActive,
  profileClaimsAll,
  profileDenialClearByEvidence,
  projectArchive,
  projectMemberIndex,
  reviewHistoryPeriod,
} from "../store";
import { COMMANDS } from "./commandTable";
import { invoke, setBridgeDispatcher, setBridgeGeneration } from "./invoke";

const GO_DIR = resolve(process.cwd(), "../workbench-go");

function expandGoParams(raw: string): Array<{ name: string; type: string }> {
  const trimmed = raw.trim();
  if (!trimmed) return [];
  const parts = trimmed.split(",").map((part) => part.trim()).filter(Boolean);
  const out: Array<{ name: string; type: string }> = [];
  let currentType = "";
  for (let i = parts.length - 1; i >= 0; i -= 1) {
    const tokens = parts[i].split(/\s+/);
    if (tokens.length === 1) {
      out.push({ name: tokens[0], type: currentType });
    } else {
      currentType = tokens.slice(1).join(" ");
      out.push({ name: tokens[0], type: currentType });
    }
  }
  out.reverse();
  if (out.length > 0 && out[0].type.includes("context.Context")) {
    return out.slice(1);
  }
  return out;
}

function collectGoServiceMethods(): Map<string, Array<{ name: string; type: string }>> {
  const methods = new Map<string, Array<{ name: string; type: string }>>();
  const signature = /^func\s*\([^)]*\*?(PreviewService|MailService|SubscriptionService)\)\s*([A-Z]\w*)\s*\(([^)]*)\)/gm;
  for (const file of readdirSync(GO_DIR)) {
    if (!file.endsWith(".go") || file.endsWith("_test.go")) continue;
    const source = readFileSync(resolve(GO_DIR, file), "utf8");
    let match: RegExpExecArray | null;
    while ((match = signature.exec(source)) !== null) {
      methods.set(`${match[1]}.${match[2]}`, expandGoParams(match[3]));
    }
  }
  return methods;
}

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
  vi.unstubAllGlobals();
});

describe("commandTable 与 Go 服务签名对齐", () => {
  it("每条命令都指向存在的 Go 方法且参数个数一致", () => {
    const goMethods = collectGoServiceMethods();
    expect(goMethods.size).toBeGreaterThan(200);
    const mismatches: string[] = [];
    for (const [cmd, entry] of Object.entries(COMMANDS)) {
      if (!entry) {
        mismatches.push(`${cmd}: null entry`);
        continue;
      }
      const key = `${entry.service}.${entry.method}`;
      const params = goMethods.get(key);
      if (!params) {
        mismatches.push(`${cmd}: missing Go method ${key}`);
        continue;
      }
      if (params.length !== entry.args.length) {
        mismatches.push(
          `${cmd}: ${key} expects ${params.length} args (${params.map((p) => p.name).join(",")}), commandTable has ${entry.args.length} (${entry.args.join(",")})`,
        );
      }
    }
    expect(mismatches).toEqual([]);
  });
});

describe("桌面桥接关键参数与返回形状适配", () => {
  it("open_url、db_search_cards_fts、export_cards_json 按 Go 契约传递参数", async () => {
    const dispatch = vi.fn(async () => ({ cards: [] }));
    setBridgeGeneration(3);
    setBridgeDispatcher(dispatch);

    vi.stubGlobal("window", { __TAURI_INTERNALS__: {} });
    await openExternalUrl("https://example.com");
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.OpenURL", "https://example.com");

    await dbSearchCardsFts("检索词", "/lib", 50);
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.BrowseCards", 3, "检索词", 0);

    await exportCardsJson("/lib", "/tmp/cards.json");
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.ExportCardsJSONFile", 3, "/tmp/cards.json");
  });

  it("备份复制与恢复命令补齐 base64、protected、revision、note 字段映射并解包 status", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("RestoreNoteSnapshot") || name.endsWith("RestoreNoteSnapshotWithHistory")) {
        return { status: "updated", revision: 2 };
      }
      return true;
    });
    setBridgeGeneration(5);
    setBridgeDispatcher(dispatch);

    await backupCopyToDirectory("/backups", new Uint8Array([1, 2, 3]));
    expect(dispatch).toHaveBeenLastCalledWith(
      "main.PreviewService.CopyBackupToDirectory",
      "/backups",
      btoa("\x01\x02\x03"),
    );

    const material = { id: "m1" } as unknown as Parameters<typeof backupRestoreMaterial>[1];
    await backupRestoreMaterial({ protected: true, fingerprint: "fp-m" }, material, "/lib");
    expect(dispatch).toHaveBeenLastCalledWith(
      "main.PreviewService.RestoreBackupMaterial",
      5,
      true,
      "fp-m",
      material,
    );

    const note = {
      id: "n1",
      title: "标题",
      bodyMd: "正文",
      tags: ["学习"],
      currentRevision: 4,
      isPinned: true,
      isFavorite: false,
      isDeleted: false,
      createdAt: 1,
      updatedAt: 2,
    } as unknown as Parameters<typeof backupRestoreNote>[1];

    expect(await backupRestoreNote({ protected: true, fingerprint: "fp-n" }, note, "/lib")).toBe("updated");
    expect(dispatch).toHaveBeenLastCalledWith(
      "main.PreviewService.RestoreNoteSnapshot",
      5,
      expect.objectContaining({ id: "n1", body: "正文", revision: 4, pinned: true }),
      4,
      true,
      "fp-n",
    );

    const history = [{ noteId: "n1", revision: 1, title: "旧", bodyMd: "旧文", savedAt: 1 }];
    expect(await backupRestoreNoteHistory({ protected: false, fingerprint: null }, note, history, "/lib")).toBe("updated");
    expect(dispatch).toHaveBeenLastCalledWith(
      "main.PreviewService.RestoreNoteSnapshotWithHistory",
      5,
      expect.objectContaining({ id: "n1", body: "正文", revision: 4 }),
      4,
      false,
      null,
      history,
    );

    expect(await noteRestoreUpsert(note, "/lib")).toBe("updated");
    expect(dispatch).toHaveBeenLastCalledWith(
      "main.PreviewService.RestoreNoteSnapshotWithHistory",
      5,
      expect.objectContaining({ id: "n1", body: "正文", revision: 4 }),
      4,
      false,
      null,
      [],
    );
  });

  it("复盘、项目、画像、订阅与卡片替换命令传参正确", async () => {
    const dispatch = vi.fn(async () => []);
    setBridgeGeneration(9);
    setBridgeDispatcher(dispatch);

    await goalReviewSnapshot(100, 200, "/lib");
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.GoalReview", 9, 100, 200);

    await reviewHistoryPeriod(100, 200, "/lib");
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.ReadReviewHistoryPeriod", 9, 100, 200);

    await projectMemberIndex("/lib");
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.ListProjectMemberIndex", 9);

    await projectArchive("proj-1", "/lib");
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.ArchiveProject", 9, "proj-1");

    await profileClaimAdd({ id: "c1", kind: "inference", content: "喜欢实证", evidenceJson: '["n1","n2"]', scope: "global" }, "/lib");
    expect(dispatch).toHaveBeenLastCalledWith(
      "main.PreviewService.AddClaim",
      9,
      "inference",
      "喜欢实证",
      ["n1", "n2"],
      "global",
    );

    await profileClaimsActive("/lib");
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.ListClaims", 9, "active", expect.any(Number));

    await profileClaimsAll("/lib");
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.ListClaims", 9, "all", expect.any(Number));

    await profileDenialClearByEvidence('["e1","e2"]', "/lib");
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.ClearClaimDenial", 9, ["e1", "e2"]);

    const sub = { id: "s1", type: "rss", title: "订阅", targetUrl: "https://example.com/feed", intervalMinutes: 60, lastPolledAt: null, isActive: true, createdAt: 1 };
    await dbSaveSubscription(sub, "/lib");
    expect(dispatch).toHaveBeenLastCalledWith("main.SubscriptionService.SaveSubscription", sub);

    const cards = [{ id: "k1", headline: "卡" }];
    await invoke("db_replace_cards", { dir: "/lib", cards });
    expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.ReplaceCards", 9, cards);
  });

  it("向量写入与向量/混合检索正确转换字段与返回结构", async () => {
    const rawCard = { id: "k1", version: 1, headline: "卡一", summary: "", details: "", category: "CS", tags: [], links: [] };
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("SearchCardsVector")) return [{ card: rawCard, score: 0.91 }];
      if (name.endsWith("SearchCardsHybrid")) return [{ card: rawCard, score: 0.5 }];
      return undefined;
    });
    setBridgeGeneration(2);
    setBridgeDispatcher(dispatch);

    await dbSaveCardEmbedding("k1", [0.1, 0.2], { provider: "hash", model: "char-ngram-128" }, "/lib");
    expect(dispatch).toHaveBeenLastCalledWith(
      "main.PreviewService.SaveCardEmbedding",
      2,
      "k1",
      [0.1, 0.2],
      "hash",
      "char-ngram-128",
    );

    await dbSaveCardEmbeddingsBatch([{ cardId: "k1", embedding: [0.3, 0.4] }], { provider: "hash", model: "char-ngram-128" }, "/lib");
    expect(dispatch).toHaveBeenLastCalledWith(
      "main.PreviewService.SaveCardEmbeddingsBatch",
      2,
      [{ cardId: "k1", vector: [0.3, 0.4] }],
      "hash",
      "char-ngram-128",
    );

    await noteSaveChunkEmbeddings(
      [{ noteId: "n1", chunkIndex: 0, contentRevision: 3, embedding: [0.5, 0.6] }],
      { provider: "hash", model: "char-ngram-128" },
      "/lib",
    );
    expect(dispatch).toHaveBeenLastCalledWith(
      "main.PreviewService.SaveNoteChunkEmbeddings",
      2,
      [{ noteId: "n1", chunkIndex: 0, contentRevision: 3, embedding: [0.5, 0.6] }],
      "hash",
      "char-ngram-128",
    );

    const vecHits = await dbSearchCardsVector([0.1, 0.2], { provider: "hash", model: "char-ngram-128" }, 5, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SearchCardsVector", 2, [0.1, 0.2], "hash", "char-ngram-128", 5);
    expect(vecHits).toEqual([[expect.objectContaining({ id: "k1", headline: "卡一" }), 0.91]]);

    const hybridHits = await dbSearchCardsHybrid("卡一", [0.1, 0.2], { provider: "hash", model: "char-ngram-128" }, 6, "/lib", "proj-1");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SearchCardsHybrid", 2, "卡一", [0.1, 0.2], "hash", "char-ngram-128", 6, "proj-1");
    expect(hybridHits).toEqual([expect.objectContaining({ id: "k1", headline: "卡一" })]);
  });
});

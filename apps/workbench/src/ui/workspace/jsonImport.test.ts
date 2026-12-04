import { describe, expect, it } from "vitest";
import { applyJsonBackup, type JsonImportPorts } from "./jsonImport";
import { cardFromJson, type KnowledgeCard } from "../../domain/card";

/**
 * 用**真实的生产解析器**构造卡片（`cardFromJson` 会补全 20+ 个字段并生成 id）。
 *
 * 不手写一个 `as KnowledgeCard` 的假对象：那既会触发 TS2352，也等于绕开真实契约——
 * 测试应当走与生产同一条解析路径。
 */
function card(over: { headline?: string; details?: string } = {}): KnowledgeCard {
  return cardFromJson(over);
}

/** 记录每次写入的调用，供断言「两类都导」。 */
function ports(): JsonImportPorts & { materials: unknown[]; cards: unknown[] } {
  const materials: unknown[] = [];
  const cards: unknown[] = [];
  return {
    materials,
    cards,
    updateMaterial: async (m) => { materials.push(m); },
    updateCard: async (c) => { cards.push(c); },
    parseCard: (raw) => card(raw as { headline?: string; details?: string }),
  };
}
describe("applyJsonBackup：调用点行为（不只是 plan 的形状）", () => {
  it("**工作区备份含非空素材与卡片时，两种写入各被调用一次**", () => {
    // 这是本轮真正的回归点：上一版只测 plan 的形状，调用点「见到 cards 就只导卡片」
    // 仍会全绿。断言必须落在 updateMaterial / updateCard 的调用次数上。
    const p = ports();
    const ok: string[] = [];
    return applyJsonBackup({
      kind: "workspace",
      materials: [{ id: "m1", title: "素材甲", rawText: "x" }],
      cards: [{ headline: "卡片乙", details: "d" }],
    }, ok, p).then(() => {
      expect(p.materials).toHaveLength(1);
      expect(p.cards).toHaveLength(1);
      // 两类标题都要进 ok——只查 kind 是不够的。
      expect(ok).toEqual(["素材甲", "卡片乙"]);
    });
  });

  it("只有素材时导素材、不导卡片，也不抛「须包含卡片数组」", () => {
    const p = ports();
    const ok: string[] = [];
    return applyJsonBackup(
      { kind: "workspace", materials: [{ id: "m1", title: "素材甲", rawText: "" }], cards: null },
      ok,
      p,
    ).then(() => {
      expect(p.materials).toHaveLength(1);
      expect(p.cards).toHaveLength(0);
      expect(ok).toEqual(["素材甲"]);
    });
  });

  it("只有卡片时导卡片、不导素材", async () => {
    const p = ports();
    const ok: string[] = [];
    await applyJsonBackup({ kind: "cards", cards: [{ headline: "卡片甲", details: "d" }] }, ok, p);
    expect(p.materials).toHaveLength(0);
    expect(p.cards).toHaveLength(1);
    expect(ok).toEqual(["卡片甲"]);
  });

  it("invalid 抛「JSON 文件须包含卡片数组」，且不写入任何东西", async () => {
    const p = ports();
    const ok: string[] = [];
    await expect(applyJsonBackup({ kind: "invalid" }, ok, p)).rejects.toThrow("JSON 文件须包含卡片数组");
    expect(p.materials).toHaveLength(0);
    expect(p.cards).toHaveLength(0);
  });

  it("素材格式无效就抛，且**不继续写卡片**（避免半截导入）", async () => {
    const p = ports();
    const ok: string[] = [];
    await expect(
      applyJsonBackup({
        kind: "workspace",
        materials: [{ id: "", title: "", rawText: "x" }],
        cards: [{ headline: "h", details: "d" }],
      }, ok, p),
    ).rejects.toThrow("备份素材格式无效");
    expect(p.cards).toHaveLength(0);
  });

  it("卡片缺标题或正文就抛", async () => {
    const p = ports();
    const ok: string[] = [];
    await expect(
      applyJsonBackup({ kind: "cards", cards: [{ headline: "只有标题" }] }, ok, p),
    ).rejects.toThrow("卡片缺少标题或正文");
  });
});

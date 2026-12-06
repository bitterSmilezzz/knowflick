import { describe, expect, it } from "vitest";
import { mergeCard } from "./archive";
import type { KnowledgeCard } from "./card";

// mergeCard 的每一条规则（导入/恢复合并的核心）。
//
// 为什么值得逐条测：这些规则一旦错，恢复备份时会**静默丢掉用户的学习进度**
// （复习次数、掌握度、收藏时间、已读时间），而界面上什么都不显示——
// 用户只会觉得「我明明复习过，怎么回退了」。
//
// 现有 archive.merge.test.ts 只覆盖了 details 的冲突规则；这里补齐其余分支。

function card(partial: Partial<KnowledgeCard> = {}): KnowledgeCard {
  return {
    id: "id-a",
    category: "物理",
    headline: "题",
    summary: "摘要",
    details: "正文",
    links: [],
    source: "seed",
    createdAt: 1_000,
    editedAt: null,
    seenAt: null,
    swiped: null,
    isFavorite: false,
    favoritedAt: null,
    reviewCount: 0,
    masteryLevel: 0,
    lastReviewedAt: null,
    repetition: 0,
    intervalDays: 1,
    easeFactor: 2.5,
    stability: 0,
    difficulty: 0,
    subject: null,
    branch: null,
    level: null,
    track: null,
    orderKey: null,
    prereq: [],
    ...partial,
  };
}

describe("mergeCard：标识与创建时间", () => {
  it("同 id 时用该 id，createdAt 取更早的", () => {
    const merged = mergeCard(card({ createdAt: 2_000 }), card({ createdAt: 1_000 }));
    expect(merged.id).toBe("id-a");
    expect(merged.createdAt).toBe(1_000);
  });

  it("不同 id 时按 createdAt 选（更早的那张的 id）", () => {
    const merged = mergeCard(card({ id: "id-b", createdAt: 1_000 }), card({ id: "id-c", createdAt: 2_000 }));
    expect(merged.id).toBe("id-b");
  });

  it("createdAt 相同则按 id 字典序取较小者（保证顺序确定）", () => {
    const merged = mergeCard(card({ id: "id-z", createdAt: 1_000 }), card({ id: "id-a", createdAt: 1_000 }));
    expect(merged.id).toBe("id-a");
  });

  it("合并必须对称：交换入参不能改变结果", () => {
    const a = card({ id: "id-a", createdAt: 1_000, reviewCount: 3, masteryLevel: 2, lastReviewedAt: 500 });
    const b = card({ id: "id-b", createdAt: 2_000, reviewCount: 1, masteryLevel: 1, lastReviewedAt: 900 });
    const ab = mergeCard(a, b);
    const ba = mergeCard(b, a);
    // 除「主/副」带来的字段（subject 等）外，学习状态与标识必须一致。
    expect(ba.id).toBe(ab.id);
    expect(ba.createdAt).toBe(ab.createdAt);
    expect(ba.reviewCount).toBe(ab.reviewCount);
    expect(ba.masteryLevel).toBe(ab.masteryLevel);
    expect(ba.lastReviewedAt).toBe(ab.lastReviewedAt);
    expect(ba.seenAt).toBe(ab.seenAt);
    expect(ba.favoritedAt).toBe(ab.favoritedAt);
    expect(ba.isFavorite).toBe(ab.isFavorite);
  });
});

describe("mergeCard：文本字段", () => {
  it("主卡的文本为空时用副卡的（不是留空）", () => {
    const merged = mergeCard(
      card({ createdAt: 2_000, category: "  ", headline: "", summary: "" }),
      card({ createdAt: 1_000, category: "化学", headline: "旧题", summary: "旧摘要" }),
    );
    expect(merged.category).toBe("化学");
    expect(merged.headline).toBe("旧题");
    expect(merged.summary).toBe("旧摘要");
  });

  it("两边 details 都为空时 details 为空字符串", () => {
    const merged = mergeCard(card({ details: "" }), card({ details: "  " }));
    expect(merged.details.trim()).toBe("");
  });
});

describe("mergeCard：学习进度不能被吞掉", () => {
  it("复习次数取较大者（哪怕另一张更晚创建）", () => {
    const merged = mergeCard(
      card({ createdAt: 2_000, reviewCount: 2 }),
      card({ createdAt: 1_000, reviewCount: 9 }),
    );
    expect(merged.reviewCount).toBe(9);
  });

  it("两边都复习过时，较晚复习那一侧的进度整体胜出", () => {
    const merged = mergeCard(
      card({ lastReviewedAt: 800, masteryLevel: 3, repetition: 4, intervalDays: 7, easeFactor: 2.6 }),
      card({ lastReviewedAt: 900, masteryLevel: 2, repetition: 5, intervalDays: 9, easeFactor: 2.4 }),
    );
    expect(merged.lastReviewedAt).toBe(900);
    expect(merged.masteryLevel).toBe(2);
    expect(merged.repetition).toBe(5);
    expect(merged.intervalDays).toBe(9);
    expect(merged.easeFactor).toBe(2.4);
  });

  it("复习时间相同时逐项取较大者（不整块丢）", () => {
    const merged = mergeCard(
      card({ lastReviewedAt: 900, masteryLevel: 3, repetition: 2, intervalDays: 5, easeFactor: 2.1, stability: 0.1, difficulty: 0.2 }),
      card({ lastReviewedAt: 900, masteryLevel: 1, repetition: 6, intervalDays: 1, easeFactor: 2.8, stability: 0.4, difficulty: 0.05 }),
    );
    expect(merged.masteryLevel).toBe(3);
    expect(merged.repetition).toBe(6);
    expect(merged.intervalDays).toBe(5);
    expect(merged.easeFactor).toBe(2.8);
    expect(merged.stability).toBe(0.4);
    expect(merged.difficulty).toBe(0.2);
  });

  it("只有一侧复习过时用那一侧，另一侧为空不覆盖", () => {
    const merged = mergeCard(
      card({ lastReviewedAt: null, masteryLevel: 0 }),
      card({ lastReviewedAt: 900, masteryLevel: 4, repetition: 3, intervalDays: 8, easeFactor: 2.7 }),
    );
    expect(merged.lastReviewedAt).toBe(900);
    expect(merged.masteryLevel).toBe(4);
    expect(merged.reviewCount).toBe(0);
  });

  it("较晚复习一侧稳定度/难度为 0 时借另一侧的非零值", () => {
    const merged = mergeCard(
      card({ lastReviewedAt: 900, stability: 0, difficulty: 0 }),
      card({ lastReviewedAt: 800, stability: 0.7, difficulty: 0.3 }),
    );
    expect(merged.lastReviewedAt).toBe(900);
    expect(merged.stability).toBe(0.7);
    expect(merged.difficulty).toBe(0.3);
  });

  it("两边都没复习过时 lastReviewedAt 为空", () => {
    const merged = mergeCard(card(), card());
    expect(merged.lastReviewedAt).toBeNull();
  });
});

describe("mergeCard：已读与收藏", () => {
  it("seenAt 取较晚者，swiped 取对应那一侧", () => {
    const merged = mergeCard(
      card({ seenAt: 800, swiped: "left" }),
      card({ seenAt: 900, swiped: "right" }),
    );
    expect(merged.seenAt).toBe(900);
    expect(merged.swiped).toBe("right");
  });

  it("只有一侧有 seenAt 时用那一侧", () => {
    const merged = mergeCard(card({ seenAt: null }), card({ seenAt: 900, swiped: "right" }));
    expect(merged.seenAt).toBe(900);
    expect(merged.swiped).toBe("right");
  });

  it("两边都没 seenAt 时用任意一侧的 swiped（不丢动作）", () => {
    const merged = mergeCard(card({ swiped: "left" }), card());
    expect(merged.seenAt).toBeNull();
    expect(merged.swiped).toBe("left");
  });

  it("收藏任一侧成立即收藏，时间取较晚", () => {
    const merged = mergeCard(
      card({ isFavorite: true, favoritedAt: 700 }),
      card({ isFavorite: false, favoritedAt: 800 }),
    );
    expect(merged.isFavorite).toBe(true);
    expect(merged.favoritedAt).toBe(800);
  });

  it("收藏但没有时间戳时回落到 seenAt", () => {
    const merged = mergeCard(card({ isFavorite: true, favoritedAt: null, seenAt: 900 }), card());
    expect(merged.isFavorite).toBe(true);
    expect(merged.favoritedAt).toBe(900);
  });

  it("未收藏且无时间戳时 favoritedAt 为空", () => {
    const merged = mergeCard(card(), card());
    expect(merged.isFavorite).toBe(false);
    expect(merged.favoritedAt).toBeNull();
  });
});

describe("mergeCard：来源与附属字段", () => {
  it("主卡是 seed、副卡不是时，保留非 seed 来源（不把导入的卡打回预置）", () => {
    const merged = mergeCard(
      card({ createdAt: 2_000, source: "seed" }),
      card({ createdAt: 1_000, source: "imported" }),
    );
    expect(merged.source).toBe("imported");
  });

  it("两边都是 seed 时保持 seed", () => {
    expect(mergeCard(card({ source: "seed" }), card({ source: "seed" })).source).toBe("seed");
  });

  it("links 取主卡非空的那一份", () => {
    const merged = mergeCard(
      card({ createdAt: 2_000, links: [] }),
      card({ createdAt: 1_000, links: [{ title: "来源", url: "https://example.test" }] }),
    );
    expect(merged.links).toHaveLength(1);
    expect(merged.links[0].url).toBe("https://example.test");
  });

  it("选修字段按「主卡优先、缺了才用副卡」合并", () => {
    const merged = mergeCard(
      card({ createdAt: 2_000, subject: "物理", branch: null, prereq: [] }),
      card({ createdAt: 1_000, subject: "化学", branch: "有机", prereq: ["基础"] }),
    );
    expect(merged.subject).toBe("物理");
    expect(merged.branch).toBe("有机");
    expect(merged.prereq).toEqual(["基础"]);
  });
});

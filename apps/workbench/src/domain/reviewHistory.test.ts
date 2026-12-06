import { describe, expect, it } from "vitest";
import {
  createReviewEvent,
  isReviewProjectID,
  validateReviewHistory,
  type ReviewEvent,
  type ReviewHistorySnapshot,
} from "./reviewHistory";

// 复习历史快照的**严格校验**（含所有拒绝分支）。
//
// 为什么补这个文件：覆盖率清单里记着「它的拒绝分支基本没被直接测过」，
// 而这一层是备份恢复的最后一道闸——它放过的畸形数据会被直接写进库。
// 之前试过一次（16 条里 12 条失败）已回滚，所以这次先按**实际行为**对齐断言，
// 不为凑绿放宽任何一条。

const GOOD_UUID = "11111111-1111-4111-8111-111111111111";
const OTHER_UUID = "22222222-2222-4222-9222-222222222222";

function event(partial: Partial<ReviewEvent> = {}): ReviewEvent {
  return {
    id: GOOD_UUID,
    cardId: "card-1",
    reviewedAt: 1_700_000_000_000,
    rating: "good",
    algorithm: "sm2",
    projectIds: [],
    projectAttributionComplete: true,
    ...partial,
  };
}

function snapshot(partial: Partial<ReviewHistorySnapshot> = {}): ReviewHistorySnapshot {
  return { version: 1, coverageStartedAt: 1_700_000_000_000, events: [event()], ...partial };
}

describe("isReviewProjectID", () => {
  it("只认严格 UUID v4（版本位与变体位都要对）", () => {
    expect(isReviewProjectID(GOOD_UUID)).toBe(true);
    // 版本位不是 4
    expect(isReviewProjectID("11111111-1111-1111-8111-111111111111")).toBe(false);
    // 变体位不是 8/9/a/b
    expect(isReviewProjectID("11111111-1111-4111-c111-111111111111")).toBe(false);
    expect(isReviewProjectID("not-a-uuid")).toBe(false);
    expect(isReviewProjectID(123)).toBe(false);
    expect(isReviewProjectID(null)).toBe(false);
  });
});

describe("createReviewEvent", () => {
  it("去重并按字典序排列项目归属", () => {
    const created = createReviewEvent({
      cardId: "card-1",
      reviewedAt: 1,
      rating: "good",
      algorithm: "sm2",
      projectIds: [OTHER_UUID, GOOD_UUID, OTHER_UUID],
      projectAttributionComplete: false,
    });
    expect(created.projectIds).toEqual([GOOD_UUID, OTHER_UUID]);
    expect(created.projectAttributionComplete).toBe(false);
    expect(created.id).toMatch(UUID_V4_HINT);
  });

  it("生成本身不合规的事件会当场被拒（不是等写库时才发现）", () => {
    expect(() =>
      createReviewEvent({
        cardId: "",
        reviewedAt: 1,
        rating: "good",
        algorithm: "sm2",
        projectIds: [],
        projectAttributionComplete: true,
      }),
    ).toThrow("复习事件字段无效");
  });
});

// 版本位/变体位：用正则字面量表达「形如 UUID v4」，避免把具体值写死。
const UUID_V4_HINT = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

describe("validateReviewHistory 的拒绝分支", () => {
  // 每条都对应源码里一处具体的 throw，逐条钉住：
  // 这些分支只在「备份包被改坏 / 跨版本不兼容」时才走到，平时永远不触发，
  // 一旦有一条失守，畸形快照就会被静默接受。
  const cases: Array<[string, unknown, string]> = [
    ["快照不是对象", null, "复习历史快照结构无效"],
    ["快照是数组", [], "复习历史快照结构无效"],
    ["快照多一个字段", { ...snapshot(), extra: 1 }, "复习历史快照字段无效"],
    ["版本号不是 1", { ...snapshot(), version: 2 }, "复习历史快照字段无效"],
    ["起始时间不是整数", { ...snapshot(), coverageStartedAt: 1.5 }, "复习历史快照字段无效"],
    ["起始时间为负", { ...snapshot(), coverageStartedAt: -1 }, "复习历史快照字段无效"],
    ["events 不是数组", { ...snapshot(), events: {} }, "复习历史快照字段无效"],
    ["事件缺字段", { ...snapshot(), events: [{ ...event(), projectIds: undefined }] }, "复习事件字段无效"],
    ["事件多字段", { ...snapshot(), events: [{ ...event(), extra: true }] }, "复习事件字段无效"],
    ["事件 id 不合法", { ...snapshot(), events: [event({ id: "x" })] }, "复习事件字段无效"],
    ["cardId 为空", { ...snapshot(), events: [event({ cardId: "" })] }, "复习事件字段无效"],
    ["cardId 含控制字符", { ...snapshot(), events: [event({ cardId: "a\u0000b" })] }, "复习事件字段无效"],
    ["reviewedAt 不是安全整数", { ...snapshot(), events: [event({ reviewedAt: 1.5 })] }, "复习事件字段无效"],
    ["reviewedAt 为负", { ...snapshot(), events: [event({ reviewedAt: -1 })] }, "复习事件字段无效"],
    ["rating 不在枚举", { ...snapshot(), events: [event({ rating: "unknown" as never })] }, "复习事件字段无效"],
    ["algorithm 不在枚举", { ...snapshot(), events: [event({ algorithm: "anki" as never })] }, "复习事件字段无效"],
    ["projectAttributionComplete 不是布尔", { ...snapshot(), events: [{ ...event(), projectAttributionComplete: 1 }] }, "复习事件字段无效"],
    ["projectIds 不是数组", { ...snapshot(), events: [{ ...event(), projectIds: "x" }] }, "复习事件字段无效"],
    ["projectIds 含非 UUID", { ...snapshot(), events: [event({ projectIds: ["not-uuid"] })] }, "复习事件项目归属无效"],
    ["projectIds 未排序", { ...snapshot(), events: [event({ projectIds: [OTHER_UUID, GOOD_UUID] })] }, "复习事件项目归属无效"],
    ["projectIds 有重复（不满足严格递增）", { ...snapshot(), events: [event({ projectIds: [GOOD_UUID, GOOD_UUID] })] }, "复习事件项目归属无效"],
    ["事件标识重复", { ...snapshot(), events: [event(), event()] }, "复习历史包含重复事件标识"],
  ];

  for (const [name, value, message] of cases) {
    it(`拒绝：${name}`, () => {
      expect(() => validateReviewHistory(value)).toThrow(message);
    });
  }
});

describe("uuidV4 的两条路径", () => {
  it("crypto.randomUUID 可用时直接用它", () => {
    const created = createReviewEvent({
      cardId: "card-1",
      reviewedAt: 1,
      rating: "good",
      algorithm: "sm2",
      projectIds: [],
      projectAttributionComplete: true,
    });
    expect(created.id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  });

  it("没有 randomUUID 时自己拼一个合规的 v4（降级路径也要能过校验）", () => {
    // 这条分支在旧运行环境里真的会走到：它必须产出**能过 UUID_V4 校验**的值，
    // 否则 createReviewEvent 会自己把自己拒掉。
    const original = globalThis.crypto;
    const bytes = new Uint8Array(16).fill(0xab);
    const fakeCrypto = {
      getRandomValues: (target: Uint8Array) => {
        target.set(bytes.subarray(0, target.length));
        return target;
      },
    };
    // crypto 在全局是只读 getter，直接赋值会抛 TypeError（实测），要用 defineProperty 覆盖。
    Object.defineProperty(globalThis, "crypto", { value: fakeCrypto, configurable: true });
    try {
      const created = createReviewEvent({
        cardId: "card-1",
        reviewedAt: 1,
        rating: "good",
        algorithm: "sm2",
        projectIds: [],
        projectAttributionComplete: true,
      });
      expect(created.id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    } finally {
      Object.defineProperty(globalThis, "crypto", { value: original, configurable: true });
    }
  });

  it("既没有 getRandomValues 也没有 randomUUID 时明确报错（不静默生成弱标识）", () => {
    const original = globalThis.crypto;
    // 同上：只读 getter，用 defineProperty 覆盖成 undefined 才能走到「两个能力都没有」的分支。
    Object.defineProperty(globalThis, "crypto", { value: undefined, configurable: true });
    try {
      expect(() =>
        createReviewEvent({
          cardId: "card-1",
          reviewedAt: 1,
          rating: "good",
          algorithm: "sm2",
          projectIds: [],
          projectAttributionComplete: true,
        }),
      ).toThrow("当前环境无法安全生成复习事件标识");
    } finally {
      Object.defineProperty(globalThis, "crypto", { value: original, configurable: true });
    }
  });
});

describe("validateReviewHistory 的接受分支", () => {
  it("接受合法快照并原样返回事件顺序", () => {
    const value = snapshot({ events: [event(), event({ id: OTHER_UUID })] });
    const parsed = validateReviewHistory(value);
    expect(parsed.version).toBe(1);
    expect(parsed.events.map((e) => e.id)).toEqual([GOOD_UUID, OTHER_UUID]);
  });

  it("接受空事件列表（新库尚未产生复习记录）", () => {
    expect(validateReviewHistory(snapshot({ events: [] })).events).toEqual([]);
  });
});

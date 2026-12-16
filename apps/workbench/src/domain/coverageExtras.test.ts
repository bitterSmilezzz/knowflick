import { describe, expect, it } from "vitest";
import { parseSearchHistory, pushSearchHistory } from "./searchHistory";
import { fsrsRetrievability } from "./review";
import { generateProfileLearningProposals, parseProfileLearningProposals, profileNotesInScope } from "./profileLearning";
import { defaultSettings } from "./settings";
import { emailBodyForAi, groupMailThreads, parseMailDigestSources } from "./mail";
import type { RawMaterial } from "../shell/store";

describe("纯函数兜底分支", () => {
  it("空/损坏的搜索历史解析为空数组，空白查询不进入历史", () => {
    expect(parseSearchHistory("")).toEqual([]);
    expect(parseSearchHistory("{broken")).toEqual([]);
    expect(pushSearchHistory(["a"], "   ")).toEqual(["a"]);
  });

  it("FSRS 零稳定性时保持率回退为 1", () => {
    expect(fsrsRetrievability(0, 0)).toBe(1);
  });
});

describe("个人画像学习提案的兜底分支", () => {
  it("非法模型输出与未开启 AI / 未配置模型的拒绝", async () => {
    expect(() => parseProfileLearningProposals(`{"x":1}`, [])).toThrow("建议列表格式无效");
    expect(() => parseProfileLearningProposals(`[[]]`, [])).toThrow("无法识别的建议");
    await expect(generateProfileLearningProposals([], { ...defaultSettings, enableAI: false }, "")).rejects.toThrow("AI 功能未开启");
    await expect(generateProfileLearningProposals([], { ...defaultSettings, enableAI: true, model: "  " }, "")).rejects.toThrow("配置模型名称");
    expect(() => parseProfileLearningProposals(`[{"content":"有效建议内容","evidenceIds":["n1","n1"]}]`, ["n1"])).toThrow("重复证据");
    expect(profileNotesInScope([], "global", new Map(), false)).toEqual([]);
  });
});

describe("邮件领域兜底分支", () => {
  const mail = (id: string, title: string, accountId: string, createdAt: number) => ({
    id, title, rawText: "正文", sourceType: "email", inboxStatus: "inbox", createdAt,
    metadataJson: JSON.stringify({ accountId, from: "a@example.com" }),
  }) as unknown as RawMaterial;

  it("非邮件素材直出原文；摘要来源格式非法时返回空数组", () => {
    const plain = { id: "p1", title: "笔记", rawText: "普通正文", sourceType: "note", metadataJson: "{}" } as unknown as RawMaterial;
    expect(emailBodyForAi(plain)).toBe("普通正文");
    expect(parseMailDigestSources(plain)).toEqual([]);
    const badDigest = { id: "d1", title: "摘要", rawText: "", sourceType: "email-digest", metadataJson: `{"sources":{}}` } as unknown as RawMaterial;
    expect(parseMailDigestSources(badDigest)).toEqual([]);
  });

  it("按权重排序邮件线程时同权重回退到最新时间", () => {
    const threads = groupMailThreads([mail("m1", "主题甲", "acc-1", 100), mail("m2", "主题乙", "acc-1", 200)], (m) => (m.id === "m1" ? 1 : 0));
    expect(threads.map((thread) => thread.messages[0].id)).toEqual(["m1", "m2"]);
    const equal = groupMailThreads([mail("m1", "主题甲", "acc-1", 100), mail("m2", "主题乙", "acc-1", 200)], () => 0);
    expect(equal.map((thread) => thread.messages[0].id)).toEqual(["m2", "m1"]);
  });
});

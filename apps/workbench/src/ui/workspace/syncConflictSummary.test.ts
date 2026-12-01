import { describe, expect, it } from "vitest";
import { conflictPair, conflictSideSummary } from "./syncConflictSummary";

// 这些断言守的是「用户能不能看见两端内容」，不是「摘要写得好不好看」。
describe("冲突两端摘要", () => {
  it("分片体里的 payload 要被认出来（远端那一侧最常见）", () => {
    const shard = JSON.stringify({ kind: "note", id: "n1", revision: 3, payload: { id: "n1", title: "远端标题", bodyMd: "远端正文" } });
    const summary = conflictSideSummary(shard);
    expect(summary.title).toBe("远端标题");
    expect(summary.body).toBe("远端正文");
    expect(summary.raw).toBe(false);
  });

  it("直接存实体本身也要认（本端那一侧）", () => {
    const summary = conflictSideSummary(JSON.stringify({ id: "n1", title: "本机标题", body: "本机正文" }));
    expect(summary.title).toBe("本机标题");
    expect(summary.body).toBe("本机正文");
  });

  it("素材类实体取不到 title/body 时用 name 与 rawText", () => {
    const summary = conflictSideSummary(JSON.stringify({ id: "m1", name: "一份素材", rawText: "素材原文" }));
    expect(summary.title).toBe("一份素材");
    expect(summary.body).toBe("素材原文");
  });

  it("解析不了的原文要原样给出来，不能当成空", () => {
    const summary = conflictSideSummary("不是 JSON 的一段内容");
    expect(summary.raw).toBe(true);
    expect(summary.body).toBe("不是 JSON 的一段内容");
  });

  it("空的一端要写明没有内容，而不是留空白", () => {
    expect(conflictSideSummary("null").body).toBe("（这一端没有内容）");
    expect(conflictSideSummary("").body).toBe("（这一端没有内容）");
  });

  it("两端并列时各自取各自的内容（不能串）", () => {
    const local = JSON.stringify({ id: "n1", title: "本机", bodyMd: "本机正文" });
    const remote = JSON.stringify({ kind: "note", id: "n1", revision: 2, payload: { id: "n1", title: "远端", bodyMd: "远端正文" } });
    const pair = conflictPair(local, remote);
    expect(pair.local.title).toBe("本机");
    expect(pair.remote.title).toBe("远端");
  });

  it("长正文截断后要带省略号，界面不能撑破", () => {
    const long = "正".repeat(400);
    const summary = conflictSideSummary(JSON.stringify({ id: "n1", bodyMd: long }));
    expect(summary.body.length).toBeLessThan(400);
    expect(summary.body.endsWith("…")).toBe(true);
  });

  it("正文里的换行要压平成一行，避免列表被撑开", () => {
    const summary = conflictSideSummary(JSON.stringify({ id: "n1", bodyMd: "第一行\n\n第二行" }));
    expect(summary.body).toBe("第一行 第二行");
  });
});

import { describe, expect, it } from "vitest";
import { candidateStatusLabel, feedSourceKindLabel, feedStatusLabel, formatTimestamp, MEETING_TEMPLATES, meetingTemplateLabel, readinessSummary } from "./scenes";

describe("场景展示纯函数", () => {
  it("信息流状态与来源类型标签完整", () => {
    expect(feedStatusLabel("ok")).toBe("已同步");
    expect(feedStatusLabel("partial")).toBe("部分成功");
    expect(feedStatusLabel("unauthorized")).toBe("未授权");
    expect(feedStatusLabel("rate_limited")).toBe("限流");
    expect(feedStatusLabel("error")).toBe("失败");
    expect(feedStatusLabel("idle")).toBe("未拉取");
    expect(feedStatusLabel("custom")).toBe("custom");
    expect(feedStatusLabel("")).toBe("未知");
    expect(feedSourceKindLabel("rss")).toBe("RSS/Atom");
    expect(feedSourceKindLabel("x")).toBe("X 官方 API");
    expect(feedSourceKindLabel("finance")).toBe("金融公开源");
    expect(feedSourceKindLabel("other")).toBe("其它来源");
  });

  it("会议模板与候选状态标签", () => {
    expect(MEETING_TEMPLATES).toHaveLength(3);
    expect(meetingTemplateLabel("minutes.structured")).toBe("结构化摘要");
    expect(meetingTemplateLabel("minutes.decisions_todos")).toBe("决策与待办");
    expect(meetingTemplateLabel("minutes.segment_digest")).toBe("逐段精要");
    expect(meetingTemplateLabel("custom.tpl")).toBe("custom.tpl");
    expect(candidateStatusLabel("pending")).toBe("待确认");
    expect(candidateStatusLabel("confirmed")).toBe("已导入");
    expect(candidateStatusLabel("dismissed")).toBe("已忽略");
    expect(candidateStatusLabel("weird")).toBe("weird");
  });

  it("就绪度摘要与时间格式化", () => {
    expect(readinessSummary({ score: 0, requiredCount: 0, coveredCount: 0, weakNodes: [], hasData: false })).toContain("暂无覆盖数据");
    const text = readinessSummary({ score: 61.4, requiredCount: 8, coveredCount: 5, weakNodes: [{}, {}], hasData: true, disclaimer: "估计值" });
    expect(text).toContain("就绪度 61%");
    expect(text).toContain("必需节点 8");
    expect(text).toContain("薄弱 2 个");
    expect(formatTimestamp(0)).toBe("—");
    expect(formatTimestamp(-1)).toBe("—");
    expect(formatTimestamp(Number.NaN)).toBe("—");
    expect(formatTimestamp(Date.UTC(2026, 11, 16, 3, 4))).toMatch(/^2026-12-16 \d{2}:\d{2}$/);
  });
});

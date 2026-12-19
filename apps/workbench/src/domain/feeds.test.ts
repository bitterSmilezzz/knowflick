import { describe, expect, it } from "vitest";
import { buildFeedFiltersJson, describeFeedFilters, parseFeedFiltersJson, parseKeywordList } from "./feeds";

describe("信息流过滤关键词", () => {
  it("解析关键词去重并忽略大小写重复", () => {
    expect(parseKeywordList(" AI, 模型，ai , , 财经 ")).toEqual(["AI", "模型", "财经"]);
    expect(parseKeywordList("")).toEqual([]);
  });

  it("生成 filters_json：空规则为 {}，仅在有值时写入字段", () => {
    expect(buildFeedFiltersJson("", " ")).toBe("{}");
    expect(buildFeedFiltersJson("AI,模型", "")).toBe('{"include":["AI","模型"]}');
    expect(buildFeedFiltersJson("", "广告,推广")).toBe('{"exclude":["广告","推广"]}');
    expect(buildFeedFiltersJson("AI", "广告,推广")).toBe('{"include":["AI"],"exclude":["广告","推广"]}');
  });

  it("回读 filters_json：容错解析并还原成可编辑文本", () => {
    expect(parseFeedFiltersJson('{"include":["AI","模型"],"exclude":["广告"]}')).toEqual({ include: "AI, 模型", exclude: "广告" });
    expect(parseFeedFiltersJson("{}")).toEqual({ include: "", exclude: "" });
    expect(parseFeedFiltersJson("{bad")).toEqual({ include: "", exclude: "" });
    expect(parseFeedFiltersJson('{"include":"AI"}')).toEqual({ include: "", exclude: "" });
    expect(parseFeedFiltersJson('{"exclude":["广告","广告","营销"]}')).toEqual({ include: "", exclude: "广告, 营销" });
  });

  it("生成规则摘要：不过滤/包含/排除/两者", () => {
    expect(describeFeedFilters("{}")).toBe("不过滤");
    expect(describeFeedFilters('{"include":["AI","模型"]}')).toBe("包含 AI、模型");
    expect(describeFeedFilters('{"exclude":["广告"]}')).toBe("排除 广告");
    expect(describeFeedFilters('{"include":["AI"],"exclude":["广告"]}')).toBe("包含 AI；排除 广告");
    expect(describeFeedFilters("{bad")).toBe("不过滤");
  });
});

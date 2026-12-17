import { describe, expect, it } from "vitest";
import { buildFeedFiltersJson, parseKeywordList } from "./feeds";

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
});

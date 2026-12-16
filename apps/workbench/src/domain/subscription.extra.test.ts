import { describe, expect, it } from "vitest";
import {
  normalizeTarget,
  parseFeed,
  parseGithubReleases,
  parseGithubTrending,
  parseSubscriptionPayload,
  requestUrlFor,
  type SubscriptionType,
} from "./subscription";
import { normalizePaperTheme, parseSettings, personalizationEnabled, setPersonalization } from "./settings";
import { identifyPlatform, parseBilibiliBvid, parseGitHubRepo } from "./sniffer";

describe("订阅解析与归一化的边界", () => {
  it("GitHub 仓库名含非法字符时拒绝", () => {
    expect(() => normalizeTarget("github_release", "owner/bad name")).toThrow("仓库名含有非法字符");
    expect(() => normalizeTarget("github_release", "owneronly")).toThrow("owner/repo");
  });

  it("未知订阅类型保守返回 trimmed 值", () => {
    expect(normalizeTarget("legacy" as SubscriptionType, "  hello  ")).toBe("hello");
  });

  it("Atom 缺少标题或链接的条目被跳过；非法 base 不补全相对链接", () => {
    const atom = `<feed>
      <entry><title>只有标题</title></entry>
      <entry><title>可见</title><id>urn:1</id><updated>2026-12-16T00:00:00Z</updated></entry>
    </feed>`;
    const items = parseFeed(atom, "ftp://invalid-base");
    expect(items).toHaveLength(1);
    expect(items[0].title).toBe("可见");
    expect(items[0].url).toBe("urn:1");
  });

  it("RSS 补全协议相对与相对路径链接", () => {
    const rss = `<rss><channel>
      <item><title>协议相对</title><link>//cdn.example.com/a</link></item>
      <item><title>相对路径</title><link>/posts/2</link></item>
      <item><title>目录相对</title><link>posts/3</link></item>
    </channel></rss>`;
    const items = parseFeed(rss, "https://example.com/feed.xml");
    expect(items.map((item) => item.url)).toEqual([
      "https://cdn.example.com/a",
      "https://example.com/posts/2",
      "https://example.com/posts/3",
    ]);
  });

  it("GitHub Release 非数组与 Trending 缺少仓库列表时报错", () => {
    expect(() => parseGithubReleases(`{}`, "o/r")).toThrow("Release 数组");
    expect(() => parseGithubTrending(`{"other":true}`)).toThrow("仓库列表");
  });

  it("Trending 跳过缺少 full_name 的仓库，未知类型返回空", () => {
    const items = parseGithubTrending(JSON.stringify({ items: [{ full_name: " " }, { full_name: "a/b", language: "Go", stargazers_count: 3 }] }));
    expect(items).toHaveLength(1);
    expect(items[0].title).toBe("a/b");
    expect(parseSubscriptionPayload({ type: "unknown" as SubscriptionType, targetUrl: "" }, "{}")).toEqual([]);
    expect(requestUrlFor({ type: "unknown" as SubscriptionType, targetUrl: "" })).toBe("");
  });
});

describe("设置与嗅探的兜底分支", () => {
  it("个性化开关读写与非对象输入回退默认值", () => {
    expect(personalizationEnabled({})).toBe(true);
    expect(personalizationEnabled({ personalizationEnabled: false })).toBe(false);
    expect(setPersonalization({ a: 1 }, false)).toEqual({ a: 1, personalizationEnabled: false });
    expect(parseSettings("[]").settings.paperTheme).toBe("SYSTEM");
    expect(normalizePaperTheme(123)).toBe("SYSTEM");
  });

  it("非法链接嗅探走安全兜底", () => {
    expect(identifyPlatform("not a url")).toBe("generic");
    expect(parseGitHubRepo("https://github.com/onlyowner")).toBeNull();
    expect(parseGitHubRepo("not a url")).toBeNull();
    expect(parseBilibiliBvid("https://example.com/no-video")).toBeNull();
  });
});

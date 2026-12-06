import { describe, expect, it } from "vitest";
import { phonetics, pinyinMatchShortText } from "./pinyin";

// 拼音匹配的**每一档评分**。
//
// 为什么逐档钉：这些分数直接决定搜索结果排序（去重后按分排序）。
// 现有测试只验了「大于 0」与「首字母 > 全拼」，等于没验具体档位——
// 把 70 改成 50 也会通过，但用户看到的结果顺序就变了。
//
// 另外两条容易错的边界：
//  · 全拼查询短于 3 个字符、首字母短于 2 个字符时**必须返回 0**（太短的查询会命中一切）
//  · 非汉字/非字母数字的字符被跳过，不产生音素

describe("phonetics 的字符分类", () => {
  it("空文本返回空对", () => {
    expect(phonetics("")).toEqual({ full: "", initials: "" });
  });

  it("字母与数字原样保留（转小写）并同时进全拼与首字母", () => {
    expect(phonetics("AI 2024")).toEqual({ full: "ai2024", initials: "ai2024" });
  });

  it("标点与空格被跳过，不产生音素", () => {
    expect(phonetics("中，子星！")).toEqual(phonetics("中子星"));
  });

  it("汉字走词典：全拼与首字母都来自同一份词表", () => {
    const pair = phonetics("人工智能");
    expect(pair.full).toBe("rengongzhineng");
    expect(pair.initials).toBe("rgzn");
    expect(pair.full.length).toBeGreaterThan(pair.initials.length);
  });

  it("同一文本重复调用命中缓存且结果一致", () => {
    const first = phonetics("中子星");
    const second = phonetics("中子星");
    expect(second).toEqual(first);
  });
});

describe("pinyinMatchShortText：全拼的评分档位", () => {
  // 用一张词典里确定有全拼的卡。
  const text = "中子星";
  const full = phonetics(text).full; // zhongzixing

  it("完全相等给 70", () => {
    expect(pinyinMatchShortText(text, full, "pinyin_full")).toBe(70);
  });

  it("前缀匹配给 60", () => {
    expect(pinyinMatchShortText(text, "zhong", "pinyin_full")).toBe(60);
  });

  it("中间包含且查询 ≥ 4 字符给 45", () => {
    expect(pinyinMatchShortText(text, "zixi", "pinyin_full")).toBe(45);
  });

  it("中间包含但查询只有 3 字符不给分（太短容易误命中）", () => {
    expect(pinyinMatchShortText(text, "zix", "pinyin_full")).toBe(0);
  });

  it("查询短于 3 字符一律 0（哪怕完全相同）", () => {
    expect(pinyinMatchShortText(text, "zh", "pinyin_full")).toBe(0);
  });

  it("完全不匹配给 0", () => {
    expect(pinyinMatchShortText(text, "zzzz", "pinyin_full")).toBe(0);
  });
});

describe("pinyinMatchShortText：首字母的评分档位", () => {
  const text = "中子星";
  const initials = phonetics(text).initials; // zzx

  it("完全相等给 65", () => {
    expect(pinyinMatchShortText(text, initials, "initials")).toBe(65);
  });

  it("前缀匹配给 55", () => {
    expect(pinyinMatchShortText(text, "zz", "initials")).toBe(55);
  });

  it("中间包含且覆盖比例 ≥ 0.5 给 40", () => {
    // "zx" 长 2、initials 长 3，比例 0.667 ≥ 0.5
    // 但 "zx" 不是 "zzx" 的前缀，所以走「包含」这一档。
    expect(pinyinMatchShortText(text, "zx", "initials")).toBe(40);
  });

  it("包含但覆盖比例过半不成立时给 0", () => {
    // 构造一个长 initials、短查询的组合：包含成立但比例 < 0.5
    const long = "人工智能与机器学习";
    const longInitials = phonetics(long).initials;
    const short = longInitials.slice(1, 3); // 取中间两字
    expect(short.length / longInitials.length).toBeLessThan(0.5);
    expect(pinyinMatchShortText(long, short, "initials")).toBe(0);
  });

  it("查询短于 2 字符一律 0", () => {
    expect(pinyinMatchShortText(text, "z", "initials")).toBe(0);
  });

  it("空查询给 0（不区分类型）", () => {
    expect(pinyinMatchShortText(text, "", "initials")).toBe(0);
    expect(pinyinMatchShortText(text, "", "pinyin_full")).toBe(0);
  });
});

describe("评分档位的相对顺序（排序依赖它）", () => {
  const text = "中子星";
  const full = phonetics(text).full;
  const initials = phonetics(text).initials;

  it("全拼：相等 > 前缀 > 包含", () => {
    const exact = pinyinMatchShortText(text, full, "pinyin_full");
    const prefix = pinyinMatchShortText(text, "zhong", "pinyin_full");
    const contained = pinyinMatchShortText(text, "zixi", "pinyin_full");
    // 相对顺序之外也要钉住具体档位：只写「大于」时，把 70 与 60 一起改成 20/10 仍会通过。
    expect(exact).toBe(70);
    expect(prefix).toBe(60);
    expect(contained).toBe(45);
    expect(exact).toBeGreaterThan(prefix);
    expect(prefix).toBeGreaterThan(contained);
  });

  it("首字母：相等 > 前缀 > 包含", () => {
    const exact = pinyinMatchShortText(text, initials, "initials");
    const prefix = pinyinMatchShortText(text, "zz", "initials");
    const contained = pinyinMatchShortText(text, "zx", "initials");
    expect(exact).toBe(65);
    expect(prefix).toBe(55);
    expect(contained).toBe(40);
    expect(exact).toBeGreaterThan(prefix);
    expect(prefix).toBeGreaterThan(contained);
  });
});

import { describe, expect, it } from "vitest";
import { findNearDuplicates, hammingDistance, nearDupeMessages, similarityFingerprint } from "./nearDuplicate";

describe("文字近似的重复候选（C04：候选、不自动删）", () => {
  const original = "北极星项目的周报：本周完成了检索模块的性能优化，万条数据下延迟从 33ms 降到 13.6ms，下周开始做语义索引。";

  it("指纹确定性；规范化不受大小写/空白/标点影响", () => {
    expect(similarityFingerprint(original)).toBe(similarityFingerprint(original));
    expect(similarityFingerprint(original)).toBe(
      similarityFingerprint("北极星项目的周报：本周完成了检索模块的性能优化，万条数据下延迟从 33ms 降到 13.6ms，下周开始做语义索引！")
    );
    expect(similarityFingerprint("")).toBe("");
  });

  it("改写少量措辞 → 命中候选；完全不同的话题 → 不命中", () => {
    const rewritten = "北极星项目的周报：本周完成了检索模块的性能优化，万条数据下延迟降到大约 13ms 的水平，下周开始做语义索引的工作。";
    const unrelated = "今天试着做了一个新菜谱：红烧牛腩要先焯水，再小火炖两个小时，最后收汁。";
    const candidates = findNearDuplicates(original, [
      { id: "n1", title: "改写版", body: rewritten },
      { id: "n2", title: "无关", body: unrelated },
    ]);
    expect(candidates.map((c) => c.id)).toEqual(["n1"]);
  });

  it("候选按距离非降序排列；完全相同的文本距离为 0", () => {
    // simhash 对微小差异可能不敏感（这正是它的用途）——加一个空格可能得到
    // 相同指纹。可靠性质是「非降序 + 相同文本必为 0」，不是相邻项严格不同。
    const close = original.replace("万条数据下延迟从 33ms 降到 13.6ms", "万条记录下延迟自 33ms 降至 13.6ms");
    const candidates = findNearDuplicates(original, [
      { id: "far", title: "较像", body: close },
      { id: "same", title: "相同", body: original },
    ]);
    expect(candidates.length, "两个相近条目都应成为候选——空数组会让下面的循环空过").toBeGreaterThan(0);
    for (let i = 1; i < candidates.length; i++) {
      expect(candidates[i].distance).toBeGreaterThanOrEqual(candidates[i - 1].distance);
    }
    expect(candidates.find((c) => c.id === "same")?.distance).toBe(0);
  });

  it("空正文没有候选（不把空笔记互相判重）", () => {
    expect(findNearDuplicates("", [{ id: "x", title: "t", body: "anything" }])).toEqual([]);
    expect(findNearDuplicates(original, [{ id: "x", title: "t", body: "" }])).toEqual([]);
  });

  it("汉明距离边界：相同为 0，长度不同返回 64（视为完全不同）", () => {
    const fp = similarityFingerprint(original);
    expect(hammingDistance(fp, fp)).toBe(0);
    expect(hammingDistance(fp, "")).toBe(64);
  });
});

describe("nearDupeMessages：候选变人话的三条口径", () => {
  const cands = Array.from({ length: 6 }, (_, i) => ({ title: `旧文${i + 1}` }));

  it("最多列 3 条——候选可能有十几条，全列会把用户淹掉", () => {
    expect(nearDupeMessages("新文", cands)).toHaveLength(3);
    // 取的是**最靠前**的（findNearDuplicates 已按距离排序），不是随机三个。
    expect(nearDupeMessages("新文", cands)[0]).toContain("旧文1");
  });

  it("措辞必须说「请自行确认是否重复」——不能让用户以为系统已替他们判了", () => {
    // 两个相似观点可能时间/立场/项目不同，自动删是错的；措辞也不能暗示已判重。
    const [msg] = nearDupeMessages("新文", [{ title: "旧文" }]);
    expect(msg).toContain("请自行确认是否重复");
    expect(msg).not.toContain("已删除");
    expect(msg).not.toContain("重复，已");
  });

  it("带出双方标题，用户才知道该比对哪两篇", () => {
    const [msg] = nearDupeMessages("新的想法", [{ title: "旧的想法" }]);
    expect(msg).toContain("新的想法");
    expect(msg).toContain("旧的想法");
  });

  it("没有候选时不产出任何提示", () => {
    expect(nearDupeMessages("新文", [])).toEqual([]);
  });
});

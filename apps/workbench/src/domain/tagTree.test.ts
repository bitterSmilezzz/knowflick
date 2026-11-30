import { describe, expect, it } from "vitest";
import { parseTagInput, tagIndent, tagTree } from "./tagTree";

describe("标签层级展示", () => {
  it("同名不同父是两个标签，靠 path 区分而不是末段名", () => {
    const rows = [
      { id: "t1", path: "工作/会议", parentId: "work" },
      { id: "t2", path: "生活/会议", parentId: "life" },
    ];
    const nodes = tagTree(rows);
    expect(nodes.map((node) => node.id)).toEqual(["t1", "t2"]);
    expect(nodes.map((node) => node.leaf)).toEqual(["会议", "会议"]);
    expect(nodes[0].path).not.toBe(nodes[1].path);
  });

  it("按路径排序，父在子前（折叠展开才不会乱序）", () => {
    const nodes = tagTree([
      { id: "c", path: "工作/项目A/会议", parentId: "a" },
      { id: "a", path: "工作", parentId: null },
      { id: "b", path: "工作/项目A", parentId: "a" },
    ]);
    expect(nodes.map((node) => node.path)).toEqual(["工作", "工作/项目A", "工作/项目A/会议"]);
    expect(nodes.map((node) => node.depth)).toEqual([0, 1, 2]);
  });

  it("缩进按深度，零级不加前缀", () => {
    expect(tagIndent(0)).toBe("");
    expect(tagIndent(2)).toBe("　　");
    expect(tagIndent(-1)).toBe("");
  });

  it.each([
    ["工作/项目A, 会议", ["工作/项目A", "会议"]],
    ["工作/项目A，会议", ["工作/项目A", "会议"]],
    [" , , ", []],
    [" 单个 ", ["单个"]],
])("输入 %s 拆成 %j", (input, want) => {
    expect(parseTagInput(input)).toEqual(want);
  });
});

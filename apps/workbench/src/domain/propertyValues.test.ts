import { describe, expect, it } from "vitest";
import {
  editableProperties,
  filledPropertyCount,
  inputToValue,
  missingTargetsHint,
  valueToInput,
  type PropertyDef,
} from "./propertyValues";

const defs: PropertyDef[] = [
  { id: "p-title", name: "书名", kind: "text", optionsJson: [] },
  { id: "p-year", name: "年份", kind: "number", optionsJson: [] },
  { id: "p-date", name: "读完日期", kind: "date", optionsJson: [] },
  { id: "p-tags", name: "标签", kind: "multiselect", optionsJson: [] },
  { id: "p-sum", name: "合计", kind: "formula", optionsJson: null },
];

describe("属性取值规则", () => {
  it("公式字段不进编辑区（只读，不给输入框）", () => {
    expect(editableProperties(defs).map((item) => item.id)).toEqual(["p-title", "p-year", "p-date", "p-tags"]);
  });

  it("读数回填输入框：空值给空串，不是 null 或 []", () => {
    expect(valueToInput("text", null)).toBe("");
    expect(valueToInput("number", null)).toBe("");
    expect(valueToInput("multiselect", [])).toBe("");
    expect(valueToInput("text", "深入理解计算机系统")).toBe("深入理解计算机系统");
    expect(valueToInput("number", 2026)).toBe("2026");
    expect(valueToInput("multiselect", ["a", "b"])).toBe("a, b");
    // 数字 0 是有效值，不能当成空。
    expect(valueToInput("number", 0)).toBe("0");
  });

  // 参数化而不是循环内断言：循环里断言时，数组为空会「零次执行」直接通过——
  // 那是伪证据，守卫 check_test_assertions 会拦（本仓已有同类事故）。
  it.each(["text", "number", "date", "select", "multiselect"] as const)(
    "空文案判空：%s 与服务端「空值不占行」同口径",
    (kind) => {
      const parsed = inputToValue(kind, "   ");
      expect(parsed.empty).toBe(true);
      expect(parsed.value).toBeNull();
      expect(parsed.error).toBe("");
    },
  );

  it("数字写错当场报错，不悄悄存成 0", () => {
    const parsed = inputToValue("number", "两千");
    expect(parsed.error).toContain("不是有效数字");
    expect(parsed.empty).toBe(false);
    // 0 本身是合法输入。
    expect(inputToValue("number", "0").value).toBe(0);
    expect(inputToValue("number", "0").empty).toBe(false);
  });

  it("日期只接受 YYYY-MM-DD，与服务端校验同口径", () => {
    expect(inputToValue("date", "2026-11-30").value).toBe("2026-11-30");
    expect(inputToValue("date", "2026/11/30").error).toContain("YYYY-MM-DD");
    expect(inputToValue("date", "2026-11-30T00:00:00Z").error).toContain("YYYY-MM-DD");
  });

  it("多选与关系按逗号切分，中英文逗号都认", () => {
    expect(inputToValue("multiselect", "a, b").value).toEqual(["a", "b"]);
    expect(inputToValue("multiselect", "a，b").value).toEqual(["a", "b"]);
    // **关系值不是字符串数组**：服务端按 {kind,id} 解析，裸 id 数组会让目标静默消失。
    expect(inputToValue("relation", "note-1").value).toEqual([{ kind: "note", id: "note-1" }]);
    expect(inputToValue("relation", "a, b").value).toEqual([
      { kind: "note", id: "a" },
      { kind: "note", id: "b" },
    ]);
  });

  it("已填字段数只算定义里存在的字段（已删字段的残留取值不算）", () => {
    expect(filledPropertyCount(defs, [
      { noteId: "n1", propertyId: "p-title", valueJson: "书" },
      { noteId: "n1", propertyId: "p-gone", valueJson: "残留" },
    ])).toBe(1);
  });

  it("公式字段不接受输入：明确报只读，不是静默忽略", () => {
    expect(inputToValue("formula", "任何内容").error).toContain("只读");
  });

  it("关系目标缺失时给出提示，并写明值没被改写", () => {
    const hint = missingTargetsHint(["note-gone"]);
    expect(hint).toContain("note-gone");
    // 「值没有被改写」是规格承诺：改写会让目标恢复永远复原不了，必须写在界面上。
    expect(hint).toContain("没有被改写");
  });

  it("多个缺失目标逐个列出，不漏不并成一个", () => {
    expect(missingTargetsHint(["a-gone", "b-gone"])).toContain("a-gone、b-gone");
  });

  it("没有缺失时不渲染任何提示（不能把正常关系标成已删除）", () => {
    expect(missingTargetsHint([])).toBe("");
    expect(missingTargetsHint(undefined)).toBe("");
    // 全空白同样不该提示：宁可不说，也不要冤枉用户。
    expect(missingTargetsHint(["  "])).toBe("");
  });

  it("关系值读出来再存回去，形状不变（否则目标会静默消失）", () => {
    const stored = [{ kind: "note", id: "n1" }, { kind: "note", id: "n2" }];
    const text = valueToInput("relation", stored);
    expect(text).toBe("n1, n2");
    // 往返一圈必须还原成同一形状——早先这里会变成 ["n1","n2"]，服务端按 {kind,id} 解析，
    // 于是 targets=0：不报错、界面照常显示，目标全没了。
    expect(inputToValue("relation", text).value).toEqual(stored);
  });

  it("关系值兼容历史裸 id，并按 note 解释", () => {
    expect(inputToValue("relation", valueToInput("relation", ["legacy-id"])).value)
      .toEqual([{ kind: "note", id: "legacy-id" }]);
  });

  it("非 note 的 kind 往返不丢（写成 kind:id）", () => {
    const stored = [{ kind: "material", id: "m1" }];
    const text = valueToInput("relation", stored);
    expect(text).toBe("material:m1");
    expect(inputToValue("relation", text).value).toEqual(stored);
  });
});

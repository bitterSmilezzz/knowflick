import { describe, expect, it } from "vitest";
import {
  computeStatsRow,
  evalFormula,
  evaluateTableFormulas,
  parseTableAt,
  type FormulaContext,
} from "./tableFormula";

const ctx = (values: Record<string, string[]>): FormulaContext => ({
  headers: Object.keys(values),
  columns: new Map(Object.entries(values)),
  stack: new Set(),
});

const tableText = (rows: string[][]): string[] => [`| ${rows[0].join(" | ")} |`, "| --- | --- |", ...rows.slice(1).map((r) => `| ${r.join(" | ")} |`)];

describe("表格公式求值", () => {
  it("中英文列名的聚合与算术都正确", () => {
    const c = ctx({ 价格: ["10", "20.5", ""], "Score": ["3", "4"] });
    expect(evalFormula("=sum(价格)", c)).toBe(30.5);
    expect(evalFormula("=avg(价格)", c)).toBe(15.25);
    expect(evalFormula("=count(价格)", c)).toBe(2);
    expect(evalFormula("=max(Score) * 2 + 1", c)).toBe(9);
    expect(evalFormula("=(10 - 4) / 2", c)).toBe(3);
  });

  it("日期列的 min/max 按日期先后，文本列只给计数", () => {
    const c = ctx({ 日期: ["2024/3/9", "2023-12-01", "2024/2/28"], 备注: ["甲", "", "乙"] });
    expect(evalFormula("=earliest(日期)", c)).toBe("2023-12-01");
    expect(evalFormula("=latest(日期)", c)).toBe("2024/3/9");
    expect(computeStatsRow(parseTableAt(tableText([["日期", "备注"], ["2024/3/9", "甲"], ["2023-12-01", ""]]), 0)!).used).toEqual(["earliest", "count"]);
  });

  it("未知列、循环引用与除零都给具体中文原因", () => {
    const c = ctx({ 价格: ["1"] });
    expect(() => evalFormula("=sum(价格s)", c)).toThrow("未知列：价格s");
    expect(() => evalFormula("=1 / 0", c)).toThrow("除数为零");
    expect(() => evalFormula("=sum(", c)).toThrow();
    const loop = parseTableAt(tableText([["甲", "乙"], ["=sum(乙)", "=sum(甲)"]]), 0)!;
    const result = evaluateTableFormulas(loop);
    expect(result.errors.get("0:0")).toContain("循环引用：甲");
    expect(result.errors.get("0:1")).toContain("循环引用：乙");
  });

  it("公式原文不落计算结果，改数据后重新求值即更新", () => {
    const t1 = parseTableAt(tableText([["价格", "合计"], ["10", "=sum(价格)"], ["20", ""]]), 0)!;
    expect(evaluateTableFormulas(t1).cells.get("0:1")).toBe("30");
    const t2 = parseTableAt(tableText([["价格", "合计"], ["10", "=sum(价格)"], ["50", ""]]), 0)!;
    expect(evaluateTableFormulas(t2).cells.get("0:1")).toBe("60");
    expect(t2.rows[0][1]).toBe("=sum(价格)");
  });

  it("引用另一公式列时按拓扑顺序求值", () => {
    const t = parseTableAt(tableText([["单价", "数量", "小计", "总计"], ["2", "3", "=sum(单价)", "=sum(小计) * 2"]]), 0)!;
    const result = evaluateTableFormulas(t);
    expect(result.errors.size).toBe(0);
    expect(result.cells.get("0:2")).toBe("2");
    expect(result.cells.get("0:3")).toBe("4");
  });
});

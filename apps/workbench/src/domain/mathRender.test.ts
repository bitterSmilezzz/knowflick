import { describe, expect, it } from "vitest";
import { findMathSegments, mathErrorReason, renderMath } from "./mathRender";

describe("LaTeX 定界与渲染", () => {
  it("三种定界都能识别，并给出原文里的精确范围", () => {
    const text = "前 $x^2$ 中 $$y_1$$ 后 \\[z\\] 尾";
    const segs = findMathSegments(text);
    expect(segs).toHaveLength(3);
    expect(segs.map((s) => s.tex)).toEqual(["x^2", "y_1", "z"]);
    expect(segs.map((s) => s.display)).toEqual([false, true, true]);
    for (const s of segs) expect(text.slice(s.start, s.end).length).toBeGreaterThan(s.tex.length);
  });

  it("转义的美元符、空公式与跨行文本不当成公式", () => {
    expect(findMathSegments("价格 \\$5 起")).toEqual([]);
    expect(findMathSegments("$$$$")).toEqual([]);
    expect(findMathSegments("$第一行\n第二行$")).toEqual([]);
    expect(findMathSegments("$没闭合")).toEqual([]);
    expect(findMathSegments("花费 $5 和 $10，也可以写 $2+3$。").map(({ tex }) => tex)).toEqual(["2+3"]);
  });

  it("KaTeX 渲染成功返回 HTML，编号公式原样保留 tag", () => {
    expect(renderMath("x^2", false).html).toContain("katex");
    expect(renderMath("E=mc^2 \\tag{1}", true).html).toContain("tag");
    expect(findMathSegments("$a$ 与 $b$")).toHaveLength(2);
  });

  it("语法错误给中文原因，不外抛英文原文", () => {
    const result = renderMath("\\frac{", false);
    expect(result.html).toBeNull();
    expect(result.error).toBeTruthy();
    expect(result.error).not.toMatch(/[A-Za-z]{4,}/);
    expect(mathErrorReason(new Error("KaTeX parse error: Expected 'EOF'"))).toContain("括号");
    expect(renderMath("\includegraphics{https://example.com/a.png}", false).html ?? "").not.toContain("<img");
  });
});

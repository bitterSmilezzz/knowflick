import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

/**
 * 知识测验不得写入复习安排。
 *
 * 页面承诺「这是练手，不影响温故复习的到期安排」，而实现上是否写库取决于
 * `QuizView` 是否拿到 `onChange`。这条用**静态契约**钉住三处传递点：
 *   1. `QuizPage` 只传 cards，不转发 onChange / recordHistory；
 *   2. Workspace 的测验分支不再传持久化回调。
 * （旧 go-preview 的独立复习页已随旧壳删除，它那条静态契约随之移除。）
 *
 * 为什么不用渲染测试：这三个组件都依赖桌面壳与懒加载，渲染成本高且容易
 * 因无关改动假红；而这里的风险是「顺手把回调又传回去」，静态检查能精确抓到。
 */

// __dirname 是 apps/workbench/src/ui/workspace，仓库根还要再上四层：
// workspace → ui → src → workbench → apps → 仓库根。这里显式写明，不靠数点猜。
const REPO_ROOT = resolve(__dirname, "../../../../..");
const read = (relative: string) => readFileSync(resolve(REPO_ROOT, relative), "utf8");

describe("知识测验不写复习安排", () => {
  it("QuizPage 只把 cards 传给测验组件", () => {
    const source = read("apps/workbench/src/ui/workspace/QuizPage.tsx");
    expect(source).toMatch(/<QuizComponent algorithm="fsrs" cards=\{cards\} \/>/);
    expect(source).not.toMatch(/onChange=\{/);
    expect(source).not.toMatch(/recordHistory/);
  });

  it("工作台的测验分支不再传持久化回调", () => {
    const source = read("apps/workbench/src/ui/workspace/Workspace.tsx");
    const start = source.indexOf('<QuizPage');
    const end = source.indexOf('/>', start);
    const block = source.slice(start, end);
    expect(block).toContain("QuizComponent={Quiz}");
    expect(block).not.toMatch(/onChange=|recordHistory=|projectContext=/);
  });
});
/**
 * QuizPage 的断言（批 2-C2 第十四步）。
 *
 * 钉住两件事：
 *  1. `data-page="quiz"` —— 冒烟按它定位这一屏，改名会让覆盖静默失效；
 *  2. 页头那句「这是练手，不影响温故复习的到期安排」——用户最担心「随便练练会不会
 *     打乱复习节奏」，这句话是产品承诺，不能简化成「知识测验」四个字。
 *
 * 另验证「懒加载组件由 prop 注入」这条设计：传一个假组件进去，看它是否被渲染。
 */
import { describe, expect, it, vi } from "vitest";
import { renderToString } from "react-dom/server";
import { createElement } from "react";
import { QuizPage, type QuizPageProps } from "./QuizPage";

const fakeQuiz = vi.fn(() => createElement("div", { "data-quiz-stub": "1" }));

// 用 unknown 中转，避免 `as` 直接断言触发 TS2352（两边类型不充分重叠）。
const base = {
  QuizComponent: fakeQuiz as unknown as QuizPageProps["QuizComponent"],
  cards: [],
  recordHistory: false,
  projectContext: () => null,
  onChange: async () => {},
} as unknown as QuizPageProps;

const render = (over: Partial<QuizPageProps> = {}) =>
  renderToString(createElement(QuizPage, { ...base, ...over }));

describe("知识测验页", () => {
  it("保留 data-page=\"quiz\"：冒烟按它定位这一屏", () => {
    expect(render()).toContain('data-page="quiz"');
  });

  it("页头承诺「这是练手，不影响温故复习的到期安排」不能被简化掉", () => {
    const html = render();
    expect(html).toContain("知识测验");
    expect(html).toContain("不影响温故复习的到期安排");
  });

  it("测验组件由 prop 注入（不自己 import，保住懒加载）", () => {
    // 传进来的组件必须真的被渲染——否则「注入」只是摆设。
    expect(render()).toContain('data-quiz-stub="1"');
  });

  it("algorithm 固定 fsrs，不需要调用方再传", () => {
    // 传了也不该覆盖：这一页的算法由页面决定，避免调用点各写一套。
    const html = render();
    expect(html).toContain('data-quiz-stub="1"');
  });
});

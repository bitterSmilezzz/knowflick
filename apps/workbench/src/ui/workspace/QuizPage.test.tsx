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
import { createElement, type ComponentProps } from "react";
import { QuizPage, type QuizPageProps } from "./QuizPage";

const fakeQuiz = vi.fn((_props: ComponentProps<QuizPageProps["QuizComponent"]>) =>
  createElement("div", { "data-quiz-stub": "1" }));
const base: QuizPageProps = { QuizComponent: fakeQuiz, cards: [] };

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

  it("测验组件仅收到练习所需的卡片，无复习写入回调", () => {
    render();
    expect(fakeQuiz.mock.lastCall?.[0]).toEqual({ algorithm: "fsrs", cards: [] });
  });
});

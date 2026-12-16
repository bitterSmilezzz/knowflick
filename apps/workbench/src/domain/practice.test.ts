import { describe, expect, it } from "vitest";
import { buildMockAnswerInputs, evaluateQuestionAnswer, judgeLabel, mockExamSummary, parseJudgeAnswer, parseOptionKeys } from "./practice";

describe("练习作答纯函数", () => {
  it("解析选项与判断题答案", () => {
    expect(parseOptionKeys(" a, B，a  c ")).toEqual(["A", "B", "C"]);
    expect(parseOptionKeys("")).toEqual([]);
    expect(parseJudgeAnswer("对")).toBe(true);
    expect(parseJudgeAnswer("TRUE")).toBe(true);
    expect(parseJudgeAnswer("错")).toBe(false);
    expect(parseJudgeAnswer("0")).toBe(false);
    expect(parseJudgeAnswer("maybe")).toBeNull();
  });

  it("单选题/多选题/判断题自动判分", () => {
    const single = evaluateQuestionAnswer({ type: "single", answer: { keys: ["B"] } }, "b");
    expect(single).toEqual({ correct: true, responseJson: '{"keys":["B"]}', normalized: "B" });
    expect(evaluateQuestionAnswer({ type: "single", answer: { keys: ["B"] } }, "A,B").correct).toBe(false);
    expect(evaluateQuestionAnswer({ type: "single", answer: { keys: ["B"] } }, "").correct).toBe(false);
    const multi = evaluateQuestionAnswer({ type: "multi", answer: { keys: ["C", "A"] } }, "c, a");
    expect(multi.correct).toBe(true);
    expect(multi.normalized).toBe("A,C");
    expect(evaluateQuestionAnswer({ type: "multi", answer: { keys: ["A", "C"] } }, "A").correct).toBe(false);
    const judge = evaluateQuestionAnswer({ type: "judge", answer: { bool: true } }, "对");
    expect(judge).toEqual({ correct: true, responseJson: '{"bool":true}', normalized: "true" });
    expect(evaluateQuestionAnswer({ type: "judge", answer: { bool: true } }, "maybe")).toEqual({ correct: false, responseJson: '{"bool":null}', normalized: "" });
    const subjective = evaluateQuestionAnswer({ type: "case", answer: { reference: "采分点" } }, " 我的回答 ");
    expect(subjective).toEqual({ correct: false, responseJson: '{"reference":"我的回答"}', normalized: "我的回答" });
  });

  it("构造模考提交作答列表并限制自评分范围", () => {
    const items = buildMockAnswerInputs(
      [
        { id: "q1", type: "judge", answer: { bool: true } },
        { id: "q2", type: "case", answer: { reference: "采分点" } },
      ],
      ["q1", "q2", "missing"],
      { q1: "对", q2: " 我的作答 " },
      { q2: "1.5" },
    );
    expect(items[0]).toEqual({ questionId: "q1", responseJson: '{"bool":true}' });
    expect(items[1]).toEqual({ questionId: "q2", responseJson: '{"reference":"我的作答"}', selfScore: 1 });
    expect(items[2]).toEqual({ questionId: "missing", responseJson: "{}" });
    const noSelf = buildMockAnswerInputs([{ id: "q2", type: "case", answer: {} }], ["q2"], { q2: "x" }, { q2: "bad" });
    expect(noSelf[0].selfScore).toBeUndefined();
  });

  it("模考摘要与判断标签", () => {
    expect(mockExamSummary({ title: "期中模考", status: "in_progress", score: 0, maxScore: 10, questionIds: ["q1", "q2"] })).toBe("期中模考 · 2 题 · 进行中");
    expect(mockExamSummary({ title: "", status: "submitted", score: 8, maxScore: 10, questionIds: ["q1"] })).toBe("未命名模考 · 1 题 · 已提交 · 得分 8/10");
    expect(judgeLabel(true)).toBe("正确");
    expect(judgeLabel(false)).toBe("错误");
  });
});

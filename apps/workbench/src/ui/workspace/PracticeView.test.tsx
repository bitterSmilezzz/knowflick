import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setBridgeDispatcher, setBridgeGeneration } from "../../shell/bridge/invoke";
import {
  askTutorAction,
  createMockExamFromQuestions,
  createQuickJudgeQuestion,
  loadMockExamDetailAction,
  PracticePanel,
  PracticeView,
  submitMockExamAnswersAction,
  submitPracticeAttempt,
} from "./PracticeView";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

const question = {
  id: "q1", type: "judge", stem: "流动资产包括现金", options: [], answer: { bool: true },
  explanation: "", difficulty: 1, nodeIds: [], sourceKind: "user", sourceRef: "", verified: true, createdAt: 1, updatedAt: 2,
};

const baseProps = {
  questions: [] as (typeof question)[], wrongIds: [] as string[], exams: [], selectedQuestionId: "",
  answer: "", stem: "", judgeAnswer: true, mockTitle: "", tutorQuestion: "", tutorAnswers: [],
  activeExam: null as { id: string; title: string; questionIds: string[]; limitMs: number; status: string; score: number; maxScore: number; startedAt: number; submittedAt: number | null; createdAt: number; updatedAt: number } | null,
  mockAnswers: {} as Record<string, string>, mockSelfScores: {} as Record<string, string>, busy: false, error: "", notice: "",
  onSelectQuestion: () => {}, onAnswerChange: () => {}, onStemChange: () => {}, onJudgeAnswerChange: () => {},
  onMockTitleChange: () => {}, onTutorQuestionChange: () => {}, onSubmitAnswer: () => {}, onCreateQuestion: () => {},
  onCreateMock: () => {}, onAskTutor: () => {}, onRefresh: () => {},
  onOpenExam: () => {}, onCloseExam: () => {}, onMockAnswerChange: () => {}, onMockSelfScoreChange: () => {}, onSubmitMock: () => {},
};

describe("题库练习页面", () => {
  it("空题库与提示渲染", () => {
    const html = renderToStaticMarkup(<PracticePanel {...baseProps} error="失败" notice="已刷新" />);
    expect(html).toContain("题库练习");
    expect(html).toContain("题目 0 道 · 错题本 0 道 · 模考 0 场");
    expect(html).toContain("题库为空");
    expect(html).toContain("还没有模考");
    expect(html).toContain("已刷新");
    expect(html).toContain("失败");
    expect(renderToStaticMarkup(<PracticeView dir="/lib" />)).toContain("新建判断题");
  });

  it("有题目与模考时渲染练习与提交入口", () => {
    const html = renderToStaticMarkup(
      <PracticePanel
        {...baseProps}
        questions={[question]}
        selectedQuestionId="q1"
        wrongIds={["q1"]}
        exams={[
          { id: "e1", title: "快速模考", questionIds: ["q1"], limitMs: 3600000, status: "in_progress", score: 0, maxScore: 1, startedAt: 1, submittedAt: null, createdAt: 1, updatedAt: 2 },
          { id: "e2", title: "已交模考", questionIds: ["q1"], limitMs: 0, status: "submitted", score: 1, maxScore: 1, startedAt: 1, submittedAt: 2, createdAt: 1, updatedAt: 2 },
        ]}
        tutorAnswers={[{ id: "a1", artifactType: "tutor_answer", title: "导师回答 · 为什么选 B", contentMarkdown: "因为 B 符合题意", sourceCardIds: [], sourceNoteIds: [], dateScopeStart: null, dateScopeEnd: null, createdAt: 1, updatedAt: 2, isDeleted: false } as never]}
      />,
    );
    expect(html).toContain("题目 1 道 · 错题本 1 道 · 模考 2 场");
    expect(html).toContain("当前题目：流动资产包括现金（judge）");
    expect(html).toContain("提交作答");
    expect(html).toContain("快速模考 · 1 题 · 进行中");
    expect(html).toContain("已交模考 · 1 题 · 已提交 · 得分 1/1");
    expect(html).toContain("用现有题目创建模考");
    expect(html).toContain("进入模考");
    expect(html).toContain("导师回答 · 为什么选 B");
    expect(html).toContain("因为 B 符合题意");
  });

  it("模考作答界面渲染与提交", () => {
    const html = renderToStaticMarkup(
      <PracticePanel
        {...baseProps}
        questions={[question]}
        activeExam={{ id: "e1", title: "期中模考", questionIds: ["q1"], limitMs: 0, status: "in_progress", score: 0, maxScore: 1, startedAt: 1, submittedAt: null, createdAt: 1, updatedAt: 2 }}
      />,
    );
    expect(html).toContain("模考作答：期中模考");
    expect(html).toContain("流动资产包括现金");
    expect(html).toContain("提交模考");
    expect(html).toContain("返回模考列表");
  });

  it("练习动作校验并调用桥接", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("SaveQuestion")) return { id: "q2", stem: "新判断题题干内容" };
      if (name.endsWith("SaveQuestionAttempt")) return { id: "a1", correct: true };
      if (name.endsWith("CreateMockExam")) return { id: "e1", title: "期中模考", questionIds: ["q1"] };
      return "job-1";
    });
    setBridgeGeneration(13);
    setBridgeDispatcher(dispatch);
    await expect(createQuickJudgeQuestion(" ", true)).rejects.toThrow("题干不能为空");
    await expect(createQuickJudgeQuestion("新判断题题干内容", false, "/lib")).resolves.toBe("已创建判断题：新判断题题干内容");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SaveQuestion", 13, expect.objectContaining({ type: "judge", answer: { bool: false } }));
    await expect(submitPracticeAttempt(question as never, "对", "/lib")).resolves.toBe("回答正确");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SaveQuestionAttempt", 13, expect.objectContaining({ questionId: "q1", correct: true }));
    await expect(submitPracticeAttempt(question as never, "错", "/lib")).resolves.toBe("回答错误，已记录到错题本");
    await expect(createMockExamFromQuestions("期中模考", [], 0, "/lib")).rejects.toThrow("至少一道题目");
    await expect(createMockExamFromQuestions("期中模考", ["q1"], 3600000, "/lib")).resolves.toBe("已创建模考：期中模考（1 题）");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.CreateMockExam", 13, expect.objectContaining({ title: "期中模考", questionIds: ["q1"], limitMs: 3600000 }));
    await expect(askTutorAction({ question: " " })).rejects.toThrow("问题不能为空");
    await expect(askTutorAction({ question: "为什么选 B？", mode: "explain" }, "/lib")).resolves.toContain("后台队列");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.TriggerTutorAnswer", 13, { question: "为什么选 B？", mode: "explain" }, "");
    const examDispatch = vi.fn(async (name: string) => {
      if (name.endsWith("GetMockExam")) return { id: "e1", title: "期中模考", questionIds: ["q1"], limitMs: 0, status: "in_progress", score: 0, maxScore: 1, startedAt: 1, submittedAt: null, createdAt: 1, updatedAt: 2 };
      if (name.endsWith("ListMockAnswers")) return [];
      if (name.endsWith("SubmitMockExam")) return [{ examId: "e1", questionId: "q1", responseJson: "{}", correct: true, score: 1, answeredAt: 1 }];
      return null;
    });
    setBridgeDispatcher(examDispatch);
    await expect(loadMockExamDetailAction("e1", "/lib")).resolves.toMatchObject({ id: "e1", title: "期中模考" });
    expect(examDispatch).toHaveBeenCalledWith("main.PreviewService.GetMockExam", 13, "e1");
    expect(examDispatch).toHaveBeenCalledWith("main.PreviewService.ListMockAnswers", 13, "e1");
    await expect(submitMockExamAnswersAction(
      { id: "e1", title: "期中模考", questionIds: ["q1"], limitMs: 0, status: "in_progress", score: 0, maxScore: 1, startedAt: 1, submittedAt: null, createdAt: 1, updatedAt: 2 },
      [question as never], { q1: "对" }, {}, "/lib",
    )).resolves.toBe("模考已提交：得分 1 / 1");
    expect(examDispatch).toHaveBeenCalledWith("main.PreviewService.SubmitMockExam", 13, "e1", [{ questionId: "q1", responseJson: '{"bool":true}' }]);
  });
});

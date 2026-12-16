import { afterEach, describe, expect, it, vi } from "vitest";
import {
  archiveLearningGoal,
  createLearningGoal,
  createMockExam,
  generateStudyPlan,
  getMockExam,
  listMockAnswers,
  listMockExams,
  studyPlanProgress,
  submitMockExam,
  triggerTutorAnswer,
  getQuestion,
  getStudyPlan,
  learningCoverage,
  learningReadiness,
  learningGoalCoverage,
  listLearningGoals,
  listQuestionAttempts,
  listQuestions,
  listStudyAdjustments,
  listStudyPlans,
  listSyllabusNodes,
  recordStudyAdjustment,
  saveQuestion,
  saveQuestionAttempt,
  saveSyllabusNode,
  setLearningCoverage,
  setStudyTaskStatus,
  wrongQuestionIds,
} from "../store";
import { setBridgeDispatcher, setBridgeGeneration } from "./invoke";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

describe("学习域与题库桥接", () => {
  it("学习目标与计划生成参数映射", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("ListLearningGoals")) return [];
      if (name.endsWith("CreateLearningGoal")) return { id: "g1", examName: "中级会计" };
      if (name.endsWith("GenerateStudyPlan")) return { id: "p1", goalId: "g1" };
      return null;
    });
    setBridgeGeneration(2);
    setBridgeDispatcher(dispatch);
    await listLearningGoals(true, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ListLearningGoals", 2, true);
    await createLearningGoal({ examName: "中级会计", examDate: 1000, subjects: ["会计实务"] }, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.CreateLearningGoal", 2, expect.objectContaining({ examName: "中级会计" }));
    await generateStudyPlan("g1", { fromMs: 500, learnPerDay: 2, practicePerDay: 1, reviewPerDay: 1 }, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.GenerateStudyPlan", 2, "g1", 500, 2, 1, 1);
  });

  it("题库与作答输入对象与筛选参数", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("ListQuestions")) return [];
      if (name.endsWith("SaveQuestion")) return { id: "q1" };
      if (name.endsWith("SaveQuestionAttempt")) return { id: "a1", correct: true };
      return true;
    });
    setBridgeGeneration(3);
    setBridgeDispatcher(dispatch);
    await listQuestions({ type: "single", verified: true, limit: 10 }, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ListQuestions", 3, { type: "single", verified: true, limit: 10 });
    await saveQuestion({ type: "single", stem: "题干", options: [{ key: "A", text: "甲" }, { key: "B", text: "乙" }], answer: { keys: ["A"] } }, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SaveQuestion", 3, expect.objectContaining({ stem: "题干" }));
    await saveQuestionAttempt({ questionId: "q1", responseJson: `{"keys":["A"]}`, correct: true }, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SaveQuestionAttempt", 3, expect.objectContaining({ questionId: "q1" }));
    await setStudyTaskStatus("t1", "done", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SetStudyTaskStatus", 3, "t1", "done");
  });
});

describe("学习域与题库其余封装透传", () => {
  it("所有封装以正确方法名与位置参数调用宿主", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("GetQuestion")) return null;
      if (name.endsWith("GetStudyPlan")) return null;
      if (name.endsWith("ListLearningGoals") || name.endsWith("ListSyllabusNodes") || name.endsWith("ListStudyPlans") || name.endsWith("ListQuestions") || name.endsWith("ListQuestionAttempts") || name.endsWith("WrongQuestionIDs") || name.endsWith("LearningCoverage") || name.endsWith("ListStudyAdjustments")) return [];
      return {};
    });
    setBridgeGeneration(9);
    setBridgeDispatcher(dispatch);
    await archiveLearningGoal("g1", "/lib");
    await listSyllabusNodes("g1", "/lib");
    await saveSyllabusNode({ goalId: "g1", title: "第一章" }, "/lib");
    await setLearningCoverage("n1", "note", "note-1", "learned", "/lib");
    await learningCoverage("n1", "/lib");
    await learningGoalCoverage("g1", "/lib");
    await getStudyPlan("p1", "/lib");
    await listStudyPlans("g1", "/lib");
    await recordStudyAdjustment("p1", "顺延", `{"days":2}`, "/lib");
    await listStudyAdjustments("p1", "/lib");
    await getQuestion("q1", "/lib");
    await listQuestionAttempts("q1", 25, "/lib");
    await wrongQuestionIds(30, "/lib");

    const calls = dispatch.mock.calls.map(([name, ...args]) => [name, ...args]);
    expect(calls).toEqual(expect.arrayContaining([
      ["main.PreviewService.ArchiveLearningGoal", 9, "g1"],
      ["main.PreviewService.ListSyllabusNodes", 9, "g1"],
      ["main.PreviewService.SaveSyllabusNode", 9, expect.objectContaining({ goalId: "g1" })],
      ["main.PreviewService.SetLearningCoverage", 9, "n1", "note", "note-1", "learned"],
      ["main.PreviewService.LearningCoverage", 9, "n1"],
      ["main.PreviewService.LearningGoalCoverage", 9, "g1"],
      ["main.PreviewService.GetStudyPlan", 9, "p1"],
      ["main.PreviewService.ListStudyPlans", 9, "g1"],
      ["main.PreviewService.RecordStudyAdjustment", 9, "p1", "顺延", `{"days":2}`],
      ["main.PreviewService.ListStudyAdjustments", 9, "p1"],
      ["main.PreviewService.GetQuestion", 9, "q1"],
      ["main.PreviewService.ListQuestionAttempts", 9, "q1", 25],
      ["main.PreviewService.WrongQuestionIDs", 9, 30],
    ]));
  });
});


describe("模考桥接", () => {
  it("创建/读取/列表/提交/作答列表按位置传参", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("CreateMockExam")) return { id: "e1", title: "模考", questionIds: ["q1"] };
      if (name.endsWith("GetMockExam")) return { id: "e1" };
      if (name.endsWith("ListMockExams")) return [];
      if (name.endsWith("SubmitMockExam")) return [{ questionId: "q1", correct: true }];
      if (name.endsWith("ListMockAnswers")) return [];
      return null;
    });
    setBridgeGeneration(11);
    setBridgeDispatcher(dispatch);
    await createMockExam({ title: "模考", questionIds: ["q1"], limitMs: 60000 }, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.CreateMockExam", 11, expect.objectContaining({ title: "模考", questionIds: ["q1"] }));
    await getMockExam("e1", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.GetMockExam", 11, "e1");
    await listMockExams(20, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ListMockExams", 11, 20);
    await submitMockExam("e1", [{ questionId: "q1", responseJson: `{"keys":["A"]}` }], "/lib");
    expect(dispatch).toHaveBeenCalledWith(
      "main.PreviewService.SubmitMockExam", 11, "e1",
      [expect.objectContaining({ questionId: "q1", responseJson: `{"keys":["A"]}` })],
    );
    await listMockAnswers("e1", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ListMockAnswers", 11, "e1");
  });
});


describe("导师回答触发桥接", () => {
  it("triggerTutorAnswer 传输入对象与模型", async () => {
    const dispatch = vi.fn(async () => "job-tutor");
    setBridgeGeneration(12);
    setBridgeDispatcher(dispatch);
    await triggerTutorAnswer({ mode: "ask", question: "什么是流动资产？" }, "tutor-model", "/lib");
    expect(dispatch).toHaveBeenCalledWith(
      "main.PreviewService.TriggerTutorAnswer", 12,
      expect.objectContaining({ mode: "ask", question: "什么是流动资产？" }), "tutor-model",
    );
  });
});


describe("就绪度桥接", () => {
  it("learningReadiness 传 goalId", async () => {
    const dispatch = vi.fn(async () => ({ score: 65, requiredCount: 3, coveredCount: 2, masteredCount: 1, weakNodes: [], disclaimer: "", hasData: true }));
    setBridgeGeneration(13);
    setBridgeDispatcher(dispatch);
    const report = await learningReadiness("g1", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.LearningReadiness", 13, "g1");
    expect(report.score).toBe(65);
  });
});


describe("学习计划进度桥接", () => {
  it("studyPlanProgress 传 planId", async () => {
    const dispatch = vi.fn(async () => ({ totalTasks: 5, done: 2, skipped: 1, pending: 2, donePercent: 60, totalDays: 3, doneDays: 1 }));
    setBridgeGeneration(14);
    setBridgeDispatcher(dispatch);
    const progress = await studyPlanProgress("p1", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.StudyPlanProgress", 14, "p1");
    expect(progress.donePercent).toBe(60);
  });
});

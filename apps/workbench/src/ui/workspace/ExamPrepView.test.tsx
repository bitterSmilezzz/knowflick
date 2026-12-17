import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setBridgeDispatcher, setBridgeGeneration } from "../../shell/bridge/invoke";
import {
  addSyllabusNodeAction,
  confirmAuthorityCandidateWithNotice,
  createExamGoalFromForm,
  dismissAuthorityCandidateWithNotice,
  ExamPrepPanel,
  ExamPrepView,
  findAuthorityCandidatesFor,
  generateExamPlanFor,
  setLearningCoverageAction,
} from "./ExamPrepView";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

const goal = { id: "g1", examName: "中级会计", examDate: 1800000000000, target: "", subjects: ["会计实务"], syllabusSource: "", syllabusVersion: "", archivedAt: null, createdAt: 1, updatedAt: 2 };
const baseProps = {
  goals: [] as typeof goal[], selectedGoalId: "", nodes: [], readiness: null, plans: [], candidates: [],
  coverage: {} as Record<string, Record<string, number>>, nodeTitle: "", nodeSubject: "", nodeWeight: "3",
  coverageNodeId: "", coverageRefKind: "note", coverageRefId: "", coverageState: "learned", refOptions: [] as { id: string; title: string; kind: "note" | "material" | "card" }[],
  examName: "", examDate: "", gap: "", busy: false, error: "", notice: "",
  onSelectGoal: () => {}, onExamNameChange: () => {}, onExamDateChange: () => {}, onGapChange: () => {},
  onCreateGoal: () => {}, onGeneratePlan: () => {}, onFindCandidates: () => {}, onRefresh: () => {},
  onConfirmCandidate: () => {}, onDismissCandidate: () => {},
  onNodeTitleChange: () => {}, onNodeSubjectChange: () => {}, onNodeWeightChange: () => {}, onAddNode: () => {},
  onCoverageNodeChange: () => {}, onCoverageRefKindChange: () => {}, onCoverageRefIdChange: () => {},
  onCoverageStateChange: () => {}, onSaveCoverage: () => {},
};

describe("备考计划页面", () => {
  it("空状态渲染", () => {
    const html = renderToStaticMarkup(<ExamPrepPanel {...baseProps} error="出错" notice="已刷新" />);
    expect(html).toContain("备考计划");
    expect(html).toContain("还没有学习目标");
    expect(html).toContain("还没有学习计划");
    expect(html).toContain("暂无待确认的权威候选");
    expect(html).toContain("已刷新");
    expect(html).toContain("出错");
    const container = renderToStaticMarkup(<ExamPrepView dir="/lib" />);
    expect(container).toContain("新建学习目标");
  });

  it("有目标时渲染计划、就绪度与候选", () => {
    const html = renderToStaticMarkup(
      <ExamPrepPanel
        {...baseProps}
        goals={[goal]}
        selectedGoalId="g1"
        nodes={[{ id: "n1", goalId: "g1", parentId: null, subject: "会计", title: "总论", weight: 3, required: true, sourceRef: "", sourceKind: "user", sortOrder: 0, createdAt: 1, updatedAt: 2 }]}
        readiness={{ score: 72, requiredCount: 3, coveredCount: 2, masteredCount: 1, weakNodes: [{ nodeId: "n2", title: "长投", subject: "会计", mastery: 0.2, covered: true, mastered: false }], disclaimer: "就绪度只是估计值", hasData: true }}
        plans={[{ id: "p1", goalId: "g1", startDate: "2026-12-16", examDate: "2027-01-10", phases: [{ name: "基础", startDate: "2026-12-16", endDate: "2026-12-31" }], tasks: [], createdAt: 1, updatedAt: 2 }]}
        candidates={[{ id: "c1", gap: "长期股权投资", goalId: "g1", title: "官方考试大纲", url: "https://gov.cn/syllabus", publisher: "财政部", publishedAt: 0, authority: "official_syllabus", license: "公开", note: "", status: "pending", importedNoteId: "", createdAt: 1, updatedAt: 2 }]}
      />,
    );
    expect(html).toContain("中级会计");
    expect(html).toContain("生成学习计划");
    expect(html).toContain("大纲节点 1 个");
    expect(html).toContain("总论（权重 3）");
    expect(html).toContain("覆盖：已存 0 / 已掌握 0");
    expect(html).toContain("就绪度 72%");
    expect(html).toContain("就绪度只是估计值");
    expect(html).toContain("基础");
    expect(html).toContain("官方考试大纲");
    expect(html).toContain("官方大纲/考试机构");
    expect(html).toContain("确认导入");
    expect(html).toContain("忽略");
    expect(html).toContain("记录学习覆盖");
    const withOptions = renderToStaticMarkup(
      <ExamPrepPanel
        {...baseProps}
        goals={[goal]}
        selectedGoalId="g1"
        nodes={[{ id: "n1", goalId: "g1", parentId: null, subject: "会计", title: "总论", weight: 3, required: true, sourceRef: "", sourceKind: "user", sortOrder: 0, createdAt: 1, updatedAt: 2 }]}
        refOptions={[
          { id: "note-1", title: "笔记 · 总论笔记", kind: "note" },
          { id: "mat-1", title: "素材 · 教材", kind: "material" },
        ]}
      />,
    );
    expect(withOptions).toContain("选择来源");
    expect(withOptions).toContain("笔记 · 总论笔记");
    expect(withOptions).not.toContain("素材 · 教材");
  });

  it("动作函数校验并调用桥接", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("CreateLearningGoal")) return { ...goal, id: "g-new" };
      if (name.endsWith("GenerateStudyPlan")) return { id: "p1", tasks: [{}, {}] };
      if (name.endsWith("ConfirmAuthorityCandidate")) return { noteId: "note-3" };
      if (name.endsWith("DismissAuthorityCandidate")) return { id: "c1", status: "dismissed" };
      return "job-1";
    });
    setBridgeGeneration(9);
    setBridgeDispatcher(dispatch);
    await expect(createExamGoalFromForm({ examName: " ", examDate: "" })).rejects.toThrow("考试名称");
    await expect(createExamGoalFromForm({ examName: " 中级会计 ", examDate: "2027-01-10" }, "/lib")).resolves.toEqual({ goal: { ...goal, id: "g-new" }, message: "已创建学习目标：中级会计" });
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.CreateLearningGoal", 9, expect.objectContaining({ examName: "中级会计", examDate: Date.parse("2027-01-10") }));
    await expect(createExamGoalFromForm({ examName: "中级", examDate: "bad-date" }, "/lib")).resolves.toMatchObject({ message: "已创建学习目标：中级会计" });
    await expect(generateExamPlanFor("", "/lib")).rejects.toThrow("先选择学习目标");
    await expect(generateExamPlanFor("g1", "/lib")).resolves.toBe("学习计划已生成：2 项任务");
    await expect(findAuthorityCandidatesFor({ gap: "", goalId: "g1", goalName: "中级会计" }, "/lib")).rejects.toThrow("学习缺口");
    await expect(findAuthorityCandidatesFor({ gap: " 长投 ", goalId: "g1", goalName: "中级会计" }, "/lib")).resolves.toContain("权威候选检索任务");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.TriggerAuthorityCandidates", 9, { gap: "长投", goalId: "g1", goalName: "中级会计" }, "");
    await expect(confirmAuthorityCandidateWithNotice("c1", "/lib")).resolves.toBe("已导入笔记：note-3");
    await expect(dismissAuthorityCandidateWithNotice("c1", "/lib")).resolves.toBe("已忽略候选");
    await expect(addSyllabusNodeAction({ goalId: "", title: "x" })).rejects.toThrow("先选择学习目标");
    await expect(addSyllabusNodeAction({ goalId: "g1", title: " " })).rejects.toThrow("标题不能为空");
    const dispatchNode = vi.fn(async () => ({ id: "n-new", title: "长期股权投资" }));
    setBridgeDispatcher(dispatchNode);
    await expect(addSyllabusNodeAction({ goalId: "g1", title: " 长期股权投资 ", subject: " 会计 ", weight: 5.6 }, "/lib")).resolves.toBe("已添加大纲节点：长期股权投资");
    expect(dispatchNode).toHaveBeenCalledWith("main.PreviewService.SaveSyllabusNode", 9, expect.objectContaining({ goalId: "g1", title: "长期股权投资", subject: "会计", weight: 6 }));
    await expect(setLearningCoverageAction("", "note", "n1", "learned")).rejects.toThrow("大纲节点");
    await expect(setLearningCoverageAction("node-1", "note", " ", "learned")).rejects.toThrow("覆盖来源标识");
    const dispatchCoverage = vi.fn(async () => null);
    setBridgeDispatcher(dispatchCoverage);
    await expect(setLearningCoverageAction("node-1", "note", " note-9 ", "mastered", "/lib")).resolves.toBe("已记录学习覆盖：note note-9 → mastered");
    expect(dispatchCoverage).toHaveBeenCalledWith("main.PreviewService.SetLearningCoverage", 9, "node-1", "note", "note-9", "mastered");
  });
});

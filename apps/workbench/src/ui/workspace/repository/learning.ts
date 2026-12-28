import { confirmAuthorityCandidate, createLearningGoal, createMockExam, dbListMaterials, dbLoadCards, dismissAuthorityCandidate, generateStudyPlan, getMockExam, learningGoalCoverage, learningReadiness, listAuthorityCandidates, listLearningGoals, listMockAnswers, listMockExams, listQuestions, listStudyPlans, listSyllabusNodes, saveQuestion, saveQuestionAttempt, saveSyllabusNode, setLearningCoverage, submitMockExam, triggerAuthorityCandidates, triggerTutorAnswer, wrongQuestionIds } from "../../../shell/store";
import type { LearningGoal, LearningPlan, MockAnswerInput, MockExam, QuizQuestion, ReadinessReport, StoredAuthorityCandidate, SyllabusNode } from "../../../shell/store";
import { readArtifacts } from "./workspace";
import type { Artifact } from "./workspace";
import { buildMockAnswerInputs, evaluateQuestionAnswer } from "../../../domain/practice";
import { readNotes } from "./notes";

export async function loadLearningGoals(dir?: string): Promise<LearningGoal[]> {
  return listLearningGoals(false, dir);
}

export async function loadExamGoalDetails(goalId: string, dir?: string): Promise<{
  nodes: SyllabusNode[];
  readiness: ReadinessReport;
  plans: LearningPlan[];
  candidates: StoredAuthorityCandidate[];
  coverage: Record<string, Record<string, number>>;
}> {
  const [nodes, readiness, plans, candidates, coverage] = await Promise.all([
    listSyllabusNodes(goalId, dir), learningReadiness(goalId, dir), listStudyPlans(goalId, dir),
    listAuthorityCandidates({ goalId, status: "pending" }, dir), learningGoalCoverage(goalId, dir),
  ]);
  return { nodes, readiness, plans, candidates, coverage };
}

export async function addSyllabusNodeAction(input: { goalId: string; title: string; subject?: string; weight?: number }, dir?: string): Promise<string> {
  if (!input.goalId) throw new Error("请先选择学习目标");
  if (!input.title.trim()) throw new Error("大纲节点标题不能为空");
  const weight = Number.isFinite(input.weight) ? Math.max(0, Math.round(input.weight ?? 0)) : 0;
  const saved = await saveSyllabusNode({
    goalId: input.goalId, title: input.title.trim(), subject: input.subject?.trim() ?? "", weight,
    required: true, sourceKind: "user",
  }, dir);
  return `已添加大纲节点：${saved.title}`;
}

export async function loadTutorAnswers(dir?: string): Promise<Artifact[]> {
  const list = await readArtifacts(dir ?? "");
  return list.filter((item) => item.artifactType === "tutor_answer").slice(0, 5);
}

export async function createExamGoalFromForm(input: { examName: string; examDate: string }, dir?: string): Promise<{ goal: LearningGoal; message: string }> {
  if (!input.examName.trim()) throw new Error("请填写考试名称");
  const parsed = input.examDate ? Date.parse(input.examDate) : 0;
  const goal = await createLearningGoal({ examName: input.examName.trim(), examDate: Number.isNaN(parsed) ? 0 : parsed, subjects: [] }, dir);
  return { goal, message: `已创建学习目标：${goal.examName}` };
}

export async function generateExamPlanFor(goalId: string, dir?: string): Promise<string> {
  if (!goalId) throw new Error("请先选择学习目标");
  const plan = await generateStudyPlan(goalId, { fromMs: Date.now() }, dir);
  return `学习计划已生成：${plan.tasks.length} 项任务`;
}

export async function findAuthorityCandidatesFor(input: { gap: string; goalId: string; goalName: string }, dir?: string): Promise<string> {
  if (!input.gap.trim()) throw new Error("请填写学习缺口");
  await triggerAuthorityCandidates({ gap: input.gap.trim(), goalId: input.goalId, goalName: input.goalName }, "", dir);
  return "已加入权威候选检索任务，完成后点刷新查看";
}

export async function confirmAuthorityCandidateWithNotice(id: string, dir?: string): Promise<string> {
  const result = await confirmAuthorityCandidate(id, dir);
  return `已导入笔记：${result.noteId}`;
}

export async function dismissAuthorityCandidateWithNotice(id: string, dir?: string): Promise<string> {
  await dismissAuthorityCandidate(id, dir);
  return "已忽略候选";
}

export async function loadPracticeData(dir?: string): Promise<{ questions: QuizQuestion[]; wrongIds: string[]; exams: MockExam[] }> {
  const [questions, wrongIds, exams] = await Promise.all([
    listQuestions({ limit: 50 }, dir), wrongQuestionIds(50, dir), listMockExams(50, dir),
  ]);
  return { questions, wrongIds, exams };
}

export async function createQuickJudgeQuestion(stem: string, answer: boolean, dir?: string): Promise<string> {
  if (!stem.trim()) throw new Error("题干不能为空");
  const saved = await saveQuestion({
    type: "judge", stem: stem.trim(), options: [], answer: { bool: answer }, explanation: "",
    difficulty: 1, nodeIds: [], sourceKind: "user", sourceRef: "", verified: true,
  }, dir);
  return `已创建判断题：${saved.stem.slice(0, 30)}`;
}

export async function submitPracticeAttempt(question: QuizQuestion, rawAnswer: string, dir?: string): Promise<string> {
  const evaluated = evaluateQuestionAnswer(question, rawAnswer);
  await saveQuestionAttempt({
    questionId: question.id, mode: "drill", startedAt: Date.now(), durationMs: 0,
    responseJson: evaluated.responseJson, correct: evaluated.correct,
  }, dir);
  return evaluated.correct ? "回答正确" : "回答错误，已记录到错题本";
}

export async function createMockExamFromQuestions(title: string, questionIds: string[], limitMs: number, dir?: string): Promise<string> {
  if (questionIds.length === 0) throw new Error("请先创建至少一道题目");
  const exam = await createMockExam({ title: title.trim() || "快速模考", questionIds, limitMs: limitMs > 0 ? limitMs : 0 }, dir);
  return `已创建模考：${exam.title}（${exam.questionIds.length} 题）`;
}

export async function askTutorAction(input: { question: string; mode?: string }, dir?: string): Promise<string> {
  if (!input.question.trim()) throw new Error("导师问题不能为空");
  await triggerTutorAnswer({ question: input.question.trim(), mode: input.mode?.trim() || "ask" }, "", dir);
  return "AI 导师问题已加入后台队列";
}

export async function loadMockExamDetailAction(examId: string, dir?: string): Promise<MockExam | null> {
  const exam = await getMockExam(examId, dir);
  if (exam) await listMockAnswers(examId, dir);
  return exam;
}

export async function submitMockExamAnswersAction(
  exam: MockExam, questions: QuizQuestion[], rawAnswers: Record<string, string>, selfScores: Record<string, string> = {}, dir?: string,
): Promise<string> {
  const inputs = buildMockAnswerInputs(questions, exam.questionIds, rawAnswers, selfScores) as MockAnswerInput[];
  const answers = await submitMockExam(exam.id, inputs, dir);
  const score = answers.reduce((sum, answer) => sum + (answer.score ?? 0), 0);
  return `模考已提交：得分 ${score} / ${exam.maxScore || answers.length}`;
}

export async function setLearningCoverageAction(nodeId: string, refKind: string, refId: string, state: string, dir?: string): Promise<string> {
  if (!nodeId) throw new Error("请先选择大纲节点");
  if (!refId.trim()) throw new Error("覆盖来源标识不能为空");
  await setLearningCoverage(nodeId, refKind, refId.trim(), state, dir);
  return `已记录学习覆盖：${refKind} ${refId.trim()} → ${state}`;
}

export interface CoverageRefOption {
  id: string;
  title: string;
  kind: "note" | "material" | "card";
}

export async function loadCoverageRefs(dir?: string): Promise<CoverageRefOption[]> {
  const target = dir ?? "";
  const [notesState, materials, cards] = await Promise.all([
    readNotes(target), dbListMaterials(false, dir, 10000), dbLoadCards(dir, 200),
  ]);
  const options: CoverageRefOption[] = [];
  for (const note of notesState.notes) {
    if (!note.isDeleted) options.push({ id: note.id, title: `笔记 · ${note.title || "未命名"}`, kind: "note" });
  }
  for (const material of materials) {
    options.push({ id: material.id, title: `素材 · ${material.title || "未命名"}`, kind: "material" });
  }
  for (const card of cards) {
    options.push({ id: card.id, title: `卡片 · ${card.headline || "未命名"}`, kind: "card" });
  }
  return options;
}

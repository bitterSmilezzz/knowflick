import type { QuizQuestion } from "./learning";

export interface EvaluatedAnswer {
  correct: boolean;
  responseJson: string;
  normalized: string;
}

export function parseOptionKeys(raw: string): string[] {
  const seen = new Set<string>();
  const keys: string[] = [];
  for (const part of raw.split(/[,，\s]+/)) {
    const key = part.trim().toUpperCase();
    if (!key || seen.has(key)) continue;
    seen.add(key);
    keys.push(key);
  }
  return keys;
}

export function parseJudgeAnswer(raw: string): boolean | null {
  const value = raw.trim().toLowerCase();
  if (["true", "1", "对", "正确", "yes", "是"].includes(value)) return true;
  if (["false", "0", "错", "错误", "no", "否"].includes(value)) return false;
  return null;
}

/** 按题型自动判分并生成作答事件 JSON（主观题不自动判分，返回 correct=false 供人工自评）。 */
export function evaluateQuestionAnswer(question: Pick<QuizQuestion, "type" | "answer">, raw: string): EvaluatedAnswer {
  if (question.type === "single" || question.type === "multi") {
    const keys = question.type === "single" ? parseOptionKeys(raw).slice(0, 1) : parseOptionKeys(raw).sort();
    const expected = [...(question.answer.keys ?? [])].map((key) => key.trim().toUpperCase()).sort();
    const correct = keys.length > 0 && keys.length === expected.length && keys.every((key, index) => key === expected[index]);
    return { correct, responseJson: JSON.stringify({ keys }), normalized: keys.join(",") };
  }
  if (question.type === "judge") {
    const value = parseJudgeAnswer(raw);
    return { correct: value !== null && value === question.answer.bool, responseJson: JSON.stringify({ bool: value }), normalized: value === null ? "" : String(value) };
  }
  return { correct: false, responseJson: JSON.stringify({ reference: raw.trim() }), normalized: raw.trim() };
}

export function mockExamSummary(exam: { title: string; status: string; score: number; maxScore: number; questionIds: string[] }): string {
  const status = exam.status === "submitted" ? "已提交" : "进行中";
  const score = exam.status === "submitted" ? ` · 得分 ${exam.score}/${exam.maxScore}` : "";
  return `${exam.title || "未命名模考"} · ${exam.questionIds.length} 题 · ${status}${score}`;
}

export function judgeLabel(value: boolean): string {
  return value ? "正确" : "错误";
}

export interface MockAnswerItemInput {
  questionId: string;
  responseJson: string;
  selfScore?: number;
}

/** 按考试题目顺序把逐题输入转为提交契约：客观题按判分结果生成 responseJson，主观题附带 0..1 自评。 */
export function buildMockAnswerInputs(
  questions: Array<Pick<QuizQuestion, "id" | "type" | "answer">>,
  questionIds: string[],
  rawAnswers: Record<string, string>,
  selfScores: Record<string, string> = {},
): MockAnswerItemInput[] {
  return questionIds.map((questionId) => {
    const question = questions.find((item) => item.id === questionId);
    const raw = rawAnswers[questionId] ?? "";
    if (!question) return { questionId, responseJson: "{}" };
    const evaluated = evaluateQuestionAnswer(question, raw);
    if (question.type === "case") {
      const parsed = Number.parseFloat(selfScores[questionId] ?? "");
      const selfScore = Number.isFinite(parsed) ? Math.max(0, Math.min(1, parsed)) : undefined;
      return { questionId, responseJson: evaluated.responseJson, selfScore };
    }
    return { questionId, responseJson: evaluated.responseJson };
  });
}

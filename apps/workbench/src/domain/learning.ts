export interface LearningGoal {
  id: string;
  examName: string;
  examDate: number;
  target: string;
  subjects: string[];
  syllabusSource: string;
  syllabusVersion: string;
  archivedAt: number | null;
  createdAt: number;
  updatedAt: number;
}

export interface LearningGoalInput {
  id?: string;
  examName: string;
  examDate: number;
  target?: string;
  subjects?: string[];
  syllabusSource?: string;
  syllabusVersion?: string;
}

export interface SyllabusNode {
  id: string;
  goalId: string;
  parentId: string | null;
  subject: string;
  title: string;
  weight: number;
  required: boolean;
  sourceRef: string;
  sourceKind: string;
  sortOrder: number;
  createdAt: number;
  updatedAt: number;
}

export interface SyllabusNodeInput {
  id?: string;
  goalId: string;
  parentId?: string;
  subject?: string;
  title: string;
  weight?: number;
  required?: boolean;
  sourceRef?: string;
  sourceKind?: string;
  sortOrder?: number;
}

export interface LearningCoverage {
  nodeId: string;
  refKind: string;
  refId: string;
  state: string;
  updatedAt: number;
}

export interface LearningPlanPhase {
  name: string;
  startDate: string;
  endDate: string;
}

export interface LearningPlanTask {
  id: string;
  planId: string;
  day: string;
  phase: string;
  kind: string;
  title: string;
  nodeIds: string[];
  status: string;
  sortOrder: number;
  createdAt: number;
  updatedAt: number;
}

export interface LearningPlan {
  id: string;
  goalId: string;
  startDate: string;
  examDate: string;
  phases: LearningPlanPhase[];
  tasks: LearningPlanTask[];
  createdAt: number;
  updatedAt: number;
}

export interface LearningAdjustment {
  id: string;
  planId: string;
  reason: string;
  detailJson: string;
  createdAt: number;
}

export interface QuestionOption {
  key: string;
  text: string;
}

export interface QuestionAnswer {
  keys?: string[];
  bool?: boolean;
  reference?: string;
}

export interface QuizQuestion {
  id: string;
  type: string;
  stem: string;
  options: QuestionOption[];
  answer: QuestionAnswer;
  explanation: string;
  difficulty: number;
  nodeIds: string[];
  sourceKind: string;
  sourceRef: string;
  verified: boolean;
  createdAt: number;
  updatedAt: number;
}

export interface QuestionInput {
  id?: string;
  type: string;
  stem: string;
  options?: QuestionOption[];
  answer: QuestionAnswer;
  explanation?: string;
  difficulty?: number;
  nodeIds?: string[];
  sourceKind?: string;
  sourceRef?: string;
  verified?: boolean;
}

export interface QuestionAttempt {
  id: string;
  questionId: string;
  mode: string;
  startedAt: number;
  durationMs: number;
  responseJson: string;
  correct: boolean;
  createdAt: number;
}

export interface QuestionAttemptInput {
  id?: string;
  questionId: string;
  mode?: string;
  startedAt?: number;
  durationMs?: number;
  responseJson?: string;
  correct: boolean;
}

export interface QuestionFilter {
  type?: string;
  sourceKind?: string;
  verified?: boolean | null;
  limit?: number;
}

export interface MockExam {
  id: string;
  title: string;
  questionIds: string[];
  limitMs: number;
  status: "in_progress" | "submitted" | string;
  score: number;
  maxScore: number;
  startedAt: number;
  submittedAt: number | null;
  createdAt: number;
  updatedAt: number;
}

export interface MockExamInput {
  id?: string;
  title?: string;
  questionIds: string[];
  limitMs?: number;
  startedAt?: number;
}

export interface MockAnswer {
  examId: string;
  questionId: string;
  responseJson: string;
  correct: boolean;
  score: number;
  answeredAt: number;
}

export interface MockAnswerInput {
  questionId: string;
  responseJson?: string;
  selfScore?: number;
}


export interface TutorSource {
  title: string;
  excerpt: string;
}

export interface TutorInput {
  mode: "ask" | "explain" | "wrong_answer" | string;
  goalName?: string;
  nodeTitle?: string;
  question: string;
  reference?: string;
  userAnswer?: string;
  sources?: TutorSource[];
}

export interface NodeProgress {
  nodeId: string;
  title: string;
  subject: string;
  mastery: number;
  covered: boolean;
  mastered: boolean;
}

export interface ReadinessReport {
  score: number;
  requiredCount: number;
  coveredCount: number;
  masteredCount: number;
  weakNodes: NodeProgress[];
  disclaimer: string;
  hasData: boolean;
}

export interface PlanProgress {
  totalTasks: number;
  done: number;
  skipped: number;
  pending: number;
  donePercent: number;
  totalDays: number;
  doneDays: number;
}

export type Authority =
  | "official_syllabus"
  | "official_textbook"
  | "authority_publisher"
  | "university_public"
  | "community"
  | "ai_generated"
  | "unknown";

export interface AuthorityCandidate {
  title: string;
  url: string;
  publisher: string;
  publishedAt?: number;
  authority: Authority;
  license?: string;
  note?: string;
}

export interface StoredAuthorityCandidate extends Required<AuthorityCandidate> {
  id: string;
  gap: string;
  goalId: string;
  status: "pending" | "confirmed" | "dismissed" | string;
  importedNoteId: string;
  createdAt: number;
  updatedAt: number;
}

export interface CandidateSearchInput {
  gap: string;
  goalId?: string;
  goalName?: string;
  syllabusSource?: string;
  allowedDomains?: string[];
}

export interface CandidateFilter {
  goalId?: string;
  status?: string;
  limit?: number;
}

export const AUTHORITY_LABELS: Record<Authority, string> = {
  official_syllabus: "官方大纲/考试机构",
  official_textbook: "官方教材",
  authority_publisher: "权威出版/机构",
  university_public: "高校公开课",
  community: "学习社区",
  ai_generated: "AI 生成",
  unknown: "未知来源",
};

export function authorityLabel(authority: string): string {
  return AUTHORITY_LABELS[authority as Authority] ?? "未知来源";
}

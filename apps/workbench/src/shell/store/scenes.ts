import type {
  LearningAdjustment, LearningCoverage, LearningGoal, LearningGoalInput, LearningPlan, PlanProgress, ReadinessReport,
  MockAnswer, MockAnswerInput, MockExam, MockExamInput, TutorInput,
  QuestionAttempt, QuestionAttemptInput, QuestionFilter, QuizQuestion, QuestionInput, SyllabusNode, SyllabusNodeInput,
  CandidateFilter, CandidateSearchInput, StoredAuthorityCandidate,
} from "../../domain/learning";
import type { FeedItem, FeedItemCounts, FeedItemFilter, FeedItemState, FeedSource, FeedSourceInput } from "../../domain/feeds";
import { invoke } from "../bridge/invoke";
import { CaptureFragmentResult } from "./notes";

export function triggerFeedPoll(sourceId: string, dir?: string): Promise<string> {
  return invoke("trigger_feed_poll", { dir: dir ?? null, sourceId });
}

export function triggerFeedDigest(period: "daily" | "weekly" = "daily", sourceIds: string[] = [], model = "", dir?: string): Promise<string> {
  return invoke("trigger_feed_digest", { dir: dir ?? null, period, sourceIds, model });
}

// ---------- 学习域与题库（WP-08） ----------
export type {
  LearningAdjustment, LearningCoverage, LearningGoal, LearningGoalInput, LearningPlan, LearningPlanTask, PlanProgress, ReadinessReport,
  MockAnswer, MockAnswerInput, MockExam, MockExamInput, TutorInput, TutorSource,
  QuestionAttempt, QuestionAttemptInput, QuestionFilter, QuizQuestion, QuestionInput, SyllabusNode, SyllabusNodeInput,
  Authority, AuthorityCandidate, StoredAuthorityCandidate, CandidateSearchInput, CandidateFilter,
} from "../../domain/learning";

export function listLearningGoals(includeArchived = false, dir?: string): Promise<LearningGoal[]> {
  return invoke("learning_goals", { dir: dir ?? null, includeArchived });
}

export function createLearningGoal(input: LearningGoalInput, dir?: string): Promise<LearningGoal> {
  return invoke("learning_goal_create", { dir: dir ?? null, input });
}

export function archiveLearningGoal(id: string, dir?: string): Promise<boolean> {
  return invoke("learning_goal_archive", { dir: dir ?? null, id });
}

export function listSyllabusNodes(goalId: string, dir?: string): Promise<SyllabusNode[]> {
  return invoke("syllabus_nodes", { dir: dir ?? null, goalId });
}

export function saveSyllabusNode(input: SyllabusNodeInput, dir?: string): Promise<SyllabusNode> {
  return invoke("syllabus_node_save", { dir: dir ?? null, input });
}

export function setLearningCoverage(nodeId: string, refKind: string, refId: string, state: string, dir?: string): Promise<void> {
  return invoke("learning_coverage_set", { dir: dir ?? null, nodeId, refKind, refId, state });
}

export function learningCoverage(nodeId: string, dir?: string): Promise<LearningCoverage[]> {
  return invoke("learning_coverage", { dir: dir ?? null, nodeId });
}

export function learningGoalCoverage(goalId: string, dir?: string): Promise<Record<string, Record<string, number>>> {
  return invoke("learning_goal_coverage", { dir: dir ?? null, goalId });
}

export function generateStudyPlan(
  goalId: string,
  options: { fromMs?: number; learnPerDay?: number; practicePerDay?: number; reviewPerDay?: number } = {},
  dir?: string,
): Promise<LearningPlan> {
  return invoke("study_plan_generate", {
    dir: dir ?? null,
    goalId,
    fromMs: options.fromMs ?? 0,
    learnPerDay: options.learnPerDay ?? 0,
    practicePerDay: options.practicePerDay ?? 0,
    reviewPerDay: options.reviewPerDay ?? 0,
  });
}

export function getStudyPlan(planId: string, dir?: string): Promise<LearningPlan | null> {
  return invoke("study_plan_get", { dir: dir ?? null, planId });
}

export function listStudyPlans(goalId: string, dir?: string): Promise<LearningPlan[]> {
  return invoke("study_plan_list", { dir: dir ?? null, goalId });
}

export function setStudyTaskStatus(taskId: string, status: string, dir?: string): Promise<boolean> {
  return invoke("study_task_status", { dir: dir ?? null, taskId, status });
}

export function recordStudyAdjustment(planId: string, reason: string, detailJson = "{}", dir?: string): Promise<void> {
  return invoke("study_adjustment_record", { dir: dir ?? null, planId, reason, detailJson });
}

export function listStudyAdjustments(planId: string, dir?: string): Promise<LearningAdjustment[]> {
  return invoke("study_adjustment_list", { dir: dir ?? null, planId });
}

export function listQuestions(filter: QuestionFilter = {}, dir?: string): Promise<QuizQuestion[]> {
  return invoke("question_list", { dir: dir ?? null, filter });
}

export function getQuestion(id: string, dir?: string): Promise<QuizQuestion | null> {
  return invoke("question_get", { dir: dir ?? null, id });
}

export function saveQuestion(input: QuestionInput, dir?: string): Promise<QuizQuestion> {
  return invoke("question_save", { dir: dir ?? null, input });
}

export function saveQuestionAttempt(input: QuestionAttemptInput, dir?: string): Promise<QuestionAttempt> {
  return invoke("question_attempt_save", { dir: dir ?? null, input });
}

export function listQuestionAttempts(questionId: string, limit = 50, dir?: string): Promise<QuestionAttempt[]> {
  return invoke("question_attempts", { dir: dir ?? null, questionId, limit });
}

export function wrongQuestionIds(limit = 100, dir?: string): Promise<string[]> {
  return invoke("wrong_question_ids", { dir: dir ?? null, limit });
}

// ---------- 信息流（WP-06） ----------
export type {
  FeedItem, FeedItemCounts, FeedItemFilter, FeedItemState, FeedSource, FeedSourceInput,
} from "../../domain/feeds";

export function listFeedSources(includeDisabled = false, dir?: string): Promise<FeedSource[]> {
  return invoke("feed_sources", { dir: dir ?? null, includeDisabled });
}

export function saveFeedSource(input: FeedSourceInput, dir?: string): Promise<FeedSource> {
  return invoke("feed_source_save", { dir: dir ?? null, input });
}

export function listFeedItems(filter: FeedItemFilter = {}, dir?: string): Promise<FeedItem[]> {
  return invoke("feed_items", { dir: dir ?? null, filter });
}

export function setFeedItemState(itemId: string, state: FeedItemState, dir?: string): Promise<boolean> {
  return invoke("feed_item_state", { dir: dir ?? null, itemId, state });
}

export function feedItemCounts(sourceId = "", dir?: string): Promise<FeedItemCounts> {
  return invoke("feed_item_counts", { dir: dir ?? null, sourceId });
}

export function promoteFeedItem(itemId: string, dir?: string): Promise<CaptureFragmentResult> {
  return invoke("feed_item_promote", { dir: dir ?? null, itemId });
}

export function createMockExam(input: MockExamInput, dir?: string): Promise<MockExam> {
  return invoke("mock_exam_create", { dir: dir ?? null, input });
}

export function getMockExam(examId: string, dir?: string): Promise<MockExam | null> {
  return invoke("mock_exam_get", { dir: dir ?? null, examId });
}

export function listMockExams(limit = 50, dir?: string): Promise<MockExam[]> {
  return invoke("mock_exam_list", { dir: dir ?? null, limit });
}

export function submitMockExam(examId: string, answers: MockAnswerInput[], dir?: string): Promise<MockAnswer[]> {
  return invoke("mock_exam_submit", { dir: dir ?? null, examId, answers });
}

export function listMockAnswers(examId: string, dir?: string): Promise<MockAnswer[]> {
  return invoke("mock_exam_answers", { dir: dir ?? null, examId });
}

export function triggerTutorAnswer(input: TutorInput, model = "", dir?: string): Promise<string> {
  return invoke("trigger_tutor_answer", { dir: dir ?? null, input, model });
}

export function learningReadiness(goalId: string, dir?: string): Promise<ReadinessReport> {
  return invoke("learning_readiness", { dir: dir ?? null, goalId });
}

export function studyPlanProgress(planId: string, dir?: string): Promise<PlanProgress> {
  return invoke("study_plan_progress", { dir: dir ?? null, planId });
}

export function writeFeedCredential(name: string, value: string, dir?: string): Promise<void> {
  return invoke("feed_credential_write", { dir: dir ?? null, name, value });
}

export function triggerAuthorityCandidates(input: CandidateSearchInput, model = "", dir?: string): Promise<string> {
  return invoke("authority_candidates_trigger", { dir: dir ?? null, input, model });
}

export function listAuthorityCandidates(filter: CandidateFilter = {}, dir?: string): Promise<StoredAuthorityCandidate[]> {
  return invoke("authority_candidates_list", { dir: dir ?? null, filter });
}

export function confirmAuthorityCandidate(id: string, dir?: string): Promise<CaptureFragmentResult> {
  return invoke("authority_candidate_confirm", { dir: dir ?? null, id });
}

export function dismissAuthorityCandidate(id: string, dir?: string): Promise<StoredAuthorityCandidate> {
  return invoke("authority_candidate_dismiss", { dir: dir ?? null, id });
}

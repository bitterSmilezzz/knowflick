import { useCallback, useEffect, useState } from "react";
import type { LearningGoal, LearningPlan, ReadinessReport, StoredAuthorityCandidate, SyllabusNode } from "../../domain/learning";
import { authorityLabel } from "../../domain/learning";
import { candidateStatusLabel, readinessSummary } from "../../domain/scenes";
import {
  confirmAuthorityCandidateWithNotice,
  createExamGoalFromForm,
  dismissAuthorityCandidateWithNotice,
  findAuthorityCandidatesFor,
  generateExamPlanFor,
  loadExamGoalDetails,
  loadLearningGoals,
} from "./repository";

export {
  confirmAuthorityCandidateWithNotice, createExamGoalFromForm, dismissAuthorityCandidateWithNotice,
  findAuthorityCandidatesFor, generateExamPlanFor,
} from "./repository";

export interface ExamPrepPanelProps {
  goals: LearningGoal[];
  selectedGoalId: string;
  nodes: SyllabusNode[];
  readiness: ReadinessReport | null;
  plans: LearningPlan[];
  candidates: StoredAuthorityCandidate[];
  examName: string;
  examDate: string;
  gap: string;
  busy: boolean;
  error: string;
  notice: string;
  onSelectGoal: (id: string) => void;
  onExamNameChange: (value: string) => void;
  onExamDateChange: (value: string) => void;
  onGapChange: (value: string) => void;
  onCreateGoal: () => void;
  onGeneratePlan: () => void;
  onFindCandidates: () => void;
  onRefresh: () => void;
  onConfirmCandidate: (id: string) => void;
  onDismissCandidate: (id: string) => void;
}

export function ExamPrepPanel(props: ExamPrepPanelProps) {
  const { goals, selectedGoalId, nodes, readiness, plans, candidates, busy, error, notice } = props;
  return (
    <section className="ws-panel" aria-label="备考计划">
      <h2>备考计划</h2>
      <p>截至考试日倒排学习计划、估算就绪度，并为学习缺口查找可追溯的权威候选资料（确认后导入笔记）。</p>
      {notice ? <div role="status">{notice}</div> : null}
      {error ? <div role="alert">{error}</div> : null}
      <div className="ws-row">
        <input aria-label="考试名称" placeholder="考试名称（如 中级会计）" value={props.examName} onChange={(e) => props.onExamNameChange(e.target.value)} />
        <input aria-label="考试日期" type="date" value={props.examDate} onChange={(e) => props.onExamDateChange(e.target.value)} />
        <button onClick={props.onCreateGoal} disabled={busy}>新建学习目标</button>
        <button onClick={props.onRefresh} disabled={busy}>刷新</button>
      </div>
      {goals.length === 0 ? <p>还没有学习目标：先新建一个考试目标。</p> : (
        <div className="ws-row">
          <label>
            当前学习目标
            <select aria-label="当前学习目标" value={selectedGoalId} onChange={(e) => props.onSelectGoal(e.target.value)}>
              {goals.map((goal) => (
                <option key={goal.id} value={goal.id}>{goal.examName}{goal.examDate > 0 ? `（${new Date(goal.examDate).toLocaleDateString()}）` : ""}</option>
              ))}
            </select>
          </label>
          <button onClick={props.onGeneratePlan} disabled={busy || !selectedGoalId}>生成学习计划</button>
        </div>
      )}
      <p>大纲节点 {nodes.length} 个 · {readiness ? readinessSummary(readiness) : "尚未估算就绪度"}</p>
      {readiness && readiness.hasData && readiness.disclaimer ? <p>{readiness.disclaimer}</p> : null}
      {plans.length > 0 ? (
        <ul aria-label="学习计划列表">
          {plans.map((plan) => (
            <li key={plan.id}>{plan.startDate} → {plan.examDate} · {plan.phases.map((p) => p.name).join(" / ")} · {plan.tasks.length} 项任务</li>
          ))}
        </ul>
      ) : <p>还没有学习计划。</p>}
      <div className="ws-row">
        <input aria-label="学习缺口" placeholder="学习缺口（如 长期股权投资）" value={props.gap} onChange={(e) => props.onGapChange(e.target.value)} />
        <button onClick={props.onFindCandidates} disabled={busy || !selectedGoalId}>查找权威候选</button>
      </div>
      {candidates.length === 0 ? <p>暂无待确认的权威候选。</p> : (
        <ul aria-label="权威候选列表">
          {candidates.map((item) => (
            <li key={item.id}>
              <strong>{item.title}</strong>
              <span> · {authorityLabel(item.authority)} · {item.publisher || "未知机构"} · {candidateStatusLabel(item.status)}</span>
              <a href={item.url} target="_blank" rel="noreferrer">{item.url}</a>
              {item.status === "pending" ? (
                <>
                  <button onClick={() => props.onConfirmCandidate(item.id)} disabled={busy}>确认导入</button>
                  <button onClick={() => props.onDismissCandidate(item.id)} disabled={busy}>忽略</button>
                </>
              ) : null}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export function ExamPrepView({ dir, onNotice, onError }: { dir?: string; onNotice?: (message: string) => void; onError?: (message: string) => void }) {
  const [goals, setGoals] = useState<LearningGoal[]>([]);
  const [selectedGoalId, setSelectedGoalId] = useState("");
  const [nodes, setNodes] = useState<SyllabusNode[]>([]);
  const [readiness, setReadiness] = useState<ReadinessReport | null>(null);
  const [plans, setPlans] = useState<LearningPlan[]>([]);
  const [candidates, setCandidates] = useState<StoredAuthorityCandidate[]>([]);
  const [examName, setExamName] = useState("");
  const [examDate, setExamDate] = useState("");
  const [gap, setGap] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const reportNotice = (message: string) => { setNotice(message); onNotice?.(message); };
  const reportError = useCallback((err: unknown) => {
    const message = err instanceof Error ? err.message : String(err);
    setError(message);
    onError?.(message);
  }, [onError]);
  const refreshGoals = useCallback(async () => {
    try {
      const list = await loadLearningGoals(dir);
      setGoals(list);
      setSelectedGoalId((current) => current || list[0]?.id || "");
      setError("");
    } catch (err) { reportError(err); }
  }, [dir, reportError]);
  const refreshGoal = useCallback(async (goalId: string) => {
    if (!goalId) { setNodes([]); setReadiness(null); setPlans([]); setCandidates([]); return; }
    try {
      const loaded = await loadExamGoalDetails(goalId, dir);
      setNodes(loaded.nodes); setReadiness(loaded.readiness); setPlans(loaded.plans); setCandidates(loaded.candidates);
    } catch (err) { reportError(err); }
  }, [dir, reportError]);
  useEffect(() => { void refreshGoals(); }, [refreshGoals]);
  useEffect(() => { void refreshGoal(selectedGoalId); }, [selectedGoalId, refreshGoal]);
  const run = async (action: () => Promise<string>) => {
    setBusy(true);
    try { reportNotice(await action()); await refreshGoals(); if (selectedGoalId) await refreshGoal(selectedGoalId); } catch (err) { reportError(err); } finally { setBusy(false); }
  };
  const createGoal = () => void run(async () => {
    const result = await createExamGoalFromForm({ examName, examDate }, dir);
    setSelectedGoalId(result.goal.id); setExamName(""); setExamDate("");
    return result.message;
  });
  const generatePlan = () => void run(() => generateExamPlanFor(selectedGoalId, dir));
  const findCandidates = () => void run(() => findAuthorityCandidatesFor({
    gap, goalId: selectedGoalId, goalName: goals.find((item) => item.id === selectedGoalId)?.examName ?? "",
  }, dir));
  const confirm = (id: string) => void run(() => confirmAuthorityCandidateWithNotice(id, dir));
  const dismiss = (id: string) => void run(() => dismissAuthorityCandidateWithNotice(id, dir));
  return (
    <ExamPrepPanel
      goals={goals} selectedGoalId={selectedGoalId} nodes={nodes} readiness={readiness} plans={plans} candidates={candidates}
      examName={examName} examDate={examDate} gap={gap} busy={busy} error={error} notice={notice}
      onSelectGoal={setSelectedGoalId} onExamNameChange={setExamName} onExamDateChange={setExamDate} onGapChange={setGap}
      onCreateGoal={createGoal} onGeneratePlan={generatePlan} onFindCandidates={findCandidates}
      onRefresh={() => { void refreshGoals(); if (selectedGoalId) void refreshGoal(selectedGoalId); }}
      onConfirmCandidate={confirm} onDismissCandidate={dismiss}
    />
  );
}

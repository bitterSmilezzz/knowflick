import { useCallback, useEffect, useState } from "react";
import { inShell } from "../../shell/platform";
import type { LearningGoal, LearningPlan, ReadinessReport, StoredAuthorityCandidate, SyllabusNode } from "../../domain/learning";
import { authorityLabel } from "../../domain/learning";
import { candidateStatusLabel, readinessSummary } from "../../domain/scenes";
import type { CoverageRefOption } from "./repository";
import {
  addSyllabusNodeAction,
  confirmAuthorityCandidateWithNotice,
  createExamGoalFromForm,
  dismissAuthorityCandidateWithNotice,
  findAuthorityCandidatesFor,
  generateExamPlanFor,
  loadCoverageRefs,
  loadExamGoalDetails,
  loadLearningGoals,
  setLearningCoverageAction,
} from "./repository";

export {
  addSyllabusNodeAction, confirmAuthorityCandidateWithNotice, createExamGoalFromForm, dismissAuthorityCandidateWithNotice,
  findAuthorityCandidatesFor, generateExamPlanFor, setLearningCoverageAction,
} from "./repository";

export interface ExamPrepPanelProps {
  goals: LearningGoal[];
  selectedGoalId: string;
  nodes: SyllabusNode[];
  readiness: ReadinessReport | null;
  plans: LearningPlan[];
  candidates: StoredAuthorityCandidate[];
  coverage: Record<string, Record<string, number>>;
  nodeTitle: string;
  nodeSubject: string;
  nodeWeight: string;
  coverageNodeId: string;
  coverageRefKind: string;
  coverageRefId: string;
  coverageState: string;
  refOptions: CoverageRefOption[];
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
  onNodeTitleChange: (value: string) => void;
  onNodeSubjectChange: (value: string) => void;
  onNodeWeightChange: (value: string) => void;
  onAddNode: () => void;
  onCoverageNodeChange: (value: string) => void;
  onCoverageRefKindChange: (value: string) => void;
  onCoverageRefIdChange: (value: string) => void;
  onCoverageStateChange: (value: string) => void;
  onSaveCoverage: () => void;
}

export function ExamPrepPanel(props: ExamPrepPanelProps) {
  const { goals, selectedGoalId, nodes, readiness, plans, candidates, busy, error, notice } = props;
  return (
    <div className="ws-flow" aria-label="备考计划">
      <div className="ws-flow-head">
        <h2>备考计划</h2>
        <p className="ws-hint">截至考试日倒排学习计划、估算就绪度，并为学习缺口查找可追溯的权威候选资料（确认后导入笔记）。</p>
      </div>
      {!inShell() ? <div className="ws-desktop-banner">桌面客户端专属功能：浏览器体验模式不读取本地备考目标，请打开桌面客户端使用备考计划。</div> : null}
      {notice ? <div role="status" className="ws-flow-status">{notice}</div> : null}
      {error ? <div role="alert" className="ws-flow-alert">{error}</div> : null}

      <section className="ws-panel ws-step" aria-label="第一步：考试目标与计划">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">1</span>
          <div>
            <h3>考试目标与倒排计划</h3>
            <p className="ws-hint">先新建或选择一场考试，再生成分阶段学习计划。</p>
          </div>
          <button type="button" className="ws-bordered" onClick={props.onRefresh} disabled={busy}>刷新</button>
        </div>
        <div className="ws-fields-2">
          <label className="ws-field-label">
            <span>考试名称</span>
            <input aria-label="考试名称" placeholder="如 中级会计" value={props.examName} onChange={(e) => props.onExamNameChange(e.target.value)} />
          </label>
          <label className="ws-field-label">
            <span>考试日期</span>
            <input aria-label="考试日期" type="date" value={props.examDate} onChange={(e) => props.onExamDateChange(e.target.value)} />
          </label>
        </div>
        <div className="ws-step-actions">
          <button type="button" className="ws-primary" onClick={props.onCreateGoal} disabled={busy}>新建学习目标</button>
        </div>
        {goals.length === 0 ? <p className="ws-step-empty">还没有学习目标：先新建一个考试目标。</p> : (
          <div className="ws-fields-2">
            <label className="ws-field-label">
              <span>当前学习目标</span>
              <select aria-label="当前学习目标" value={selectedGoalId} onChange={(e) => props.onSelectGoal(e.target.value)}>
                {goals.map((goal) => (
                  <option key={goal.id} value={goal.id}>{goal.examName}{goal.examDate > 0 ? `（${new Date(goal.examDate).toLocaleDateString()}）` : ""}</option>
                ))}
              </select>
            </label>
            <div className="ws-step-actions ws-step-side">
              <button type="button" className="ws-bordered" onClick={props.onGeneratePlan} disabled={busy || !selectedGoalId}>生成学习计划</button>
            </div>
          </div>
        )}
        {plans.length > 0 ? (
          <ul className="ws-flow-list" aria-label="学习计划列表">
            {plans.map((plan) => (
              <li key={plan.id}>{plan.startDate} → {plan.examDate} · {plan.phases.map((p) => p.name).join(" / ")} · {plan.tasks.length} 项任务</li>
            ))}
          </ul>
        ) : <p className="ws-step-empty">还没有学习计划。</p>}
      </section>

      <section className="ws-panel ws-step" aria-label="第二步：大纲与学习覆盖">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">2</span>
          <div>
            <h3>大纲节点与覆盖记录</h3>
            <p className="ws-hint">大纲节点 {nodes.length} 个 · {readiness ? readinessSummary(readiness) : "尚未估算就绪度"}</p>
          </div>
        </div>
        {readiness && readiness.hasData && readiness.disclaimer ? <p className="ws-hint">{readiness.disclaimer}</p> : null}
        {nodes.length > 0 ? (
          <ul className="ws-flow-list" aria-label="大纲节点列表">
            {nodes.map((node) => {
              const state = props.coverage[node.id] ?? {};
              const mastered = state.mastered ?? 0;
              const saved = state.saved ?? 0;
              return (
                <li key={node.id}>
                  {node.subject ? `${node.subject} · ` : ""}{node.title}（权重 {node.weight}）· 覆盖：已存 {saved} / 已掌握 {mastered}
                </li>
              );
            })}
          </ul>
        ) : <p className="ws-step-empty">还没有大纲节点：先添加一个知识点。</p>}
        <div className="ws-fields-2">
          <label className="ws-field-label">
            <span>大纲节点标题</span>
            <input aria-label="大纲节点标题" placeholder="如 长期股权投资" value={props.nodeTitle} onChange={(e) => props.onNodeTitleChange(e.target.value)} />
          </label>
          <label className="ws-field-label">
            <span>学科（可选）</span>
            <input aria-label="大纲节点学科" placeholder="可选" value={props.nodeSubject} onChange={(e) => props.onNodeSubjectChange(e.target.value)} />
          </label>
        </div>
        <details className="ws-adv">
          <summary>高级：节点权重</summary>
          <div className="ws-fields-2">
            <label className="ws-field-label">
              <span>权重</span>
              <input aria-label="大纲节点权重" inputMode="numeric" placeholder="权重" value={props.nodeWeight} onChange={(e) => props.onNodeWeightChange(e.target.value)} />
            </label>
          </div>
        </details>
        <div className="ws-step-actions">
          <button type="button" className="ws-bordered" onClick={props.onAddNode} disabled={busy || !selectedGoalId}>添加大纲节点</button>
        </div>
        <details className="ws-adv">
          <summary>高级：手动关联学习覆盖来源</summary>
          <div className="ws-fields-2">
            <label className="ws-field-label">
              <span>覆盖节点</span>
              <select aria-label="覆盖节点" value={props.coverageNodeId} onChange={(e) => props.onCoverageNodeChange(e.target.value)}>
                <option value="">选择节点</option>
                {nodes.map((node) => <option key={node.id} value={node.id}>{node.title}</option>)}
              </select>
            </label>
            <label className="ws-field-label">
              <span>覆盖状态</span>
              <select aria-label="覆盖状态" value={props.coverageState} onChange={(e) => props.onCoverageStateChange(e.target.value)}>
                <option value="saved">已保存</option>
                <option value="learned">已学习</option>
                <option value="practiced">已练习</option>
                <option value="mastered">已掌握</option>
                <option value="due">待复习</option>
              </select>
            </label>
            <label className="ws-field-label">
              <span>覆盖来源类型</span>
              <select aria-label="覆盖来源类型" value={props.coverageRefKind} onChange={(e) => props.onCoverageRefKindChange(e.target.value)}>
                <option value="note">笔记</option>
                <option value="material">素材</option>
                <option value="card">卡片</option>
              </select>
            </label>
            <label className="ws-field-label">
              <span>覆盖来源</span>
              {props.refOptions.length > 0 ? (
                <select aria-label="覆盖来源" value={props.coverageRefId} onChange={(e) => props.onCoverageRefIdChange(e.target.value)}>
                  <option value="">选择来源</option>
                  {props.refOptions.filter((option) => option.kind === props.coverageRefKind).map((option) => (
                    <option key={option.id} value={option.id}>{option.title}</option>
                  ))}
                </select>
              ) : (
                <input aria-label="覆盖来源标识" placeholder="来源 ID（笔记/素材/卡片）" value={props.coverageRefId} onChange={(e) => props.onCoverageRefIdChange(e.target.value)} />
              )}
            </label>
          </div>
          <div className="ws-step-actions" style={{ marginTop: 10 }}>
            <button type="button" className="ws-primary" onClick={props.onSaveCoverage} disabled={busy || !selectedGoalId}>记录学习覆盖</button>
          </div>
        </details>
      </section>

      <section className="ws-panel ws-step" aria-label="第三步：权威候选资料">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">3</span>
          <div>
            <h3>权威候选资料</h3>
            <p className="ws-hint">按来源分级查找学习缺口资料，确认后才导入笔记。</p>
          </div>
        </div>
        <label className="ws-field-label">
          <span>学习缺口</span>
          <input aria-label="学习缺口" placeholder="如 长期股权投资" value={props.gap} onChange={(e) => props.onGapChange(e.target.value)} />
        </label>
        <div className="ws-step-actions">
          <button type="button" className="ws-primary" onClick={props.onFindCandidates} disabled={busy || !selectedGoalId}>查找权威候选</button>
        </div>
        {candidates.length === 0 ? <p className="ws-hint">暂无待确认的权威候选。</p> : (
          <ul className="ws-flow-list" aria-label="权威候选列表">
            {candidates.map((item) => (
              <li key={item.id}>
                <strong>{item.title}</strong>
                <span> · {authorityLabel(item.authority)} · {item.publisher || "未知机构"} · {candidateStatusLabel(item.status)}</span>
                <a href={item.url} target="_blank" rel="noreferrer">{item.url}</a>
                {item.status === "pending" ? (
                  <div className="ws-step-actions">
                    <button type="button" className="ws-primary" onClick={() => props.onConfirmCandidate(item.id)} disabled={busy}>确认导入</button>
                    <button type="button" className="ws-bordered" onClick={() => props.onDismissCandidate(item.id)} disabled={busy}>忽略</button>
                  </div>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

export function ExamPrepView({ dir, onNotice, onError }: { dir?: string; onNotice?: (message: string) => void; onError?: (message: string) => void }) {
  const [goals, setGoals] = useState<LearningGoal[]>([]);
  const [selectedGoalId, setSelectedGoalId] = useState("");
  const [nodes, setNodes] = useState<SyllabusNode[]>([]);
  const [readiness, setReadiness] = useState<ReadinessReport | null>(null);
  const [plans, setPlans] = useState<LearningPlan[]>([]);
  const [candidates, setCandidates] = useState<StoredAuthorityCandidate[]>([]);
  const [coverage, setCoverage] = useState<Record<string, Record<string, number>>>({});
  const [nodeTitle, setNodeTitle] = useState("");
  const [nodeSubject, setNodeSubject] = useState("");
  const [nodeWeight, setNodeWeight] = useState("3");
  const [coverageNodeId, setCoverageNodeId] = useState("");
  const [coverageRefKind, setCoverageRefKind] = useState("note");
  const [coverageRefId, setCoverageRefId] = useState("");
  const [coverageState, setCoverageState] = useState("learned");
  const [refOptions, setRefOptions] = useState<CoverageRefOption[]>([]);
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
    if (!inShell()) return;
    try {
      const list = await loadLearningGoals(dir);
      setGoals(list);
      setSelectedGoalId((current) => current || list[0]?.id || "");
      setError("");
    } catch (err) { reportError(err); }
  }, [dir, reportError]);
  const refreshGoal = useCallback(async (goalId: string) => {
    if (!inShell() || !goalId) { setNodes([]); setReadiness(null); setPlans([]); setCandidates([]); setCoverage({}); return; }
    try {
      const loaded = await loadExamGoalDetails(goalId, dir);
      setNodes(loaded.nodes); setReadiness(loaded.readiness); setPlans(loaded.plans);
      setCandidates(loaded.candidates); setCoverage(loaded.coverage);
      setCoverageNodeId((current) => loaded.nodes.some((node) => node.id === current) ? current : (loaded.nodes[0]?.id ?? ""));
    } catch (err) { reportError(err); }
  }, [dir, reportError]);
  useEffect(() => { void refreshGoals(); }, [refreshGoals]);
  useEffect(() => { void refreshGoal(selectedGoalId); }, [selectedGoalId, refreshGoal]);
  useEffect(() => {
    if (!inShell()) return;
    let active = true;
    void loadCoverageRefs(dir).then((options) => { if (active) setRefOptions(options); }).catch(() => { if (active) setRefOptions([]); });
    return () => { active = false; };
  }, [dir]);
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
  const addNode = () => void run(async () => {
    const weight = Number.parseInt(nodeWeight, 10);
    const message = await addSyllabusNodeAction({
      goalId: selectedGoalId, title: nodeTitle, subject: nodeSubject, weight: Number.isFinite(weight) ? weight : 0,
    }, dir);
    setNodeTitle(""); setNodeSubject(""); setNodeWeight("3");
    return message;
  });
  const saveCoverage = () => void run(async () => {
    const message = await setLearningCoverageAction(coverageNodeId, coverageRefKind, coverageRefId, coverageState, dir);
    setCoverageRefId("");
    return message;
  });
  const confirm = (id: string) => void run(() => confirmAuthorityCandidateWithNotice(id, dir));
  const dismiss = (id: string) => void run(() => dismissAuthorityCandidateWithNotice(id, dir));
  return (
    <ExamPrepPanel
      goals={goals} selectedGoalId={selectedGoalId} nodes={nodes} readiness={readiness} plans={plans} candidates={candidates}
      coverage={coverage} nodeTitle={nodeTitle} nodeSubject={nodeSubject} nodeWeight={nodeWeight}
      coverageNodeId={coverageNodeId} coverageRefKind={coverageRefKind} coverageRefId={coverageRefId} coverageState={coverageState}
      refOptions={refOptions}
      examName={examName} examDate={examDate} gap={gap} busy={busy} error={error} notice={notice}
      onSelectGoal={setSelectedGoalId} onExamNameChange={setExamName} onExamDateChange={setExamDate} onGapChange={setGap}
      onCreateGoal={createGoal} onGeneratePlan={generatePlan} onFindCandidates={findCandidates}
      onNodeTitleChange={setNodeTitle} onNodeSubjectChange={setNodeSubject} onNodeWeightChange={setNodeWeight} onAddNode={addNode}
      onCoverageNodeChange={setCoverageNodeId}
      onCoverageRefKindChange={(value) => { setCoverageRefKind(value); setCoverageRefId(""); }}
      onCoverageRefIdChange={setCoverageRefId} onCoverageStateChange={setCoverageState} onSaveCoverage={saveCoverage}
      onRefresh={() => { void refreshGoals(); if (selectedGoalId) void refreshGoal(selectedGoalId); }}
      onConfirmCandidate={confirm} onDismissCandidate={dismiss}
    />
  );
}

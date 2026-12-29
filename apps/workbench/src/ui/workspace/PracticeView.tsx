import { useCallback, useEffect, useState } from "react";
import { inShell } from "../../shell/platform";
import type { MockExam, QuizQuestion } from "../../domain/learning";
import type { Artifact } from "./repository";
import { mockExamSummary } from "../../domain/practice";
import {
  askTutorAction,
  createMockExamFromQuestions,
  createQuickJudgeQuestion,
  loadMockExamDetailAction,
  loadPracticeData,
  loadTutorAnswers,
  submitMockExamAnswersAction,
  submitPracticeAttempt,
} from "./repository";

export {
  askTutorAction, createMockExamFromQuestions, createQuickJudgeQuestion, loadMockExamDetailAction,
  submitMockExamAnswersAction, submitPracticeAttempt,
} from "./repository";

export interface PracticePanelProps {
  questions: QuizQuestion[];
  wrongIds: string[];
  exams: MockExam[];
  selectedQuestionId: string;
  answer: string;
  stem: string;
  judgeAnswer: boolean;
  mockTitle: string;
  tutorQuestion: string;
  tutorAnswers: Artifact[];
  activeExam: MockExam | null;
  mockAnswers: Record<string, string>;
  mockSelfScores: Record<string, string>;
  busy: boolean;
  error: string;
  notice: string;
  onSelectQuestion: (id: string) => void;
  onAnswerChange: (value: string) => void;
  onStemChange: (value: string) => void;
  onJudgeAnswerChange: (value: boolean) => void;
  onMockTitleChange: (value: string) => void;
  onTutorQuestionChange: (value: string) => void;
  onSubmitAnswer: () => void;
  onCreateQuestion: () => void;
  onCreateMock: () => void;
  onAskTutor: () => void;
  onRefresh: () => void;
  onOpenExam: (examId: string) => void;
  onCloseExam: () => void;
  onMockAnswerChange: (questionId: string, value: string) => void;
  onMockSelfScoreChange: (questionId: string, value: string) => void;
  onSubmitMock: () => void;
}

export function PracticePanel(props: PracticePanelProps) {
  const { questions, wrongIds, exams, selectedQuestionId, busy, error, notice } = props;
  const selected = questions.find((item) => item.id === selectedQuestionId) ?? questions[0];
  return (
    <div className="ws-flow" aria-label="题库练习">
      <div className="ws-flow-head">
        <h2>题库练习</h2>
        <p className="ws-hint">题目 {questions.length} 道 · 错题本 {wrongIds.length} 道 · 模考 {exams.length} 场</p>
      </div>
      {!inShell() ? <div className="ws-desktop-banner">桌面客户端专属功能：浏览器体验模式不读取本地题库，请打开桌面客户端进行练习与模考。</div> : null}
      {notice ? <div role="status" className="ws-flow-status">{notice}</div> : null}
      {error ? <div role="alert" className="ws-flow-alert">{error}</div> : null}

      <section className="ws-panel ws-step" aria-label="第一步：日常练习与出题">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">1</span>
          <div>
            <h3>日常练习与出题</h3>
            <p className="ws-hint">客观题自动判分，错题自动记入错题本。</p>
          </div>
        </div>
        <div className="ws-step-actions">
          <button type="button" className="ws-bordered" onClick={props.onRefresh} disabled={busy}>刷新</button>
        </div>
        {questions.length === 0 ? <p className="ws-hint">题库为空：先创建一道判断题。</p> : (
          <>
            <label className="ws-field-label">
              <span>选择题目</span>
              <select aria-label="选择题目" value={selected?.id ?? ""} onChange={(e) => props.onSelectQuestion(e.target.value)}>
                {questions.map((item) => <option key={item.id} value={item.id}>{item.type} · {item.stem.slice(0, 40)}</option>)}
              </select>
            </label>
            {selected ? <p className="ws-hint">当前题目：{selected.stem}（{selected.type}）</p> : null}
            <div className="ws-fields-2">
              <label className="ws-field-label">
                <span>作答</span>
                <input aria-label="作答" placeholder={selected?.type === "judge" ? "对/错" : "选项（如 A,B）"} value={props.answer} onChange={(e) => props.onAnswerChange(e.target.value)} />
              </label>
              <div className="ws-step-actions ws-step-side">
                <button type="button" className="ws-primary" onClick={props.onSubmitAnswer} disabled={busy || !selected}>提交作答</button>
              </div>
            </div>
          </>
        )}
        <details className="ws-adv" open={questions.length === 0}>
          <summary>手动出题：新建判断题</summary>
          <div className="ws-fields-2">
            <label className="ws-field-label">
              <span>判断题题干</span>
              <input aria-label="判断题题干" placeholder="输入判断题题干" value={props.stem} onChange={(e) => props.onStemChange(e.target.value)} />
            </label>
            <label className="ws-step-side">
              <input aria-label="判断题答案" type="checkbox" checked={props.judgeAnswer} onChange={(e) => props.onJudgeAnswerChange(e.target.checked)} />{" "}
              答案为正确
            </label>
          </div>
          <div className="ws-step-actions" style={{ marginTop: 10 }}>
            <button type="button" className="ws-bordered" onClick={props.onCreateQuestion} disabled={busy}>新建判断题</button>
          </div>
        </details>
      </section>

      <section className="ws-panel ws-step" aria-label="第二步：模拟考试">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">2</span>
          <div>
            <h3>模拟考试</h3>
            <p className="ws-hint">用现有题库快速组卷并提交判分，主观题支持 0–1 自评。</p>
          </div>
        </div>
        <div className="ws-fields-2">
          <label className="ws-field-label">
            <span>模考名称</span>
            <input aria-label="模考名称" placeholder="如 期中模拟" value={props.mockTitle} onChange={(e) => props.onMockTitleChange(e.target.value)} />
          </label>
          <div className="ws-step-actions ws-step-side">
            <button type="button" className="ws-primary" onClick={props.onCreateMock} disabled={busy || questions.length === 0}>用现有题目创建模考</button>
          </div>
        </div>
        {props.activeExam ? (
          <div aria-label="模考作答">
            <h4>模考作答：{props.activeExam.title}</h4>
            <ul className="ws-flow-list">
              {props.activeExam.questionIds.map((questionId, index) => {
                const question = questions.find((item) => item.id === questionId);
                return (
                  <li key={questionId}>
                    <span>{index + 1}. {question?.stem ?? questionId}（{question?.type ?? "未知"}）</span>
                    <input aria-label={`模考第 ${index + 1} 题作答`} value={props.mockAnswers[questionId] ?? ""} onChange={(e) => props.onMockAnswerChange(questionId, e.target.value)} />
                    {question?.type === "case" ? (
                      <input aria-label={`模考第 ${index + 1} 题自评`} placeholder="自评 0-1" value={props.mockSelfScores[questionId] ?? ""} onChange={(e) => props.onMockSelfScoreChange(questionId, e.target.value)} />
                    ) : null}
                  </li>
                );
              })}
            </ul>
            <div className="ws-step-actions">
              <button type="button" className="ws-primary" onClick={props.onSubmitMock} disabled={busy}>提交模考</button>
              <button type="button" className="ws-bordered" onClick={props.onCloseExam} disabled={busy}>返回模考列表</button>
            </div>
          </div>
        ) : exams.length > 0 ? (
          <ul className="ws-flow-list" aria-label="模考列表">
            {exams.map((exam) => (
              <li key={exam.id}>
                <span>{mockExamSummary(exam)}</span>
                {exam.status !== "submitted" ? <button type="button" className="ws-bordered" onClick={() => props.onOpenExam(exam.id)} disabled={busy}>进入模考</button> : null}
              </li>
            ))}
          </ul>
        ) : <p className="ws-hint">还没有模考。</p>}
      </section>

      <section className="ws-panel ws-step" aria-label="第三步：AI 导师答疑">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">3</span>
          <div>
            <h3>AI 导师答疑</h3>
            <p className="ws-hint">提问会基于已有资料在后台生成回答，并校验来源引用。</p>
          </div>
        </div>
        <label className="ws-field-label">
          <span>导师问题</span>
          <input aria-label="导师问题" placeholder="如：为什么选 B？" value={props.tutorQuestion} onChange={(e) => props.onTutorQuestionChange(e.target.value)} />
        </label>
        <div className="ws-step-actions">
          <button type="button" className="ws-primary" onClick={props.onAskTutor} disabled={busy}>问 AI 导师</button>
        </div>
        {props.tutorAnswers.length > 0 ? (
          <ul className="ws-flow-list" aria-label="导师回答列表">
            {props.tutorAnswers.map((item) => (
              <li key={item.id}><strong>{item.title}</strong>：{String(item.contentMarkdown ?? "").slice(0, 80)}</li>
            ))}
          </ul>
        ) : <p className="ws-hint">还没有导师回答：提问完成后点刷新查看（也会保存到产物库）。</p>}
      </section>
    </div>
  );
}

export function PracticeView({ dir, onNotice, onError }: { dir?: string; onNotice?: (message: string) => void; onError?: (message: string) => void }) {
  const [questions, setQuestions] = useState<QuizQuestion[]>([]);
  const [wrongIds, setWrongIds] = useState<string[]>([]);
  const [exams, setExams] = useState<MockExam[]>([]);
  const [selectedQuestionId, setSelectedQuestionId] = useState("");
  const [answer, setAnswer] = useState("");
  const [stem, setStem] = useState("");
  const [judgeAnswer, setJudgeAnswer] = useState(true);
  const [mockTitle, setMockTitle] = useState("");
  const [tutorQuestion, setTutorQuestion] = useState("");
  const [tutorAnswers, setTutorAnswers] = useState<Artifact[]>([]);
  const [activeExam, setActiveExam] = useState<MockExam | null>(null);
  const [mockAnswers, setMockAnswers] = useState<Record<string, string>>({});
  const [mockSelfScores, setMockSelfScores] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const reportNotice = (message: string) => { setNotice(message); onNotice?.(message); };
  const reportError = useCallback((err: unknown) => {
    const message = err instanceof Error ? err.message : String(err);
    setError(message);
    onError?.(message);
  }, [onError]);
  const refresh = useCallback(async () => {
    if (!inShell()) return;
    try {
      const loaded = await loadPracticeData(dir);
      setQuestions(loaded.questions);
      setWrongIds(loaded.wrongIds);
      setExams(loaded.exams);
      setTutorAnswers(await loadTutorAnswers(dir));
      setSelectedQuestionId((current) => current || loaded.questions[0]?.id || "");
      setError("");
    } catch (err) { reportError(err); }
  }, [dir, reportError]);
  useEffect(() => { void refresh(); }, [refresh]);
  const run = async (action: () => Promise<string>) => {
    setBusy(true);
    try { reportNotice(await action()); await refresh(); } catch (err) { reportError(err); } finally { setBusy(false); }
  };
  const selected = questions.find((item) => item.id === selectedQuestionId) ?? questions[0];
  const submitAnswer = () => void run(async () => {
    if (!selected) throw new Error("请先选择题目");
    if (!answer.trim()) throw new Error("请填写作答");
    const message = await submitPracticeAttempt(selected, answer, dir);
    setAnswer("");
    return message;
  });
  const createQuestion = () => void run(async () => {
    const message = await createQuickJudgeQuestion(stem, judgeAnswer, dir);
    setStem("");
    return message;
  });
  const createMock = () => void run(async () => {
    const message = await createMockExamFromQuestions(mockTitle, questions.map((item) => item.id), 3600000, dir);
    setMockTitle("");
    return message;
  });
  const askTutor = () => void run(async () => {
    const message = await askTutorAction({ question: tutorQuestion }, dir);
    setTutorQuestion("");
    return message;
  });
  const openExam = (examId: string) => void run(async () => {
    const exam = await loadMockExamDetailAction(examId, dir);
    if (!exam) throw new Error("模考不存在");
    setActiveExam(exam);
    setMockAnswers({});
    setMockSelfScores({});
    return `已进入模考：${exam.title}`;
  });
  const submitMock = () => void run(async () => {
    if (!activeExam) throw new Error("请先进入一场模考");
    const message = await submitMockExamAnswersAction(activeExam, questions, mockAnswers, mockSelfScores, dir);
    setActiveExam(null);
    setMockAnswers({});
    setMockSelfScores({});
    return message;
  });
  return (
    <PracticePanel
      questions={questions} wrongIds={wrongIds} exams={exams} selectedQuestionId={selected?.id ?? ""} answer={answer}
      stem={stem} judgeAnswer={judgeAnswer} mockTitle={mockTitle} tutorQuestion={tutorQuestion} tutorAnswers={tutorAnswers}
      activeExam={activeExam} mockAnswers={mockAnswers} mockSelfScores={mockSelfScores}
      busy={busy} error={error} notice={notice}
      onSelectQuestion={setSelectedQuestionId} onAnswerChange={setAnswer} onStemChange={setStem}
      onJudgeAnswerChange={setJudgeAnswer} onMockTitleChange={setMockTitle} onTutorQuestionChange={setTutorQuestion}
      onSubmitAnswer={submitAnswer} onCreateQuestion={createQuestion} onCreateMock={createMock} onAskTutor={askTutor}
      onRefresh={() => void refresh()} onOpenExam={openExam} onCloseExam={() => setActiveExam(null)}
      onMockAnswerChange={(questionId, value) => setMockAnswers((current) => ({ ...current, [questionId]: value }))}
      onMockSelfScoreChange={(questionId, value) => setMockSelfScores((current) => ({ ...current, [questionId]: value }))}
      onSubmitMock={submitMock}
    />
  );
}

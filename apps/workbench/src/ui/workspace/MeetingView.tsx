import { useState, type ReactNode } from "react";
import { MEETING_TEMPLATES, meetingTemplateLabel } from "../../domain/scenes";
import {
  exportMeetingPackAction,
  startMeetingMinutesAction,
  startMeetingTranscribeAction,
  triggerSelectionAssistAction,
} from "./repository";
import { MeetingRecorder } from "./MeetingRecorder";

export {
  exportMeetingPackAction, startMeetingMinutesAction, startMeetingTranscribeAction, triggerSelectionAssistAction,
} from "./repository";

export interface MeetingPanelProps {
  recorder?: ReactNode;
  noteId: string;
  audioPath: string;
  sourceRef: string;
  model: string;
  templateId: string;
  selection: string;
  selectionMode: string;
  busy: boolean;
  error: string;
  notice: string;
  onNoteIdChange: (value: string) => void;
  onAudioPathChange: (value: string) => void;
  onSourceRefChange: (value: string) => void;
  onModelChange: (value: string) => void;
  onTemplateChange: (value: string) => void;
  onSelectionChange: (value: string) => void;
  onSelectionModeChange: (value: string) => void;
  onTranscribe: () => void;
  onMinutes: () => void;
  onExportPack: () => void;
  onSelectionAssist: () => void;
}

export const SELECTION_MODES: ReadonlyArray<{ id: string; label: string }> = [
  { id: "explain", label: "解释" },
  { id: "expand", label: "补充" },
  { id: "summarize", label: "总结" },
  { id: "analyze", label: "分析" },
];

/**
 * 会议面板（2026-12-26 结构化改造）。
 *
 * 改造前的问题：一屏平铺 7 个 input + 5 个同权重的次级按钮，0 个主按钮，
 * placeholder 被当标签用——用户不知道先做什么，也分不清哪些参数平时要改。
 *
 * 现在按业务流水线分成三阶段：**录音与转写 → 生成纪要 → 导出与选区**。
 * 每阶段有标题、一句说明和一个主操作；低频参数（来源引用、模型）收进折叠区。
 */
export function MeetingPanel(props: MeetingPanelProps) {
  const { busy, error, notice } = props;
  return (
    <div className="ws-flow" aria-label="会议流程">
      <div className="ws-flow-head">
        <h2>会议</h2>
        <p className="ws-hint">把录音变成纪要：转写音频 → 按模板生成纪要 → 导出可分享的会议包。</p>
      </div>
      {notice ? <div role="status" className="ws-flow-status">{notice}</div> : null}
      {error ? <div role="alert" className="ws-flow-alert">{error}</div> : null}
      {props.recorder}

      <section className="ws-panel ws-step" aria-label="第一步：转写音频">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">1</span>
          <div>
            <h3>转写音频</h3>
            <p className="ws-hint">
              {props.audioPath
                ? `已关联音频：${props.audioPath}${props.noteId ? `（笔记：${props.noteId}）` : ""}，直接点「开始转写」。`
                : "录好音会自动填入音频与会议标识，然后直接点「开始转写」。"}
            </p>
          </div>
        </div>
        <div className="ws-step-actions">
          <button type="button" className="ws-primary" onClick={props.onTranscribe} disabled={busy}>开始转写</button>
        </div>
        <details className="ws-adv">
          <summary>高级：手动指定笔记 ID / 音频路径 / 来源引用 / 模型</summary>
          <div className="ws-row ws-fields-2">
            <label className="ws-field-label">
              <span>归属笔记</span>
              <input aria-label="会议笔记标识" placeholder="会议笔记 ID" value={props.noteId} onChange={(e) => props.onNoteIdChange(e.target.value)} />
            </label>
            <label className="ws-field-label">
              <span>音频路径</span>
              <input aria-label="音频路径" placeholder="media/audio/…" value={props.audioPath} onChange={(e) => props.onAudioPathChange(e.target.value)} />
            </label>
          </div>
          <div className="ws-row ws-fields-2">
            <label className="ws-field-label">
              <span>来源引用（可选）</span>
              <input aria-label="转写来源引用" placeholder="用于去重，可留空" value={props.sourceRef} onChange={(e) => props.onSourceRefChange(e.target.value)} />
            </label>
            <label className="ws-field-label">
              <span>模型</span>
              <input aria-label="模型名称" placeholder="如 whisper-small" value={props.model} onChange={(e) => props.onModelChange(e.target.value)} />
            </label>
          </div>
        </details>
      </section>

      <section className="ws-panel ws-step" aria-label="第二步：生成纪要">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">2</span>
          <div>
            <h3>生成与导出</h3>
            <p className="ws-hint">选模板生成纪要；导出会把正文、转写和附件打包。</p>
          </div>
        </div>
        <div className="ws-row ws-fields-2">
          <label className="ws-field-label">
            <span>纪要模板</span>
            <select aria-label="纪要模板" value={props.templateId} onChange={(e) => props.onTemplateChange(e.target.value)}>
              {MEETING_TEMPLATES.map((item) => <option key={item.id} value={item.id}>{item.label}</option>)}
            </select>
          </label>
          <div className="ws-step-side">当前模板：{meetingTemplateLabel(props.templateId)}</div>
        </div>
        <div className="ws-step-actions">
          <button type="button" className="ws-primary" onClick={props.onMinutes} disabled={busy}>生成纪要</button>
          <button type="button" className="ws-bordered" onClick={props.onExportPack} disabled={busy}>导出会议包</button>
        </div>
      </section>

      <section className="ws-panel ws-step" aria-label="第三步：选区 AI">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">3</span>
          <div>
            <h3>选区 AI</h3>
            <p className="ws-hint">粘贴转写里的一段文字，让 AI 解释或补充。</p>
          </div>
        </div>
        <textarea className="ws-textarea" aria-label="选区文本" placeholder="选中要 AI 分析补充的文本" rows={3} value={props.selection} onChange={(e) => props.onSelectionChange(e.target.value)} />
        <div className="ws-step-actions">
          <select className="ws-select" aria-label="选区 AI 模式" value={props.selectionMode} onChange={(e) => props.onSelectionModeChange(e.target.value)}>
            {SELECTION_MODES.map((item) => <option key={item.id} value={item.id}>{item.label}</option>)}
          </select>
          <button type="button" className="ws-bordered" onClick={props.onSelectionAssist} disabled={busy}>选区 AI</button>
        </div>
      </section>
    </div>
  );
}

export function MeetingView({ dir, onNotice, onError }: { dir?: string; onNotice?: (message: string) => void; onError?: (message: string) => void }) {
  const [noteId, setNoteId] = useState("");
  const [audioPath, setAudioPath] = useState("");
  const [sourceRef, setSourceRef] = useState("");
  const [model, setModel] = useState("");
  const [templateId, setTemplateId] = useState(MEETING_TEMPLATES[0].id);
  const [selection, setSelection] = useState("");
  const [selectionMode, setSelectionMode] = useState("explain");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const reportNotice = (message: string) => { setNotice(message); onNotice?.(message); };
  const reportError = (err: unknown) => {
    const message = err instanceof Error ? err.message : String(err);
    setError(message);
    onError?.(message);
  };
  const run = async (action: () => Promise<string>) => {
    setBusy(true);
    try { reportNotice(await action()); setError(""); } catch (err) { reportError(err); } finally { setBusy(false); }
  };
  const transcribe = () => void run(() => startMeetingTranscribeAction({ noteId, audioPath, sourceRef, model }, dir));
  const minutes = () => void run(() => startMeetingMinutesAction({ noteId, templateId, model, sourceRef }, dir));
  const exportPack = () => void run(() => exportMeetingPackAction(noteId, dir));
  const selectionAssist = () => void run(() => triggerSelectionAssistAction({
    selection, noteId, mode: selectionMode, model,
  }, dir));
  const handleRecordingSaved = (savedPath: string) => {
    setAudioPath(savedPath);
    if (!noteId.trim()) {
      const stamp = new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-");
      setNoteId(`meeting-${stamp}`);
    }
  };
  return (
    <MeetingPanel
      recorder={<MeetingRecorder dir={dir} onSaved={handleRecordingSaved} onNotice={reportNotice} onError={reportError} />}
      noteId={noteId} audioPath={audioPath} sourceRef={sourceRef} model={model} templateId={templateId}
      selection={selection} selectionMode={selectionMode} busy={busy} error={error} notice={notice}
      onNoteIdChange={setNoteId} onAudioPathChange={setAudioPath} onSourceRefChange={setSourceRef}
      onModelChange={setModel} onTemplateChange={setTemplateId}
      onSelectionChange={setSelection} onSelectionModeChange={setSelectionMode}
      onTranscribe={transcribe} onMinutes={minutes} onExportPack={exportPack} onSelectionAssist={selectionAssist}
    />
  );
}

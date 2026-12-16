import { useState } from "react";
import { MEETING_TEMPLATES, meetingTemplateLabel } from "../../domain/scenes";
import {
  exportMeetingPackAction,
  startMeetingMinutesAction,
  startMeetingTranscribeAction,
} from "./repository";

export { exportMeetingPackAction, startMeetingMinutesAction, startMeetingTranscribeAction } from "./repository";

export interface MeetingPanelProps {
  noteId: string;
  audioPath: string;
  sourceRef: string;
  model: string;
  templateId: string;
  busy: boolean;
  error: string;
  notice: string;
  onNoteIdChange: (value: string) => void;
  onAudioPathChange: (value: string) => void;
  onSourceRefChange: (value: string) => void;
  onModelChange: (value: string) => void;
  onTemplateChange: (value: string) => void;
  onTranscribe: () => void;
  onMinutes: () => void;
  onExportPack: () => void;
}

export function MeetingPanel(props: MeetingPanelProps) {
  const { busy, error, notice } = props;
  return (
    <section className="ws-panel" aria-label="会议">
      <h2>会议</h2>
      <p>同一篇笔记里保留录音、转写、纪要与附件：先转写音频，再按模板生成纪要，最后导出可分享的会议笔记包。</p>
      {notice ? <div role="status">{notice}</div> : null}
      {error ? <div role="alert">{error}</div> : null}
      <div className="ws-row">
        <input aria-label="会议笔记标识" placeholder="会议笔记 ID" value={props.noteId} onChange={(e) => props.onNoteIdChange(e.target.value)} />
        <input aria-label="音频路径" placeholder="音频相对路径（media/audio/...）" value={props.audioPath} onChange={(e) => props.onAudioPathChange(e.target.value)} />
        <input aria-label="转写来源引用" placeholder="来源引用（可选）" value={props.sourceRef} onChange={(e) => props.onSourceRefChange(e.target.value)} />
        <input aria-label="模型名称" placeholder="模型（如 whisper-small）" value={props.model} onChange={(e) => props.onModelChange(e.target.value)} />
        <button onClick={props.onTranscribe} disabled={busy}>开始转写</button>
      </div>
      <div className="ws-row">
        <label>
          纪要模板
          <select aria-label="纪要模板" value={props.templateId} onChange={(e) => props.onTemplateChange(e.target.value)}>
            {MEETING_TEMPLATES.map((item) => <option key={item.id} value={item.id}>{item.label}</option>)}
          </select>
        </label>
        <span>当前模板：{meetingTemplateLabel(props.templateId)}</span>
        <button onClick={props.onMinutes} disabled={busy}>生成纪要</button>
        <button onClick={props.onExportPack} disabled={busy}>导出会议包</button>
      </div>
    </section>
  );
}

export function MeetingView({ dir, onNotice, onError }: { dir?: string; onNotice?: (message: string) => void; onError?: (message: string) => void }) {
  const [noteId, setNoteId] = useState("");
  const [audioPath, setAudioPath] = useState("");
  const [sourceRef, setSourceRef] = useState("");
  const [model, setModel] = useState("");
  const [templateId, setTemplateId] = useState(MEETING_TEMPLATES[0].id);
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
  return (
    <MeetingPanel
      noteId={noteId} audioPath={audioPath} sourceRef={sourceRef} model={model} templateId={templateId}
      busy={busy} error={error} notice={notice}
      onNoteIdChange={setNoteId} onAudioPathChange={setAudioPath} onSourceRefChange={setSourceRef}
      onModelChange={setModel} onTemplateChange={setTemplateId}
      onTranscribe={transcribe} onMinutes={minutes} onExportPack={exportPack}
    />
  );
}

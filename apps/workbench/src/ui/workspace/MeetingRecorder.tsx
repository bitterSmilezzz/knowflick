import { useCallback, useEffect, useRef, useState } from "react";
import { inShell } from "../../shell/platform";
import type { RecordingUploadInfo } from "./repository";
import {
  discardRecordingUploadAction,
  finalizeRecordingUploadAction,
  loadPendingRecordings,
  resumeRecordingUploadAction,
  uploadRecordingChunkAction,
} from "./repository";

export {
  discardRecordingUploadAction, finalizeRecordingUploadAction, loadPendingRecordings,
  resumeRecordingUploadAction, saveRecordedAudio, uploadRecordingChunkAction,
} from "./repository";

export const RECORDER_MIME_CANDIDATES = ["audio/webm;codecs=opus", "audio/webm", "audio/ogg;codecs=opus", "audio/mp4"];

export function pickRecorderMime(supported?: (type: string) => boolean): string {
  if (!supported) return RECORDER_MIME_CANDIDATES[0];
  for (const type of RECORDER_MIME_CANDIDATES) {
    if (supported(type)) return type;
  }
  return "";
}

export function formatRecordingElapsed(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return "00:00";
  const totalSeconds = Math.floor(ms / 1000);
  const hours = Math.floor(totalSeconds / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = totalSeconds % 60;
  const pad = (value: number) => String(value).padStart(2, "0");
  return hours > 0 ? `${hours}:${pad(minutes)}:${pad(seconds)}` : `${pad(minutes)}:${pad(seconds)}`;
}

export type RecorderStatus = "idle" | "recording" | "paused" | "saving";

const STATUS_LABELS: Record<RecorderStatus, string> = {
  idle: "未录音", recording: "录音中", paused: "已暂停", saving: "正在保存录音",
};

export interface MeetingRecorderPanelProps {
  status: RecorderStatus;
  elapsedMs: number;
  savedPath: string;
  pendingUploads: RecordingUploadInfo[];
  error: string;
  notice: string;
  onStart: () => void;
  onStop: () => void;
  onPause: () => void;
  onResume: () => void;
  onResumePending: (item: RecordingUploadInfo) => void;
  onDiscardPending: (uploadId: string) => void;
}

export function MeetingRecorderPanel(props: MeetingRecorderPanelProps) {
  const { status, elapsedMs, savedPath } = props;
  const busy = status === "saving";
  return (
    <section className="ws-panel ws-step" aria-label="会议录音">
      <div className="ws-step-head">
        <div>
          <h3>会议录音</h3>
          <p className="ws-hint">状态：{STATUS_LABELS[status]} · 已录 {formatRecordingElapsed(elapsedMs)}</p>
        </div>
      </div>
      {props.notice ? <div role="status" className="ws-flow-status">{props.notice}</div> : null}
      {props.error ? <div role="alert" className="ws-flow-alert">{props.error}</div> : null}
      <div className="ws-step-actions">
        {status === "idle" || status === "saving" ? (
          <button type="button" className="ws-bordered" onClick={props.onStart} disabled={busy}>开始录音</button>
        ) : (
          <>
            <button type="button" className="ws-primary" onClick={props.onStop} disabled={busy}>停止并保存</button>
            {status === "recording" ? <button type="button" className="ws-bordered" onClick={props.onPause}>暂停</button> : <button type="button" className="ws-bordered" onClick={props.onResume}>继续录音</button>}
          </>
        )}
      </div>
      {savedPath ? <p className="ws-hint">已保存音频附件：{savedPath}（已填入下方音频路径，可直接开始转写）</p> : null}
      {props.pendingUploads.length > 0 ? (
        <div aria-label="未完成录音">
          <p className="ws-hint">发现未完成的录音上传（应用重启后可恢复合并）：</p>
          <ul className="ws-flow-list">
            {props.pendingUploads.map((item) => (
              <li key={item.uploadId}>
                <span>{item.uploadId} · {item.chunks} 个分片 · {item.totalBytes} 字节</span>
                <div className="ws-step-actions">
                  <button type="button" className="ws-bordered" onClick={() => props.onResumePending(item)} disabled={busy}>恢复合并</button>
                  <button type="button" className="ws-bordered" onClick={() => props.onDiscardPending(item.uploadId)} disabled={busy}>丢弃</button>
                </div>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      <p className="ws-hint">提示：长录音每 5 秒分片上传，最多可录约 3 小时；浏览器或桌面 WebView 需要麦克风权限。</p>
    </section>
  );
}

export function MeetingRecorder({ dir, onSaved, onNotice, onError }: {
  dir?: string;
  onSaved?: (path: string) => void;
  onNotice?: (message: string) => void;
  onError?: (message: string) => void;
}) {
  const [status, setStatus] = useState<RecorderStatus>("idle");
  const [elapsedMs, setElapsedMs] = useState(0);
  const [savedPath, setSavedPath] = useState("");
  const [pendingUploads, setPendingUploads] = useState<RecordingUploadInfo[]>([]);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const recorderRef = useRef<MediaRecorder | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const uploadIdRef = useRef("");
  const chunkCountRef = useRef(0);
  const uploadChainRef = useRef<Promise<void>>(Promise.resolve());
  const uploadErrorRef = useRef("");
  const startedAtRef = useRef(0);
  const pausedTotalRef = useRef(0);
  const pausedAtRef = useRef(0);
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);

  const stopTracks = () => {
    streamRef.current?.getTracks().forEach((track) => track.stop());
    streamRef.current = null;
    if (timerRef.current) { clearInterval(timerRef.current); timerRef.current = null; }
  };
  const refreshPending = useCallback(async () => {
    if (!inShell()) return;
    try {
      setPendingUploads(await loadPendingRecordings(dir));
    } catch {
      setPendingUploads([]);
    }
  }, [dir]);
  useEffect(() => {
    void refreshPending();
    return () => { stopTracks(); };
  }, [refreshPending]);
  const reportError = (err: unknown) => {
    const message = err instanceof Error ? err.message : String(err);
    setError(message);
    onError?.(message);
  };
  const reportNotice = (message: string) => { setNotice(message); onNotice?.(message); };
  const start = async () => {
    try {
      if (typeof navigator === "undefined" || !navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") {
        throw new Error("当前环境不支持麦克风录音");
      }
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      const mime = pickRecorderMime((type) => MediaRecorder.isTypeSupported(type));
      let recorder: MediaRecorder;
      try {
        recorder = new MediaRecorder(stream, { ...(mime ? { mimeType: mime } : {}), audioBitsPerSecond: 32000 });
      } catch {
        recorder = new MediaRecorder(stream);
      }
      const uploadId = (globalThis.crypto?.randomUUID?.() ?? `rec-${Date.now()}-${Math.random().toString(36).slice(2)}`)
        .replace(/[^A-Za-z0-9_-]/g, "").slice(0, 64);
      uploadIdRef.current = uploadId;
      chunkCountRef.current = 0;
      uploadChainRef.current = Promise.resolve();
      uploadErrorRef.current = "";
      recorder.ondataavailable = (event) => {
        if (!event.data || event.data.size <= 0) return;
        const index = chunkCountRef.current++;
        const chunkType = event.data.type || recorder.mimeType || mime || "audio/webm";
        uploadChainRef.current = uploadChainRef.current.then(async () => {
          if (uploadErrorRef.current) return;
          const bytes = new Uint8Array(await event.data.arrayBuffer());
          await uploadRecordingChunkAction(uploadId, chunkType, index, bytes, dir);
        }).catch((err) => {
          uploadErrorRef.current = err instanceof Error ? err.message : String(err);
        });
      };
      recorder.onstop = () => {
        void (async () => {
          await uploadChainRef.current;
          stopTracks();
          setStatus("saving");
          try {
            if (uploadErrorRef.current) throw new Error(`录音分片上传失败：${uploadErrorRef.current}`);
            const totalChunks = chunkCountRef.current;
            if (totalChunks <= 0) throw new Error("录音没有收到任何分片，请重新录制");
            const path = await finalizeRecordingUploadAction(uploadId, recorder.mimeType || mime || "audio/webm", totalChunks, dir);
            setSavedPath(path);
            setStatus("idle");
            setElapsedMs(0);
            reportNotice(`录音已保存：${path}`);
            onSaved?.(path);
            await refreshPending();
          } catch (err) {
            setStatus("idle");
            reportError(err);
          }
        })();
      };
      recorderRef.current = recorder;
      streamRef.current = stream;
      recorder.start(5000);
      startedAtRef.current = Date.now();
      pausedTotalRef.current = 0;
      pausedAtRef.current = 0;
      setStatus("recording");
      setElapsedMs(0);
      setError("");
      reportNotice("正在录音，最多可录制长时间会议");
      timerRef.current = setInterval(() => {
        setElapsedMs((current) => current + 1000);
      }, 1000);
    } catch (err) {
      reportError(err);
    }
  };
  const stop = () => {
    if (!recorderRef.current || recorderRef.current.state === "inactive") return;
    setStatus("saving");
    recorderRef.current.stop();
  };
  const pause = () => {
    if (!recorderRef.current || recorderRef.current.state !== "recording") return;
    recorderRef.current.pause();
    pausedAtRef.current = Date.now();
    setStatus("paused");
  };
  const resume = () => {
    if (!recorderRef.current || recorderRef.current.state !== "paused") return;
    recorderRef.current.resume();
    if (pausedAtRef.current) pausedTotalRef.current += Date.now() - pausedAtRef.current;
    pausedAtRef.current = 0;
    setStatus("recording");
  };
  const resumePending = (item: RecordingUploadInfo) => {
    void (async () => {
      setStatus("saving");
      try {
        const message = await resumeRecordingUploadAction(item, dir);
        const path = message.replace(/^已恢复录音：/, "");
        setSavedPath(path);
        setStatus("idle");
        reportNotice(message);
        onSaved?.(path);
        await refreshPending();
      } catch (err) {
        setStatus("idle");
        reportError(err);
      }
    })();
  };
  const discardPending = (uploadId: string) => {
    void (async () => {
      try {
        reportNotice(await discardRecordingUploadAction(uploadId, dir));
        await refreshPending();
      } catch (err) {
        reportError(err);
      }
    })();
  };
  return (
    <MeetingRecorderPanel
      status={status} elapsedMs={elapsedMs} savedPath={savedPath} pendingUploads={pendingUploads} error={error} notice={notice}
      onStart={() => void start()} onStop={stop} onPause={pause} onResume={resume}
      onResumePending={resumePending} onDiscardPending={discardPending}
    />
  );
}

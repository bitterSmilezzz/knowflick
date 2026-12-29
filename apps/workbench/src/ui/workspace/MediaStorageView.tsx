import { useCallback, useEffect, useState } from "react";
import { inShell } from "../../shell/platform";
import type { MediaUsageReport } from "../../domain/media";
import { authorityKindLabel, formatBytes, mediaUsagePercent } from "../../domain/media";
import { cleanupDerivedMediaWithNotice, enqueueMediaTranscodeFromForm, generateImageThumbnailWithNotice, loadMediaUsage } from "./repository";

export { cleanupDerivedMediaWithNotice, enqueueMediaTranscodeFromForm, generateImageThumbnailWithNotice } from "./repository";

export interface MediaStoragePanelProps {
  usage: MediaUsageReport | null;
  limit: string;
  sha: string;
  maxSide: string;
  transcodeInput: string;
  transcodeOutput: string;
  transcodeBitrate: string;
  transcodeSampleRate: string;
  transcodeChannels: string;
  busy: boolean;
  error: string;
  notice: string;
  onLimitChange: (value: string) => void;
  onShaChange: (value: string) => void;
  onMaxSideChange: (value: string) => void;
  onRefresh: () => void;
  onCleanup: () => void;
  onGenerateThumbnail: () => void;
  onTranscodeInputChange: (value: string) => void;
  onTranscodeOutputChange: (value: string) => void;
  onTranscodeBitrateChange: (value: string) => void;
  onTranscodeSampleRateChange: (value: string) => void;
  onTranscodeChannelsChange: (value: string) => void;
  onEnqueueTranscode: () => void;
}

export function MediaStoragePanel(props: MediaStoragePanelProps) {
  const { usage, busy, error, notice } = props;
  return (
    <div className="ws-flow" aria-label="媒体存储">
      <div className="ws-flow-head">
        <h2>媒体存储</h2>
        <p className="ws-hint">查看媒体原件与派生件占用、清理无引用派生件，或提交缩略图与音频转码任务。</p>
      </div>
      {!inShell() ? <div className="ws-desktop-banner">桌面客户端专属功能：浏览器体验模式不读取本地媒体库，请打开桌面客户端管理媒体存储。</div> : null}
      {notice ? <div role="status" className="ws-flow-status">{notice}</div> : null}
      {error ? <div role="alert" className="ws-flow-alert">{error}</div> : null}

      <section className="ws-panel ws-step" aria-label="第一步：容量概览与清理">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">1</span>
          <div>
            <h3>容量概览与清理</h3>
            <p className="ws-hint">清理只删除未引用的派生件（如缩略图），不会动原件。</p>
          </div>
        </div>
        <div className="ws-step-actions">
          <button type="button" className="ws-primary" onClick={props.onRefresh} disabled={busy}>刷新用量</button>
          <button type="button" className="ws-bordered" onClick={props.onCleanup} disabled={busy}>清理未引用派生媒体</button>
        </div>
        <details className="ws-adv">
          <summary>高级：设置配额上限（字节，0 表示不限额）</summary>
          <div className="ws-fields-2">
            <label className="ws-field-label">
              <span>配额上限（字节）</span>
              <input aria-label="配额上限" inputMode="numeric" value={props.limit} onChange={(e) => props.onLimitChange(e.target.value)} />
            </label>
          </div>
        </details>
        {usage ? (
          <>
            <p className="ws-hint">已用 {formatBytes(usage.usedBytes)} · 原件 {formatBytes(usage.originalBytes)} · 派生 {formatBytes(usage.derivedBytes)} · 配额占用 {mediaUsagePercent(usage)}%{usage.exceeded ? "（已超出配额）" : ""}</p>
            <p className="ws-hint">可清理派生件 {usage.reclaimableCount} 个，约 {formatBytes(usage.reclaimableBytes)}（只删派生，原件不会被动）</p>
            {usage.kinds.length === 0 ? <p className="ws-hint">媒体库为空。</p> : (
              <ul className="ws-flow-list" aria-label="媒体分类用量">
                {usage.kinds.map((item) => (
                  <li key={item.kind}>{authorityKindLabel(item.kind)}：{item.count} 个 · {formatBytes(item.bytes)}</li>
                ))}
              </ul>
            )}
          </>
        ) : <p className="ws-hint">尚未读取媒体用量。</p>}
      </section>

      <section className="ws-panel ws-step" aria-label="第二步：生成缩略图">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">2</span>
          <div>
            <h3>生成图片缩略图</h3>
            <p className="ws-hint">通常自动按需生成；如需为指定原图手动补生成，再展开填写。</p>
          </div>
        </div>
        <details className="ws-adv">
          <summary>高级：按原图 SHA-256 手动生成缩略图</summary>
          <div className="ws-fields-2">
            <label className="ws-field-label">
              <span>原图 SHA-256</span>
              <input aria-label="原图 SHA-256" placeholder="原图 blob 的 SHA-256" value={props.sha} onChange={(e) => props.onShaChange(e.target.value)} />
            </label>
            <label className="ws-field-label">
              <span>缩略图最长边</span>
              <input aria-label="缩略图边长" inputMode="numeric" placeholder="最长边（默认 320）" value={props.maxSide} onChange={(e) => props.onMaxSideChange(e.target.value)} />
            </label>
          </div>
          <div className="ws-step-actions" style={{ marginTop: 10 }}>
            <button type="button" className="ws-primary" onClick={props.onGenerateThumbnail} disabled={busy}>生成缩略图</button>
          </div>
        </details>
      </section>

      <section className="ws-panel ws-step" aria-label="音频转码">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">3</span>
          <div>
            <h3>音频转码任务</h3>
            <p className="ws-hint">长录音通常自动处理；如需手动指定库内路径转码，再展开填写。</p>
          </div>
        </div>
        <details className="ws-adv">
          <summary>高级：手动指定路径与编码参数（码率 / 采样率 / 声道数）</summary>
          <div className="ws-fields-2">
            <label className="ws-field-label">
              <span>待转码音频路径</span>
              <input aria-label="待转码音频路径" placeholder="如 media/audio/in.m4a" value={props.transcodeInput} onChange={(e) => props.onTranscodeInputChange(e.target.value)} />
            </label>
            <label className="ws-field-label">
              <span>转码输出路径</span>
              <input aria-label="转码输出路径" placeholder="如 media/audio/out.ogg" value={props.transcodeOutput} onChange={(e) => props.onTranscodeOutputChange(e.target.value)} />
            </label>
          </div>
          <div className="ws-fields-2">
            <label className="ws-field-label">
              <span>码率（kbps）</span>
              <input aria-label="转码码率" inputMode="numeric" placeholder="码率 kbps" value={props.transcodeBitrate} onChange={(e) => props.onTranscodeBitrateChange(e.target.value)} />
            </label>
            <label className="ws-field-label">
              <span>采样率（Hz）</span>
              <input aria-label="转码采样率" inputMode="numeric" placeholder="采样率 Hz" value={props.transcodeSampleRate} onChange={(e) => props.onTranscodeSampleRateChange(e.target.value)} />
            </label>
            <label className="ws-field-label">
              <span>声道数</span>
              <input aria-label="转码声道数" inputMode="numeric" placeholder="声道数" value={props.transcodeChannels} onChange={(e) => props.onTranscodeChannelsChange(e.target.value)} />
            </label>
          </div>
          <div className="ws-step-actions" style={{ marginTop: 10 }}>
            <button type="button" className="ws-primary" onClick={props.onEnqueueTranscode} disabled={busy}>加入转码任务</button>
          </div>
        </details>
      </section>
    </div>
  );
}

export function MediaStorageView({ dir, onNotice, onError }: { dir?: string; onNotice?: (message: string) => void; onError?: (message: string) => void }) {
  const [usage, setUsage] = useState<MediaUsageReport | null>(null);
  const [limit, setLimit] = useState("0");
  const [sha, setSha] = useState("");
  const [maxSide, setMaxSide] = useState("320");
  const [transcodeInput, setTranscodeInput] = useState("");
  const [transcodeOutput, setTranscodeOutput] = useState("");
  const [transcodeBitrate, setTranscodeBitrate] = useState("");
  const [transcodeSampleRate, setTranscodeSampleRate] = useState("");
  const [transcodeChannels, setTranscodeChannels] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const reportNotice = (message: string) => { setNotice(message); onNotice?.(message); };
  const reportError = useCallback((err: unknown) => {
    const message = err instanceof Error ? err.message : String(err);
    setError(message);
    onError?.(message);
  }, [onError]);
  const parsedLimit = Number.parseInt(limit, 10);
  const refresh = useCallback(async () => {
    if (!inShell()) return;
    try {
      setUsage(await loadMediaUsage(Number.isFinite(parsedLimit) && parsedLimit > 0 ? parsedLimit : 0, dir));
      setError("");
    } catch (err) { reportError(err); }
  }, [dir, parsedLimit, reportError]);
  useEffect(() => { void refresh(); }, [refresh]);
  const run = async (action: () => Promise<string>) => {
    setBusy(true);
    try { reportNotice(await action()); await refresh(); } catch (err) { reportError(err); } finally { setBusy(false); }
  };
  return (
    <MediaStoragePanel
      usage={usage} limit={limit} sha={sha} maxSide={maxSide}
      transcodeInput={transcodeInput} transcodeOutput={transcodeOutput} transcodeBitrate={transcodeBitrate}
      transcodeSampleRate={transcodeSampleRate} transcodeChannels={transcodeChannels}
      busy={busy} error={error} notice={notice}
      onLimitChange={setLimit} onShaChange={setSha} onMaxSideChange={setMaxSide}
      onTranscodeInputChange={setTranscodeInput} onTranscodeOutputChange={setTranscodeOutput}
      onTranscodeBitrateChange={setTranscodeBitrate} onTranscodeSampleRateChange={setTranscodeSampleRate}
      onTranscodeChannelsChange={setTranscodeChannels}
      onRefresh={() => void refresh()} onCleanup={() => void run(() => cleanupDerivedMediaWithNotice(dir))}
      onGenerateThumbnail={() => void run(() => generateImageThumbnailWithNotice(sha, Number.parseInt(maxSide, 10), dir))}
      onEnqueueTranscode={() => void run(async () => {
        const message = await enqueueMediaTranscodeFromForm({
          inputPath: transcodeInput, outputPath: transcodeOutput, bitrateKbps: transcodeBitrate,
          sampleRate: transcodeSampleRate, channels: transcodeChannels,
        }, dir);
        setTranscodeInput(""); setTranscodeOutput("");
        return message;
      })}
    />
  );
}

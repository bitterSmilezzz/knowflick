/**
 * 笔记语义索引重建面板（WP-04）。
 *
 * 后台静默任务只跑有限轮数、失败不打扰；这里给一条**手动**的路：
 * 不限轮数重建、实时进度、随时取消。取消只停下当前任务，已写入的向量保留
 * （分块向量按修订号写入，没写到的下轮会再取到）。
 */
import { useEffect, useRef, useState } from "react";
import { EmbeddingEngine, syncNoteChunkEmbeddings } from "../../domain/embeddingEngine";
import { inShell } from "../../shell/platform";
import { userError } from "./userError";
import { BusyLabel } from "./BusyLabel";
import { Icon } from "./Icon";

interface Props {
  dir: string;
  providerId: string;
  baseURL: string;
  apiKey: string;
}

export function VectorIndexPanel({ dir, providerId, baseURL, apiKey }: Props) {
  const [busy, setBusy] = useState(false);
  const [indexed, setIndexed] = useState(0);
  const [message, setMessage] = useState("");
  const task = useRef<AbortController | null>(null);
  const desktop = inShell();

  useEffect(() => () => task.current?.abort(), []);

  const rebuild = async () => {
    if (busy) return;
    const controller = new AbortController();
    task.current = controller;
    setBusy(true);
    setIndexed(0);
    setMessage("");
    try {
      const engine = new EmbeddingEngine({ providerId, baseURL, apiKey });
      const result = await syncNoteChunkEmbeddings(engine, {
        dir,
        signal: controller.signal,
        unlimited: true,
        onProgress: (count) => setIndexed(count),
      });
      if (result.cancelled) {
        setMessage(`已取消：本次重建了 ${result.indexedCount} 个分块，其余保持原状，下次可继续。`);
      } else if (result.failed) {
        setMessage(`重建中断：已写入 ${result.indexedCount} 个分块，失败原因见控制台（未嵌入的会在下次重建时继续）。`);
      } else {
        setMessage(`重建完成：共写入 ${result.indexedCount} 个分块。`);
      }
    } catch (error) {
      setMessage(`重建失败：${userError(error)}`);
    } finally {
      task.current = null;
      setBusy(false);
    }
  };

  return (
    <section className="ws-settings-card" data-group="embedding" data-panel="vector-index">
      <div className="ws-settings-card-head">
        <Icon name="layers" size={15} />
        <div>
          <h2>笔记语义索引</h2>
          <p className="ws-hint">把笔记分块补成向量，让问答能按意思召回；后台会自动补，这里用于手动重建与查看进度</p>
        </div>
      </div>

      <div className="ws-settings-body">
        {!desktop ? (
          <p className="ws-hint" style={{ margin: 0 }}>语义索引只在桌面客户端可用；浏览器体验走关键词匹配。</p>
        ) : (
          <div className="ws-asr-actions">
            <button
              type="button"
              className="ws-bordered"
              data-action="rebuild-vector-index"
              disabled={busy}
              onClick={() => void rebuild()}
            >
              <BusyLabel busy={busy} idle="重建语义索引" busyText="重建中…" />
            </button>
            {busy ? (
              <button type="button" className="ws-bordered" onClick={() => task.current?.abort()}>取消</button>
            ) : null}
            {busy ? <span className="ws-hint" role="status">已写入 {indexed} 个分块…</span> : null}
          </div>
        )}
        {message ? <p className="ws-hint" role="status" style={{ margin: 0 }}>{message}</p> : null}
      </div>
    </section>
  );
}

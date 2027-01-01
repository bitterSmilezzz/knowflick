/**
 * 文档索引重建面板（P1-3.4）。
 *
 * 索引在导入时与素材、原件同一事务写入，正常情况下不需要重建；
 * 但解析器换过、或当初解析失败只留下了原件，索引就会缺行或过期。此时要有一条
 * 能重跑的路——解析在前端（documentParser），落库在 Go，两边都不假装自己会解析。
 *
 * 顺序、失败隔离与取消语义在 domain/attachmentReindex.ts 里，这里有回归；
 * 本组件只做状态与呈现。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import {listAttachmentIndexTargets, readMedia, replaceAttachmentSegments, type AttachmentIndexTarget} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { parseDocumentFile } from "../../domain/documentParser";
import { rebuildAttachmentIndex } from "../../domain/attachmentReindex";
import { userError } from "./userError";
import { BusyLabel } from "./BusyLabel";

interface Props {
  dir: string;
}

export function AttachmentIndexPanel({ dir }: Props) {
  const [targets, setTargets] = useState<AttachmentIndexTarget[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState({ done: 0, total: 0 });
  const [failed, setFailed] = useState<Array<{ title: string; reason: string }>>([]);
  const [message, setMessage] = useState("");
  const cancelled = useRef(false);
  const desktop = inShell();

  const load = useCallback(async () => {
    if (!desktop) { setLoading(false); return; }
    setLoading(true);
    try {
      setTargets(await listAttachmentIndexTargets());
    } catch (error) {
      setMessage(`读取文档清单失败：${userError(error)}`);
    } finally {
      setLoading(false);
    }
  }, [desktop]);

  useEffect(() => { void load(); }, [load, dir]);

  const pending = targets.filter((item) => item.needsRebuild).length;

  const rebuild = async () => {
    setBusy(true);
    setFailed([]);
    setMessage("");
    setProgress({ done: 0, total: targets.length });
    cancelled.current = false;
    try {
      const result = await rebuildAttachmentIndex(targets, {
        readBytes: async (relativePath) => {
          const bytes = await readMedia(relativePath, dir);
          return bytes;
        },
        parse: async (fileName, bytes) => {
          const buffer = bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer;
          const parsed = await parseDocumentFile(fileName, buffer);
          return { segments: parsed.indexSegments ?? [] };
        },
        replace: (materialId, segments) => replaceAttachmentSegments(materialId, segments),
      }, {
        onProgress: (done, total) => setProgress({ done, total }),
        isCancelled: () => cancelled.current,
      });
      setFailed(result.failed);
      setMessage(result.cancelled
        ? `已取消：完成 ${result.finished} 份，其余保持原状。`
        : `重建完成：${result.finished} 份成功${result.failed.length ? `，${result.failed.length} 份失败` : ""}。`);
      await load();
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="ws-subpanel-body" data-section="attachment-index">
      <div className="mail-section-heading"><h3>文档索引</h3></div>
      {!desktop ? (
        <p className="ws-subpanel-note">文档原件与索引只在桌面客户端保存；浏览器体验不解析本地文件。</p>
      ) : (
        <>
          <p className="ws-subpanel-note">
            {loading
              ? "正在读取文档清单…"
              : `共 ${targets.length} 份文档原件，${pending} 份待重建。`}
            {" "}PDF 仅索引全文、暂不发布页码，会持续显示待重建（已知限制）。
          </p>
          {busy ? <p className="ws-hint" role="status">正在重建 {progress.done}/{progress.total}…</p> : null}
          {message ? <p className="ws-hint" role="status">{message}</p> : null}
          {failed.length ? (
            <ul className="ws-subpanel-list" aria-label="重建失败清单">
              {failed.map((item) => (
                <li key={item.title}>
                  <span className="ws-subpanel-main">{item.title}</span>
                  <span className="ws-subpanel-meta">{item.reason}</span>
                </li>
              ))}
            </ul>
          ) : null}
          <div className="ws-subpanel-form">
            <button type="button" className="ws-bordered" data-action="rebuild-attachment-index"
              disabled={busy || loading || targets.length === 0} onClick={() => void rebuild()}>
              <BusyLabel busy={busy} idle="重建文档索引" busyText="重建中…" />
            </button>
            {busy ? (
              <button type="button" className="ws-bordered" onClick={() => { cancelled.current = true; }}>取消</button>
            ) : null}
          </div>
        </>
      )}
    </div>
  );
}

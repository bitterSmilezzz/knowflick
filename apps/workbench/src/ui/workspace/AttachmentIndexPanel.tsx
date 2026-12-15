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
    <div className="mail-section" data-section="attachment-index" style={{ marginTop: 12 }}>
      <div className="mail-section-heading"><h3>文档索引</h3></div>
      <div style={{ display: "grid", gap: 8 }}>
        {!desktop ? (
          <p className="ws-hint" style={{ margin: 0 }}>文档原件与索引只在桌面客户端保存；浏览器体验不解析本地文件。</p>
        ) : (
          <>
            <p className="ws-hint" style={{ margin: 0 }}>
              {loading
                ? "正在读取文档清单…"
                : `共 ${targets.length} 份文档原件，其中 ${pending} 份需要重建索引。`}
              {" "}导入时已建好索引；只有解析器更换或当初解析失败才需要重建。
            </p>
            {/* PDF 会一直显示「需要重建」：当前解析器抽不出可信页号，重建后仍是 0 段。
                不说清楚的话，用户会反复点一个不可能成功的按钮。 */}
            <p className="ws-hint" style={{ margin: 0 }}>
              PDF 目前只索引全文、不发布页码（抽取器还抽不出可信的中文逐页文本），
              因此 PDF 会一直显示为需要重建——重建不会让它变成已索引，这是已知限制。
            </p>
            {busy ? <p className="ws-hint" role="status">正在重建 {progress.done}/{progress.total}…</p> : null}
            {message ? <p className="ws-hint" role="status">{message}</p> : null}
            {failed.length ? (
              <ul className="ws-hint" aria-label="重建失败清单" style={{ margin: 0, paddingInlineStart: 18 }}>
                {failed.map((item) => <li key={item.title}>{item.title}：{item.reason}</li>)}
              </ul>
            ) : null}
            <div style={{ display: "flex", gap: 8 }}>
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
    </div>
  );
}

/**
 * 附件文字识别（P1-1）：状态、重试与人工纠错。
 *
 * 三层口径必须同时诚实：
 * - 引擎可能不存在（Windows/Linux 没有 Vision），那就是 failed + 中文原因 + 可重试，**不是**「没识别到文字」；
 * - 置信度不是准确率，界面不给百分比，也不暗示「识别可靠」；实测中文「季度预算」会被认成「李度预算」；
 * - 识别文本不回写正文（原件与派生分离），纠错只改索引用的那一份。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import {cancelOCR, enqueueOCR, ocrStatus, runOCR, saveOCRCorrection, type OCRStatusRow} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { ocrProgress, ocrProgressText } from "../../domain/ocrProgress";
import { userError } from "./userError";
import { BusyLabel } from "./BusyLabel";

interface Props {
  ownerKind: "material" | "note";
  ownerID: string;
  /** 这一条内容下可识别的附件路径（图片/PDF 的库内相对路径）。 */
  attachments: string[];
  /** 模块开关（official-image-ocr）。关闭时不入队、不识别，并说明去哪里开。 */
  enabled: boolean;
}

/** 取消失败的文案（导出是为了让测试断言同一份文本）。 */
export function cancelFailureText(reason: string): string {
  return `取消失败：${reason}`;
}

const STATUS_LABEL: Record<OCRStatusRow["status"], string> = {
  queued: "排队中",
  running: "识别中",
  done: "已识别",
  failed: "识别失败",
  cancelled: "已取消",
};

export function OCRPanel({ ownerKind, ownerID, attachments, enabled }: Props) {
  const [statusRows, setRows] = useState<OCRStatusRow[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [draft, setDraft] = useState<Record<string, string>>({});
  const cancelled = useRef(false);
  const statusRequest = useRef(0);
  const desktop = inShell();
  const visiblePaths = new Set(attachments);
  const rows = statusRows.filter((row) => row.page === 1 && visiblePaths.has(row.relativePath));
  const progress = ocrProgress(visiblePaths.size, rows);

  const load = useCallback(async () => {
    if (!desktop) return;
    const request = ++statusRequest.current;
    try {
      const result = await ocrStatus(ownerKind, ownerID);
      if (request === statusRequest.current) setRows(result);
    } catch (error) {
      if (request === statusRequest.current) setMessage(`读取识别状态失败：${userError(error)}`);
    }
  }, [desktop, ownerKind, ownerID]);

  useEffect(() => {
    const requestCounter = statusRequest;
    void load();
    return () => {
      cancelled.current = true;
      requestCounter.current++;
    };
  }, [load]);

  useEffect(() => {
    if (!busy || !enabled) return;
    let refreshing = false;
    const timer = window.setInterval(() => {
      if (refreshing) return;
      refreshing = true;
      void load().finally(() => { refreshing = false; });
    }, 700);
    return () => window.clearInterval(timer);
  }, [busy, enabled, load]);

  /**
   * 跑一轮识别。Go 侧每次只原子认领一页（LIMIT 1 + RETURNING），
   * 所以这里必须循环调用，直到某一轮既没成功也没失败为止。
   */
  const runAll = async () => {
    setBusy(true);
    setMessage("");
    cancelled.current = false;
    let done = 0;
    let failed = 0;
    try {
      for (let guard = 0; guard < 500; guard++) {
        if (cancelled.current) break;
        const counts = await runOCR();
        done += counts.done;
        failed += counts.failed;
        // 每轮刷新一次状态：界面要看到「页 n/总页」往前走，而不是只在结束时跳到结果。
        await load();
        if (counts.done + counts.failed === 0) break;
      }
      if (!cancelled.current) {
        setMessage(`识别结束：成功 ${done} 页${failed ? `，失败 ${failed} 页（原因见下方）` : ""}。`);
      }
    } catch (error) {
      if (!cancelled.current) setMessage(`识别中断：${userError(error)}`);
    } finally {
      setBusy(false);
    }
  };

  /**
   * 停止：只把前端循环停住不算「取消」——排队行仍是 queued，重开界面会继续跑。
   * 所以同时把这一条归属下排队中/识别中的页落成 cancelled。
   */
  const stopAll = async () => {
    cancelled.current = true;
    try {
      const count = await cancelOCR(ownerKind, ownerID);
      setMessage(count > 0 ? `已取消 ${count} 页（已识别的结果保留）。` : "没有可取消的页：当前没有排队或识别中的任务。");
      await load();
    } catch (error) {
      setMessage(cancelFailureText(userError(error)));
    }
  };

  const enqueueAll = async () => {
    setMessage("");
    try {
      for (const path of attachments) await enqueueOCR(ownerKind, ownerID, path, 1);
      await load();
      setMessage(`已把 ${attachments.length} 个附件加入识别队列。`);
    } catch (error) {
      setMessage(`入队失败：${userError(error)}`);
    }
  };

  const saveCorrection = async (row: OCRStatusRow) => {
    const key = `${row.relativePath}#${row.page}`;
    const value = draft[key] ?? row.correctedText;
    try {
      await saveOCRCorrection(ownerKind, ownerID, row.relativePath, row.page, value);
      setMessage(value.trim() ? "纠错已保存，检索用的就是这段文字。" : "已清除纠错，检索回到识别原文。");
      await load();
    } catch (error) {
      setMessage(`保存纠错失败：${userError(error)}`);
    }
  };

  if (!desktop || attachments.length === 0) return null;
  // 开关关闭时不假装能用：说明在哪儿开，而不是给一个点了没反应的按钮。
  if (!enabled) {
    return (
      <div className="mail-section" data-section="ocr" style={{ marginTop: 12 }}>
        <div className="mail-section-heading"><h3>附件文字识别</h3></div>
        <p className="ws-hint" style={{ margin: 0 }}>识别模块已关闭。可在设置的「功能模块与官方插件」中开启「本地图片文字识别」。</p>
      </div>
    );
  }

  return (
    <div className="mail-section" data-section="ocr" style={{ marginTop: 12 }}>
      <div className="mail-section-heading"><h3>附件文字识别</h3></div>
      <p className="ws-hint" style={{ margin: 0 }}>
        识别结果只用于检索与复制，<strong>不会回写正文</strong>。置信度不是准确率——
        实测中文会被认错（如「季度预算」被识别成「李度预算」），所以识别错了请直接改下面的文本。
      </p>
      <progress aria-label="附件识别进度" value={progress.finished} max={progress.total} />
      <p className="ws-hint" role="status" data-ocr-progress>{ocrProgressText(progress)}</p>
      {message ? <p className="ws-hint" role="status">{message}</p> : null}
      <div style={{ display: "flex", gap: 8 }}>
        <button type="button" className="ws-bordered" data-action="ocr-enqueue" disabled={busy} onClick={() => void enqueueAll()}>
          加入识别队列
        </button>
        <button type="button" className="ws-bordered" data-action="ocr-run" disabled={busy} onClick={() => void runAll()}>
          <BusyLabel busy={busy} idle="开始识别" busyText="识别中…" />
        </button>
        {busy ? <button type="button" className="ws-bordered" data-action="ocr-cancel" onClick={() => void stopAll()}>停止</button> : null}
      </div>
      {rows.length === 0 ? <p className="ws-hint">还没有识别记录。点「加入识别队列」再点「开始识别」。</p> : null}
      {rows.length > 0 ? (
        <ul className="ws-hint" aria-label="识别状态" style={{ margin: 0, paddingInlineStart: 18 }}>
          {rows.map((row) => {
            const key = `${row.relativePath}#${row.page}`;
            return (
              <li key={key}>
                <span>{row.relativePath.split("/").pop()} 第 {row.page} 页：{STATUS_LABEL[row.status]}</span>
                {row.status === "failed" && row.error ? <span>（{row.error}）</span> : null}
                {row.status === "done" ? (
                  <div style={{ display: "grid", gap: 4, marginTop: 4 }}>
                    <textarea
                      aria-label={`纠错：第 ${row.page} 页`}
                      rows={2}
                      value={draft[key] ?? row.correctedText}
                      placeholder={row.text.slice(0, 120)}
                      onChange={(event) => setDraft((old) => ({ ...old, [key]: event.target.value }))}
                    />
                    <span>
                      <button type="button" className="ws-md-note-link" onClick={() => void saveCorrection(row)}>保存纠错</button>
                      {row.hasCorrection ? "（检索当前用的是纠错文本）" : "（检索当前用的是识别原文）"}
                    </span>
                  </div>
                ) : null}
              </li>
            );
          })}
        </ul>
      ) : null}
    </div>
  );
}

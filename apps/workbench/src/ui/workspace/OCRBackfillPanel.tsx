/**
 * 「对已有附件补识别」面板（P1-1 入口 3）。
 *
 * 自动入队只覆盖新导入；老库、当初关着模块导入的、以及修好引擎后想重跑的，
 * 没有这个入口就永远补不上。批次节奏、续扫与停止条件在 domain/ocrBackfill.ts 里，
 * 那里有回归；本组件只做状态与呈现。
 *
 * 与识别面板同一口径：关闭模块时说明去哪开，不给点了没反应的按钮。
 */
import { useRef, useState } from "react";
import {cancelOCRAll, enqueueOCRBackfill, runOCR} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { backfillText, runOCRBackfill, stopOCRBackfill, type BackfillResult } from "../../domain/ocrBackfill";
import { userError } from "./userError";
import { BusyLabel } from "./BusyLabel";

interface Props {
  /** 识别模块开关：关闭时不入队、不识别。 */
  enabled: boolean;
  /**
   * 当前库目录。
   *
   * 续扫位置按库分开存：换一个库时沿用上一个库的位置会从中间开始扫，
   * 悄悄漏掉排在前面的素材——补识别不完整，而界面不会说。
   */
  dir: string;
}

/**
 * 续扫位置存在**模块级**而不是组件的 ref 里。
 *
 * 为什么：设置页切走再切回来，组件会重新挂载，ref 随之清空——
 * 那时「请再点一次接着补」又会变成从库头重扫，承诺再次落空。
 * 位置是「这台机器上这批补识别扫到哪了」，本来就该活得比一个组件久；
 * 进程退出后位置失效也无妨：下一个位置只是把已识别页再算一遍，
 * 不会覆盖任何结果（EnqueueOCR 只在 failed/cancelled 时重排）。
 */
const savedCursors = new Map<string, string>();
/** 测试与「从头开始」用：清掉保存的续扫位置（不传库目录就清空全部）。 */
export function resetBackfillCursor(dir?: string) {
  if (dir) savedCursors.delete(dir);
  else savedCursors.clear();
}
/** 测试用：读某个库当前保存的续扫位置。 */
export function currentBackfillCursor(dir: string) {
  return savedCursors.get(dir) ?? "";
}

export function OCRBackfillPanel({ enabled, dir }: Props) {
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<BackfillResult | null>(null);
  const [message, setMessage] = useState("");
  const cancelled = useRef(false);
  const desktop = inShell();

  // 浏览器体验没有识别引擎，也没有识别存储：不渲染这个入口。
  if (!desktop) return null;

  const io = {
    enqueue: (limit: number, cursor: string) => enqueueOCRBackfill(limit, cursor),
    run: () => runOCR(),
    cancelAll: () => cancelOCRAll(),
  };

  const start = async () => {
    setBusy(true);
    setMessage("");
    setResult(null);
    cancelled.current = false;
    try {
      const finished = await runOCRBackfill(io, {
        startCursor: currentBackfillCursor(dir),
        isCancelled: () => cancelled.current,
        onProgress: (progress) => setResult({ ...progress }),
      });
      // 扫到库尾时 Go 给的是空串，下一轮自然从头开始；中途停下则保留位置。
      savedCursors.set(dir, finished.cursor);
      setResult(finished);
      setMessage(
        finished.queued === 0 && finished.skipped > 0 && !finished.cancelled && !finished.truncated
          ? "没有需要补识别的页：已有的识别结果都还在。"
          : backfillText(finished),
      );
    } catch (error) {
      setMessage(`补识别中断：${userError(error)}`);
    } finally {
      setBusy(false);
    }
  };

  /**
   * 停止：只把前端循环停住不算取消——排队行仍是 queued，重开界面会接着跑。
   * 所以同时把全库排队中/识别中的页落成 cancelled。
   */
  const stop = async () => {
    cancelled.current = true;
    try {
      setMessage(await stopOCRBackfill(io));
    } catch (error) {
      setMessage(`取消失败：${userError(error)}`);
    }
  };

  return (
    <section data-group="ocr-backfill" className="ws-settings-card">
      <div className="ws-settings-card-head">
        <div>
          <h2>对已有附件补识别</h2>
          <p className="ws-hint">
            给库里已有的素材附件（图片与 PDF）逐页补做文字识别。已识别的页不会重做，
            已有人工纠错的结果也不会被覆盖。PDF 按页处理，每批入队少量页，随时可以停。
            <strong>笔记里粘贴的图片不在这里补</strong>：在笔记编辑器里打开附件识别即可。
            「停止」会取消<strong>全库</strong>排队中的识别（包括从单条内容里加入的任务），已完成的保留。
          </p>
        </div>
      </div>
      {!enabled ? (
        <p className="ws-hint" role="status">
          识别模块已关闭。可在上面的「功能模块与官方插件」中开启「本地图片文字识别」。
        </p>
      ) : (
        <>
          <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
            <button type="button" className="ws-bordered" data-action="ocr-backfill" disabled={busy} onClick={() => void start()}>
              <BusyLabel busy={busy} idle="开始补识别" busyText="补识别中…" />
            </button>
            {busy ? (
              <button type="button" className="ws-bordered" data-action="ocr-backfill-stop" onClick={() => void stop()}>
                停止
              </button>
            ) : null}
            {!busy && currentBackfillCursor(dir) ? (
              <button type="button" className="ws-bordered" data-action="ocr-backfill-restart" onClick={() => { resetBackfillCursor(dir); setResult(null); setMessage("已回到起点：下次点「开始补识别」会从库头重新扫一遍（已有的识别结果仍不会重做）。"); }}>
                从头开始
              </button>
            ) : null}
          </div>
          {result ? (
            <p className="ws-hint" role="status" data-ocr-backfill-progress>{backfillText(result)}</p>
          ) : null}
          {message ? <p className="ws-hint" role="status">{message}</p> : null}
        </>
      )}
    </section>
  );
}

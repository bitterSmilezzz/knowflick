/**
 * 批量补识别的编排（P1-1「对已有附件补识别」）。
 *
 * 为什么放在领域层：'按游标一批批推进、每批跑完再下一批、失败不阻塞、可取消' 是规则，
 * 不是界面细节。埋在组件里就只能靠点界面验证，而这条路径在浏览器体验里根本不触发
 * （没有桌面壳就没有识别引擎），等于没有回归。
 *
 * 入队与执行由调用方注入：Go 侧负责按页截断、去重与续扫位置，这里只决定批次节奏与停止条件。
 */
import type { OCRBackfillCounts } from "../shell/store";

export interface BackfillIo {
  /**
   * 入队一批，返回本次真正排进队列的页数与**续扫位置**。
   *
   * cursor 原样传给下一批：Go 侧从那里往后扫。每次都从库头扫的话，
   * 已完成的页每批都被重复计数，失败页每批都被重新排队——一份坏 PDF
   * 会让补识别原地打转，界面上永远停在「补识别中」。
   */
  enqueue(limit: number, cursor: string): Promise<OCRBackfillCounts>;
  /** 跑一轮识别，返回完成与失败页数。 */
  run(): Promise<{ done: number; failed: number }>;
  /**
   * 真正停住队列（把排队中/识别中的页落成 cancelled）。
   *
   * 只把前端循环停掉不算取消：排队行仍是 queued，重开界面会接着跑。
   */
  cancelAll(): Promise<number>;
}

export interface BackfillResult {
  queued: number;
  /** 本机没有识别引擎而跳过的附件数（不是「文件坏」）。 */
  engineMissing: number;
  skipped: number;
  done: number;
  failed: number;
  /** 读不出页数的附件数（PDF 损坏之类，与识别失败原因不同）。 */
  unreadable: number;
  /** 是否因调用方取消而提前结束。 */
  cancelled: boolean;
  /** 是否因为到达本次批数上限而停下（还有更多没扫，不会被静默吞掉）。 */
  truncated: boolean;
  /**
   * 停下时握在手里的续扫位置。
   *
   * 必须由调用方存起来再传回下一次：只把它留在函数里、下次从 "" 开始，
   * 就等于「请再点一次」却从头重扫——已完成页又被算一遍「跳过」、失败页又被重试，
   * 正是游标要修的那个毛病。
   */
  cursor: string;
}

/**
 * 一批一批地补：先入队，再把队列跑空，再接着下一批。
 *
 * 不一次性把整库排进队列：一份 200 页的 PDF 会先占满队列，用户点「停止」时
 * 面对的是一大坨待处理行；分批则每批结束都能看到进度、也能立刻停。
 *
 * 停止条件用 Go 返回的 hasMore，**不是**「这批排进 0 页」：库头已识别的前缀
 * 会让某一批排进 0 页，但后面还有没扫过的素材。用 0 页当终点会漏掉它们。
 */
export async function runOCRBackfill(
  io: BackfillIo,
  options: {
    batchPages?: number;
    maxBatches?: number;
    onProgress?: (result: BackfillResult) => void;
    isCancelled?: () => boolean;
    /** 上次停下时留下的续扫位置；空串等于从头开始。 */
    startCursor?: string;
  } = {},
): Promise<BackfillResult> {
  const batchPages = options.batchPages ?? 8;
  const maxBatches = options.maxBatches ?? 200;
  const result: BackfillResult = { queued: 0, engineMissing: 0, skipped: 0, done: 0, failed: 0, unreadable: 0, cancelled: false, truncated: false, cursor: options.startCursor ?? "" };
  let cursor = result.cursor;
  for (let batch = 0; batch < maxBatches; batch++) {
    if (options.isCancelled?.()) {
      result.cancelled = true;
      return result;
    }
    const counts = await io.enqueue(batchPages, cursor);
    // counts.cursor 由 Go 给：扫到库尾时是空串。
    result.queued += counts.queued;
    result.skipped += counts.skipped;
    result.unreadable += counts.unreadable;
    result.engineMissing += counts.engineMissing;
    result.failed += counts.enqueueFailed;
    cursor = counts.cursor;
    result.cursor = cursor;
    options.onProgress?.({ ...result });
    // 这一批什么都没排进去，就没有可跑的：直接看还有没有要扫的。
    // 老库里前一大段都识别过时，这个前缀可能连续好几批，白跑一次 run 也白搭一次往返。
    if (counts.queued > 0) {
      // 把刚排进去的这批跑空，再排下一批。
      for (let round = 0; round < batchPages * 4; round++) {
        if (options.isCancelled?.()) {
          result.cancelled = true;
          return result;
        }
        const ran = await io.run();
        result.done += ran.done;
        result.failed += ran.failed;
        options.onProgress?.({ ...result });
        if (ran.done + ran.failed === 0) break;
      }
    }
    // 「这批排进 0 页」不是终点：后面可能还有没扫过的素材。
    if (!counts.hasMore) {
      return result;
    }
  }
  // 到达批数上限但 Go 那边还有没扫的：显式标记，界面提示再点一次。
  // 静默截断的话，用户以为补完了；下一次点又从库头开始，
  // 已完成页被反复计数、失败页被反复重试——那正是游标要修的老毛病。
  result.truncated = true;
  return result;
}

/** 取消时把队列真正停住，并说明停了几页。 */
export async function stopOCRBackfill(io: Pick<BackfillIo, "cancelAll">): Promise<string> {
  const count = await io.cancelAll();
  return count > 0
    ? `已取消 ${count} 页（已识别的结果与人工纠错保留）。`
    : "没有可取消的页：当前没有排队或识别中的任务。";
}

/** 进度文案：入队与完成分开说，避免「已处理」把还没跑的字也算进去。 */
export function backfillText(result: BackfillResult): string {
  const parts = [`已入队 ${result.queued} 页`, `已识别 ${result.done} 页`];
  if (result.skipped) parts.push(`跳过 ${result.skipped} 页（已有结果）`);
  if (result.unreadable) parts.push(`${result.unreadable} 份读不出页数`);
  if (result.engineMissing) parts.push(`${result.engineMissing} 份因本机没有识别引擎而跳过`);
  if (result.failed) parts.push(`失败 ${result.failed} 页`);
  if (result.cancelled) parts.push("已停止");
  if (result.truncated) parts.push("本次只处理到上限，请再点一次接着补");
  return parts.join("，") + "。";
}

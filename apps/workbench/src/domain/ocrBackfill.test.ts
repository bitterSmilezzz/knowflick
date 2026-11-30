import { describe, expect, it, vi } from "vitest";
import { backfillText, runOCRBackfill, stopOCRBackfill } from "./ocrBackfill";

/**
 * 有状态的假件：按游标入队，run 每次消耗一页。
 *
 * 为什么不能写死 run 的返回值：真实 run 在队列空时返回 0，编排靠这个信号停内层循环。
 * 写死 done:1 会让内层循环一直跑到上限——测出来的数字是假件的产物，不是编排的行为。
 */
function io(
  batches: Array<{ queued: number; skipped?: number; unreadable?: number; engineMissing?: number; enqueueFailed?: number; hasMore: boolean }>,
  options: { cancelled?: () => boolean } = {},
) {
  let pending = 0;
  let step = 0;
  const cursors: string[] = [];
  const enqueue = vi.fn(async (limit: number, cursor: string) => {
    cursors.push(cursor);
    if (options.cancelled?.()) throw new Error("取消后不该再入队");
    const next = batches[Math.min(step, batches.length - 1)];
    step += 1;
    pending += next.queued;
    // 游标由「第几批」构成：假件只要保证传回的是上一批给的字符串即可。
    return {
      queued: limit < next.queued ? limit : next.queued,
      skipped: next.skipped ?? 0,
      unreadable: next.unreadable ?? 0,
      engineMissing: next.engineMissing ?? 0,
      enqueueFailed: next.enqueueFailed ?? 0,
      hasMore: next.hasMore,
      cursor: next.hasMore ? `batch-${step}` : "",
    };
  });
  const run = vi.fn(async () => {
    if (pending === 0) return { done: 0, failed: 0 };
    pending -= 1;
    return { done: 1, failed: 0 };
  });
  const cancelAll = vi.fn(async () => 3);
  return { enqueue, run, cancelAll, cursors };
}

describe("批量补识别编排", () => {
  it("一批排完后把队列跑空，再接着下一批", async () => {
    const fake = io([
      { queued: 3, hasMore: true },
      { queued: 2, hasMore: true },
      { queued: 0, hasMore: false },
    ]);
    const result = await runOCRBackfill(fake, { batchPages: 3 });
    expect(result.queued).toBe(5);
    expect(result.done).toBe(5);
    expect(result.cancelled).toBe(false);
  });

  it("把上一批的游标原样传给下一批（不从头重扫）", async () => {
    const fake = io([
      { queued: 2, hasMore: true },
      { queued: 1, hasMore: false },
    ]);
    await runOCRBackfill(fake, { batchPages: 2 });
    expect(fake.cursors).toEqual(["", "batch-1"]);
  });

  it("前缀全是已识别时也继续往下扫（不能把「这批排进 0 页」当终点）", async () => {
    const fake = io([
      { queued: 0, skipped: 10, hasMore: true },
      { queued: 2, hasMore: false },
    ]);
    const result = await runOCRBackfill(fake, { batchPages: 8 });
    expect(result.skipped).toBe(10);
    expect(result.queued).toBe(2);
    expect(result.done).toBe(2);
  });

  it("Go 说没有更多就结束，不空转", async () => {
    const fake = io([{ queued: 0, skipped: 4, hasMore: false }]);
    const result = await runOCRBackfill(fake, { batchPages: 4 });
    expect(result.queued).toBe(0);
    expect(result.skipped).toBe(4);
    expect(fake.run).not.toHaveBeenCalled();
  });

  it("取消后不再入队也不再跑", async () => {
    let stop = false;
    const fake = io(
      [
        { queued: 3, hasMore: true },
        { queued: 3, hasMore: true },
      ],
      { cancelled: () => stop },
    );
    const result = await runOCRBackfill(fake, {
      batchPages: 3,
      isCancelled: () => stop,
      onProgress: () => { stop = true; },
    });
    expect(result.cancelled).toBe(true);
    expect(fake.enqueue).toHaveBeenCalledTimes(1);
  });

  it("读不出页数与识别失败分开计数", async () => {
    const fake = io([{ queued: 2, unreadable: 1, enqueueFailed: 1, hasMore: true }, { queued: 0, hasMore: false }]);
    const result = await runOCRBackfill(fake, { batchPages: 2 });
    expect(result.unreadable).toBe(1);
    expect(result.failed).toBe(1);
    expect(result.done).toBe(2);
  });

  it("停止会把队列真正落库（不是只停前端循环）", async () => {
    const text = await stopOCRBackfill({ cancelAll: async () => 3 });
    expect(text).toContain("已取消 3 页");
    expect(text).toContain("人工纠错保留");
  });

  it("没有可取消的页时如实说明", async () => {
    expect(await stopOCRBackfill({ cancelAll: async () => 0 })).toContain("没有可取消的页");
  });

  it("到达批数上限时标记 truncated，并留下可续扫的位置", async () => {
    const fake = io([{ queued: 1, hasMore: true }]);
    const result = await runOCRBackfill(fake, { batchPages: 1, maxBatches: 2 });
    expect(result.truncated).toBe(true);
    // 关键：位置必须能交回调用方。只在函数里留着、下次从 "" 开始的话，
    // 「请再点一次接着补」就是假的——实际会从库头重扫。
    expect(result.cursor).not.toBe("");
    expect(backfillText(result)).toContain("请再点一次接着补");
  });

  it("把上次留下的位置接回来，从那里继续而不是从库头", async () => {
    const fake = io([{ queued: 1, hasMore: false }]);
    const result = await runOCRBackfill(fake, { batchPages: 1, startCursor: "saved-7" });
    expect(fake.cursors[0]).toBe("saved-7");
    // 扫到库尾：Go 给空串，调用方据此清掉保存的位置。
    expect(result.cursor).toBe("");
  });

  it("本机没有引擎的跳过与文件读不出分开说", () => {
    const text = backfillText({ queued: 0, engineMissing: 3, skipped: 0, done: 0, failed: 0, unreadable: 1, cancelled: false, truncated: false, cursor: "" });
    expect(text).toContain("3 份因本机没有识别引擎而跳过");
    expect(text).toContain("1 份读不出页数");
  });

  it("进度文案把入队、完成、跳过、读不出页数分开说", () => {
    const text = backfillText({ queued: 5, skipped: 2, done: 4, failed: 1, unreadable: 2, engineMissing: 0, cancelled: true, truncated: false, cursor: "" });
    expect(text).toContain("已入队 5 页");
    expect(text).toContain("已识别 4 页");
    expect(text).toContain("跳过 2 页");
    expect(text).toContain("2 份读不出页数");
    expect(text).toContain("失败 1 页");
    expect(text).toContain("已停止");
  });
});

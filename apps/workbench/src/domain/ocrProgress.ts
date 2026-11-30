/**
 * 识别进度（P1-1：「排队中 → 识别中（页 n/总页）→ 已识别 / 失败」）。
 *
 * 每页一行状态，总页数就是附件页数（本切片单张图片固定 1 页）。
 * 已终结 = done / failed / cancelled：取消过的页也算终结，否则用户按了停止、
 * 进度条永远停在半路。running 单独计数，用来区分「在跑」与「在排队」。
 */
export interface OCRProgress {
  total: number;
  done: number;
  failed: number;
  cancelled: number;
  running: number;
  queued: number;
  unqueued: number;
  finished: number;
}

export function ocrProgress(total: number, rows: ReadonlyArray<{ status: string }>): OCRProgress {
  const progress: OCRProgress = { total, done: 0, failed: 0, cancelled: 0, running: 0, queued: 0, unqueued: total - rows.length, finished: 0 };
  for (const row of rows) {
    if (row.status === "done") progress.done += 1;
    else if (row.status === "failed") progress.failed += 1;
    else if (row.status === "cancelled") progress.cancelled += 1;
    else if (row.status === "running") progress.running += 1;
    else progress.queued += 1;
  }
  progress.finished = progress.done + progress.failed + progress.cancelled;
  return progress;
}

/** 进度条文案。总数不会为 0 时调用（面板在没有附件时根本不渲染）。 */
export function ocrProgressText(progress: OCRProgress): string {
  if (progress.total === 0) return "还没有识别记录。";
  return `已处理 ${progress.finished}/${progress.total} 页：成功 ${progress.done}、失败 ${progress.failed}、取消 ${progress.cancelled}；未入队 ${progress.unqueued}、排队 ${progress.queued}、识别中 ${progress.running}。`;
}

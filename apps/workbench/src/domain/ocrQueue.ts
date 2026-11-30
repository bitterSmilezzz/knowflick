/**
 * 图片导入后是否自动入队识别（P1-1 入口 1）。
 *
 * 三条都必须满足：在桌面壳里（浏览器体验没有识别存储）、这张素材确实落了
 * 附件文件（浏览器把图片内嵌成 data URL，没有 mediaPath）、识别模块开着。
 * 抽成纯函数是为了能被断言——埋进导入分支里就只能靠真机碰运气。
 */
export function shouldAutoEnqueueOCR(options: {
  inShell: boolean;
  mediaPath: string | null | undefined;
  ocrEnabled: boolean;
}): boolean {
  if (!options.inShell) return false;
  if (options.ocrEnabled !== true) return false;
  const path = options.mediaPath;
  return typeof path === "string" && path.length > 0;
}

/** 入队失败不阻塞导入：返回给调用方记日志用的说明，而不是抛出。 */
export function autoEnqueueFailure(name: string, reason: string): string {
  return `图片识别入队跳过：${name}（${reason}）`;
}

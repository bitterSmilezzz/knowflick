/**
 * 批量导入的**循环骨架**（批 2-C2 第二十一步）。
 *
 * 这一步搬的是 Workspace 里最后一段「结构性」代码：逐文件 for 循环 + 进度提示 +
 * 逐文件保住已导入内容的 try/catch。它本身不碰库，因此可以整体注入依赖后搬走——
 * 剩下留在 Workspace 的只有真正读写库的 `importOneFile`。
 *
 * 为什么顺序与「一次只提示一条」值得钉住：
 *  · 进度提示必须在**处理该文件之前**发出（先说「正在导入第 2/3 个」再干活），
 *    否则用户看到的是「做完第 1 个才说第 1 个」；
 *  · 文案是「当前序号/总数：文件名」，序号从 1 开始（用户不数 0）；
 *  · 任何单个文件失败都不能中断整批——这一条已在 importOneSafely 里，这里只负责串起来。
 */
import { importOneSafely, type ImportOutcome } from "./importReport";

/** 进度提示文案：`正在导入 2/3：b.md`。序号从 1 开始。 */
export function importProgressText(index: number, total: number, name: string): string {
  return `正在导入 ${index + 1}/${total}：${name}`;
}

export interface ImportBatchPorts<F> {
  /** 发进度提示（真实实现是 setNotice）。 */
  notify: (text: string) => void;
  /** 处理单个文件；失败由本函数兜住，不抛。 */
  importOne: (file: F) => Promise<void>;
}

/**
 * 跑完一整批文件，返回累计结果。
 *
 * **不会抛出**：单文件失败由 importOneSafely 记入 `failed`，循环继续。
 * 若这里改用 try/catch 包整批，一个坏文件会让后面所有文件都不再被尝试，
 * 而用户只会看到「导入中断」。
 */
export async function runImportBatch<F extends { name: string }>(
  files: F[],
  outcome: ImportOutcome,
  ports: ImportBatchPorts<F>,
): Promise<ImportOutcome> {
  const total = files.length;
  for (const [index, file] of files.entries()) {
    // 先提示、再处理：用户先看到「正在导入第 N 个」，不会反过来。
    ports.notify(importProgressText(index, total, file.name));
    await importOneSafely(file, outcome, ports.importOne);
  }
  return outcome;
}

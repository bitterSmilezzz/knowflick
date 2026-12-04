/**
 * 批量导入的**结果汇总与回执文案**（批 2-C2 第二十步）。
 *
 * 抽的三段都是产品承诺，改错只改变用户看到什么、不会报错：
 *  1. **单文件失败不中断整批**——一个坏文件不该让整批停掉，也不该吞掉已经导入的；
 *  2. 回执分三类（已导入 / 内容相同跳过 / 失败），且**全失败时说法不同**——
 *     「没有文件导入成功：逐个列原因」与「已导入 3 条；1 个失败」是两种情形，不能共用一句；
 *  3. 失败清单必须带原因，否则用户只知道失败、不知道下一步做什么。
 *
 * 原来的实现把这几段拼在 setNotice / setError 的调用里，断言无从下手。
 */

export interface ImportOutcome {
  ok: string[];
  skipped: string[];
  failed: Array<{ name: string; reason: string }>;
  nearDupeHints: string[];
}

/** 一次导入的初始累计器。 */
export function emptyImportOutcome(): ImportOutcome {
  return { ok: [], skipped: [], failed: [], nearDupeHints: [] };
}

/**
 * 跑一个文件并把结果并入累计器：**任何单个失败都只记一条，不抛出**。
 *
 * 为什么在这里兜住而不是让调用方 try：若把 try/catch 留在循环外，一个文件失败会
 * 让整批停下，已经导入的内容虽在库里、但回执不会说明「还有几个没试」——用户只会看到「导入中断」。
 * reason 用与 UI 一致的口径：`err.message`（Error）或 String(err)。
 */
export async function importOneSafely<F extends { name: string }>(
  f: F,
  outcome: ImportOutcome,
  importOne: (f: F) => Promise<void>,
): Promise<void> {
  try {
    await importOne(f);
  } catch (err) {
    outcome.failed.push({ name: f.name, reason: err instanceof Error ? err.message : String(err) });
  }
}

/** 失败清单文案：每个都带原因，用户才知道下一步。 */
export function failedReasonList(failed: Array<{ name: string; reason: string }>): string {
  return failed.map((f) => `${f.name}（${f.reason}）`).join("；");
}
/**
 * 回执的三段文案 + 「是否算全失败」的判定。
 *
 * 全失败（一个都没成、也没跳过）时**不能说「已导入 0 条」**：那读起来像完成了，
 * 而这批文件其实一个都没进来，必须改成「没有文件导入成功：逐个列原因」。
 */
export function importReceipt(outcome: ImportOutcome): {
  allFailed: boolean;
  summary: string;
  failedList: string;
} {
  const { ok, skipped, failed } = outcome;
  const parts: string[] = [];
  if (ok.length) parts.push(`已导入 ${ok.length} 条`);
  if (skipped.length) parts.push(`${skipped.length} 个与库里内容相同已跳过`);
  if (failed.length) parts.push(`${failed.length} 个失败`);
  return {
    allFailed: !ok.length && !skipped.length && failed.length > 0,
    summary: parts.join("；") || "没有需要导入的文件",
    failedList: failedReasonList(failed),
  };
}

/** 近似重复提示的整句（只提示、不自动删）。 */
export function nearDupeNotice(hints: string[]): string | null {
  if (!hints.length) return null;
  return `疑似近似重复（未自动删除，请确认）：${hints.join("；")}`;
}

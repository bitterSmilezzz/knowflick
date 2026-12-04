/**
 * 文档导入的**入口决策**（批 2-C2 第二十六步）。
 *
 * 抽的是文档分支里「还没碰 IO 就该定下来的事」：模块开关是否放行、走哪条写入路径。
 * 三条都是产品口径，改错不会报错、只会静默改变行为：
 *
 *  1. **文档解析模块关闭时必须拒绝**（T09）。这不是「把按钮藏起来」——
 *     执行层要真的拒绝并告诉用户怎么开启；否则用户在模块关闭时仍能导入文档，
 *     等于开关没生效。
 *  2. **只有桌面端 + PDF/DOCX/PPTX 保留原件**（`shouldRetainOriginal`）：
 *     保留原件走 `importDocument`（同一个事务里写素材、原件与分段索引），
 *     其余走「先建素材行、再按 contentHash 判重」那条路径。
 *  3. 两条路径的**登记时机不同**（保留原件在 `importDocument` 成功后登记；
 *     内容哈希路径在 `updateMaterial` 成功后登记），所以路径必须显式判出来，
 *     不能让调用方猜。
 */
import { shouldRetainOriginal } from "./importPolicy";

/** 文档解析模块关闭时的中文原因（含下一步怎么做）。 */
export const DOC_EXTRACTOR_DISABLED_MESSAGE =
  "文档解析模块已关闭（设置 → 模块管理）。请重新启用「本地文档大纲与切片解析器」后再导入文档。";

export type DocImportPlan =
  /** 保留原件并分段（桌面端 + PDF/DOCX/PPTX）。 */
  | { kind: "retained" }
  /** 不保留原件：建素材行后按 contentHash 判重。 */
  | { kind: "material-only" };

/**
 * 模块关闭时抛出（中文原因含下一步）。**调用时机必须与原实现一致**：
 *
 * 原实现是「先 `await f.arrayBuffer()` 读字节、再判开关」。
 * 若把这一步提前到读字节之前，「模块关闭 + 文件读不出来」时用户看到的错误会从
 * 「读文件失败」变成「模块已关闭」——那是**错误优先级的改变**，不是等价重构。
 * 所以本函数单独暴露，由调用点在原来的位置调用。
 */
export function assertDocExtractorEnabled(docExtractorEnabled: boolean): void {
  if (!docExtractorEnabled) throw new Error(DOC_EXTRACTOR_DISABLED_MESSAGE);
}

/**
 * 判定文档该走哪条路径（**不含模块开关**——那一步由 assertDocExtractorEnabled 单独负责）。
 *
 * 两条路径的登记时机不同，所以必须显式判出来，不能让调用方猜。
 */
export function planDocImport(input: { name: string; inShell: boolean }): DocImportPlan {
  return shouldRetainOriginal(input.name, input.inShell) ? { kind: "retained" } : { kind: "material-only" };
}

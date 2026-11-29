/**
 * 网页快照的选取与说明文案（P1-2）。
 *
 * 为什么放在领域层：'取最新一条快照' 与 '没有快照时怎么解释' 是规则，
 * 不是渲染细节；而这条路径在浏览器体验下不触发（没有桌面壳就没有快照），
 * 埋在组件里等于没有回归。
 */

export interface SnapshotSummary {
  materialId: string;
  capturedAt: number;
}

/** 一条素材的最新快照；没有则返回 null。多次抓取会留下多条，展示取最新。 */
export function latestSnapshotOf<T extends SnapshotSummary>(all: readonly T[], materialId: string): T | null {
  let latest: T | null = null;
  for (const item of all) {
    if (item.materialId !== materialId) continue;
    if (!latest || item.capturedAt > latest.capturedAt) latest = item;
  }
  return latest;
}

/**
 * 没有快照时要说清原因，不能只显示一句「无」。
 *
 * 手动粘贴的正文从来没有抓取过程——那条素材本来就不存在「当时原文」，
 * 与「抓过但没存下」是两回事，用户需要能分辨。
 */
export function snapshotAbsenceReason(sourceUrl: string | null | undefined): string {
  return sourceUrl
    ? "这条素材还没有快照。快照在「抓取正文」成功时保存；手动粘贴的正文没有抓取过程，因此没有可信的当时原文。"
    : "这条素材没有来源网址，不适用网页快照。";
}

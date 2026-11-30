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

/** 字节数文案：小于 1 MB 用 KB，否则用 MB。避免「0.00 MB」这种没有信息量的预告。 */
export function formatSnapshotBytes(bytes: number): string {
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + " KB";
  return (bytes / 1024 / 1024).toFixed(1) + " MB";
}

/**
 * 快照删除按钮的两段文案。
 *
 * 为什么不是组件里的一行三元：'删之前就要说清释放多少' 是规则，而且这条路径在
 * 浏览器体验下不触发（没有桌面壳就没有快照），埋在组件里等于没有回归。
 * 只在删完的回执里报释放字节，用户是按下去才知道代价，那不叫确认。
 */
export function snapshotDeleteLabel(
  snapshot: { capturedAt: number; bytes: number; missing: boolean },
  armed: boolean,
  locale = "zh-CN",
): string {
  const day = new Date(snapshot.capturedAt).toLocaleDateString(locale);
  if (snapshot.missing) {
    // 正文文件已经不在：这条只剩一行记录，没有占用可释放，别承诺「释放」。
    return armed ? "再点一次删除这条记录（不可撤销）" : "删除 " + day + " 的快照记录";
  }
  const size = formatSnapshotBytes(snapshot.bytes);
  // 快照删掉就再也拿不回来（原页可能已改版或消失），所以确认态必须明说不可撤销。
  return armed
    ? "再点一次删除（不可撤销；将释放 " + size + "，不影响笔记正文）"
    : "删除 " + day + " 的快照（" + size + "）";
}

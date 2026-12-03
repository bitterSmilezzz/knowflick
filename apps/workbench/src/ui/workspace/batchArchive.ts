/**
 * 批量归档的范围规则（批 2-C2 第五步）。
 *
 * 为什么单独抽：这段逻辑只有一条真正的规则，但它是**有边界**的——
 *   · 只看被选中的（不是全库）；
 *   · 只归档仍处于 `inbox` 的；已处理/已归档的再次点归档不该被「重新计算」一次
 *     （落一次盘、改一次 updatedAt，等于把归档时间往后推，历史会失真）；
 *   · 返回值是**要写成什么**，不是「写了没有」——调用方只管写盘。
 *
 * 抽成纯函数之后，这条边界第一次有了断言。
 */
import type { RawMaterial } from "../../shell/store";

export function archiveTargets(
  materials: readonly RawMaterial[],
  selected: ReadonlySet<string>,
  now: number,
): RawMaterial[] {
  const targets: RawMaterial[] = [];
  for (const material of materials) {
    if (!selected.has(material.id)) continue;
    // 只有仍在收件箱的才需要归档；其余原样跳过（不刷新 updatedAt）。
    if (material.inboxStatus !== "inbox") continue;
    targets.push({ ...material, inboxStatus: "processed", updatedAt: now });
  }
  return targets;
}

/**
 * 调用方的处置决定（抽出来才有断言，见同名 .test.ts）。
 *
 * 抽它的原因：`targets.length === 0` 时有三种**不同**的用户处境，处理方式不能一样——
 *   · 没选任何东西：什么都不做（用户只是点了下按钮）；
 *   · 选了但都已在归档区：清选择 + 明确说明，否则用户会反复点而不知道为什么不生效；
 *   · 选了且有可归档的：正常归档。
 * 原实现三种都走同一个 `return`，第二种就成了静默失败。
 */
export type ArchiveDisposition =
  | { kind: "none" }
  | { kind: "all-already-archived"; selected: number }
  | { kind: "archive"; selected: number; targets: RawMaterial[] };

export function archiveDisposition(
  materials: readonly RawMaterial[],
  selected: ReadonlySet<string>,
  now: number,
): ArchiveDisposition {
  const targets = archiveTargets(materials, selected, now);
  if (targets.length > 0) {
    return { kind: "archive", selected: selected.size, targets };
  }
  if (selected.size === 0) return { kind: "none" };
  return { kind: "all-already-archived", selected: selected.size };
}

/** 这一处境该给用户的提示；null 表示不必提示。 */
export function archiveNotice(disposition: ArchiveDisposition): string | null {
  if (disposition.kind === "archive") return `已归档 ${disposition.targets.length} 条素材`;
  if (disposition.kind === "all-already-archived") {
    return `所选 ${disposition.selected} 条素材都已在归档区，无需处理。`;
  }
  return null;
}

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

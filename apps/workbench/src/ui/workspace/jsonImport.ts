/**
 * JSON 备份的**执行**部分（批 2-C2 第二十三步）。
 *
 * 为什么还要抽这一层：上一版只把**分派判定**（`planJsonBackup`）抽走了，
 * 断言也只覆盖「plan 的形状」。但那次真正的 bug 出在**调用点**——
 * 见到 cards 就只导卡片、丢掉 materials；若调用点再这么写，plan 的断言仍会全绿。
 * 所以这里把「拿到 plan 之后怎么导」也变成可测单元，
 * 断言直接查**两种写入各被调用几次**、**两类标题是否都进 ok**。
 *
 * 顺序与原实现逐字一致：先导素材、再导卡片；只有素材时到此为止
 * （**不能抛「须包含卡片数组」**——素材已经进库，同一份文件不该既报成功又报失败）。
 */
import { isBackupMaterialValid, type JsonBackupPlan } from "./importPolicy";
import type { KnowledgeCard } from "../../domain/card";
import type { RawMaterial } from "../../domain/dto";

export interface JsonImportPorts {
  /** 写入一条素材（真实实现是 updateMaterial）。类型与它一致，调用方不必 as。 */
  updateMaterial: (material: RawMaterial) => Promise<void>;
  /** 写入一张卡片（真实实现是 updateCard）。 */
  updateCard: (card: KnowledgeCard) => Promise<void>;
  /**
   * 卡片解析（真实实现是 cardFromJson）。
   *
   * **返回类型就用真实卡片类型**：`cardFromJson` 从不返回 null（非对象时直接抛
   * 「卡片不是对象」），所以这里不该写成 `| null`——那会逼调用点加 `!c` 这类死判断，
   * 也会让 `updateCard` 的实参需要 `as` 强制转换。
   */
  parseCard: (raw: unknown) => KnowledgeCard;
}

/**
 * 按 plan 执行导入，把成功的标题追加进 `ok`。
 *
 * 抛出条件（与原实现一致）：素材行缺 id/正文/标题 → 「备份素材格式无效」；
 * 卡片缺标题或正文 → 「卡片缺少标题或正文」；plan 为 invalid → 「JSON 文件须包含卡片数组」。
 */
export async function applyJsonBackup(
  plan: JsonBackupPlan,
  ok: string[],
  ports: JsonImportPorts,
): Promise<void> {
  if (plan.kind === "invalid") throw new Error("JSON 文件须包含卡片数组");
  // 先导素材（仅 workspace 有），再导卡片——顺序与原实现逐字一致。
  if (plan.kind === "workspace") {
    for (const m of plan.materials) {
      if (!isBackupMaterialValid(m)) throw new Error("备份素材格式无效");
      // isBackupMaterialValid 是类型谓词，通过后 m 就是 RawMaterial，无需窄化 cast。
      await ports.updateMaterial({ ...m, mediaSizeBytes: m.mediaSizeBytes || 0 });
      ok.push(m.title);
    }
    // 只有素材、没有卡片：到此为止（见文件头最后一段）。
    if (!plan.cards) return;
    await importCards(plan.cards, ok, ports);
    return;
  }
  await importCards(plan.cards, ok, ports);
}

/** 卡片循环（两处共用，避免「只导一路」这类分叉再次出现）。 */
async function importCards(cards: unknown[], ok: string[], ports: JsonImportPorts): Promise<void> {
  for (const item of cards) {
    const c = ports.parseCard(item);
    // 与原实现逐字一致：cardFromJson 从不返回 null，所以不判 !c。
    if (!c.headline || !c.details) throw new Error("卡片缺少标题或正文");
    await ports.updateCard(c);
    ok.push(c.headline);
  }
}

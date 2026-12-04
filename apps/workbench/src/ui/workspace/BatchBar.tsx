/**
 * 中栏的批量操作栏（批 2-C2 第二十七步，中栏列表的第一块）。
 *
 * 搬的是**整段内联 JSX**，包含「已选 N」、批量归档 / 导出 / 标记已复习 / 收藏 /
 * 设置统一分类（含输入框与确认、取消）以及退出批量选择。
 *
 * 三条不变量（都靠**逐字保留选择器**守住，冒烟与样式表盯着它们）：
 *  · `data-batch-count`（`workspace_ui_smoke.mjs` 读它核对「已选 N」）；
 *  · `ws-batch-bar`（`workspace.css` 的布局选择器）；
 *  · 各按钮的 `aria-label` 逐字不变——冒烟按标签找按钮，改一个字就找不到。
 *
 * 状态仍归调用方：`batchCards` / `batchMaterials` / `batchCategory` 与全部动作都以 props 传入。
 */
import type { KnowledgeCard } from "../../domain/card";
import type { RawMaterial } from "../../domain/dto";
import { Icon } from "./Icon";

export interface BatchBarProps {
  batchCards: KnowledgeCard[];
  batchMaterials: RawMaterial[];
  batchCategory: string | null;
  loading: boolean;
  busy: boolean;
  /** 批量归档（仅素材）。 */
  onArchiveSelected: () => void;
  /** 导出选中内容；参数是条数，供调用方组回执文案。 */
  onExportSelected: (count: number) => void;
  /**
   * 对选中卡片批量执行一次改动。**整段原样传进来**：标签文案（「标记为已复习」「收藏」
   * 「归类到「X」」）与 mutate 表达式（seenAt / favoritedAt / category）都留在搬走的 JSX 里，
   * 不在调用点重写——否则最容易改掉的是用户看到的字或日期逻辑。
   */
  onRunOnSelectedCards: (label: string, mutate: (card: KnowledgeCard) => KnowledgeCard) => void;
  /** 设置 / 清空「统一分类」的输入值（null 表示取消输入状态）。 */
  onSetCategory: (value: string | null) => void;
  /** 退出批量选择（清空选中并收起输入状态）。 */
  onExitBatch: () => void;
}

export function BatchBar({
  batchCards, batchMaterials, batchCategory, loading, busy,
  onArchiveSelected, onExportSelected, onRunOnSelectedCards, onSetCategory, onExitBatch,
}: BatchBarProps) {
  return (
        <div className="ws-batch-bar" role="group" aria-label="批量操作">
          <span className="ws-batch-count" data-batch-count>
            {batchCards.length > 0
              ? `已选 ${batchCards.length} 张卡片`
              : `已选 ${batchMaterials.length} 条素材`}
          </span>
          <div className="ws-batch-actions">
            {batchMaterials.length > 0 && batchCards.length === 0 ? (
              <button
                className="ws-bordered"
                aria-label="批量归档素材"
                disabled={loading || busy}
                onClick={() => void onArchiveSelected()}
              >
                    归档
              </button>
            ) : null}
            <button
              className="ws-bordered"
              aria-label="导出选中内容"
              disabled={loading || busy}
              onClick={() => {
                // 复用整库导出的同一套生成逻辑，只是把范围收窄到选中项，
                // 避免出现第二套导出格式。
                onExportSelected(batchMaterials.length + batchCards.length);
              }}
            >
              导出选中
            </button>
            <button
              className="ws-bordered"
              aria-label="标记为已复习"
              disabled={loading || busy}
              onClick={() => void onRunOnSelectedCards("标记为已复习", (card) => ({
                ...card, seenAt: card.seenAt ?? Date.now(),
              }))}
            >
              标记已复习
            </button>
            <button
              className="ws-bordered"
              aria-label="收藏选中卡片"
              disabled={loading || busy}
              onClick={() => void onRunOnSelectedCards("收藏", (card) => ({
                ...card, isFavorite: true, favoritedAt: card.favoritedAt ?? Date.now(),
              }))}
            >
              收藏
            </button>
            {batchCards.length === 0 ? null : batchCategory === null ? (
              <button
                className="ws-bordered"
                aria-label="设置统一分类"
                disabled={loading || busy}
                onClick={() => onSetCategory(batchCards[0]?.category || "")}
              >
                设分类
              </button>
            ) : (
              <span className="ws-batch-input">
                <input
                  autoFocus
                  aria-label="统一分类名称"
                  placeholder="分类名称"
                  value={batchCategory}
                  onChange={(event) => onSetCategory(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === "Enter") {
                      event.preventDefault();
                      const category = batchCategory.trim();
                      if (category) void onRunOnSelectedCards(`归类到「${category}」`, (card) => ({ ...card, category }));
                      else onSetCategory(null);
                    } else if (event.key === "Escape") {
                      event.preventDefault();
                      onSetCategory(null);
                    }
                  }}
                />
                <button
                  className="ws-primary"
                  aria-label="确认设置分类"
                  disabled={loading || busy || !batchCategory.trim()}
                  onClick={() => {
                    const category = batchCategory.trim();
                    if (category) void onRunOnSelectedCards(`归类到「${category}」`, (card) => ({ ...card, category }));
                    else onSetCategory(null);
                  }}
                >
                  应用
                </button>
                <button className="ws-icon-button" aria-label="取消设置分类" disabled={loading || busy} onClick={() => onSetCategory(null)}>
                  <Icon name="close" size={14} />
                </button>
              </span>
            )}
            <button
              className="ws-icon-button"
              aria-label="退出批量选择"
              title="退出批量选择"
              disabled={loading || busy}
              onClick={() => { onExitBatch(); onSetCategory(null); }}
            >
              <Icon name="close" size={14} />
            </button>
          </div>
        </div>
  );
}

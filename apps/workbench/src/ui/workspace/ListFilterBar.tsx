/**
 * 中栏列表的筛选条（批 2-C2 第二十九步，中栏第三块）。
 *
 * 搬的是**整段内联 JSX**：类型页签（全部 / 素材 / 知识卡 / 笔记 / 订阅）、
 * 知识库下拉（仅在已有知识库时出现）与右侧的「最近更新」标记。
 *
 * 四条不变量（都靠**逐字保留**选择器与文案守住）：
 *  · `className="ws-filter-tabs"` 且页签必须是其中的 `button`——
 *    `note_retrieval_smoke` 与 `workspace_ui_smoke` 都按 `'.ws-filter-tabs button'` 找页签；
 *  · 页签的**可见文案**逐字不变（「全部」「素材」「知识卡」「笔记」「订阅」）——
 *    冒烟是按 `textContent.trim()` 精确匹配的，改一个字就找不到那个页签；
 *  · 选中态用 `aria-pressed`（不是 class）——样式表按它高亮，冒烟不复位就不用它；
 *  · `select[aria-label="按知识库筛选"]` 逐字不变（`note_retrieval_smoke` 直接选它）。
 *
 * **页签顺序与注释里的原因一并原样保留**：笔记进全局检索是 T13（G01）的修复点，
 * 订阅是「来源」维度而非内容类型——这两条注释是后来人判断「能不能删掉某一项」的唯一依据。
 */
import type { KnowledgeBase } from "../../domain/note";

/** 类型页签的取值域（与 `Workspace` 的 `source` 状态一致）。 */
export const LIST_SOURCE_TABS = [
  ["all", "全部"],
  ["material", "素材"],
  ["card", "知识卡"],
  // T13（G01）：笔记进入全局检索——长文笔记里的结论此前搜不到。
  ["note", "笔记"],
  // 订阅是「来源」维度，不是内容类型；单独一项便于清理自动收进来的内容。
  ["subscription", "订阅"],
] as const;

export interface ListFilterBarProps {
  /** 当前类型页签。 */
  source: string;
  onSourceChange: (source: string) => void;
  /** 当前知识库范围（空串 = 全部）。 */
  kbScope: string;
  onKbScopeChange: (scope: string) => void;
  knowledgeBases: KnowledgeBase[];
}

export function ListFilterBar({
  source, onSourceChange, kbScope, onKbScopeChange, knowledgeBases,
}: ListFilterBarProps) {
  return (
            <div className="ws-list-controls">
              <div className="ws-filter-tabs">
                {LIST_SOURCE_TABS.map(([id, label]) => (
                  <button key={id} aria-pressed={source === id} onClick={() => onSourceChange(id)}>
                    {label}
                  </button>
                ))}
              </div>
              {knowledgeBases.length > 0 ? (
                <label className="ws-kb-scope">
                  <span>知识库</span>
                  <select
                    aria-label="按知识库筛选"
                    value={kbScope}
                    onChange={(e) => onKbScopeChange(e.target.value)}
                  >
                    <option value="">全部</option>
                    {knowledgeBases.map((k) => (
                      <option key={k.id} value={k.id}>{k.name}</option>
                    ))}
                  </select>
                </label>
              ) : null}
              <span>最近更新</span>
            </div>
  );
}

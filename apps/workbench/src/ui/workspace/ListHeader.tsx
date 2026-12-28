/**
 * 中栏列表头（批 2-C2 第二十八步，中栏列表的第二块）。
 *
 * 搬的是**整段内联 JSX**：标题行（标签或库名 + 条数）、搜索框、清除搜索、
 * 快捷键提示，以及下拉的「最近搜索」（含逐条删除与清空）。
 *
 * 四条不变量（都靠**逐字保留**选择器与文案守住，改一个字就报红）：
 *  · `className="ws-search"` 里必须有 `input`——5 套冒烟都用 `.ws-search input` 取搜索框
 *    （`workspace_ui_smoke` / `scale_ui_smoke` / `source_matrix_smoke` / `taste_usability_gate`）；
 *  · `aria-label="搜索知识库"` 逐字不变——`desktop_interaction_smoke` 按它断言「/ 聚焦搜索」，
 *    `usability_journey_smoke` 按它断言 Tab 能到达搜索框；
 *  · `ws-search-history` 与其中 `li` 的条数被 `workspace_ui_smoke` 直接数；
 *  · `aria-label="清除搜索"` 登记在 `check_doc_consistency.py` 的 EVIDENCE_MAP（`clear-search`）。
 *
 * 状态仍归调用方：`query` / `searchHistory` / 展开态与全部动作都以 props 传入。
 * `onBlur` 的「焦点还在本容器里就不收」判断**必须留在这里**：它依赖具体 DOM 边界，
 * 外移到调用方会让「点历史项时先收面板」重新出现（原冒烟就是查这个）。
 */
import type { RefObject } from "react";
import { Icon } from "./Icon";
import { confirmDialog } from "./AppDialog";

export interface ListHeaderProps {
  /** 标题：标签优先，否则当前集合名。 */
  title: string;
  /** 标题右侧的条数（筛选后的条数，不是总数）。 */
  count: number;
  query: string;
  onQueryChange: (value: string) => void;
  searchRef: RefObject<HTMLInputElement | null>;
  /** 「最近搜索」是否展开。 */
  historyOpen: boolean;
  onHistoryOpenChange: (open: boolean) => void;
  searchHistory: string[];
  /**
   * 搜索框右侧的快捷键提示。**由调用方算好传入**，组件不读 `navigator.platform`——
   * 直接读会让组件在 vitest 的 node 环境里不可测（那里没有 navigator.platform）。
   */
  searchHint: string;
  onRememberSearch: (term: string) => void;
  onForgetSearch: (term: string) => void;
  onClearSearchHistory: () => void;
}

export function ListHeader({
  title, count, query, onQueryChange, searchRef,
  historyOpen, onHistoryOpenChange, searchHistory, searchHint,
  onRememberSearch, onForgetSearch, onClearSearchHistory,
}: ListHeaderProps) {
  return (
            <div className="ws-list-head">
              <div className="ws-list-title">
                <h1>{title}</h1>
                <span>{count} 条</span>
              </div>
              <div
                className="ws-search-wrap"
                onBlur={(event) => {
                  if (event.currentTarget.contains(event.relatedTarget as Node | null)) return;
                  onHistoryOpenChange(false);
                  onRememberSearch(query);
                }}
              >
                <label className="ws-search">
                  <Icon name="search" />
                  <input
                    ref={searchRef}
                    aria-label="搜索知识库"
                    placeholder="搜索标题、正文、发件人或标签"
                    value={query}
                    onFocus={() => onHistoryOpenChange(true)}
                    onChange={(e) => onQueryChange(e.target.value)}
                    onKeyDown={(event) => {
                      if (event.key !== "Enter") return;
                      event.preventDefault();
                      onRememberSearch(query);
                    }}
                  />
                  {query ? (
                    <button type="button" aria-label="清除搜索" onClick={() => onQueryChange("")}>
                      <Icon name="close" size={14} />
                    </button>
                  ) : (
                    <kbd>{searchHint}</kbd>
                  )}
                </label>
                {historyOpen && searchHistory.length > 0 ? (
                  <div className="ws-search-history" role="group" aria-label="最近搜索">
                    <div className="ws-search-history-head">
                      <span>最近搜索</span>
                      <button
                        type="button"
                        // 清空最近搜索不可撤销（实现直接 persist([])），先确认一次。
                        onClick={() => {
                          void (async () => {
                            if (!(await confirmDialog({
                              title: "清空最近搜索？",
                              message: "清空最近搜索记录？清空后无法恢复。",
                              confirmLabel: "清空",
                              destructive: true,
                            }))) return;
                            onClearSearchHistory();
                          })();
                        }}
                      >清空</button>
                    </div>
                    <ul>
                      {searchHistory.map((term) => (
                        <li key={term}>
                          <button
                            type="button"
                            className="ws-search-history-term"
                            onClick={() => {
                              onQueryChange(term);
                              onRememberSearch(term);
                              searchRef.current?.focus();
                            }}
                          >
                            <Icon name="search" size={13} />
                            <span>{term}</span>
                          </button>
                          <button
                            type="button"
                            className="ws-search-history-remove"
                            aria-label={`从最近搜索删除：${term}`}
                            onClick={() => onForgetSearch(term)}
                          >
                            <Icon name="close" size={13} />
                          </button>
                        </li>
                      ))}
                    </ul>
                  </div>
                ) : null}
              </div>
            </div>
  );
}

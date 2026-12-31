/**
 * 中栏条目列表（批 2-C2 第三十步，中栏最后一块）。
 *
 * 搬的是**整段内联 JSX**：加载态、空状态（三类文案 + 清除筛选）与条目行本身，
 * 外加「加载更多」。
 *
 * 五条不变量（都靠**逐字保留**选择器与文案守住）：
 *  · `ws-entries` / `role="listbox"` / `aria-label="内容列表"`——`desktop_interaction_smoke` 直接取 `.ws-entries` 算可视边界；
 *  · 每个条目必须是 `.ws-entry` 且带 `data-entry-id`——`desktop_interaction_smoke` 断言 `.ws-entry` 恰好 60 个、
 *    并按 `dataset.entryId` 核对键盘选中项（`keyboard-63` / `keyboard-0`）；`note_retrieval_smoke` 与 `scale_ui_smoke` 也数它；
 *  · 选中态用 `aria-selected` + `tabIndex`（0 只在选中项）——键盘浏览依赖这一对，换别的方式会让第一次 Tab 进不去；
 *  · 多选态是 `ws-entry ws-entry-picked` 与 `data-picked="true"`（class 与属性**两者都要**：样式表看 class，冒烟看属性）；
 *  · 空状态三类文案逐字不变（「没有找到匹配内容」「还没有待整理的内容」「这里还没有内容」）。
 *
 * 两条**判断**留在组件里，不外移到调用方：
 *  ① 空状态标题的优先级（query/tag/source 先于 collection）；
 *  ② 多选修饰键分支（meta/ctrl/shift 走多选，否则单选并收起批量态）。
 *  这两条分别决定「用户看到哪一句」与「点一下发生什么」，外移会让调用点变成第二个真相源。
 *
 * `layout` 与 `readerRef` 是宿主对象，以 props 注入，不在组件里新建。
 */
import type { RefObject, MouseEvent } from "react";
import { highlightText, extractSnippet } from "./HighlightText";
import { Icon, sourceLabel } from "./Icon";
import { subscriptionIdOf, isMaterialEntry, type Entry } from "./model";

/**
 * 组件真正用到的那三个附件命中字段（原类型 `shell/store` 的 `AttachmentHit`）。
 *
 * **不直接 import `shell/store`**：界面层直接依赖 store 会触发 C3 的职责守卫，
 * 也会让「界面 → store」的文件计数多一条。结构化子类型让调用方仍可原样传
 * `AttachmentHit[]`，无需断言或转换。
 */
export interface NoteAttachmentHit {
  ownerKind?: "material" | "note";
  materialId: string;
  snippet: string;
}

export interface PaneLayoutLike {
  /** 窄窗口时中栏与阅读区共用一栏。 */
  compact: boolean;
  /** 选中后把阅读区切到前景（宽窗口下是并排，不必切）。 */
  showCompactReader: () => void;
}

export interface EntryListProps {
  loading: boolean;
  /** 已过滤后的条目；组件自己按 visibleCount 切片。 */
  entries: Entry[];
  /** 当前可见条数（调用方持有，供键盘导航与「加载更多」共用）。 */
  visibleCount: number;
  onLoadMore: () => void;
  /** 当前选中条目 id（不在 entries 里时由调用方另行回退）。 */
  selectedId: string;
  /** 当前多选集合（只读：组件只查 has，不就地改）。 */
  batchIds: ReadonlySet<string>;
  /** 多选集合整体替换（组件新建一份再交给调用方）。 */
  onBatchIdsChange: (next: ReadonlySet<string>) => void;
  onSelectId: (id: string) => void;
  layout: PaneLayoutLike;
  readerRef: RefObject<HTMLElement | null>;
  /** 笔记命中时直接打开那篇笔记（T13/G01：搜原文 → 打开笔记）。 */
  onOpenNote: (id: string) => void;
  query: string;
  tag: string;
  source: string;
  /** 当前集合：决定空状态语气（「还没有待整理的内容」只属于 inbox）。 */
  collection: string;
  onClearFilters: () => void;
  /** 只读这三个字段，见 `NoteAttachmentHit`。 */
  attachmentHits: NoteAttachmentHit[];
}

export function EntryList({
  loading, entries, visibleCount, onLoadMore, selectedId, batchIds,
  onBatchIdsChange, onSelectId, layout, readerRef, onOpenNote,
  query, tag, source, collection, onClearFilters, attachmentHits,
}: EntryListProps) {
  return (
    <div className="ws-entries" role="listbox" aria-label="内容列表">
      {loading ? (
        <div className="ws-list-empty" role="status">
          正在读取知识库…
        </div>
      ) : entries.length === 0 ? (
        <div className="ws-list-empty">
          <Icon name={query ? "search" : "inbox"} size={26} />
          <h2>
            {query || tag || source !== "all"
              ? "没有找到匹配内容"
              : collection === "inbox"
                ? "还没有待整理的内容"
                : "这里还没有内容"}
          </h2>
          <p>
            {query
              ? "试试更短的关键词，或清除筛选。"
              : "点击「记录」添加内容。"}
          </p>
          {/* 有筛选时给「清除筛选」；没有筛选时**不放**「记录第一条」——
              侧栏的「记录 ⌘N」常驻可见，再放一个做同一件事的按钮只会
              让用户以为是两个不同的入口。 */}
          {query || tag || source !== "all" ? (
            <button className="ws-primary" onClick={onClearFilters}>
              清除筛选
            </button>
          ) : null}
        </div>
      ) : (
        <>
          {entries.slice(0, visibleCount).map((e) => {
            // 用谓词收窄，不写 `as RawMaterial`——断言不是类型安全，kind 与
            // original 的联动由 `isMaterialEntry` 负责。
            const meta =
              e.kind === "note"
                ? { label: e.category || "笔记", icon: "note" }
                : isMaterialEntry(e)
                  ? sourceLabel(e.original.sourceType, e.url, subscriptionIdOf(e.original))
                  : sourceLabel("card", e.url, null);
            const isSelected = selectedId === e.id;
            return (
              <button
                key={e.id}
                data-entry-id={e.id}
                tabIndex={isSelected ? 0 : -1}
                role="option"
                aria-selected={isSelected}
                className={batchIds.has(e.id) ? "ws-entry ws-entry-picked" : "ws-entry"}
                data-picked={batchIds.has(e.id) ? "true" : undefined}
                onClick={(event: MouseEvent<HTMLButtonElement>) => {
                  if (event.metaKey || event.ctrlKey || event.shiftKey) {
                    const next = new Set(batchIds);
                    if (next.has(e.id)) next.delete(e.id); else next.add(e.id);
                    onBatchIdsChange(next);
                    onSelectId(e.id);
                    return;
                  }
                  onBatchIdsChange(new Set());
                  onSelectId(e.id);
                  layout.showCompactReader();
                  // T13（G01）：笔记命中直接打开那篇笔记（搜原文 → 打开笔记）
                  if (e.kind === "note") onOpenNote(e.id);
                  else if (layout.compact) requestAnimationFrame(() => readerRef.current?.focus());
                }}
              >
                <span className="ws-entry-top">
                  <span className="ws-entry-title">{highlightText(e.title, query)}</span>
                  <time>
                    {new Date(e.date).toLocaleDateString("zh-CN", {
                      month: "2-digit",
                      day: "2-digit",
                    })}
                  </time>
                </span>
                <span className="ws-entry-bottom">
                  <Icon name={meta.icon} size={12} />
                  <span className="ws-entry-source">{meta.label}</span>
                  {isMaterialEntry(e) && e.original.sourceType === "ink" ? null : (
                    <span className="ws-entry-summary">
                      {highlightText(
                        (e.kind === "note" && attachmentHits.find((hit) => hit.ownerKind === "note" && hit.materialId === e.id)?.snippet) ||
                          extractSnippet(e.text, query, 80),
                        query
                      )}
                    </span>
                  )}
                </span>
              </button>
            );
          })}
          {visibleCount < entries.length ? (
            <button className="ws-nav-row" onClick={onLoadMore}>
              加载更多（还有 {entries.length - visibleCount} 条）
            </button>
          ) : null}
        </>
      )}
    </div>
  );
}

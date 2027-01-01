/**
 * 中栏列表的极简筛选条：把范围、来源类型、分类与知识库下拉收进单个「筛选 ▾」叠层。
 */
import { useEffect, useId, useRef, useState } from "react";
import type { KnowledgeBase } from "../../domain/note";
import type { Collection } from "./model";
import { Icon } from "./Icon";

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
  /** 当前集合（知识库模式下额外呈现「全部 / 收藏 / 已归档」范围切换）。 */
  collection?: Collection;
  onSelectCollection?: (next: Collection) => void;
  favoritesCount?: number;
  archiveCount?: number;
  /** 可选分类标签（原侧栏「分类」迁入列表内）。 */
  tags?: string[];
  tag?: string;
  onSelectTag?: (tag: string) => void;
  /** 当前类型页签。 */
  source: string;
  onSourceChange: (source: string) => void;
  /** 当前知识库范围（空串 = 全部）。 */
  kbScope: string;
  onKbScopeChange: (scope: string) => void;
  knowledgeBases: KnowledgeBase[];
}

export function ListFilterBar({
  collection,
  onSelectCollection,
  favoritesCount = 0,
  archiveCount = 0,
  tags = [],
  tag = "",
  onSelectTag,
  source,
  onSourceChange,
  kbScope,
  onKbScopeChange,
  knowledgeBases,
}: ListFilterBarProps) {
  const [open, setOpen] = useState(false);
  const popoverId = useId();
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);

  const showCollectionScope = Boolean(
    collection && onSelectCollection && collection !== "inbox",
  );
  const hasTagSelect = Boolean(showCollectionScope && tags.length > 0 && onSelectTag);
  const hasKbSelect = knowledgeBases.length > 0;

  const activeCount =
    (showCollectionScope && collection !== "library" ? 1 : 0) +
    (hasTagSelect && tag ? 1 : 0) +
    (source !== "all" ? 1 : 0) +
    (kbScope ? 1 : 0);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: PointerEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node | null)) {
        setOpen(false);
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  const resetFilters = () => {
    if (showCollectionScope && onSelectCollection) onSelectCollection("library");
    if (onSelectTag && tag) onSelectTag("");
    if (source !== "all") onSourceChange("all");
    if (kbScope) onKbScopeChange("");
  };

  return (
    <div className="ws-list-controls">
      <div className="ws-filter-root" ref={rootRef}>
        <button
          type="button"
          ref={triggerRef}
          className={`ws-filter-trigger${activeCount > 0 ? " is-filtered" : ""}`}
          aria-label="筛选"
          aria-haspopup="dialog"
          aria-expanded={open}
          aria-controls={popoverId}
          onClick={() => setOpen((prev) => !prev)}
        >
          <Icon name="filter" size={13} />
          <span>筛选</span>
          {activeCount > 0 ? (
            <span className="ws-filter-badge" aria-label={`已启用 ${activeCount} 项筛选`}>
              {activeCount}
            </span>
          ) : null}
          <Icon name="down" size={11} />
        </button>

        <div
          id={popoverId}
          className="ws-filter-popover"
          role="dialog"
          aria-label="筛选条件"
          hidden={!open}
        >
          <div className="ws-filter-popover-head">
            <div className="ws-filter-popover-meta">
              <span className="ws-filter-popover-title">筛选</span>
              <span className="ws-filter-popover-sub">
                {activeCount > 0 ? `已启用 ${activeCount} 项` : "未启用额外条件"}
              </span>
            </div>
            {activeCount > 0 ? (
              <button type="button" className="ws-filter-reset" onClick={resetFilters}>
                重置
              </button>
            ) : null}
          </div>

          {showCollectionScope && onSelectCollection ? (
            <>
              <div className="ws-filter-popover-sep" role="separator" />
              <div className="ws-collection-tabs" role="group" aria-label="知识库范围">
                <button
                  type="button"
                  aria-pressed={collection === "library" && !tag}
                  onClick={() => onSelectCollection("library")}
                >
                  全部内容
                </button>
                <button
                  type="button"
                  aria-pressed={collection === "favorites"}
                  onClick={() => onSelectCollection("favorites")}
                >
                  收藏{favoritesCount > 0 ? <span className="ws-tab-count">{favoritesCount}</span> : null}
                </button>
                <button
                  type="button"
                  aria-pressed={collection === "archive"}
                  onClick={() => onSelectCollection("archive")}
                >
                  已归档{archiveCount > 0 ? <span className="ws-tab-count">{archiveCount}</span> : null}
                </button>
              </div>
            </>
          ) : null}

          <div className="ws-filter-popover-sep" role="separator" />
          <div className="ws-filter-tabs" role="group" aria-label="内容类型">
            {LIST_SOURCE_TABS.map(([id, label]) => (
              <button
                key={id}
                type="button"
                aria-pressed={source === id}
                onClick={() => onSourceChange(id)}
              >
                {label}
              </button>
            ))}
          </div>

          {hasTagSelect || hasKbSelect ? (
            <>
              <div className="ws-filter-popover-sep" role="separator" />
              <div className="ws-filter-popover-selects">
                {hasTagSelect && onSelectTag ? (
                  <label className="ws-kb-scope">
                    <span>分类</span>
                    <select
                      className="ws-tag-filter-select"
                      aria-label="按分类筛选"
                      value={tag}
                      onChange={(e) => onSelectTag(e.target.value)}
                    >
                      <option value="">全部分类</option>
                      {tags.slice(0, 20).map((t) => (
                        <option key={t} value={t}>{t}</option>
                      ))}
                    </select>
                  </label>
                ) : null}
                {hasKbSelect ? (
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
              </div>
            </>
          ) : null}
        </div>
      </div>
      <span>最近更新</span>
    </div>
  );
}

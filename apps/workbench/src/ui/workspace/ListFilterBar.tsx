/**
 * 中栏列表的筛选条（批 2-C2 第二十九步；2026-12-30 承接原侧栏「筛选」收藏/已归档/分类）。
 */
import type { KnowledgeBase } from "../../domain/note";
import type { Collection } from "./model";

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
  const showCollectionScope = Boolean(
    collection && onSelectCollection && collection !== "inbox",
  );

  return (
    <>
      {showCollectionScope && onSelectCollection ? (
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
          {tags.length > 0 && onSelectTag ? (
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
          ) : null}
        </div>
      ) : null}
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
    </>
  );
}

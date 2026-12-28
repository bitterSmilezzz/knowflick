import type { Note } from "../../domain/note";
import { NoteSearchPreview } from "./NoteSearchPreview";

export interface NoteBatchBarProps {
  batchCount: number;
  batchNotebook: string;
  batchTags: string;
  tagOptions: Array<{ tag: string }>;
  onBatchNotebookChange: (value: string) => void;
  onBatchTagsChange: (value: string) => void;
  onMoveSelected: () => void;
  onTagSelected: () => void;
  onUntagSelected: () => void;
  onExportSelected: () => void;
  onCancelBatch: () => void;
}

/** 笔记列表顶部的批量操作栏。 */
export function NoteBatchBar({
  batchCount,
  batchNotebook,
  batchTags,
  tagOptions,
  onBatchNotebookChange,
  onBatchTagsChange,
  onMoveSelected,
  onTagSelected,
  onUntagSelected,
  onExportSelected,
  onCancelBatch,
}: NoteBatchBarProps) {
  return (
    <div className="nv-batch-bar" role="group" aria-label="批量操作">
      <span className="nv-batch-count">{`已选 ${batchCount} 篇`}</span>
      <input
        className="nv-batch-notebook"
        aria-label="批量移动到笔记本"
        placeholder="笔记本名称（留空 = 移出笔记本）"
        value={batchNotebook}
        onChange={(e) => onBatchNotebookChange(e.target.value)}
        onKeyDown={(e) => { if (e.key === "Enter") onMoveSelected(); }}
      />
      <button type="button" className="ws-primary" onClick={onMoveSelected}>移动</button>
      <input
        className="nv-batch-notebook"
        aria-label="批量加标签"
        list="nv-batch-tags"
        placeholder="加标签，逗号分隔"
        value={batchTags}
        onChange={(e) => onBatchTagsChange(e.target.value)}
        onKeyDown={(e) => { if (e.key === "Enter") onTagSelected(); }}
      />
      <button type="button" className="ws-bordered" aria-label="给选中的笔记加标签" onClick={onTagSelected}>加标签</button>
      <button type="button" className="ws-bordered" aria-label="去掉选中的笔记上的标签" onClick={onUntagSelected}>去标签</button>
      {/* 已有的标签做成候选：用户不必记住拼写，「工作」和「工作流」也就不会写错。 */}
      <datalist id="nv-batch-tags">
        {tagOptions.map((t) => (
          <option key={t.tag} value={t.tag} />
        ))}
      </datalist>
      <button type="button" className="ws-bordered" aria-label="导出选中为合集" onClick={onExportSelected}>导出合集</button>
      <button type="button" className="ws-bordered" onClick={onCancelBatch}>取消</button>
    </div>
  );
}

export interface NoteEntriesListProps {
  loaded: boolean;
  visible: Note[];
  visibleCount: number;
  pageSize: number;
  showTrash: boolean;
  showArchived: boolean;
  listQuery: string;
  selectedId: string | null;
  batchIds: ReadonlySet<string>;
  onRecoverFromTrash: (id: string) => void;
  onUnarchive: (id: string) => void;
  onTogglePick: (id: string) => void;
  onOpenNote: (note: Note) => void;
  onLoadMore: (delta: number) => void;
}

/** 笔记条目列表（含空态、回收站/已归档行、多选与分页加载更多）。 */
export function NoteEntriesList({
  loaded,
  visible,
  visibleCount,
  pageSize,
  showTrash,
  showArchived,
  listQuery,
  selectedId,
  batchIds,
  onRecoverFromTrash,
  onUnarchive,
  onTogglePick,
  onOpenNote,
  onLoadMore,
}: NoteEntriesListProps) {
  return (
    <div className="nv-entries" role="listbox" aria-label="笔记条目">
      {!loaded ? (
        <p className="ws-hint">正在读取笔记…</p>
      ) : visible.length === 0 ? (
        <div className="ws-list-empty">
          <h2>{showTrash ? "回收站是空的" : showArchived ? "没有已归档的笔记" : listQuery ? "没有匹配的笔记" : "还没有笔记"}</h2>
          <p>{
            listQuery
              ? "换个关键词试试。"
              : showArchived
                ? "归档只是把手头的笔记收起来：不删除、不丢修订，随时能移回列表。"
                : "点上面的「新建笔记」开始写。保存后即可全文搜索。"
          }</p>
        </div>
      ) : (
        visible.slice(0, visibleCount).map((n) => {
          // 回收站与「已归档」的行都不是可点开的笔记，而是一个带动作按钮的普通行——
          // 按钮嵌按钮是无效 HTML（嵌套交互元素），读屏与键盘都会出问题。
          if (showTrash || showArchived) {
            return (
              <div
                key={n.id}
                className={showTrash ? "nv-entry nv-entry-trash" : "nv-entry nv-entry-archived"}
                role="option"
                aria-selected={n.id === selectedId}
              >
                <span className="nv-entry-title">
                  {n.notebook ? <span className="nv-notebook-badge">{n.notebook}</span> : null}
                  {n.title || "(无标题)"}
                </span>
                <span className="nv-entry-preview">
                  {n.tags.length ? <span className="nv-tags-line">{n.tags.map((tg) => `#${tg}`).join(" ")}</span> : null}
                  <NoteSearchPreview body={n.bodyMd} query={listQuery} />
                </span>
                <span className="nv-entry-meta">
                  {showTrash ? (
                    <button type="button" className="nv-restore" onClick={() => onRecoverFromTrash(n.id)}>恢复</button>
                  ) : (
                    <button type="button" className="nv-unarchive" onClick={() => onUnarchive(n.id)}>移出归档</button>
                  )}
                </span>
              </div>
            );
          }
          return (
            <button
              key={n.id}
              className={batchIds.has(n.id) ? "nv-entry nv-entry-picked" : "nv-entry"}
              data-picked={batchIds.has(n.id) ? "true" : undefined}
              role="option"
              aria-selected={n.id === selectedId}
              onClick={(event) => {
                // Cmd/Ctrl/Shift + 点击 = 多选（与「全部知识」列表同一套手势）。
                if (event.metaKey || event.ctrlKey || event.shiftKey) {
                  onTogglePick(n.id);
                  return;
                }
                onOpenNote(n);
              }}
            >
              <span className="nv-entry-title">
                {n.isPinned ? <span className="nv-pin-badge">置顶</span> : null}
                {n.notebook ? <span className="nv-notebook-badge">{n.notebook}</span> : null}
                {n.title || "(无标题)"}
              </span>
              <span className="nv-entry-preview">
                {n.tags.length ? <span className="nv-tags-line">{n.tags.map((tg) => `#${tg}`).join(" ")}</span> : null}
                <NoteSearchPreview body={n.bodyMd} query={listQuery} />
              </span>
              <span className="nv-entry-meta">
                {new Date(n.updatedAt).toLocaleString("zh-CN", { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit" })}
              </span>
            </button>
          );
        })
      )}
      {loaded && visible.length > visibleCount ? (
        <button
          type="button"
          className="nv-load-more"
          onClick={() => onLoadMore(pageSize)}
        >
          {`加载更多（还有 ${visible.length - visibleCount} 篇）`}
        </button>
      ) : null}
    </div>
  );
}

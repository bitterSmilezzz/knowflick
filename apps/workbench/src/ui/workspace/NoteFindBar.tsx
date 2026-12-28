import type { RefObject } from "react";
import { findMatches } from "../../domain/noteFind";
import { Icon } from "./Icon";

export interface NoteFindBarProps {
  findInputRef: RefObject<HTMLInputElement | null>;
  body: string;
  findQuery: string;
  findIndex: number;
  replaceText: string;
  onQueryChange: (query: string) => void;
  onReplaceTextChange: (text: string) => void;
  onGotoMatch: (delta: number) => void;
  onReplaceOne: () => void;
  onReplaceEvery: () => void;
  onReplaceAcrossNotes: () => void;
  onClose: () => void;
}

/** 笔记正文查找与替换条（含跨笔记批量替换入口）。 */
export function NoteFindBar({
  findInputRef,
  body,
  findQuery,
  findIndex,
  replaceText,
  onQueryChange,
  onReplaceTextChange,
  onGotoMatch,
  onReplaceOne,
  onReplaceEvery,
  onReplaceAcrossNotes,
  onClose,
}: NoteFindBarProps) {
  return (
    <div className="nv-find" role="group" aria-label="正文查找替换">
      <input
        ref={findInputRef}
        className="nv-find-input"
        aria-label="查找正文"
        placeholder="查找"
        value={findQuery}
        onChange={(e) => onQueryChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") { e.preventDefault(); onGotoMatch(e.shiftKey ? -1 : 1); }
          if (e.key === "Escape") { e.preventDefault(); onClose(); }
        }}
      />
      <span className="nv-find-count" aria-live="polite">
        {findQuery
          ? (() => {
              const total = findMatches(body, findQuery).length;
              return total === 0 ? "没有匹配" : `第 ${Math.min(findIndex + 1, total)} / ${total} 处`;
            })()
          : ""}
      </span>
      <button type="button" className="ws-bordered" aria-label="上一处" onClick={() => onGotoMatch(-1)}>上一个</button>
      <button type="button" className="ws-bordered" aria-label="下一处" onClick={() => onGotoMatch(1)}>下一个</button>
      <input
        className="nv-find-input"
        aria-label="替换为"
        placeholder="替换为"
        value={replaceText}
        onChange={(e) => onReplaceTextChange(e.target.value)}
      />
      <button type="button" className="ws-bordered" aria-label="替换当前" onClick={onReplaceOne}>替换</button>
      <button type="button" className="ws-bordered" aria-label="全部替换" onClick={onReplaceEvery}>全部替换</button>
      <button
        type="button"
        className="ws-bordered"
        aria-label="跨笔记全部替换"
        title="把「查找 / 替换为」应用到所有笔记（每篇生成一次修订）"
        onClick={onReplaceAcrossNotes}
      >
        全部笔记
      </button>

      <button type="button" className="ws-icon-button" aria-label="关闭查找" onClick={onClose}>
        <Icon name="close" size={12} />
      </button>
    </div>
  );
}

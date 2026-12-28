import { useEffect, useRef, type Dispatch, type MutableRefObject, type RefObject, type SetStateAction } from "react";
import { moveCursor, shiftSelection } from "./keyboardSelection";
import type { Entry } from "./model";
import type { WorkspacePage } from "./workspaceRoutes";

export interface UseWorkspaceShortcutsOptions {
  page: WorkspacePage;
  loading: boolean;
  busy: boolean;
  isCollection: boolean;
  filtered: Entry[];
  selected: Entry | null;
  layout: {
    navMode: string;
    listShown: boolean;
    compact: boolean;
    showCompactReader: () => void;
    showList: () => void;
  };
  workspaceRef: RefObject<HTMLDivElement | null>;
  readerRef: RefObject<HTMLElement | null>;
  cursorIndexRef: MutableRefObject<number>;
  setPage: Dispatch<SetStateAction<WorkspacePage>>;
  setCapture: Dispatch<SetStateAction<boolean>>;
  setVisibleCount: Dispatch<SetStateAction<number>>;
  setBatchIds: Dispatch<SetStateAction<ReadonlySet<string>>>;
  setSelectedId: Dispatch<SetStateAction<string>>;
  closeNavigation: () => void;
  toggleNavigation: () => void;
  focusSearch: () => void;
}

/**
 * 工作台全局快捷键监听。
 *
 * 集中管理 ⌘K / ⌘N / ⌘⇧S / ⌘E / `/` / Enter / 方向键与 Shift+方向键范围多选，
 * 并保持与 `cursorIndexRef` 的同步校准。
 */
export function useWorkspaceShortcuts({
  page,
  loading,
  busy,
  isCollection,
  filtered,
  selected,
  layout,
  workspaceRef,
  readerRef,
  cursorIndexRef,
  setPage,
  setCapture,
  setVisibleCount,
  setBatchIds,
  setSelectedId,
  closeNavigation,
  toggleNavigation,
  focusSearch,
}: UseWorkspaceShortcutsOptions) {
  // Non-memoized callbacks change identity on every render; read through a ref
  // so keydown always sees fresh closures without re-subscribing the listener.
  const callbacksRef = useRef({ closeNavigation, toggleNavigation, focusSearch });
  callbacksRef.current = { closeNavigation, toggleNavigation, focusSearch };
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.isComposing || e.defaultPrevented) return;
      const mod = e.metaKey || e.ctrlKey;
      const target = e.target instanceof HTMLElement ? e.target : null;
      const typing = !!target?.closest("input, textarea, select, [contenteditable=true]");
      if (document.querySelector("dialog[open]")) return;
      if (e.key === "Escape" && layout.navMode === "overlay") {
        e.preventDefault(); callbacksRef.current.closeNavigation(); return;
      }
      if (mod && e.key.toLowerCase() === "k") {
        e.preventDefault();
        if (!isCollection) setPage("library");
        callbacksRef.current.focusSearch();
        return;
      }
      if (mod && e.key.toLowerCase() === "n") {
        e.preventDefault();
        if (!loading && !busy) { callbacksRef.current.closeNavigation(); setCapture(true); }
        return;
      }
      if ((e.metaKey && e.ctrlKey && e.key.toLowerCase() === "s") ||
          (mod && e.shiftKey && e.key.toLowerCase() === "s")) {
        e.preventDefault(); callbacksRef.current.toggleNavigation(); return;
      }
      if (mod && e.key.toLowerCase() === "e" && selected && isCollection && !typing && !busy) {
        e.preventDefault(); window.dispatchEvent(new CustomEvent("knowflick:edit-entry")); return;
      }
      if (typing || mod || e.altKey || !isCollection) return;
      if (e.key === "/") { e.preventDefault(); callbacksRef.current.focusSearch(); return; }
      const inReader = !!target?.closest('[data-workspace-pane="inspector"]');
      // summary（侧栏分组开关）必须排除在外：它靠浏览器默认行为展开/收起，
      // 被这里 preventDefault 掉的话，键盘用户就再也打不开「应用」「筛选」这些分组，
      // 组内的「知识测验」「统计」等入口也就永远 Tab 不到。
      if (e.key === "Enter" && selected && !inReader &&
          (!target?.closest("button, a, summary, [role=separator]") || target.closest(".ws-entry"))) {
        e.preventDefault();
        layout.showCompactReader();
        requestAnimationFrame(() => readerRef.current?.focus());
        return;
      }
      if (inReader || !layout.listShown || target?.closest(".ws-nav, [role=separator]")) return;
      if (["ArrowDown", "ArrowUp", "j", "k"].includes(e.key) && filtered.length) {
        e.preventDefault();
        const down = e.key === "ArrowDown" || e.key === "j";
        // 基准位置取自 ref：渲染快照只能给出**起点**，连按时要能累加
        // ——见 cursorIndexRef 的说明。
        const current = cursorIndexRef.current;
        const index = moveCursor(current, down, filtered.length);
        cursorIndexRef.current = index;
        setVisibleCount(n => Math.max(n, index + 1));
        // Shift+方向键 = 范围多选。没有这条，键盘用户完全无法进入批量模式
        // ——多选只能靠 ⌘/Ctrl 鼠标点击。
        if (e.shiftKey) {
          // 区间规则走 keyboardSelection（纯函数、有单测）：它算出的集合会直接喂给
          // 批量操作（runOnSelectedCards 真的写库），端点错一个就改错一整段数据。
          setBatchIds(previous => shiftSelection({
            ids: filtered.map(it => it.id),
            index,
            previous,
            selectedId: selected?.id,
          }));
        } else {
          setBatchIds(new Set());
        }
        if (layout.compact) layout.showList();
        setSelectedId(filtered[index].id);
        requestAnimationFrame(() => {
          const row = workspaceRef.current?.querySelector<HTMLElement>(`.ws-entry[data-entry-id="${CSS.escape(filtered[index].id)}"]`);
          row?.focus({ preventScroll: true });
          row?.scrollIntoView({ block: "nearest" });
        });
      }
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [page, loading, busy, isCollection, filtered, selected, layout, setPage, setCapture, setVisibleCount, setBatchIds, setSelectedId, workspaceRef, readerRef, cursorIndexRef]);

  /**
   * 渲染真正完成后，把光标 ref 校准回**真实**的选中位置。
   *
   * 方向键按下的瞬间 ref 会先累加（用于连按），但如果用户改用鼠标点了别的条目、
   * 或者换了筛选条件，ref 就该跟着回到真实位置——否则下一次按方向键会从旧位置跳。
   */
  useEffect(() => {
    const index = filtered.findIndex(it => it.id === selected?.id);
    cursorIndexRef.current = index < 0 ? 0 : index;
  }, [filtered, selected, cursorIndexRef]);
}

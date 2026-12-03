/**
 * 最近搜索的可持久化状态（从 Workspace.tsx 抽出的第一块，批 2-C2）。
 *
 * 为什么单独抽出来：这一块有 4 个 useState + 4 个 ref，逻辑上是一件事——
 * 「内存里的值、写盘顺序、以及『用户动过之后不许迟到的加载覆盖』」。
 * 留在 3300 行的 Workspace 里时，这段语义只能靠注释自证，没法用用例钉住。
 *
 * 抽出的约束：**行为必须完全一致**。所以这里照原样保留三条不变量：
 * 1. 写盘串行化（searchHistoryWritesRef），避免两次写入互相覆盖；
 * 2. edited 之后迟到的加载不得写回（否则用户的清空会被悄悄撤销，
 *    快机器上永远看不到，慢机器上表现为「点了没反应」）；
 * 3. 记录失败只给通知，不抛给调用方（搜索本身仍可用）。
 */
import { useCallback, useRef, useState } from "react";
import {
  encodeSearchHistory,
  mergeSearchHistory,
  parseSearchHistory,
  pushSearchHistory,
  removeSearchHistory,
} from "../../domain/searchHistory";
import { saveSearchHistory } from "../../shell/store";

// —— 三个可独立测试的判定（拆分时锁行为，见同名 .test.ts）——

/** edited 之后迟到的加载不得写回。 */
export function shouldAdoptFromLibrary(edited: boolean): boolean {
  return !edited;
}

/** 串行执行三次写入：前者失败不阻断后者（各自 catch）。 */
export async function serializeWrites(...steps: Array<() => Promise<void>>): Promise<void> {
  let chain: Promise<void> = Promise.resolve();
  for (const step of steps) {
    chain = chain.catch(() => {}).then(step);
  }
  await chain.catch(() => {});
}

/** 新值与旧值完全一致时视为空操作（不写盘）。 */
export function dedupeNoop(previous: string[], next: string[]): boolean {
  if (next.length !== previous.length) return false;
  return next.every((term, index) => term === previous[index]);
}

export interface SearchHistoryState {
  /** 当前展示用的最近搜索词。 */
  history: string[];
  /** 下拉是否展开（纯 UI 状态，与持久化无关）。 */
  open: boolean;
  setOpen: (open: boolean) => void;
  /** 记录一次搜索；相同词不重复写盘。 */
  remember: (value: string) => void;
  /** 删掉一个词。 */
  forget: (value: string) => void;
  /** 清空全部。 */
  clear: () => void;
  /**
   * 从库读到的历史合并进来（首屏加载用）。
   * 用户已经动过则不覆盖——这是上面第 2 条不变量。
   */
  adoptFromLibrary: (value: unknown) => void;
  /** 备份恢复时整体替换（不经过 adoptFromLibrary 的「是否动过」判断）。 */
  replace: (value: string[]) => void;
  /** 给备份采集用的原始写盘函数。 */
  persist: (value: string[]) => Promise<void>;
}

export function useSearchHistory(dir: string, notify: (message: string) => void): SearchHistoryState {
  const [history, setHistory] = useState<string[]>([]);
  const [open, setOpen] = useState(false);
  const historyRef = useRef<string[]>([]);
  /** 用户是否已经动过最近搜索（记录 / 删除 / 清空）。 */
  const editedRef = useRef(false);
  const writesRef = useRef<Promise<void>>(Promise.resolve());

  const persist = useCallback(
    (next: string[]) => {
      const text = encodeSearchHistory(next);
      // 串行化：等上一次写完再写，避免两次写入互相覆盖。
      const write = writesRef.current.catch(() => {}).then(() => saveSearchHistory(dir, text));
      writesRef.current = write;
      return write;
    },
    [dir],
  );

  const adoptFromLibrary = useCallback((value: unknown) => {
    if (!shouldAdoptFromLibrary(editedRef.current)) return;
    const parsed = parseSearchHistory(typeof value === "string" ? value : null);
    historyRef.current = parsed;
    setHistory(parsed);
  }, []);

  const replace = useCallback((next: string[]) => {
    historyRef.current = next;
    setHistory(next);
  }, []);

  const remember = useCallback(
    (value: string) => {
      const next = pushSearchHistory(historyRef.current, value);
      // 没变化就不写盘：重复搜同一个词不该产生一次磁盘写入。
      if (dedupeNoop(historyRef.current, next)) return;
      editedRef.current = true;
      historyRef.current = next;
      setHistory(next);
      void persist(next).catch(() => notify("最近搜索记录未能保存；搜索结果仍可使用。"));
    },
    [persist, notify],
  );

  const forget = useCallback(
    (value: string) => {
      const next = removeSearchHistory(historyRef.current, value);
      editedRef.current = true;
      historyRef.current = next;
      setHistory(next);
      void persist(next).catch(() => notify("最近搜索记录未能更新。"));
    },
    [persist, notify],
  );

  const clear = useCallback(() => {
    editedRef.current = true;
    historyRef.current = [];
    setHistory([]);
    void persist([]).catch(() => notify("最近搜索记录未能清空。"));
  }, [persist, notify]);

  return {
    history,
    open,
    setOpen,
    remember,
    forget,
    clear,
    adoptFromLibrary,
    replace,
    persist,
  };
}

/** 备份导入时的合并（保持原行为：写盘成功后才更新内存）。 */
export async function mergeIntoSearchHistory(
  state: SearchHistoryState,
  existingRaw: string | null,
  imported: string[],
): Promise<{ added: number; skipped: number; alreadyPresent: number; overLimit: number }> {
  const merged = mergeSearchHistory(existingRaw, imported);
  await state.persist(merged.history);
  state.replace(merged.history);
  return {
    added: merged.added,
    skipped: merged.skipped,
    alreadyPresent: merged.alreadyPresent,
    overLimit: merged.overLimit,
  };
}

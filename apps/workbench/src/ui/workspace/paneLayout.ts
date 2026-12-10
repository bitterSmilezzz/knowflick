/** Keep requested sizes separate from the widths that currently fit the window. */
export type PaneWidths = { nav: number; list: number };
export const defaultPaneWidths: PaneWidths = { nav: 200, list: 320 };
export const paneLimits = { navMin: 160, navMax: 360, listMin: 240, listMax: 480, readerMin: 360 };
export const narrowWindowWidth = 980;

export const compactWindowWidth = paneLimits.listMin + paneLimits.readerMin;

export type PaneVisibility = { nav: boolean; list: boolean };
const visibilityKeys: Record<keyof PaneVisibility, string> = {
  nav: "knowflick.split.nav-visible",
  list: "knowflick.split.list-visible",
};

export function loadPaneVisibility(storage: Pick<Storage, "getItem">): PaneVisibility {
  const read = (pane: keyof PaneVisibility) => {
    try {
      const raw = storage.getItem(visibilityKeys[pane]);
      return raw !== "0";
    } catch {
      return true;
    }
  };
  return { nav: read("nav"), list: read("list") };
}

export function savePaneVisibility(storage: Pick<Storage, "setItem">, pane: keyof PaneVisibility, visible: boolean): void {
  try {
    storage.setItem(visibilityKeys[pane], visible ? "1" : "0");
  } catch { /* Storage unavailable: the session still honours the toggle. */ }
}

export function fitPaneWidths(requested: PaneWidths, viewport: number, navVisible: boolean, listVisible = true): PaneWidths {
  const nav = Math.max(paneLimits.navMin, Math.min(paneLimits.navMax, requested.nav));
  const list = Math.max(paneLimits.listMin, Math.min(paneLimits.listMax, requested.list));
  if (!listVisible) return { nav, list };
  const budget = Math.max(paneLimits.listMin, viewport - paneLimits.readerMin);
  if (!navVisible) return { nav, list: Math.min(list, budget) };
  const fittedNav = Math.min(nav, Math.max(paneLimits.navMin, budget - paneLimits.listMin));
  return { nav: fittedNav, list: Math.min(list, Math.max(paneLimits.listMin, budget - fittedNav)) };
}

/**
 * 拖动某个窗格时它的**上限**是多少（像素）。
 *
 * 为什么要抽出来（2026-12-10）：这段算术原来只活在 `usePaneLayout` 的 `startResize` 里——
 * hook 不容易单测，于是「拖动能不能把阅读区挤没」这条规则没有任何回归。
 * 更糟的是它与 `fitPaneWidths` **口径不一致**：hook 用 `Math.min(navMax, viewport - readerMin - 另一个窗格)`
 * 算上限，没有把「另一个窗格的下限」算进预算，于是宽窗口里拖宽一个窗格能把另一个压到下限以下，
 * 松手后又被 fit 拉回来——拖动过程中看到的宽度与松手后的不一致。
 *
 * 这里用与 fit 相同的预算口径：先扣阅读区下限，再各自夹在自己的 [min, max] 里。
 */
export function paneResizeCeiling(
  pane: keyof PaneWidths,
  viewport: number,
  otherWidth: number,
  otherPresent = true,
): number {
  const floor = pane === "nav" ? paneLimits.navMin : paneLimits.listMin;
  const ceilingValue = pane === "nav" ? paneLimits.navMax : paneLimits.listMax;
  // 另一个窗格**在场**才占预算；隐藏时它不占（这正是原先的缺陷所在：
  // 旧代码无条件扣掉 widths.list / widths.nav，即使那个窗格当时根本没显示）。
  //
  // 不在场时**不要**再拿 otherWidth 当下限去兜底：传进来的值在隐藏时可能是过期的
  // 持久化宽度（比如 400），把它扣掉会让侧栏少掉一大截可拖空间，而那部分空间当时是无人的。
  const occupied = otherPresent ? otherWidth : 0;
  const raw = viewport - paneLimits.readerMin - occupied;
  // 不低于自身下限：窗口极窄时宁可挤阅读区，也不能把窗格压到不可用。
  return Math.max(floor, Math.min(ceilingValue, raw));
}

export function loadPaneWidths(storage: Pick<Storage, "getItem">): PaneWidths {
  const read = (key: string, fallback: number) => {
    try {
      const raw = storage.getItem(key);
      const value = raw === null ? fallback : Number(raw);
      return Number.isFinite(value) ? value : fallback;
    } catch { return fallback; }
  };
  return {
    nav: Math.max(paneLimits.navMin, Math.min(paneLimits.navMax, read("knowflick.split.nav-w", 200))),
    list: Math.max(paneLimits.listMin, Math.min(paneLimits.listMax, read("knowflick.split.list-w", 320))),
  };
}

/** 固定行高列表的虚拟滚动窗口计算（纯函数，便于单测与首屏 SSR）。 */
export interface VirtualWindow {
  start: number;
  end: number;
  topPadding: number;
  bottomPadding: number;
  visibleCount: number;
}

export function computeVirtualWindow(
  itemCount: number,
  rowHeight: number,
  scrollTop: number,
  viewportHeight: number,
  overscan = 4,
): VirtualWindow {
  const total = Math.max(0, Math.floor(itemCount));
  const row = rowHeight > 0 ? rowHeight : 48;
  const height = viewportHeight > 0 ? viewportHeight : 320;
  const maxScroll = Math.max(0, total * row - height);
  const top = Number.isFinite(scrollTop) && scrollTop > 0 ? Math.min(scrollTop, maxScroll) : 0;
  const buffer = Math.max(0, Math.floor(overscan));
  const firstVisible = Math.floor(top / row);
  const visibleRows = Math.ceil(height / row);
  const start = Math.max(0, Math.min(total, firstVisible - buffer));
  const end = Math.max(start, Math.min(total, firstVisible + visibleRows + buffer));
  return {
    start,
    end,
    topPadding: start * row,
    bottomPadding: Math.max(0, total - end) * row,
    visibleCount: end - start,
  };
}

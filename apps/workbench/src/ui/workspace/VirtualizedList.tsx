import { useState, type ReactNode } from "react";
import { computeVirtualWindow } from "../../domain/virtualList";

export function VirtualizedList<T>(props: {
  items: T[];
  rowHeight?: number;
  viewportHeight?: number;
  ariaLabel: string;
  itemKey: (item: T, index: number) => string;
  renderItem: (item: T, index: number) => ReactNode;
}) {
  const rowHeight = props.rowHeight ?? 56;
  const viewportHeight = props.viewportHeight ?? 360;
  const [scrollTop, setScrollTop] = useState(0);
  const win = computeVirtualWindow(props.items.length, rowHeight, scrollTop, viewportHeight, 4);
  const visible = props.items.slice(win.start, win.end);
  return (
    <div
      className="ws-virtual-list"
      aria-label={props.ariaLabel}
      style={{ maxHeight: viewportHeight, overflowY: "auto" }}
      onScroll={(event) => setScrollTop(event.currentTarget.scrollTop)}
    >
      {win.topPadding > 0 ? <div style={{ height: win.topPadding }} aria-hidden="true" /> : null}
      <ul>
        {visible.map((item, offset) => (
          <li key={props.itemKey(item, win.start + offset)}>{props.renderItem(item, win.start + offset)}</li>
        ))}
      </ul>
      {win.bottomPadding > 0 ? <div style={{ height: win.bottomPadding }} aria-hidden="true" /> : null}
    </div>
  );
}

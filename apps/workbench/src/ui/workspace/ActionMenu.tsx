/**
 * Tone UI 风格的操作菜单：第一层只留主操作，次级动作用「更多 ⋯」收起来。
 *
 * 设计决定：
 *  - 触发按钮是 30px 图标按钮，aria-haspopup=menu / aria-expanded 由它自己报状态。
 *  - 菜单面板常驻 DOM、用 hidden 切换：这样既有测试里按文字找 button 的路径
 *    仍能找到并触发（JS .click() 对 hidden 元素照样派发事件），同时读屏 / Tab
 *    只看见可见的菜单项。
 *  - 打开后焦点进第一个菜单项；Esc 关闭并把焦点还给触发按钮；方向键在菜单项间循环。
 *  - 点外面就关（pointerdown 监听只在打开时挂）。
 */
import { Fragment, useEffect, useRef, useState } from "react";
import { Icon, type IconName } from "./Icon";

export interface ActionMenuItem {
  key: string;
  label: string;
  onSelect: () => void;
  icon?: IconName;
  separatorBefore?: boolean;
  danger?: boolean;
  armed?: boolean;
  shortcut?: string;
  ariaLabel?: string;
  keepOpen?: boolean;
}

export interface ActionMenuProps {
  /** 触发按钮的可访问名；默认「更多操作」。 */
  label?: string;
  /** 菜单面板的可访问名。 */
  menuLabel: string;
  items: ActionMenuItem[];
}

export function ActionMenu({ label = "更多操作", menuLabel, items }: ActionMenuProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: PointerEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    menuRef.current?.querySelector<HTMLButtonElement>('[role="menuitem"]')?.focus();
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  return (
    <div className="ws-action-menu-root" ref={rootRef}>
      <button
        type="button"
        ref={triggerRef}
        className="ws-icon-button ws-action-menu-trigger"
        aria-label={label}
        title={label}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((value) => !value)}
      >
        <Icon name="more" size={16} />
      </button>
      <div
        className="ws-action-menu"
        role="menu"
        aria-label={menuLabel}
        ref={menuRef}
        hidden={!open}
        onKeyDown={(event) => {
          if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
          const nodes = [...event.currentTarget.querySelectorAll<HTMLButtonElement>('[role="menuitem"]')];
          const index = nodes.indexOf(document.activeElement as HTMLButtonElement);
          if (index < 0) return;
          event.preventDefault();
          const next = event.key === "ArrowDown" ? (index + 1) % nodes.length : (index - 1 + nodes.length) % nodes.length;
          nodes[next]?.focus();
        }}
      >
        {items.map((item) => (
          <Fragment key={item.key}>
            {item.separatorBefore ? <div className="ws-action-menu-sep" role="separator" /> : null}
            <button
              type="button"
              role="menuitem"
              aria-label={item.ariaLabel}
              className={`ws-action-menu-item${item.danger ? " ws-danger" : ""}${item.armed ? " ws-armed" : ""}`}
              onClick={() => {
                if (!item.keepOpen) setOpen(false);
                item.onSelect();
              }}
            >
              {item.icon ? <Icon name={item.icon} size={14} /> : null}
              <span>{item.label}</span>
              {item.shortcut ? <kbd className="ws-action-menu-shortcut">{item.shortcut}</kbd> : null}
            </button>
          </Fragment>
        ))}
      </div>
    </div>
  );
}

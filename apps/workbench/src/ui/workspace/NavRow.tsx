/**
 * 侧栏导航行（批 2-C2 第七步）。
 *
 * 为什么抽：`ws-nav-row` 在 Workspace.tsx 里出现 22 次，每次都是
 * 「图标 + 文字 + 可选计数徽标 + aria-current + onClick」这五件事重写一遍。
 * 22 份重复的直接后果不是行数，而是**每次改侧栏样式/可达性都要改 22 处**，
 * 漏一处就会出现「别的行都对、就这一行没有 aria-current」。
 *
 * 抽成组件后 props 只有 6 个（可控），并且把两条约定写死在实现里：
 *  1. `aria-current="page"` 只在当前页那一行出现——读屏靠它判断「我在哪一屏」；
 *  2. 计数徽标为 0 时不渲染（`NavCount` 原本就这么做，别在别处又加回来）。
 */
import { Icon } from "./Icon";

/** 计数徽标：0 不渲染（侧栏上出现一个「0」只会让人以为出了空集）。 */
export function NavCount({ count }: { count: number }) {
  return count > 0 ? <span className="ws-count">{count}</span> : null;
}

export interface NavRowProps {
  icon: string;
  label: string;
  /** 是否为当前页（决定 aria-current）。 */
  current?: boolean;
  /** 有计数时显示徽标；undefined 表示这一行不带计数。 */
  count?: number;
  onClick: () => void;
  /** 动作行（如「导入文件」）用 action 样式，与「目的地」区分开。 */
  action?: boolean;
  /**
   * 长操作进行中要挡住重复触发。
   *
   * **必须透传**：原来的「导入文件」是带 disabled 的，换成组件后如果不透传，
   * busy/loading 守卫会被静默丢掉——用户在导入进行中还能再点一次。
   */
  disabled?: boolean;
  /**
   * 图标尺寸。默认不传（由 Icon 决定），标签行这类次要行会传 14。
   *
   * 为什么要暴露：抽组件时最容易「统一」掉的就是尺寸差异，
   * 而它直接影响视觉层级（一级入口 vs 次级标签）。
   */
  iconSize?: number;
  /**
   * 省略文字而不是换行（标签名可能很长）。
   *
   * 不暴露 style 整个对象：只按需要暴露这一个开关，避免把组件变成
   * 「什么都能传」的壳子，那等于没抽。
   */
  ellipsis?: boolean;
}

export function NavRow({ icon, label, current, count, onClick, action, disabled, iconSize, ellipsis }: NavRowProps) {
  return (
    <button
      className={action ? "ws-nav-action" : "ws-nav-row"}
      aria-current={current ? "page" : undefined}
      title={label}
      disabled={disabled}
      onClick={onClick}
    >
      <Icon name={icon} size={iconSize} />
      <span
        style={
          ellipsis
            ? { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }
            : undefined
        }
      >
        {label}
      </span>
      {count === undefined ? null : <NavCount count={count} />}
    </button>
  );
}

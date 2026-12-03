/**
 * 侧栏宽度拖拽条（批 2-C2 第九步）。
 *
 * 为什么单独抽：这块 <div> 里有**三套交互**挤在一起——
 *   · 指针拖拽（onPointerDown → layout.startResize）
 *   · 键盘左右键（每次 10px，且必须 preventDefault + stopPropagation）
 *   · 双击复位默认宽度
 * 抽出来之前，它的键盘分支写在 JSX 内联函数里，没有单测能覆盖。
 *
 * 做法与前面几步一致：把**可判定的规则**抽成纯函数并让组件真的调用它，
 * 用例只测纯函数（本仓前端单测跑在 environment: node，没有测试库）。
 */
import type { KeyboardEvent, PointerEvent as ReactPointerEvent } from "react";

/** 键盘每次调整的步长（像素）。 */
export const RESIZE_STEP = 10;

/**
 * 按方向键算出新的宽度；不认识的键返回 null（调用方据此什么都不做）。
 *
 * 单独抽出来的理由：这条规则有两个**容易改错**的点——
 *  ① 方向必须是「右加左减」（反了用户会觉得拖拽条方向感错乱）；
 *  ② 不认识的键必须返回 null 而不是「原样返回当前宽度」——
 *     后者会让调用方照样 preventDefault，把 Tab/Enter 之类正常按键吃掉。
 */
export function resizeStepForKey(key: string): number | null {
  if (key === "ArrowRight") return RESIZE_STEP;
  if (key === "ArrowLeft") return -RESIZE_STEP;
  return null;
}

export interface NavResizerProps {
  /** 当前宽度（aria-valuenow 用）。 */
  width: number;
  min: number;
  max: number;
  onStartResize: (event: ReactPointerEvent<HTMLDivElement>) => void;
  onResetWidth: () => void;
  onNudge: (delta: number) => void;
}

export function NavResizer({ width, min, max, onStartResize, onResetWidth, onNudge }: NavResizerProps) {
  return (
    <div
      className="ws-resizer ws-resizer-nav"
      role="separator"
      tabIndex={0}
      aria-orientation="vertical"
      aria-valuemin={min}
      aria-valuemax={max}
      aria-valuenow={width}
      onPointerDown={onStartResize}
      onDoubleClick={onResetWidth}
      onKeyDown={(event: KeyboardEvent<HTMLDivElement>) => {
        const step = resizeStepForKey(event.key);
        // 不认识的键直接放行：这里 preventDefault 会把 Tab 之类正常按键吃掉。
        if (step === null) return;
        event.preventDefault();
        event.stopPropagation();
        onNudge(step);
      }}
      title="双击恢复默认宽度"
      aria-label="拖拽调整侧栏宽度"
    />
  );
}

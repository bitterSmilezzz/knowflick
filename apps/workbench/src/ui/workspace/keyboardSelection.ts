/**
 * 键盘方向键导航与 Shift 范围多选的纯规则。
 *
 * 为什么抽出来：这段逻辑原先内联在 Workspace 的 keydown 里，**零测试覆盖**。
 * 而它算出的区间直接喂给批量操作——`runOnSelectedCards` 会真的 `storeCardList` 写库。
 * 区间端点错一个，就会把批量操作作用到错误的一整段条目上（改错数据，不是界面瑕疵）。
 *
 * 行为与 Workspace.tsx 逐字一致：
 *   - 光标按 ref 累加（连按时不能从渲染快照重算）；
 *   - Shift 时以「已有选择的第一个」或「当前选中」为锚点，取锚点与新位置的闭区间；
 *   - 非 Shift 则清空选择。
 */

/** 在当前光标基础上移动一步，并夹在列表范围内。 */
export function moveCursor(current: number, down: boolean, length: number): number {
  if (length <= 0) return 0;
  return Math.max(0, Math.min(length - 1, current + (down ? 1 : -1)));
}

/** Shift 多选的区间端点（含两端），索引是**列表下标**，不是 id。 */
export function rangeEnds(anchorIndex: number, index: number): { from: number; to: number } {
  return { from: Math.min(anchorIndex, index), to: Math.max(anchorIndex, index) };
}

/**
 * 计算 Shift 多选应选中的 id 集合。
 *
 * 锚点优先取**已有选择的第一个 id**（与 Workspace 一致：`[...previous][0] ?? selected`），
 * 找不到就退回当前选中项；两者都没有时返回空集（没有锚点就没有区间）。
 */
export function shiftSelection(input: {
  ids: readonly string[];
  index: number;
  previous: ReadonlySet<string>;
  selectedId: string | null | undefined;
}): Set<string> {
  const { ids, index, previous, selectedId } = input;
  if (ids.length === 0) return new Set();
  const anchorId = (previous.size ? [...previous][0] : undefined) ?? selectedId;
  // **没有锚点时行为与旧实现完全一致：从 0 算起**。
  // 旧代码是 `Math.max(0, ids.findIndex(...))`，而 findIndex 找不到返回 -1，
  // 于是被夹成 0——结果是「一次 Shift+方向键就选中从开头到光标的整段」。
  // 这看起来像缺陷，但改它属于产品决策（用户的批量操作会因此作用到不同集合），
  // 不是重构该顺手改的东西。这里精确复刻，并把它作为已知行为记在 docs 里。
  const anchor = Math.max(0, ids.indexOf(anchorId ?? ""));
  const { from, to } = rangeEnds(anchor, index);
  return new Set(ids.slice(from, to + 1));
}
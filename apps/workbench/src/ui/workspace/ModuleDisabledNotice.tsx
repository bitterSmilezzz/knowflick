/**
 * 「模块已关闭」的说明块（批 2-C2 第十三步）。
 *
 * 抽它的原因：这是**第一处**「模块已关闭」说明块（实测目前只有认知简报用这一种措辞；
 * `OCRBackfillPanel` 里是另一种写法，尚未统一）。之所以现在抽，是因为最后那句
 * 「已有数据是否受影响」**必须每个模块自己写**——
 * 它回答的是用户真正担心的问题（关掉模块会不会丢数据）。
 * 散在多个分支里各写一遍，迟早有一处被简化成「模块已关闭」四个字。
 *
 * 口径：只说明「关了什么、去哪儿开、已有数据不受影响」三件事，不做别的。
 */
export interface ModuleDisabledNoticeProps {
  /** 模块名（用于「XX 模块已关闭」）。 */
  module: string;
  /** 去哪里重新开启（完整的一句话，例如「在设置 → 模块管理中重新启用…」）。 */
  hint: string;
  /**
   * 已有数据是否受影响。
   *
   * **必填、故意不给默认值**：默认「不受影响」在别的模块上会变成**假承诺**——
   * 认知简报关掉确实不动数据，但换一个会清理派生索引的模块，同一句话就是错的。
   * 让每个调用点自己写清楚，比省一行更值。
   */
  dataNote: string;
}

export function ModuleDisabledNotice({ module, hint, dataNote }: ModuleDisabledNoticeProps) {
  return (
    <div className="ws-empty-guide">
      <p style={{ fontWeight: 500 }}>{module}模块已关闭</p>
      <span style={{ fontSize: 12 }}>{hint}</span>
      <span style={{ fontSize: 12 }}>{dataNote}</span>
    </div>
  );
}

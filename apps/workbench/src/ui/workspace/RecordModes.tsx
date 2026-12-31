/**
 * 侧栏「记录方式」子块（批 2-C2 第六步）。
 *
 * 为什么单独抽：这四件事（手写 / 语音 / 转写 / 笔记转卡）本来是侧栏里的一个小折叠区，
 * 却夹着两条**非显然**的设计决定，留在 290 行 JSX 中间很容易在后续改动里被抹掉：
 *  1. 插件没开时**不能**用 `disabled`——禁用按钮不接收焦点、不派发事件，
 *     键盘用户 Tab 不到、鼠标点了也没反应，界面上就多出一个没人知道为什么灰掉的入口。
 *     用 `DisabledEntry`（aria-disabled）照常可聚焦，点了说明原因与下一步。
 *  2. 「笔记转卡」这个可见文字必须带动作——写成「笔记」会与列表筛选页签的「笔记」同名，
 *     同一屏两个「笔记」指两件事，品味门禁的「重复 CTA」判定也会报红。
 *
 * 抽成组件后，这两条约束写成 props 与注释，不再依赖读者正好翻到那一段。
 */
import { DisabledEntry } from "./DisabledEntry";
import { Icon } from "./Icon";

export interface RecordModesProps {
  loading: boolean;
  busy: boolean;
  /** 语音转写插件是否启用（决定「转写」是真按钮还是可解释的禁用入口）。 */
  asrEnabled: boolean;
  onInk: () => void;
  onVoice: () => void;
  onTranscribe: () => void;
  /** 「笔记转卡」触发隐藏的 .md 文件选择框。 */
  onPickNotesFile: () => void;
  /** 保存浏览碎片（链接/意图/截图等）到笔记与知识库。 */
  onFragment: () => void;
  /** 把「为什么不可用 + 下一步」说给用户听。 */
  explain: (message: string) => void;
}

export function RecordModesList({
  loading, busy, asrEnabled, onInk, onVoice, onTranscribe, onPickNotesFile, onFragment, explain,
  className = "ws-capture-modes",
}: RecordModesProps & { className?: string }) {
  const blocked = loading || busy;
  return (
    <div className={className} role="group" aria-label="记录方式">
      <button type="button" className="ws-capture-mode" aria-label="手写笔记" disabled={blocked} onClick={onInk}>
        <Icon name="edit" size={14} /><span>手写</span>
      </button>
      <button type="button" className="ws-capture-mode" aria-label="语音笔记" disabled={blocked} onClick={onVoice}>
        <Icon name="mic" size={14} /><span>语音</span>
      </button>
      {/* 插件没开时不能用 disabled：见文件头的注释（键盘可达性是硬要求）。 */}
      {asrEnabled ? (
        <button
          type="button"
          className="ws-capture-mode"
          aria-label="导入音频转写"
          disabled={blocked}
          title="导入已有音频并转写"
          onClick={onTranscribe}
        >
          <Icon name="upload" size={14} /><span>转写</span>
        </button>
      ) : (
        <DisabledEntry
          className="ws-capture-mode"
          label="导入音频转写"
          reason="语音转写插件未启用"
          hint="到设置 →「功能模块与官方插件」里开启"
          onExplain={explain}
        >
          <Icon name="upload" size={14} /><span>转写</span>
        </DisabledEntry>
      )}
      <button
        type="button"
        className="ws-capture-mode"
        aria-label="笔记转知识卡"
        disabled={blocked}
        title="把 Markdown 笔记拆成可复习的知识卡"
        onClick={onPickNotesFile}
      >
        {/* 可见文字必须带动作：写成「笔记」会与列表筛选页签重名（见文件头）。 */}
        <Icon name="card" size={14} /><span>笔记转卡</span>
      </button>
      <button
        type="button"
        className="ws-capture-mode"
        aria-label="保存浏览碎片"
        disabled={blocked}
        title="把浏览时看到的内容存成碎片（带来源与保存意图）"
        onClick={onFragment}
      >
        <Icon name="star" size={14} /><span>存碎片</span>
      </button>
    </div>
  );
}

export function RecordModes(props: RecordModesProps) {
  return (
    <details className="ws-nav-details ws-record-options">
      <summary className="ws-nav-summary">记录方式</summary>
      <RecordModesList {...props} />
    </details>
  );
}

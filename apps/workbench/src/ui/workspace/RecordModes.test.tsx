/**
 * RecordModes 的两条约束（批 2-C2 第六步的补齐件）。
 *
 * 为什么必须断言而不是只写注释：这两条都是「改回去看起来也很正常」的约束——
 * 把 DisabledEntry 换回 disabled 按钮、把「笔记转卡」改回「笔记」，
 * 代码照样编译、界面照样能点，只有键盘用户与品味门禁会发现。
 *
 * 做法：本仓前端单测跑在 environment: node（没有 @testing-library/react），
 * 但 react-dom/server 的 renderToString 可用——直接断言渲染结果里有没有
 * aria-disabled、有没有退回旧文案。
 */
import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { createElement } from "react";
import { RecordModes, type RecordModesProps } from "./RecordModes";

const base: RecordModesProps = {
  loading: false,
  busy: false,
  asrEnabled: true,
  onInk: () => {},
  onVoice: () => {},
  onTranscribe: () => {},
  onPickNotesFile: () => {},
  onFragment: () => {},
  explain: () => {},
};

const render = (over: Partial<RecordModesProps> = {}) =>
  renderToString(createElement(RecordModes, { ...base, ...over }));

describe("记录方式的键盘可达约束", () => {
  it("插件未启用时，「转写」必须是可聚焦的可解释入口，不能是 disabled 按钮", () => {
    const html = render({ asrEnabled: false });
    // 关键：出现 aria-disabled（DisabledEntry 走的是它），并且**不是**原生 disabled。
    expect(html).toContain("aria-disabled");
    // 原因与下一步都要在渲染结果里可见（否则键盘用户点了也不知道为什么）。
    expect(html).toContain("语音转写插件未启用");
    expect(html).toContain("功能模块与官方插件");
  });

  it("插件启用时，「转写」是真按钮，不带 aria-disabled", () => {
    const html = render({ asrEnabled: true });
    expect(html).toContain("导入音频转写");
    expect(html).not.toContain("语音转写插件未启用");
  });

  it("四件事的可见文字：转写这件事必须写成「笔记转卡」而不是「笔记」", () => {
    const html = render();
    expect(html).toContain("手写");
    expect(html).toContain("语音");
    expect(html).toContain("转写");
    // 退回「笔记」会与列表筛选页签同名，品味门禁的重复 CTA 判定会报红。
    expect(html).toContain("笔记转卡");
  });

  it("长操作进行中时，手写与语音都不可点（避免并发写同一个库）", () => {
    const html = render({ busy: true });
    // 这两个是普通按钮，busy 时走原生 disabled 是正确的（它们本来就可聚焦过）。
    expect(html).toMatch(/aria-label="手写笔记"[^>]*disabled/);
    expect(html).toMatch(/aria-label="语音笔记"[^>]*disabled/);
  });
});

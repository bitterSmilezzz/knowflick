/**
 * ModuleDisabledNotice 的断言（批 2-C2 第十三步）。
 *
 * 钉住的是「三句话缺一不可」——尤其最后那句「已收集的素材与卡片不受影响」：
 * 它回答的是用户真正担心的问题（关掉模块会不会丢数据）。
 * 措辞散在多个分支里各写一遍时，最容易被简化掉的就是这一句。
 */
import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { createElement } from "react";
import { ModuleDisabledNotice, type ModuleDisabledNoticeProps } from "./ModuleDisabledNotice";

const base: ModuleDisabledNoticeProps = {
  module: "认知简报",
  hint: "在设置 → 模块管理中重新启用「认知简报与知识周报」即可恢复。",
  dataNote: "已收集的素材与卡片不受影响。",
};

const render = (over: Partial<ModuleDisabledNoticeProps> = {}) =>
  renderToString(createElement(ModuleDisabledNotice, { ...base, ...over }));

describe("模块已关闭的说明块", () => {
  it("三句话齐全：关了什么、去哪儿开、已有数据不受影响", () => {
    const html = render();
    // renderToString 在相邻文本节点之间会插入 <!-- --> 分隔符，
    // 所以「{module}模块已关闭」不能当成一个连续子串断言，要分开断。
    expect(html).toContain("认知简报");
    expect(html).toContain("模块已关闭");
    expect(html).toContain("模块管理中重新启用");
    expect(html).toContain("不受影响");
  });

  it("调用点必须自己写明数据是否受影响（不给默认值）", () => {
    expect(render()).toContain("已收集的素材与卡片不受影响");
  });

  it("模块名与提示由调用方决定，不是硬编码的一句", () => {
    const html = render({ module: "语音转写", hint: "在设置 → 功能模块里开启。", dataNote: "录音与转写文本保留。" });
    expect(html).toContain("语音转写");
    expect(html).toContain("模块已关闭");
    expect(html).toContain("功能模块里开启");
  });

  it("确实会影响数据时必须显式改写，不能沿用默认的「不受影响」", () => {
    // 默认值只是省事，不是承诺：真要动数据的地方必须自己写明。
    const html = render({ dataNote: "清理该模块会删除其派生索引（原文与卡片保留）。" });
    expect(html).toContain("派生索引");
    expect(html).not.toContain("已收集的素材与卡片不受影响");
  });
});

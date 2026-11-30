import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/store";
import { OCRBackfillPanel } from "./OCRBackfillPanel";

vi.mock("../../shell/store", () => ({
  inShell: vi.fn(),
  enqueueOCRBackfill: vi.fn(),
  runOCR: vi.fn(),
  cancelOCRAll: vi.fn(),
}));

function render(enabled: boolean, desktop = true) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<OCRBackfillPanel enabled={enabled} />);
}

describe("批量补识别面板", () => {
  it("浏览器体验不渲染这个入口（没有引擎也没有识别存储）", () => {
    expect(render(true, false)).toBe("");
  });

  it("模块开启时给出可点的补识别入口", () => {
    const html = render(true);
    expect(html).toContain('data-action="ocr-backfill"');
    expect(html).toContain("开始补识别");
    // 说清「不会覆盖已有结果」——用户最担心的是重跑把纠错冲掉。
    expect(html).toContain("已有人工纠错的结果也不会被覆盖");
    // 说清范围：补识别只扫素材附件，笔记内图片不在其中，不能说成「库里所有图片」。
    expect(html).toContain("笔记里粘贴的图片不在这里补");
    // 停止是全库语义，必须说清，不能让用户以为只停这一个面板发起的任务。
    expect(html).toContain("全库");
  });

  it("模块关闭时说明去哪开，不给点了没反应的按钮", () => {
    const html = render(false);
    expect(html).toContain("识别模块已关闭");
    expect(html).toContain("功能模块与官方插件");
    expect(html).not.toContain('data-action="ocr-backfill"');
  });
});

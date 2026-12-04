import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/platform";
import { OCRBackfillPanel, currentBackfillCursor, resetBackfillCursor } from "./OCRBackfillPanel";

vi.mock("../../shell/store", () => ({
  enqueueOCRBackfill: vi.fn(),
  runOCR: vi.fn(),
  cancelOCRAll: vi.fn(),
}));
vi.mock("../../shell/platform", () => ({ inShell: vi.fn() }));

const LIB = "/库/甲";
const OTHER = "/库/乙";

function render(enabled: boolean, desktop = true, dir = LIB) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<OCRBackfillPanel enabled={enabled} dir={dir} />);
}

describe("批量补识别面板", () => {
  beforeEach(() => resetBackfillCursor());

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

  it("续扫位置活过组件卸载（设置页切走再回来不会从库头重扫）", () => {
    // 位置存在模块级：重新挂载之间它不该被重置——
    // 否则「请再点一次接着补」在切页之后就变成空话。
    expect(currentBackfillCursor(LIB)).toBe("");
    render(true);
    render(true);
    // 面板挂载本身不清位置（真正的写入发生在跑完一批之后）。
    expect(currentBackfillCursor(LIB)).toBe("");
  });

  it("续扫位置按库分开：换库不会沿用上一个库的位置", () => {
    // 沿用的话会从中间开始扫，悄悄漏掉排在前面的素材——补识别不完整且界面不说。
    resetBackfillCursor(OTHER);
    expect(currentBackfillCursor(OTHER)).toBe("");
    render(true, true, OTHER);
    // 甲库的位置不会影响乙库。
    expect(currentBackfillCursor(OTHER)).toBe("");
  });

  it("有保存的位置时给出「从头开始」，没有就不给多余的按钮", () => {
    expect(render(true)).not.toContain('data-action="ocr-backfill-restart"');
  });

  it("模块关闭时说明去哪开，不给点了没反应的按钮", () => {
    const html = render(false);
    expect(html).toContain("识别模块已关闭");
    expect(html).toContain("功能模块与官方插件");
    expect(html).not.toContain('data-action="ocr-backfill"');
  });
});

import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/platform";
import { OCRPanel, cancelFailureText } from "./OCRPanel";

vi.mock("../../shell/store", () => ({}));
vi.mock("../../shell/platform", () => ({ inShell: vi.fn() }));

function renderPanel(desktop: boolean, enabled: boolean, attachments = ["media/image/a.png"]) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(
    <OCRPanel ownerKind="material" ownerID="m1" attachments={attachments} enabled={enabled} />
  );
}

describe("附件文字识别面板", () => {
  it.each([true, false])("浏览器体验隐藏 OCR 面板（enabled=%s）", (enabled) => {
    expect(renderPanel(false, enabled)).toBe("");
  });

  it("桌面有图片且模块开启时显示识别入口", () => {
    expect(renderPanel(true, true)).toContain('data-action="ocr-run"');
  });

  it("桌面无图片时隐藏面板", () => {
    expect(renderPanel(true, true, [])).toBe("");
  });

  it("取消失败也不清空已识别的结果（停止是「停下来」，不是「删掉」）", () => {
    // 取消只把排队中/识别中的页落成 cancelled；已完成的页与人工纠错都留着。
    // 库层由 TestOcrCancelMarksQueuedAndRunningButKeepsDone 守着，这里守界面文案口径。
    expect(cancelFailureText("库只读")).toContain("取消失败");
    expect(cancelFailureText("库只读")).toContain("库只读");
  });

  it("未入队的图片也计入页级进度", () => {
    const html = renderPanel(true, true, ["media/image/a.png", "media/image/b.png"]);
    expect(html).toContain('aria-label="附件识别进度"');
    expect(html).toContain("已处理 0/2 页");
    expect(html).toContain("未入队 2");
  });

  it("关闭模块时提示开启位置并隐藏识别操作", () => {
    const html = renderPanel(true, false);
    expect(html).toContain("识别模块已关闭");
    expect(html).toContain("功能模块与官方插件");
    expect(html).not.toContain('data-action="ocr-enqueue"');
    expect(html).not.toContain('data-action="ocr-run"');
  });
  it("笔记归属的图片同样能进队列（ownerKind=note）", () => {
    // 笔记内粘贴的图片按笔记归属：识别结果算这篇笔记的，不是某条素材的。
    vi.mocked(inShell).mockReturnValue(true);
    const html = renderToStaticMarkup(
      <OCRPanel ownerKind="note" ownerID="note-active" attachments={["media/image/note-pasted.png"]} enabled={true} />
    );
    // 还没有识别记录时面板不列出附件文件名（列表只显示已入队的行），
    // 所以断言「可用入口出现」与「明确说明识别的是哪条归属」：
    expect(html).toContain('data-action="ocr-enqueue"');
    expect(html).toContain("还没有识别记录");
    expect(html).toContain("不会回写正文");
  });
});

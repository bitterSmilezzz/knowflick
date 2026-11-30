import { describe, expect, it } from "vitest";
import { ocrProgress, ocrProgressText } from "./ocrProgress";

describe("识别进度", () => {
  it.each([
    { why: "空列表", rows: [] as string[], finished: 0, total: 0 },
    { why: "三张图片中只有一张已识别", rows: ["done"], finished: 1, total: 3 },
    { why: "全部排队", rows: ["queued", "queued"], finished: 0, total: 2 },
    { why: "成功与失败都算终结", rows: ["done", "failed"], finished: 2, total: 2 },
    { why: "取消也算终结（否则停止后进度永远停在半路）", rows: ["done", "cancelled"], finished: 2, total: 2 },
    { why: "识别中不算终结", rows: ["done", "running"], finished: 1, total: 2 },
    { why: "未知状态按排队算，不丢页", rows: ["done", "weird"], finished: 1, total: 2 },
  ])("$why → $finished/$total", ({ rows, finished, total }) => {
    const progress = ocrProgress(total, rows.map((status) => ({ status })));
    expect(progress.finished).toBe(finished);
    expect(progress.total).toBe(total);
    expect(progress.unqueued).toBe(total - rows.length);
  });

  it("文案说清各状态数量，不只给一个百分比", () => {
    const text = ocrProgressText(ocrProgress(3, [{ status: "done" }, { status: "failed" }, { status: "queued" }]));
    expect(text).toContain("已处理 2/3 页");
    expect(text).toContain("成功 1");
    expect(text).toContain("失败 1");
    expect(text).toContain("排队 1");
  });
});

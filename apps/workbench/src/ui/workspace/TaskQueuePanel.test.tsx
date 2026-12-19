import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { TaskQueuePanel } from "./TaskQueuePanel";
import { TASK_KINDS, TASK_STATE_LABELS, taskKindLabel } from "../../domain/taskQueue";

describe("后台任务看板", () => {
  it("浏览器体验下说明只在桌面运行，且不给刷新按钮", () => {
    const html = renderToStaticMarkup(<TaskQueuePanel dir="/tmp/library" />);
    expect(html).toContain("后台任务");
    expect(html).toContain("只在桌面客户端运行");
    expect(html).not.toContain("refresh-task-queue");
  });

  it("状态标签覆盖五种任务状态，任务类型有中文名", () => {
    expect(TASK_STATE_LABELS.map(([state]) => state)).toEqual(["queued", "running", "succeeded", "dead", "canceled"]);
    expect(taskKindLabel("capture.fetch")).toBe("网页抓取");
    expect(taskKindLabel("meeting.transcribe")).toBe("会议转写");
    expect(taskKindLabel("unknown.kind")).toBe("unknown.kind");
  });

  it("可按模块暂停的任务类型清单都有中文名", () => {
    expect(TASK_KINDS.length).toBeGreaterThanOrEqual(9);
    for (const kind of TASK_KINDS) {
      expect(taskKindLabel(kind)).not.toBe(kind);
    }
  });
});

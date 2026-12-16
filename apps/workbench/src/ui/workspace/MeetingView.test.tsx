import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setBridgeDispatcher, setBridgeGeneration } from "../../shell/bridge/invoke";
import {
  exportMeetingPackAction,
  MeetingPanel,
  MeetingView,
  startMeetingMinutesAction,
  startMeetingTranscribeAction,
  triggerSelectionAssistAction,
} from "./MeetingView";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

const baseProps = {
  noteId: "", audioPath: "", sourceRef: "", model: "", templateId: "minutes.structured",
  selection: "", selectionMode: "explain",
  busy: false, error: "", notice: "",
  onNoteIdChange: () => {}, onAudioPathChange: () => {}, onSourceRefChange: () => {},
  onModelChange: () => {}, onTemplateChange: () => {}, onSelectionChange: () => {}, onSelectionModeChange: () => {},
  onTranscribe: () => {}, onMinutes: () => {}, onExportPack: () => {}, onSelectionAssist: () => {},
};

describe("会议页面", () => {
  it("渲染模板表单与提示", () => {
    const html = renderToStaticMarkup(<MeetingPanel {...baseProps} notice="已入队" error="失败" />);
    expect(html).toContain("会议");
    expect(html).toContain("结构化摘要");
    expect(html).toContain("决策与待办");
    expect(html).toContain("逐段精要");
    expect(html).toContain("当前模板：结构化摘要");
    expect(html).toContain("开始转写");
    expect(html).toContain("生成纪要");
    expect(html).toContain("导出会议包");
    expect(html).toContain("选区 AI");
    expect(html).toContain("解释");
    expect(html).toContain("已入队");
    expect(html).toContain("失败");
    const container = renderToStaticMarkup(<MeetingView dir="/lib" />);
    expect(container).toContain("会议笔记 ID");
  });

  it("动作函数校验并调用桥接", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("ExportMeetingPack")) {
        return { fileName: "评审会-会议包.zip", dataBase64: btoa("PK\x03\x04"), minutes: 1, transcripts: 2, attachments: ["media/image/a.png"], skipped: ["media/document/missing.pdf"] };
      }
      return "job-1";
    });
    setBridgeGeneration(10);
    setBridgeDispatcher(dispatch);
    await expect(startMeetingTranscribeAction({ noteId: "", audioPath: "" })).rejects.toThrow("音频路径");
    await expect(startMeetingTranscribeAction({ noteId: " n1 ", audioPath: " media/audio/a.ogg ", sourceRef: " ref ", model: " whisper " }, "/lib")).resolves.toBe("转写任务已加入后台队列");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.TriggerMeetingTranscribe", 10, "n1", "media/audio/a.ogg", "ref", "whisper");
    await expect(startMeetingMinutesAction({ noteId: " ", templateId: "minutes.structured" })).rejects.toThrow("会议笔记 ID");
    await expect(startMeetingMinutesAction({ noteId: "n1", templateId: "minutes.decisions_todos", model: "m" }, "/lib")).resolves.toBe("纪要任务已加入后台队列（决策与待办）");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.TriggerMeetingMinutes", 10, "n1", "", "minutes.decisions_todos", "m", "", 0);

    await expect(exportMeetingPackAction(" ", "/lib", {})).rejects.toThrow("会议笔记 ID");
    const saveFn = vi.fn(async () => null);
    await expect(exportMeetingPackAction("n1", "/lib", { save: saveFn })).resolves.toBe("已取消保存会议包");
    const writeFn = vi.fn(async () => "/tmp/pack.zip");
    await expect(exportMeetingPackAction("n1", "/lib", { save: vi.fn(async () => "/tmp/pack.zip"), write: writeFn })).resolves.toContain("已导出会议包：评审会-会议包.zip");
    expect(writeFn).toHaveBeenCalledWith("/tmp/pack.zip", expect.any(Uint8Array));
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ExportMeetingPack", 10, "n1");
    await expect(triggerSelectionAssistAction({ selection: " " })).rejects.toThrow("选中的文本");
    await expect(triggerSelectionAssistAction({ selection: " 需要分析的一段 ", noteId: "n1", mode: "analyze", model: "m" }, "/lib")).resolves.toBe("选区 AI 任务已加入后台队列");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.TriggerSelectionAssist", 10, { selection: "需要分析的一段", noteId: "n1", noteTitle: "", mode: "analyze", model: "m" });
  });
});

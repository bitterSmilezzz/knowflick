import { afterEach, describe, expect, it, vi } from "vitest";
import { triggerFeedDigest, triggerFeedPoll, triggerMediaTranscode, triggerMeetingMinutes, triggerMeetingTranscribe } from "../store";
import { setBridgeDispatcher, setBridgeGeneration } from "./invoke";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

describe("服务触发入口桥接", () => {
  it("triggerFeedPoll 传 generation 与 sourceId", async () => {
    const dispatch = vi.fn(async () => "job-1");
    setBridgeGeneration(3);
    setBridgeDispatcher(dispatch);
    await expect(triggerFeedPoll("src-1", "/lib")).resolves.toBe("job-1");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.TriggerFeedPoll", 3, "src-1");
  });

  it("triggerFeedDigest 传周期/来源/模型", async () => {
    const dispatch = vi.fn(async () => "job-digest");
    setBridgeGeneration(6);
    setBridgeDispatcher(dispatch);
    await expect(triggerFeedDigest("weekly", ["s1", "s2"], "m1", "/lib")).resolves.toBe("job-digest");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.TriggerFeedDigest", 6, "weekly", ["s1", "s2"], "m1");
  });

  it("triggerMeetingTranscribe 传全部字段（默认空串）", async () => {
    const dispatch = vi.fn(async () => "job-2");
    setBridgeGeneration(4);
    setBridgeDispatcher(dispatch);
    await triggerMeetingTranscribe({ noteId: "n1", audioPath: "/tmp/a.wav" }, "/lib");
    expect(dispatch).toHaveBeenCalledWith(
      "main.PreviewService.TriggerMeetingTranscribe", 4, "n1", "/tmp/a.wav", "", "",
    );
  });

  it("triggerMeetingMinutes 传模板/模型/sourceRef/transcriptRev", async () => {
    const dispatch = vi.fn(async () => "job-3");
    setBridgeGeneration(5);
    setBridgeDispatcher(dispatch);
    await triggerMeetingMinutes({
      noteId: "n1", noteTitle: "周会", templateId: "minutes.decisions_todos",
      model: "m1", sourceRef: "media/audio/a.webm", transcriptRev: 2,
    }, "/lib");
    expect(dispatch).toHaveBeenCalledWith(
      "main.PreviewService.TriggerMeetingMinutes", 5, "n1", "周会",
      "minutes.decisions_todos", "m1", "media/audio/a.webm", 2,
    );
  });
});


describe("媒体转码触发桥接", () => {
  it("triggerMediaTranscode 传相对路径与编码参数", async () => {
    const dispatch = vi.fn(async () => "job-transcode");
    setBridgeGeneration(7);
    setBridgeDispatcher(dispatch);
    await expect(triggerMediaTranscode({
      inputPath: "media/audio/in.wav", outputPath: "media/audio/out.ogg", bitrateKbps: 48,
    }, "/lib")).resolves.toBe("job-transcode");
    expect(dispatch).toHaveBeenCalledWith(
      "main.PreviewService.TriggerMediaTranscode", 7, "media/audio/in.wav", "media/audio/out.ogg", 48, 0, 0,
    );
  });
});

import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setBridgeDispatcher, setBridgeGeneration } from "../../shell/bridge/invoke";
import {
  discardRecordingUploadAction,
  finalizeRecordingUploadAction,
  formatRecordingElapsed,
  loadPendingRecordings,
  MeetingRecorder,
  MeetingRecorderPanel,
  pickRecorderMime,
  resumeRecordingUploadAction,
  saveRecordedAudio,
  uploadRecordingChunkAction,
} from "./MeetingRecorder";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

const baseProps = {
  status: "idle" as const, elapsedMs: 0, savedPath: "", pendingUploads: [], error: "", notice: "",
  onStart: () => {}, onStop: () => {}, onPause: () => {}, onResume: () => {}, onResumePending: () => {}, onDiscardPending: () => {},
};

describe("会议录音组件", () => {
  it("各录音状态渲染", () => {
    const idle = renderToStaticMarkup(<MeetingRecorderPanel {...baseProps} />);
    expect(idle).toContain("未录音");
    expect(idle).toContain("开始录音");
    expect(idle).toContain("00:00");
    const recording = renderToStaticMarkup(<MeetingRecorderPanel {...baseProps} status="recording" elapsedMs={65500} notice="录音中" error="设备错误" />);
    expect(recording).toContain("录音中");
    expect(recording).toContain("01:05");
    expect(recording).toContain("停止并保存");
    expect(recording).toContain("暂停");
    expect(recording).toContain("设备错误");
    const paused = renderToStaticMarkup(<MeetingRecorderPanel {...baseProps} status="paused" elapsedMs={3661000} />);
    expect(paused).toContain("已暂停");
    expect(paused).toContain("1:01:01");
    expect(paused).toContain("继续录音");
    const saving = renderToStaticMarkup(<MeetingRecorderPanel {...baseProps} status="saving" savedPath="media/audio/a.webm" />);
    expect(saving).toContain("正在保存录音");
    expect(saving).toContain("media/audio/a.webm");
    expect(renderToStaticMarkup(<MeetingRecorder dir="/lib" />)).toContain("会议录音");
    const withPending = renderToStaticMarkup(<MeetingRecorderPanel {...baseProps} pendingUploads={[{ uploadId: "rec-upload-12345", chunks: 3, totalBytes: 4096, mime: "audio/webm", updatedAt: 1 }]} />);
    expect(withPending).toContain("未完成的录音上传");
    expect(withPending).toContain("rec-upload-12345");
    expect(withPending).toContain("3 个分片");
    expect(withPending).toContain("恢复合并");
    expect(withPending).toContain("丢弃");
  });

  it("时间格式化与 MIME 选择", () => {
    expect(formatRecordingElapsed(-1)).toBe("00:00");
    expect(formatRecordingElapsed(Number.NaN)).toBe("00:00");
    expect(formatRecordingElapsed(9000)).toBe("00:09");
    expect(formatRecordingElapsed(3_600_000)).toBe("1:00:00");
    expect(pickRecorderMime()).toBe("audio/webm;codecs=opus");
    expect(pickRecorderMime((type) => type === "audio/ogg;codecs=opus")).toBe("audio/ogg;codecs=opus");
    expect(pickRecorderMime((type) => type === "audio/mp4")).toBe("audio/mp4");
    expect(pickRecorderMime(() => false)).toBe("");
  });

  it("录音保存动作校验并调用桥接", async () => {
    const dispatch = vi.fn(async () => "media/audio/rec-1.webm");
    setBridgeGeneration(12);
    setBridgeDispatcher(dispatch);
    await expect(saveRecordedAudio(new Uint8Array(), "audio/webm")).rejects.toThrow("录音内容为空");
    await expect(saveRecordedAudio(new Uint8Array([1, 2, 3]), "", "/lib")).resolves.toBe("media/audio/rec-1.webm");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SaveMediaCapture", 12, "audio", "audio/webm", "AQID");
    const chunkDispatch = vi.fn(async (name: string) => name.endsWith("UploadRecordingChunk") ? 1 : "media/audio/rec-2.webm");
    setBridgeDispatcher(chunkDispatch);
    await expect(uploadRecordingChunkAction("", "audio/webm", 0, new Uint8Array([1]))).rejects.toThrow("上传标识");
    await expect(uploadRecordingChunkAction("rec-upload-12345", "audio/webm", 0, new Uint8Array())).rejects.toThrow("分片内容为空");
    await expect(uploadRecordingChunkAction("rec-upload-12345", "audio/webm", 0, new Uint8Array([1, 2]))).resolves.toBe(1);
    expect(chunkDispatch).toHaveBeenCalledWith("main.PreviewService.UploadRecordingChunk", 12, "rec-upload-12345", "audio/webm", 0, "AQI=");
    await expect(finalizeRecordingUploadAction("rec-upload-12345", "audio/webm", 0)).rejects.toThrow("分片数量无效");
    await expect(finalizeRecordingUploadAction("rec-upload-12345", "", 3, "/lib")).resolves.toBe("media/audio/rec-2.webm");
    expect(chunkDispatch).toHaveBeenCalledWith("main.PreviewService.FinalizeRecordingUpload", 12, "rec-upload-12345", "audio/webm", 3);
    const pendingDispatch = vi.fn(async (name: string) => {
      if (name.endsWith("ListRecordingUploads")) return [{ uploadId: "rec-upload-12345", chunks: 3, totalBytes: 10, mime: "audio/ogg", updatedAt: 1 }];
      if (name.endsWith("FinalizeRecordingUpload")) return "media/audio/resumed.ogg";
      return null;
    });
    setBridgeDispatcher(pendingDispatch);
    await expect(loadPendingRecordings("/lib")).resolves.toHaveLength(1);
    expect(pendingDispatch).toHaveBeenCalledWith("main.PreviewService.ListRecordingUploads", 12);
    await expect(resumeRecordingUploadAction({ uploadId: "rec-upload-12345", chunks: 3, mime: "audio/ogg" }, "/lib")).resolves.toBe("已恢复录音：media/audio/resumed.ogg");
    expect(pendingDispatch).toHaveBeenCalledWith("main.PreviewService.FinalizeRecordingUpload", 12, "rec-upload-12345", "audio/ogg", 3);
    await expect(discardRecordingUploadAction("rec-upload-12345", "/lib")).resolves.toBe("已丢弃未完成的录音上传");
    expect(pendingDispatch).toHaveBeenCalledWith("main.PreviewService.DiscardRecordingUpload", 12, "rec-upload-12345");
  });
});

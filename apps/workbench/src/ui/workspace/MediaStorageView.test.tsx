import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setBridgeDispatcher, setBridgeGeneration } from "../../shell/bridge/invoke";
import { cleanupDerivedMediaWithNotice, enqueueMediaTranscodeFromForm, generateImageThumbnailWithNotice, MediaStoragePanel, MediaStorageView } from "./MediaStorageView";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

const baseProps = {
  usage: null, limit: "0", sha: "", maxSide: "320",
  transcodeInput: "", transcodeOutput: "", transcodeBitrate: "", transcodeSampleRate: "", transcodeChannels: "",
  busy: false, error: "", notice: "",
  onLimitChange: () => {}, onShaChange: () => {}, onMaxSideChange: () => {}, onRefresh: () => {}, onCleanup: () => {}, onGenerateThumbnail: () => {},
  onTranscodeInputChange: () => {}, onTranscodeOutputChange: () => {}, onTranscodeBitrateChange: () => {},
  onTranscodeSampleRateChange: () => {}, onTranscodeChannelsChange: () => {}, onEnqueueTranscode: () => {},
};

describe("媒体存储页面", () => {
  it("空状态渲染", () => {
    const html = renderToStaticMarkup(<MediaStoragePanel {...baseProps} error="读取失败" notice="完成" />);
    expect(html).toContain("媒体存储");
    expect(html).toContain("尚未读取媒体用量");
    expect(html).toContain("读取失败");
    expect(html).toContain("完成");
    const container = renderToStaticMarkup(<MediaStorageView dir="/lib" />);
    expect(container).toContain("清理未引用派生媒体");
    expect(container).toContain("加入转码任务");
  });

  it("音频转码表单渲染输入与提交", () => {
    const html = renderToStaticMarkup(
      <MediaStoragePanel
        {...baseProps}
        transcodeInput="media/audio/in.m4a"
        transcodeOutput="media/audio/out.ogg"
        transcodeBitrate="48"
        transcodeSampleRate="44100"
        transcodeChannels="1"
      />,
    );
    expect(html).toContain('aria-label="待转码音频路径"');
    expect(html).toContain('aria-label="转码输出路径"');
    expect(html).toContain('value="media/audio/in.m4a"');
    expect(html).toContain('value="media/audio/out.ogg"');
    expect(html).toContain('value="48"');
    expect(html).toContain('value="44100"');
    expect(html).toContain('value="1"');
    expect(html).toContain("加入转码任务");
  });

  it("渲染用量与分类", () => {
    const html = renderToStaticMarkup(
      <MediaStoragePanel
        {...baseProps}
        limit="1000000"
        usage={{
          usedBytes: 1500000, limitBytes: 1000000, remainingBytes: 0, exceeded: true,
          originalBytes: 1200000, derivedBytes: 300000, reclaimableBytes: 100000, reclaimableCount: 2,
          kinds: [{ kind: "image", count: 3, bytes: 1200000 }, { kind: "thumbnail", count: 2, bytes: 300000 }],
        }}
      />,
    );
    expect(html).toContain("已用 1.4 MB");
    expect(html).toContain("原件 1.1 MB");
    expect(html).toContain("派生 293 KB");
    expect(html).toContain("配额占用 100%");
    expect(html).toContain("已超出配额");
    expect(html).toContain("可清理派生件 2 个");
    expect(html).toContain("图片：3 个");
    expect(html).toContain("缩略图：2 个");
  });

  it("渲染空媒体库分支", () => {
    const html = renderToStaticMarkup(
      <MediaStoragePanel
        {...baseProps}
        usage={{ usedBytes: 0, limitBytes: 0, remainingBytes: -1, exceeded: false, originalBytes: 0, derivedBytes: 0, reclaimableBytes: 0, reclaimableCount: 0, kinds: [] }}
      />,
    );
    expect(html).toContain("媒体库为空");
    expect(html).toContain("配额占用 0%");
  });

  it("动作函数调用桥接并格式化回执", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("CleanupDerivedMedia")) return { removed: 2, freedBytes: 2048, removedKinds: ["thumbnail"] };
      if (name.endsWith("GenerateImageThumbnail")) return { sha256: "thumb-sha", sizeBytes: 1536 };
      return null;
    });
    setBridgeGeneration(11);
    setBridgeDispatcher(dispatch);
    await expect(cleanupDerivedMediaWithNotice("/lib")).resolves.toBe("已清理 2 项派生媒体，释放 2.0 KB");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.CleanupDerivedMedia", 11);
    await expect(generateImageThumbnailWithNotice("  ", 128)).rejects.toThrow("SHA-256");
    await expect(generateImageThumbnailWithNotice("src-sha", 128, "/lib")).resolves.toBe("已生成缩略图（1.5 KB）");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.GenerateImageThumbnail", 11, "src-sha", 128);
    const invalidSide = vi.fn(async () => ({ sha256: "t", sizeBytes: 10 }));
    setBridgeDispatcher(invalidSide);
    await generateImageThumbnailWithNotice("src-sha", Number.NaN);
    expect(invalidSide).toHaveBeenCalledWith("main.PreviewService.GenerateImageThumbnail", 11, "src-sha", 320);
    const transcode = vi.fn(async () => "job-7");
    setBridgeDispatcher(transcode);
    await expect(enqueueMediaTranscodeFromForm({ inputPath: " ", outputPath: "media/audio/out.ogg", bitrateKbps: "48", sampleRate: "", channels: "" })).rejects.toThrow("待转码音频路径");
    await expect(enqueueMediaTranscodeFromForm({ inputPath: "media/audio/in.m4a", outputPath: " ", bitrateKbps: "48", sampleRate: "", channels: "" })).rejects.toThrow("转码输出路径");
    await expect(enqueueMediaTranscodeFromForm({ inputPath: " media/audio/in.m4a ", outputPath: " media/audio/out.ogg ", bitrateKbps: "48", sampleRate: "44100", channels: "2" }, "/lib")).resolves.toBe("已加入转码任务（job-7）");
    expect(transcode).toHaveBeenCalledWith("main.PreviewService.TriggerMediaTranscode", 11, "media/audio/in.m4a", "media/audio/out.ogg", 48, 44100, 2);
    await expect(enqueueMediaTranscodeFromForm({ inputPath: "in.m4a", outputPath: "out.ogg", bitrateKbps: "abc", sampleRate: "-1", channels: "0" })).resolves.toBe("已加入转码任务（job-7）");
    expect(transcode).toHaveBeenLastCalledWith("main.PreviewService.TriggerMediaTranscode", 11, "in.m4a", "out.ogg", 0, 0, 0);
  });
});

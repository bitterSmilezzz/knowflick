import { afterEach, describe, expect, it, vi } from "vitest";
import {
  cleanupDerivedMedia,
  confirmAuthorityCandidate,
  dismissAuthorityCandidate,
  exportMeetingPack,
  generateImageThumbnail,
  listAuthorityCandidates,
  mediaStorageUsage,
  runSyncV2,
  triggerAuthorityCandidates,
  writeFeedCredential,
} from "../store";
import { setBridgeDispatcher, setBridgeGeneration } from "./invoke";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

describe("同步 v2 / 媒体 / 会议包 / 权威候选桥接", () => {
  it("runSyncV2 透传后端与凭据参数", async () => {
    const dispatch = vi.fn(async () => ({ pushed: { batches: [] } }));
    setBridgeGeneration(2);
    setBridgeDispatcher(dispatch);
    await runSyncV2("webdav", "https://dav.example", "u", "s", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.RunSyncV2", 2, "webdav", "https://dav.example", "u", "s");
  });

  it("writeFeedCredential 传凭据名与值", async () => {
    const dispatch = vi.fn(async () => null);
    setBridgeGeneration(3);
    setBridgeDispatcher(dispatch);
    await writeFeedCredential("x-openai.credential", "token-value", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.WriteFeedCredential", 3, "x-openai.credential", "token-value");
  });

  it("权威候选触发/列表/确认/忽略", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("TriggerAuthorityCandidates")) return "job-1";
      if (name.endsWith("ListAuthorityCandidates")) return [];
      if (name.endsWith("ConfirmAuthorityCandidate")) return { noteId: "n1", created: true };
      return { id: "c1", status: "dismissed" };
    });
    setBridgeGeneration(4);
    setBridgeDispatcher(dispatch);
    await expect(triggerAuthorityCandidates({ gap: "长期股权投资", goalId: "g1" }, "m1", "/lib")).resolves.toBe("job-1");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.TriggerAuthorityCandidates", 4, { gap: "长期股权投资", goalId: "g1" }, "m1");
    await listAuthorityCandidates({ status: "pending", limit: 20 }, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ListAuthorityCandidates", 4, { status: "pending", limit: 20 });
    await confirmAuthorityCandidate("c1", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ConfirmAuthorityCandidate", 4, "c1");
    await dismissAuthorityCandidate("c1", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.DismissAuthorityCandidate", 4, "c1");
  });

  it("会议包导出与媒体配额/缩略图/清理", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("ExportMeetingPack")) return { fileName: "包.zip", dataBase64: "AA==" };
      if (name.endsWith("MediaStorageUsage")) return { usedBytes: 1 };
      if (name.endsWith("GenerateImageThumbnail")) return { sha256: "abc" };
      return { removed: 1, freedBytes: 2 };
    });
    setBridgeGeneration(5);
    setBridgeDispatcher(dispatch);
    await exportMeetingPack("note-1", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ExportMeetingPack", 5, "note-1");
    await mediaStorageUsage(1024, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.MediaStorageUsage", 5, 1024);
    await generateImageThumbnail("sha-1", 256, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.GenerateImageThumbnail", 5, "sha-1", 256);
    await cleanupDerivedMedia("/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.CleanupDerivedMedia", 5);
  });
});

import { afterEach, describe, expect, it, vi } from "vitest";
import { captureFragment } from "../store";
import { setBridgeDispatcher, setBridgeGeneration } from "./invoke";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

describe("captureFragment 桥接", () => {
  it("把输入对象与当前 generation 交给 Go 的 CaptureFragment", async () => {
    const dispatch = vi.fn(async () => ({
      noteId: "note-1",
      created: true,
      jobId: "job-1",
      revision: 1,
      fragment: {
        noteId: "note-1",
        kind: "link",
        sourceUrl: "https://example.com/a",
        normalizedUrl: "https://example.com/a",
        site: "",
        author: "",
        capturedAt: 1000,
        intent: "参考这个风格",
        status: "inbox",
        snapshotRef: "",
        createdAt: 1000,
        updatedAt: 1000,
      },
    }));
    setBridgeGeneration(5);
    setBridgeDispatcher(dispatch);

    const result = await captureFragment({
      kind: "link",
      sourceUrl: "https://example.com/a",
      intent: "参考这个风格",
      noteTitle: "",
    }, "/isolated");

    expect(dispatch).toHaveBeenCalledWith(
      "main.PreviewService.CaptureFragment",
      5,
      expect.objectContaining({ kind: "link", sourceUrl: "https://example.com/a", intent: "参考这个风格" }),
    );
    expect(result.created).toBe(true);
    expect(result.fragment.normalizedUrl).toBe("https://example.com/a");
  });
});

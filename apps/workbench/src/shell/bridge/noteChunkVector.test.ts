import { afterEach, describe, expect, it, vi } from "vitest";
import { noteSearchChunksVector, noteSearchChunksVectorIndexed } from "../store";
import { setBridgeDispatcher, setBridgeGeneration } from "./invoke";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

describe("分块向量检索桥接", () => {
  it("精确版把 queryEmbedding 作为 query 传给 Go", async () => {
    const dispatch = vi.fn(async () => []);
    setBridgeGeneration(4);
    setBridgeDispatcher(dispatch);
    const vec = [0.1, 0.2, 0.3];
    await noteSearchChunksVector(vec, { provider: "local", model: "m1" }, 3, "project-1", "/lib");
    expect(dispatch).toHaveBeenCalledWith(
      "main.PreviewService.SearchNoteChunksVector",
      4, vec, "local", "m1", 3,
    );
  });

  it("索引版多传 nprobe 并默认 8", async () => {
    const dispatch = vi.fn(async () => []);
    setBridgeGeneration(2);
    setBridgeDispatcher(dispatch);
    const vec = [0.5, 0.5];
    await noteSearchChunksVectorIndexed(vec, { provider: "p", model: "m" }, 5, undefined, "/lib");
    expect(dispatch).toHaveBeenCalledWith(
      "main.PreviewService.SearchNoteChunksVectorIndexed",
      2, vec, "p", "m", 5, 8,
    );
    await noteSearchChunksVectorIndexed(vec, { provider: "p", model: "m" }, 5, 16, "/lib");
    expect(dispatch).toHaveBeenLastCalledWith(
      "main.PreviewService.SearchNoteChunksVectorIndexed",
      2, vec, "p", "m", 5, 16,
    );
  });
});

import { afterEach, expect, it, vi } from "vitest";
import { previewIntervals } from "../../domain/review";
import { dbLoadCards, dbSearchCardsFts, dbUpsertCard } from "../store";
import { setBridgeDispatcher, setBridgeGeneration } from "./invoke";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

it("loads complete study fields and the edit version across the native bridge", async () => {
  const now = 1_790_000_000_000;
  const raw = {
    id: "study-card", version: 4, headline: "复习用卡", createdAt: now,
    lastReviewedAt: now, reviewCount: 3, repetition: 2, intervalDays: 3.5,
    easeFactor: 2.4, masteryLevel: 1, stability: 3.1, difficulty: 4,
  };
  const dispatch = vi.fn(async (name: string, ..._args: unknown[]) =>
    name.endsWith("ListWorkspaceCards") ? [raw] : undefined,
  );
  setBridgeGeneration(7);
  setBridgeDispatcher(dispatch);

  const cards = await dbLoadCards("/isolated", 200, 200);
  expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ListWorkspaceCards", 7, 200, 200);
  expect(cards).toHaveLength(1);
  expect(cards[0]).toMatchObject(raw);
  expect(Object.values(previewIntervals(cards[0], "fsrs", now)).every(Number.isFinite)).toBe(true);

  await dbUpsertCard(cards[0], "/isolated");
  expect(dispatch).toHaveBeenLastCalledWith("main.PreviewService.SaveCardContent", 7,
    expect.objectContaining({ id: raw.id, version: 4 }));
});

it("retains the edit summary shape for card search results", async () => {
  const dispatch = vi.fn(async () => ({ cards: [{ id: "search-result", version: 2, content: { headline: "搜索结果" } }] }));
  setBridgeDispatcher(dispatch);
  expect(await dbSearchCardsFts("搜索")).toEqual([expect.objectContaining({ id: "search-result", headline: "搜索结果" })]);
  expect(dispatch).toHaveBeenCalledWith("main.PreviewService.BrowseCards", 0, "搜索", 0);
});

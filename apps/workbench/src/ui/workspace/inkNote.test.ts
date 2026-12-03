/**
 * inkNote 的行为锁（批 2-C2 第四步）。
 *
 * 钉住两条与界面无关、但会在拆分时被改错的判定：
 *  1. 浏览器体验没有可写目录 → mediaPath 为 null 且 savedInline=true，
 *     **不能假装笔迹已存到本机**（备份恢复要靠这个字段判断）；
 *  2. 桌面端附件写入失败要给可操作的中文原因，不把底层 err 原样抛给用户。
 */
import { describe, expect, it, vi } from "vitest";
import { inkMaterialFor, inkSaveFailure, inkSavedNotice, saveInkMaterial } from "./inkNote";
import type { InkDocument } from "../../domain/ink";

const doc = (strokes = 3): InkDocument => ({
  strokes: Array.from({ length: strokes }, (_, i) => ({ points: [{ x: i, y: i, t: i }] })),
}) as unknown as InkDocument;

const now = new Date("2026-12-03T10:00:00+08:00");

describe("手写笔记落库", () => {
  it("浏览器体验：mediaPath 为 null 且 savedInline=true，不假装已存到本机", () => {
    const bytes = new TextEncoder().encode("{}");
    const material = inkMaterialFor(doc(), { mediaPath: null, bytes, inShell: false, now });
    expect(material.mediaPath).toBeNull();
    expect(JSON.parse(material.metadataJson).savedInline).toBe(true);
    expect(material.sourceType).toBe("ink");
  });

  it("桌面端写入成功：savedInline=false 且带上附件路径", () => {
    const bytes = new TextEncoder().encode("{}");
    const material = inkMaterialFor(doc(), { mediaPath: "media/ink/x.json", bytes, inShell: true, now });
    expect(material.mediaPath).toBe("media/ink/x.json");
    expect(JSON.parse(material.metadataJson).savedInline).toBe(false);
    expect(material.mediaSizeBytes).toBe(bytes.byteLength);
  });

  it("附件写入失败给出可操作的中文原因", () => {
    const message = inkSaveFailure(new Error("磁盘已满"));
    expect(message).toContain("笔迹没能存到本机");
    expect(message).toContain("磁盘已满");
  });

  it("回执文案区分「本机」与「仅本页存储」", () => {
    expect(inkSavedNotice(5, true)).toContain("本机");
    expect(inkSavedNotice(5, false)).toContain("仅保存在本页存储");
  });

  it("桌面端存货失败时不写素材，错误向上抛", async () => {
    const storeMaterial = vi.fn(async () => {});
    await expect(
      saveInkMaterial(doc(), {
        dir: "/tmp/lib",
        inShell: () => true,
        saveMedia: async () => { throw new Error("权限不足"); },
        storeMaterial,
      }, now),
    ).rejects.toThrow("笔迹没能存到本机");
    // 关键：失败了就不该留下一条「看着已保存」的空壳素材。
    expect(storeMaterial).not.toHaveBeenCalled();
  });
});

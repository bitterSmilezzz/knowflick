/**
 * batchArchive 的边界用例（批 2-C2 第五步）。
 *
 * 钉住的规则：只归档**被选中且仍在 inbox** 的素材；
 * 其余（未选中、已处理、已归档）一律不碰——
 * 尤其是不能刷新它们的 updatedAt，否则归档时间会被「再点一次」推后，历史失真。
 */
import { describe, expect, it } from "vitest";
import { archiveTargets } from "./batchArchive";
import type { RawMaterial } from "../../shell/store";

const m = (id: string, status: string): RawMaterial =>
  ({ id, inboxStatus: status, updatedAt: 1000 } as unknown as RawMaterial);

describe("批量归档的范围规则", () => {
  it("只归档被选中且仍是 inbox 的", () => {
    const out = archiveTargets(
      [m("a", "inbox"), m("b", "inbox"), m("c", "inbox")],
      new Set(["a", "c"]),
      5000,
    );
    expect(out.map((x) => x.id)).toEqual(["a", "c"]);
    expect(out.every((x) => x.inboxStatus === "processed")).toBe(true);
    expect(out.every((x) => x.updatedAt === 5000)).toBe(true);
  });

  it("已处理/已归档的即使被选中也不改动（不刷新 updatedAt）", () => {
    const out = archiveTargets(
      [m("done", "processed"), m("arch", "archived")],
      new Set(["done", "arch"]),
      5000,
    );
    expect(out).toEqual([]);
  });

  it("没选中任何一条时返回空，调用方据此跳过整段写盘", () => {
    expect(archiveTargets([m("a", "inbox")], new Set(), 5000)).toEqual([]);
  });

  it("不改动原数组里的对象（纯函数，不就地修改）", () => {
    const original = m("a", "inbox");
    archiveTargets([original], new Set(["a"]), 5000);
    expect(original.inboxStatus).toBe("inbox");
    expect(original.updatedAt).toBe(1000);
  });
});

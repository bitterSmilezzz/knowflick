/**
 * batchArchive 的边界用例（批 2-C2 第五步）。
 *
 * 钉住的规则：只归档**被选中且仍在 inbox** 的素材；
 * 其余（未选中、已处理、已归档）一律不碰——
 * 尤其是不能刷新它们的 updatedAt，否则归档时间会被「再点一次」推后，历史失真。
 */
import { describe, expect, it } from "vitest";
import { archiveDisposition, archiveNotice, archiveTargets } from "./batchArchive";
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

describe("归档的三种处境（调用方处置）", () => {
  it("没选任何东西 → none，且不给提示", () => {
    const d = archiveDisposition([m("a", "inbox")], new Set(), 5000);
    expect(d.kind).toBe("none");
    expect(archiveNotice(d)).toBeNull();
  });

  it("选了但都已在归档区 → all-already-archived，并给出诚实提示", () => {
    // 这条是原实现的静默失败：直接 return，选择没清、也没提示。
    const d = archiveDisposition([m("done", "processed")], new Set(["done"]), 5000);
    expect(d.kind).toBe("all-already-archived");
    expect(archiveNotice(d)).toContain("都已在归档区");
  });

  it("有可归档的 → archive，提示报实际归档条数而非选中条数", () => {
    const d = archiveDisposition(
      [m("a", "inbox"), m("done", "processed")],
      new Set(["a", "done"]),
      5000,
    );
    expect(d.kind).toBe("archive");
    const notice = archiveNotice(d);
    // 选中 2 条、实际归档 1 条 —— 提示必须是 1。
    expect(notice).toContain("已归档 1 条");
    expect(notice).not.toContain("已归档 2 条");
  });
});

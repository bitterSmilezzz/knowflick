import { describe, expect, it } from "vitest";
import { formatSnapshotBytes, latestSnapshotOf, snapshotAbsenceReason, snapshotDeleteLabel } from "./snapshot";

const snap = (materialId: string, capturedAt: number) => ({ materialId, capturedAt, bytes: 10 });

describe("网页快照", () => {
  it("取这条素材最新的快照", () => {
    const all = [snap("m1", 100), snap("m1", 300), snap("m1", 200)];
    expect(latestSnapshotOf(all, "m1")?.capturedAt).toBe(300);
  });

  it("不把别的素材的快照算进来", () => {
    const all = [snap("m1", 100), snap("m2", 900)];
    expect(latestSnapshotOf(all, "m1")?.capturedAt).toBe(100);
    expect(latestSnapshotOf(all, "m3")).toBeNull();
  });

  it("删除前就说清释放多少：删完才报不算确认", () => {
    const one = { capturedAt: new Date("2026-11-01T00:00:00Z").getTime(), bytes: 4096, missing: false };
    expect(snapshotDeleteLabel(one, false)).toContain("4.0 KB");
    const armed = snapshotDeleteLabel(one, true);
    expect(armed).toContain("将释放 4.0 KB");
    expect(armed).toContain("不影响笔记正文");
    expect(armed).toContain("不可撤销");
  });

  it("正文文件已经不在时不承诺释放，只说删记录", () => {
    const ghost = { capturedAt: 1700000000000, bytes: 0, missing: true };
    expect(snapshotDeleteLabel(ghost, true)).toContain("删除这条记录");
    expect(snapshotDeleteLabel(ghost, true)).not.toContain("释放");
  });

  it("字节文案在 1 MB 处换单位，不出现 0.00 MB", () => {
    expect(formatSnapshotBytes(512)).toBe("0.5 KB");
    expect(formatSnapshotBytes(1024 * 1024 - 1)).toContain("KB");
    expect(formatSnapshotBytes(1024 * 1024)).toBe("1.0 MB");
    expect(formatSnapshotBytes(0)).toBe("0.0 KB");
  });

  it("没有快照时按有没有来源网址给出不同原因", () => {
    expect(snapshotAbsenceReason("https://example.com/a")).toContain("抓取正文");
    expect(snapshotAbsenceReason("https://example.com/a")).toContain("手动粘贴");
    expect(snapshotAbsenceReason(null)).toContain("没有来源网址");
    expect(snapshotAbsenceReason("")).toContain("没有来源网址");
  });
});

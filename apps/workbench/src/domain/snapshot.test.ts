import { describe, expect, it } from "vitest";
import { latestSnapshotOf, snapshotAbsenceReason } from "./snapshot";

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

  it("没有快照时按有没有来源网址给出不同原因", () => {
    expect(snapshotAbsenceReason("https://example.com/a")).toContain("抓取正文");
    expect(snapshotAbsenceReason("https://example.com/a")).toContain("手动粘贴");
    expect(snapshotAbsenceReason(null)).toContain("没有来源网址");
    expect(snapshotAbsenceReason("")).toContain("没有来源网址");
  });
});

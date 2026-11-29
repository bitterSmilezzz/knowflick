import { describe, expect, it } from "vitest";
import { webdavUploadResult } from "./backupCollect";

describe("WebDAV 上传回执的数据组装", () => {
  it("版本用后端上报的，不被前端自己算的覆盖", () => {
    const merged = webdavUploadResult({ fileName: "b.kfbackup", version: 11 }, [], 4);
    expect(merged.version).toBe(11);
  });

  it("后端没报版本时才用前端的兜底值", () => {
    const merged = webdavUploadResult({ fileName: "b.kfbackup" }, ["订阅未纳入备份"], 9);
    expect(merged.version).toBe(9);
    expect(merged.gaps).toEqual(["订阅未纳入备份"]);
  });

  it("加密标记原样带到回执", () => {
    const merged = webdavUploadResult({ fileName: "b.kfbackup.enc", encrypted: true, version: 11 }, [], 4);
    expect(merged.encrypted).toBe(true);
    expect(merged.version).toBe(11);
  });
});

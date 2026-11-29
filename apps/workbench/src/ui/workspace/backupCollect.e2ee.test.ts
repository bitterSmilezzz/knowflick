import { describe, expect, it } from "vitest";
import { webdavBackupReceipt } from "./backupCollect";

// 上传回执必须说清「传上去的是什么」：加密与否、格式版本、有没有缺口。
// 界面陈述与实际不一致，比不说更糟——用户会照着错误的说明判断自己的数据。
describe("WebDAV 上传回执", () => {
  const base = { fileName: "knowflick-backup-20261129.kfbackup", sha256: "0123456789abcdef0123", bytes: 1024, gaps: [] };

  it("未加密时如实说明未加密", () => {
    const text = webdavBackupReceipt({ ...base, version: 11 });
    expect(text).toContain("内容未加密");
    expect(text).toContain("v11");
  });

  it("加密时说明服务端看到的是密文且口令没保存", () => {
    const text = webdavBackupReceipt({ ...base, version: 11, encrypted: true });
    expect(text).toContain("已用你的口令加密");
    expect(text).toContain("忘了就解不开");
    expect(text).not.toContain("内容未加密");
  });

  it("部分备份要列出缺口", () => {
    const text = webdavBackupReceipt({ ...base, version: 9, gaps: ["订阅未纳入备份"] });
    expect(text).toContain("部分备份");
    expect(text).toContain("订阅未纳入备份");
  });
});

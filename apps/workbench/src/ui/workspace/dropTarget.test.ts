import { describe, expect, it } from "vitest";
import { dropTargetOf, isBackupFile } from "./dropTarget";

describe("拖拽文件的去向判定", () => {
  it("备份包走恢复，不是当普通文件导入", () => {
    // 判错会把 .kfbackup 当成文本塞进笔记，污染用户数据。
    expect(dropTargetOf(["备份.kfbackup"])).toBe("restore");
  });

  it("扩展名不区分大小写", () => {
    expect(isBackupFile("备份.KFBACKUP")).toBe(true);
    expect(dropTargetOf(["备份.KfBackup"])).toBe("restore");
  });

  it("普通文件走导入", () => {
    expect(dropTargetOf(["笔记.md", "扫描.pdf"])).toBe("import");
  });

  it("混着一件备份时整批走恢复（与 Workspace 的实现一致）", () => {
    // 原实现是 files.filter(...) 后一旦非空就 return，不逐件分流。
    expect(dropTargetOf(["笔记.md", "备份.kfbackup"])).toBe("restore");
  });

  it("空批次没有去向", () => {
    expect(dropTargetOf([])).toBeNull();
  });

  it("名字里含 kfbackup 但不是结尾，不算备份", () => {
    expect(isBackupFile("kfbackup-说明.md")).toBe(false);
    expect(dropTargetOf(["kfbackup-说明.md"])).toBe("import");
  });
});
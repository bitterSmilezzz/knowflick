import { describe, expect, it } from "vitest";
import { isEncryptedBackup } from "./store";

// 加密备份的文件头是 KFENC（见 internal/e2ee 的 header）。
// 恢复入口靠它认出「这是密文，先解密」——认错了会当普通备份包解开，
// 用户看到的是「文件坏了」而不是「需要口令」。
describe("加密备份识别", () => {
  it("认出 KFENC 文件头", () => {
    expect(isEncryptedBackup(new Uint8Array([0x4b, 0x46, 0x45, 0x4e, 0x43, 0, 1, 0]))).toBe(true);
  });

  it("zip 备份包不是密文", () => {
    expect(isEncryptedBackup(new Uint8Array([0x50, 0x4b, 0x03, 0x04]))).toBe(false);
  });

  it("空内容不是密文", () => {
    expect(isEncryptedBackup(new Uint8Array([]))).toBe(false);
  });

  it("头部不完整不算密文", () => {
    expect(isEncryptedBackup(new Uint8Array([0x4b, 0x46]))).toBe(false);
  });
});

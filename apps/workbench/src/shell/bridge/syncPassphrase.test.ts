/**
 * 同步口令两条命令的桥接契约（P3-3）。
 *
 * 为什么需要这条：命令表守卫只核对「方法名存在」，**不核对 payload 键**。
 * 而我一度以为「args 要 generation、store 传 dir」是不匹配——实际不匹配的是注释，
 * 代码是对的：`invoke.ts` 对 `param === "generation"` 会**自动注入当前代际**，
 * 前端多传的 dir 只是被忽略的键。这条用例把该行为钉住，避免以后有人「顺手清理」。
 */
import { describe, expect, it } from "vitest";
import { COMMANDS } from "./commandTable";
import { invoke, setBridgeDispatcher, setBridgeGeneration } from "./invoke";

describe("同步口令命令的桥接契约", () => {
  it("两条命令都已登记，且方法名与 Go 侧一致", () => {
    const read = COMMANDS["sync_read_passphrase"];
    const write = COMMANDS["sync_write_passphrase"];
    expect(read).not.toBeNull();
    expect(write).not.toBeNull();
    expect(read?.method).toBe("ReadSyncPassphrase");
    expect(write?.method).toBe("WriteSyncPassphrase");
  });

  it("generation 由桥接层注入，不依赖前端传 dir", () => {
    // 前端传的是 dir（与 read_webdav_credential 同样的调用形态）。
    // 桥接层必须把 generation 换成当前代际，否则 Go 侧会拿到 undefined → 拒绝。
    setBridgeGeneration(7);
    const calls: unknown[][] = [];
    setBridgeDispatcher(async (_name, ...args) => {
      calls.push(args);
      return "";
    });
    return invoke("sync_read_passphrase", { dir: "/tmp/lib" }).then(() => {
      // args 只有 generation 一个参数；它必须是当前代际 7，而不是 dir 字符串。
      expect(calls[0]).toEqual([7]);
    });
  });

  it("写口令时 value 原样透传（不能把口令当 dir 丢掉）", () => {
    setBridgeGeneration(9);
    const calls: unknown[][] = [];
    setBridgeDispatcher(async (_name, ...args) => {
      calls.push(args);
    });
    return invoke("sync_write_passphrase", { dir: "/tmp/lib", value: "口令" }).then(() => {
      expect(calls[0]).toEqual([9, "口令"]);
    });
  });

  it("「全部重推」必须带上 backend，漏传会让 Go 侧拿到空串直接失败", () => {
    setBridgeGeneration(3);
    const calls: unknown[][] = [];
    setBridgeDispatcher(async (_name, ...args) => {
      calls.push(args);
      return { objects: 0, shardObjects: 0, sealed: 0, alreadySealed: 0, notShards: 0, failed: 0, shards: [] };
    });
    return invoke("sync_repush_all", {
      backend: "webdav",
      baseURL: "https://example.org/dav",
      username: "u",
      secret: "s",
      dir: "/tmp/lib",
    }).then(() => {
      const args = calls[0];
      // 位置顺序与 commandTable.args 对齐：generation, backend, baseURL, username, secret
      expect(args[0]).toBe(3);
      expect(args[1]).toBe("webdav");
      expect(args[2]).toBe("https://example.org/dav");
      expect(args[3]).toBe("u");
      expect(args[4]).toBe("s");
    });
  });
});

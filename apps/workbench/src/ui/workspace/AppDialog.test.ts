import { afterEach, describe, expect, it } from "vitest";
import {
  cancelAllAppDialogs,
  confirmDialog,
  getActiveAppDialog,
  promptDialog,
  settleActiveAppDialog,
  splitDialogMessage,
  subscribeAppDialog,
} from "./AppDialog";

afterEach(() => {
  cancelAllAppDialogs();
});

describe("AppDialog", () => {
  it("拆分多行说明并剔除空行", () => {
    expect(splitDialogMessage("第一行\n\n  第二行  \r\n第三行\n")).toEqual([
      "第一行",
      "第二行",
      "第三行",
    ]);
  });

  it("未挂载宿主时 confirmDialog 安全返回 false、promptDialog 返回 null", async () => {
    expect(await confirmDialog("删除？")).toBe(false);
    expect(await promptDialog({ title: "重命名" })).toBe(null);
  });

  it("有订阅宿主时按先进先出顺序入队并分别结算", async () => {
    const prevDoc = globalThis.document;
    // 最小桩：让模块判定为已挂载浏览器宿主
    Object.defineProperty(globalThis, "document", { value: {}, configurable: true });
    const unsub = subscribeAppDialog(() => {});
    try {
      const p1 = confirmDialog({ title: "确认恢复", message: "行1\n行2", destructive: true });
      const p2 = promptDialog({ title: "新的视图名", defaultValue: "旧名字" });

      expect(getActiveAppDialog()?.kind).toBe("confirm");
      expect(getActiveAppDialog()?.options.title).toBe("确认恢复");

      settleActiveAppDialog(true);
      expect(await p1).toBe(true);

      expect(getActiveAppDialog()?.kind).toBe("prompt");
      settleActiveAppDialog("新名字");
      expect(await p2).toBe("新名字");
      expect(getActiveAppDialog()).toBe(null);
    } finally {
      unsub();
      if (prevDoc === undefined) {
        delete (globalThis as { document?: unknown }).document;
      } else {
        Object.defineProperty(globalThis, "document", { value: prevDoc, configurable: true });
      }
    }
  });

  it("cancelAllAppDialogs 会让队列中的所有 Promise 安全落到取消态", async () => {
    const prevDoc = globalThis.document;
    Object.defineProperty(globalThis, "document", { value: {}, configurable: true });
    const unsub = subscribeAppDialog(() => {});
    try {
      const p1 = confirmDialog("不可撤销操作");
      const p2 = promptDialog({ title: "重命名" });
      cancelAllAppDialogs();
      expect(await p1).toBe(false);
      expect(await p2).toBe(null);
    } finally {
      unsub();
      if (prevDoc === undefined) {
        delete (globalThis as { document?: unknown }).document;
      } else {
        Object.defineProperty(globalThis, "document", { value: prevDoc, configurable: true });
      }
    }
  });
});

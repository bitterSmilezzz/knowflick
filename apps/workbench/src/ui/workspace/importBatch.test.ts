import { describe, expect, it, vi } from "vitest";
import { importProgressText, runImportBatch } from "./importBatch";
import { emptyImportOutcome } from "./importReport";

describe("importProgressText：进度文案", () => {
  it("序号从 1 开始（用户不数 0），格式是「当前/总数：文件名」", () => {
    expect(importProgressText(0, 3, "a.md")).toBe("正在导入 1/3：a.md");
    expect(importProgressText(2, 3, "c.pdf")).toBe("正在导入 3/3：c.pdf");
  });
});

describe("runImportBatch：循环骨架", () => {
  it("**先提示、再处理**——不能等做完才说正在做", async () => {
    // 顺序反了用户会看到「做完第 1 个才说第 1 个」，进度条就成了事后流水账。
    const order: string[] = [];
    const outcome = emptyImportOutcome();
    await runImportBatch([{ name: "a.md" }, { name: "b.md" }], outcome, {
      notify: (text) => order.push(`notify:${text}`),
      importOne: async (f) => { order.push(`import:${f.name}`); },
    });
    expect(order).toEqual([
      "notify:正在导入 1/2：a.md",
      "import:a.md",
      "notify:正在导入 2/2：b.md",
      "import:b.md",
    ]);
  });

  it("**单个文件失败不中断整批**：后面的文件照样被处理", async () => {
    // 这是整批导入的核心承诺：一个坏文件不该让剩下 9 个都不再被尝试。
    const outcome = emptyImportOutcome();
    const tried: string[] = [];
    await runImportBatch([{ name: "坏.pdf" }, { name: "好.md" }], outcome, {
      notify: () => {},
      importOne: async (f) => {
        tried.push(f.name);
        if (f.name === "坏.pdf") throw new Error("解析失败");
      },
    });
    expect(tried).toEqual(["坏.pdf", "好.md"]);
    expect(outcome.failed).toEqual([{ name: "坏.pdf", reason: "解析失败" }]);
    expect(outcome.ok).toEqual([]);
  });

  it("不抛异常：整批跑完返回累计结果", async () => {
    const outcome = emptyImportOutcome();
    const notify = vi.fn();
    await expect(
      runImportBatch([{ name: "x" }], outcome, {
        notify,
        importOne: async () => { throw new Error("磁盘满了"); },
      }),
    ).resolves.toBe(outcome);
    expect(notify).toHaveBeenCalledTimes(1);
    expect(outcome.failed).toHaveLength(1);
  });

  it("空批次不提示任何东西", async () => {
    const notify = vi.fn();
    const outcome = emptyImportOutcome();
    await runImportBatch([], outcome, { notify, importOne: async () => {} });
    expect(notify).not.toHaveBeenCalled();
    expect(outcome.failed).toEqual([]);
  });
});

import { describe, expect, it } from "vitest";
import { emptyImportOutcome, failedReasonList, importOneSafely, importReceipt, nearDupeNotice } from "./importReport";

describe("importOneSafely：单文件失败不中断整批", () => {
  it("一个文件抛错只记一条失败，不把异常抛给调用方", async () => {
    // 若让异常冒到循环外，整批会停下——已导入的虽在库里，但回执不会说明还有几个没试，
    // 用户只看到「导入中断」。
    const outcome = emptyImportOutcome();
    await expect(
      importOneSafely({ name: "坏文件.pdf" }, outcome, async () => {
        throw new Error("解析失败");
      }),
    ).resolves.toBeUndefined();
    expect(outcome.failed).toEqual([{ name: "坏文件.pdf", reason: "解析失败" }]);
    expect(outcome.ok).toEqual([]);
  });

  it("非 Error 的抛出也要有可读原因（不能变成 [object Object]）", async () => {
    const outcome = emptyImportOutcome();
    await importOneSafely({ name: "a.txt" }, outcome, async () => {
      throw "字符串错误";
    });
    expect(outcome.failed[0].reason).toBe("字符串错误");
  });

  it("成功时不动 failed 列表", async () => {
    const outcome = emptyImportOutcome();
    let called = 0;
    await importOneSafely({ name: "a.md" }, outcome, async () => {
      called += 1;
      outcome.ok.push("a");
    });
    expect(called).toBe(1);
    expect(outcome.failed).toEqual([]);
  });
});

describe("importReceipt：三类回执与全失败判定", () => {
  it("全部失败时 allFailed 为真，且不能说「已导入 0 条」", () => {
    // 「已导入 0 条」读起来像完成了，而这批文件一个都没进来。
    const receipt = importReceipt({ ok: [], skipped: [], failed: [{ name: "a", reason: "x" }], nearDupeHints: [] });
    expect(receipt.allFailed).toBe(true);
    expect(receipt.summary).not.toContain("已导入 0");
  });

  it("有成功也有失败时不算全失败，且三类都报", () => {
    const receipt = importReceipt({
      ok: ["甲", "乙"],
      skipped: ["丙"],
      failed: [{ name: "丁", reason: "加密 PDF" }],
      nearDupeHints: [],
    });
    expect(receipt.allFailed).toBe(false);
    expect(receipt.summary).toBe("已导入 2 条；1 个与库里内容相同已跳过；1 个失败");
  });

  it("全部跳过（没有成功也没有失败）不算全失败", () => {
    // 用户拖进来的文件本来就在库里，这是正常结果，不该报错。
    const receipt = importReceipt({ ok: [], skipped: ["a", "b"], failed: [], nearDupeHints: [] });
    expect(receipt.allFailed).toBe(false);
    expect(receipt.summary).toContain("2 个与库里内容相同已跳过");
  });

  it("什么都没发生时给一句「没有需要导入的文件」", () => {
    const receipt = importReceipt(emptyImportOutcome());
    expect(receipt.allFailed).toBe(false);
    expect(receipt.summary).toBe("没有需要导入的文件");
  });
});

describe("失败清单与近似重复提示的措辞", () => {
  it("失败清单必须带原因，用户才知道下一步", () => {
    expect(failedReasonList([{ name: "a.pdf", reason: "超过 32 MB" }])).toBe("a.pdf（超过 32 MB）");
    expect(failedReasonList([
      { name: "a.pdf", reason: "加密" },
      { name: "b.docx", reason: "格式损坏" },
    ])).toBe("a.pdf（加密）；b.docx（格式损坏）");
  });

  it("没有候选时不给提示；有候选时整句说明「未自动删除」", () => {
    expect(nearDupeNotice([])).toBeNull();
    const text = nearDupeNotice(["「新」与库内「旧」文字相近，请自行确认是否重复"]);
    expect(text).toContain("未自动删除");
    expect(text).toContain("请确认");
  });
});

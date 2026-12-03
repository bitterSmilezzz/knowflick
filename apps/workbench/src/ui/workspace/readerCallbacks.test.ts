import { describe, expect, it, vi } from "vitest";
import type { MailDigestSource } from "../../domain/mail";
import { pickAttachmentMedia, saveMailDigest, type AttachmentPorts, type DigestPorts } from "./readerCallbacks";

/** 造一个「用户真的选了图」的附件端口。 */
function ports(overrides: Partial<AttachmentPorts> = {}): AttachmentPorts {
  return {
    pickImageFile: async () => "/tmp/照片.png",
    // **故意不给声明 mime**：真实路径里 DroppedFile 常常没有 type，
    // 这样才证明「扩展名优先」，而不是照抄声明值。
    readDroppedFile: async () => ({ name: "照片.png", dataB64: "AAAA" }),
    saveMedia: async (_kind, mime) => `/lib/media/${mime}.bin`,
    ...overrides,
  };
}

describe("pickAttachmentMedia：附件入口的三条早退", () => {
  it("用户取消时返回 null，且不存任何东西", async () => {
    // 取消不是错误：调用方据此什么都不做。若这里抛错，用户点「取消」会看到报错。
    const saveMedia = vi.fn();
    const result = await pickAttachmentMedia(ports({ pickImageFile: async () => null, saveMedia }), "/lib");
    expect(result).toBeNull();
    expect(saveMedia).not.toHaveBeenCalled();
  });

  it("选到读不出字节的文件时抛出、并指路到导入入口", async () => {
    // 这句话是产品承诺：导入入口确实能收其它格式。改掉它就等于不告诉用户下一步。
    await expect(
      pickAttachmentMedia(ports({ readDroppedFile: async () => ({ name: "笔记.md" }) }), "/lib"),
    ).rejects.toThrow("请改用导入入口选择文件");
  });

  it("正常路径按真实 mime 存成 image，并返回路径", async () => {
    const saveMedia = vi.fn(async () => "/lib/media/a.png");
    const result = await pickAttachmentMedia(ports({ saveMedia }), "/lib");
    expect(result).toBe("/lib/media/a.png");
    // mime 由文件名推出（imageMimeOf），不是照抄声明值——声明值常缺。
    expect(saveMedia).toHaveBeenCalledWith("image", "image/png", expect.any(Uint8Array), "/lib");
  });
});

describe("saveMailDigest：摘要落库的顺序", () => {
  it("先写素材、再重载，顺序不能反", async () => {
    // 反过来的话用户会看到「已保存」但列表里没有那条素材。
    const calls: string[] = [];
    const digestPorts: DigestPorts = {
      storeMaterial: (async () => { calls.push("store"); }) as unknown as DigestPorts["storeMaterial"],
      markSaved: () => { calls.push("markSaved"); },
      reload: async () => { calls.push("reload"); },
    };
    await saveMailDigest({ title: "今日摘要", markdown: "# 摘要", sources: [], dir: "/lib" }, digestPorts);
    // 钉住**原实现的顺序**：store → markSaved → reload。
    // 若有人把 reload 提前，用户会先看到列表刷新、「已保存」却还没置上。
    expect(calls).toEqual(["store", "markSaved", "reload"]);
  });

  it("素材被标成 email-digest，且带来源映射", async () => {
    let saved: Record<string, unknown> | null = null;
    const digestPorts: DigestPorts = {
      storeMaterial: (async (material: Record<string, unknown>) => { saved = material; }) as unknown as DigestPorts["storeMaterial"],
      markSaved: () => {},
      reload: async () => {},
    };
    await saveMailDigest(
      { title: "今日摘要", markdown: "# 摘要", sources: [{ title: "原邮件", url: "https://example.org/a" }] as unknown as MailDigestSource[], dir: "/lib" },
      digestPorts,
    );
    expect(saved).not.toBeNull();
    // 来源类型决定它在列表里的归类，错了会被当成普通素材。
    expect(saved!.sourceType).toBe("email-digest");
    // 元数据非空：否则摘要打开后找不到原件。
    expect(String(saved!.metadataJson)).toContain("https://example.org/a");
  });
});

import { describe, expect, it } from "vitest";
import { buildEmailMaterial, type ParsedMail } from "./emailPayload";

function mail(over: Partial<ParsedMail> = {}): ParsedMail {
  return {
    from: "a@example.org",
    to: "b@example.org",
    subject: "周报",
    date: "Mon, 1 Dec 2026 10:00:00 +0800",
    messageId: "<m1@example.org>",
    text: "正文内容",
    attachments: [],
    ...over,
  };
}

describe("buildEmailMaterial：邮件素材的三条口径", () => {
  it("sourceType 必须是 email——否则不进邮箱视图、也参与不了来源洞察", () => {
    const m = buildEmailMaterial(mail(), "周报.eml");
    expect(m.sourceType).toBe("email");
    expect(m.title).toBe("周报");
    expect(m.rawText).toBe("正文内容");
  });

  it("元数据要带齐 **7** 个字段，邮箱视图与去重都依赖它们", () => {
    // 7 个：accountId / from / to / date / messageId / attachments / fileName。
    // 早先这里只断言 6 个、漏了 date——「漏掉 date」那种改动不会红。
    const m = buildEmailMaterial(mail({ attachments: ["报告.pdf"] }), "周报.eml");
    const meta = JSON.parse(m.metadataJson);
    // accountId 固定值：eml 不是从账号同步来的，但要与同步来的邮件同构。
    expect(meta.accountId).toBe("eml-import");
    expect(meta.from).toBe("a@example.org");
    expect(meta.to).toBe("b@example.org");
    expect(meta.messageId).toBe("<m1@example.org>");
    // date 是邮箱视图排序的依据：漏了它，邮件会按导入时间排而不是收件时间。
    expect(meta.date).toBe("Mon, 1 Dec 2026 10:00:00 +0800");
    expect(meta.attachments).toEqual(["报告.pdf"]);
    // fileName 用于 messageId 缺失时的去重退回（emlDedupeKey）。
    expect(meta.fileName).toBe("周报.eml");
  });

  it("**没有可读正文就抛错**——静默收进一封空邮件会让用户以为导入丢内容", () => {
    expect(() => buildEmailMaterial(mail({ text: "" }), "空.eml")).toThrow("这封邮件里没有可读正文");
    // 只有空白字符也算空（trim 后才判断）。
    expect(() => buildEmailMaterial(mail({ text: "   \n\t " }), "空白.eml")).toThrow("这封邮件里没有可读正文");
  });

  it("主题缺失时用 parseEml 给的「（无主题）」而不是空标题", () => {
    // parseEml 已兜底成「（无主题）」；这里只确认它被原样带过来，不会被再清空。
    const m = buildEmailMaterial(mail({ subject: "（无主题）" }), "x.eml");
    expect(m.title).toBe("（无主题）");
  });
});

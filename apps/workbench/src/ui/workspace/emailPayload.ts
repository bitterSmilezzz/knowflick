/**
 * 邮件（.eml）素材的构建（批 2-C2 第二十五步）。
 *
 * 抽的是「解析出来的邮件 → 素材」这一段纯逻辑：它决定邮件进哪个视图、
 * 元数据里留什么、以及一封**空正文**的邮件该不该被静默收进来。
 *
 * 三条口径都是用户可见的：
 *  1. `sourceType` 必须是 `email`——否则这封邮件不会进邮箱视图、也参与不了来源洞察；
 *  2. 元数据要带 accountId / from / to / date / messageId / attachments / fileName，
 *     缺 messageId 时去重键会退回文件名（见 emlDedupeKey）；
 *  3. **没有可读正文就抛错**——静默收进一封空邮件，用户会以为导入丢内容。
 */
import type { RawMaterial } from "../../domain/dto";
import { makeMaterial } from "./model";

/** 解析结果里本模块要用到的部分（与 emlParser 的 ParsedEmail 字段对齐）。 */
export interface ParsedMail {
  from: string;
  to: string;
  subject: string;
  date: string;
  messageId: string;
  text: string;
  attachments: string[];
}

/**
 * 把一封已解析的邮件变成素材。**空正文直接抛错**，不静默收进。
 */
export function buildEmailMaterial(mail: ParsedMail, fileName: string): RawMaterial {
  if (!mail.text.trim()) throw new Error("这封邮件里没有可读正文");
  const metadata = {
    // accountId 固定值：eml 不是从某个邮箱账号同步来的，但要与同步来的邮件同构，
    // 否则邮箱视图里会出现两种形状的条目。
    accountId: "eml-import",
    from: mail.from,
    to: mail.to,
    date: mail.date,
    messageId: mail.messageId,
    attachments: mail.attachments,
    fileName,
  };
  return {
    ...makeMaterial({ title: mail.subject, text: mail.text, url: "" }),
    sourceType: "email",
    metadataJson: JSON.stringify(metadata),
  };
}

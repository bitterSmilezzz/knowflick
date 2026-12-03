/**
 * 中栏两处内联回调的取值逻辑（批 2-C2 第十六步）。
 *
 * 抽的是**回调体**，不是组件：`NotesView` / `MailboxView` 早就是独立组件，
 * 真正让 Workspace 变厚的是调用点上这些就地写的异步块。
 *
 * 为什么值得抽（不只是为了行数）：
 *  · 附件入口有一条**用户能撞上的早退**——选了非图片格式时直接抛出「请改用导入入口」，
 *    这句话是产品承诺（导入入口确实能收其它格式）。留在内联块里没法断言。
 *  · 邮件摘要的顺序：store → markSaved → reload，与原实现逐字一致。
 *    这个顺序下用户会先看到「已保存」、列表随后才刷新——那是原实现的行为，刻意保留。
 *
 * 依赖全部走参数注入（pick / read / save / store 都以函数传入），
 * 这样测试可以完全不碰 Electron 桥接层。
 */
import { imageMimeOf } from "../../domain/mediaMime";
import { base64ToBytes } from "../../shell/base64";
import { makeMailDigestMetadata, type MailDigestSource } from "../../domain/mail";
import { makeMaterial } from "./model";
import { storeMaterial } from "./repository";

/** 附件读取的外部依赖（便于测试时替换成假实现）。 */
export interface AttachmentPorts {
  pickImageFile: () => Promise<string | null>;
  readDroppedFile: (path: string) => Promise<{ name: string; mime?: string; dataB64?: string }>;
  saveMedia: (kind: "image", mime: string, bytes: Uint8Array, dir: string) => Promise<string>;
}

/**
 * 挑一张图片存成媒体，返回其路径。
 *
 * 三个早退各自有含义，别合并：
 *  · 用户取消 → 返回 null（调用方据此**不做任何事**，不是报错）；
 *  · 读不出字节 → 抛错并指路到导入入口（这里只收图片，别的格式走那条）；
 *  · 正常 → 按真实 mime 存盘。
 */
export async function pickAttachmentMedia(ports: AttachmentPorts, dir: string): Promise<string | null> {
  const path = await ports.pickImageFile();
  if (!path) return null;
  const file = await ports.readDroppedFile(path);
  if (!file.dataB64) {
    // 文本类或读不出字节：这里只接图片，别的格式走「导入」入口。
    throw new Error("这张图片读不出内容，请改用导入入口选择文件");
  }
  const mime = imageMimeOf(file.name, file.mime ?? "");
  const bytes = base64ToBytes(file.dataB64);
  return ports.saveMedia("image", mime, bytes, dir);
}

/** 保存邮件摘要所需的依赖。 */
export interface DigestPorts {
  /** 写入素材（真实实现是 repository.storeMaterial）。 */
  storeMaterial: typeof storeMaterial;
  /** 置「已保存」标记（原实现里这一步夹在 store 与 reload 之间）。 */
  markSaved: () => void;
  /** 写完后整表重载，让列表里真的出现这条素材。 */
  reload: () => Promise<void>;
}

/**
 * 把摘要素材写进库，并标记「已保存」。
 *
 * 顺序固定且不可换：**store → markSaved → reload**（与原实现逐字一致）。
 *
 * 注意「先看到『已保存』、列表随后才刷新」是**这个顺序本身就有的表现**，不是错序症状：
 * markSaved 必然在 reload 之前。原实现就是这样，刻意保留，别为了「看起来更顺」调换。
 * 真正的错序只有两种，各自都错得明显：
 *  · store 之前就置 saved —— 素材还没落库，用户看到「已保存」而库里根本没有；
 *  · reload 之后才置 saved —— 列表已重新加载、素材在列表里了，却仍显示未保存。
 * 来源映射在请求时就已捕获，所以之后改选择范围也不会指错原件。
 */
export async function saveMailDigest(
  input: { title: string; markdown: string; sources: MailDigestSource[]; dir: string },
  ports: DigestPorts,
): Promise<void> {
  const material = makeMaterial({ title: input.title, text: input.markdown, url: "" });
  material.sourceType = "email-digest";
  material.metadataJson = makeMailDigestMetadata(input.sources);
  await ports.storeMaterial(material, input.dir);
  // **顺序与原实现逐字一致**：store → markSaved → reload。
  // 早先把 reload 挪进本函数、markSaved 留在调用方，顺序就变成了 store → reload → markSaved；
  // 而 C2 的口径是「每步零行为变化」，不能顺手改。
  ports.markSaved();
  await ports.reload();
}

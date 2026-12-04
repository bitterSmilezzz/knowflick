/**
 * 图片素材的**载荷组装**（批 2-C2 第二十四步）。
 *
 * 抽的是图片分支里「与存储方式有关」的那一半：桌面端落 `media/` 文件（`mediaPath`），
 * 浏览器端内嵌 data URL（`dataUrl`）。两者的后果都是用户可见的：
 *  · 浏览器没有可写库目录——不内嵌 dataUrl，用户重开就看不到那张图；
 *  · 桌面端不落文件，就会把整张图的 base64 塞进库行（localStorage 只有约 6 MB）。
 *
 * 纯逻辑，无 IO：字节由调用方读好传入，这里只决定「放哪里、元数据写什么」。
 */
import type { RawMaterial } from "../../domain/dto";

export interface ImagePayload {
  /** 桌面端：`media/` 下的文件路径；浏览器端为 null。 */
  mediaPath: string | null;
  /** 浏览器端：data URL；桌面端为 null。 */
  dataUrl: string | null;
  /** 写进素材的 metadataJson（含 mime、文件名，浏览器端还含 dataUrl）。 */
  metadataJson: string;
  /** 素材字节数（判重键与显示都要用）。 */
  byteLength: number;
}

/** 把字节转成 data URL（浏览器端的存储方式）。 */
export function toDataUrl(bytes: Uint8Array, mime: string): string {
  // 逐字节拼字符串而不是 Buffer：浏览器环境没有 Buffer。
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return `data:${mime};base64,${btoa(binary)}`;
}

/**
 * 组装图片载荷。`mediaPath` 非空表示桌面端已落文件；否则内嵌 dataUrl。
 *
 * **两者必须恰好一个非空**：都为空 → 用户重开看不到图；都非空 → 同一张图存两份。
 */
export function buildImagePayload(input: {
  fileName: string;
  mime: string;
  bytes: Uint8Array;
  /** 桌面端由 saveMedia 返回的路径；浏览器端必须传 null。 */
  mediaPath: string | null;
  /**
   * **分支到底由环境决定，不能靠 mediaPath 的真假反推**。
   * saveMedia 直接返回宿主结果、没有非空保证；若它回了空串，
   * 用 `mediaPath ? ... : ...` 反推会让桌面端**多出一份 dataUrl**（白占库行），
   * 那是与原实现的行为差异。
   */
  inShell: boolean;
}): ImagePayload {
  const dataUrl = input.inShell ? null : toDataUrl(input.bytes, input.mime);
  const metadataJson = JSON.stringify({
    mime: input.mime,
    fileName: input.fileName,
    // 只有浏览器端才把 dataUrl 写进元数据（桌面端已有文件路径，不必复制一份）。
    ...(dataUrl ? { dataUrl } : {}),
  });
  return { mediaPath: input.mediaPath, dataUrl, metadataJson, byteLength: input.bytes.byteLength };
}

/**
 * 图片素材的实体（在 makeMaterial 之上叠加图片相关字段）。
 *
 * `makeMaterial` 由调用方传入，避免本模块依赖它的实现细节。
 */
export function buildImageMaterial(
  payload: ImagePayload,
  makeMaterial: (input: { title: string; text: string; url: string }) => RawMaterial,
  fileName: string,
): RawMaterial {
  return {
    ...makeMaterial({ title: fileName.replace(/\.[^/.]+$/, ""), text: `（图片素材：${fileName}）`, url: "" }),
    sourceType: "image",
    mediaPath: payload.mediaPath,
    mediaSizeBytes: payload.byteLength,
    metadataJson: payload.metadataJson,
  };
}

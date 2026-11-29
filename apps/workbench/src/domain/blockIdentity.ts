/**
 * 块身份（P1-4）：把 Markdown 正文切成与 Go `chunker.go` **完全一致**的块，
 * 并为每块计算稳定指纹（`bfp`）。
 *
 * 为什么必须在 TS 重新实现切分：块引用是前端功能——用户选中一段、复制引用、
 * 粘贴时都要在界面侧算 hash；而库里的分块索引在 Go（`note_chunks`）。两边口径
 * 不一致时，引用的 hash 会指向库里不存在的块，语义就漂了。对拍方式与
 * `check_clip_parity.py` 同类：同一份夹具，两端断言逐字节一致。
 *
 * 切分规则（对齐 `chunker.go`，改任何一边必须同步另一边并跑 crossend 夹具）：
 * - 标题行强制断开，合并小段时不得跨标题；
 * - 空行分段；
 * - 累积到 900 字符（TargetChunkChars）就成块；
 * - 单段超过 1200 字符（HardLimitChars）按 900 硬切；
 * - `char_start/char_end` 按 Unicode 码点计（与 Go `runeLen` 一致）。
 *
 * 块指纹：归一化文本的内容哈希短前缀。归一化规则（决定「改一个字算不算同一个块」）：
 * 去首尾空白、CRLF 转 LF、内部空白序列压成单个空格——渲染时连续空白本就等价，
 * 用户多敲一个空格不应让引用失效；改字（含标点）必变 hash。
 */

import { NOTE_URI_SCHEME } from "./noteReference";
import { contentHashOf } from "./contentHash";

export const TARGET_CHUNK_CHARS = 900;
export const HARD_LIMIT_CHARS = 1200;

export interface BlockSlice {
  index: number;
  content: string;
  charStart: number;
  charEnd: number;
}

function runeLength(text: string): number {
  return [...text].length;
}

interface Paragraph {
  start: number;
  text: string;
  heading: boolean;
}

function splitInclusiveLines(body: string): string[] {
  const out: string[] = [];
  let start = 0;
  for (let i = 0; i < body.length; i++) {
    if (body[i] === "\n") {
      out.push(body.slice(start, i + 1));
      start = i + 1;
    }
  }
  if (start < body.length) out.push(body.slice(start));
  return out;
}

function isHeading(text: string): boolean {
  return text.replace(/^[ \t\n\r\v\f]+/, "").startsWith("#");
}

function splitParagraphs(body: string): Paragraph[] {
  const paragraphs: Paragraph[] = [];
  let current = "";
  let currentStart = 0;
  let offset = 0;
  for (const line of splitInclusiveLines(body)) {
    const trimmed = line.trim();
    if (trimmed.startsWith("#") && current.trim() !== "") {
      paragraphs.push({ start: currentStart, text: current, heading: isHeading(current) });
      current = "";
      currentStart = offset;
    } else if (trimmed === "" && current.trim() !== "") {
      paragraphs.push({ start: currentStart, text: current, heading: isHeading(current) });
      current = "";
      currentStart = offset;
    }
    if (current === "") currentStart = offset;
    current += line;
    offset += runeLength(line);
  }
  if (current.trim() !== "") {
    paragraphs.push({ start: currentStart, text: current, heading: isHeading(current) });
  }
  return paragraphs;
}

export function sliceBlocks(body: string): BlockSlice[] {
  if (body.trim() === "") return [];
  const paragraphs = splitParagraphs(body);
  const chunks: BlockSlice[] = [];
  let buffer = "";
  let bufferStart = 0;
  const flush = () => {
    if (buffer.trim() === "") {
      buffer = "";
      return;
    }
    chunks.push({
      index: chunks.length,
      content: buffer.replace(/[ \t\n\r\v\f]+$/, ""),
      charStart: bufferStart,
      charEnd: bufferStart + runeLength(buffer),
    });
    buffer = "";
  };
  for (const para of paragraphs) {
    const paraChars = runeLength(para.text);
    if (para.heading && buffer.trim() !== "") {
      flush();
      bufferStart = para.start;
    }
    if (paraChars >= HARD_LIMIT_CHARS) {
      flush();
      const runes = [...para.text];
      for (let pos = 0; pos < runes.length; pos += TARGET_CHUNK_CHARS) {
        const take = Math.min(TARGET_CHUNK_CHARS, runes.length - pos);
        chunks.push({
          index: chunks.length,
          content: runes.slice(pos, pos + take).join("").trim(),
          charStart: para.start + pos,
          charEnd: para.start + pos + take,
        });
      }
      bufferStart = para.start + paraChars;
      continue;
    }
    if (buffer !== "" && runeLength(buffer) + paraChars > TARGET_CHUNK_CHARS) {
      flush();
      bufferStart = para.start;
    }
    if (buffer === "") bufferStart = para.start;
    buffer += para.text;
  }
  flush();
  return chunks;
}

/**
 * 码点偏移 → UTF-16 索引。
 *
 * `charStart/charEnd` 必须与 Go 的 `runeLen` 同口径（码点），但 JS 的
 * `String.prototype.slice` 用 UTF-16 单元索引——emoji（2 单元 1 码点）会让两者错位，
 * 直接混用会把「第二段」截断成「第二段」。所有按偏移取原文的地方都必须先换算。
 */
export function codepointToIndex(text: string, offset: number): number {
  if (offset <= 0) return 0;
  let index = 0;
  let count = 0;
  while (index < text.length && count < offset) {
    const code = text.codePointAt(index) ?? 0;
    index += code > 0xffff ? 2 : 1;
    count++;
  }
  return index;
}

/** 按码点偏移取原文片段（块引用与回落匹配都用它）。 */
export function sliceByCodepoints(text: string, start: number, end: number): string {
  return text.slice(codepointToIndex(text, start), codepointToIndex(text, end));
}
export function normalizeBlockText(content: string): string {
  return content.replace(/\r\n/g, "\n").trim().replace(/\s+/g, " ");
}

export function blockFingerprint(content: string): string {
  return contentHashOf(normalizeBlockText(content)).slice(0, 16);
}

export function blockReferenceUri(noteId: string, blockFp: string): string {
  return NOTE_URI_SCHEME + noteId + "?bfp=" + blockFp;
}

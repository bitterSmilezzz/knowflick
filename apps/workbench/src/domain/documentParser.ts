/**
 * 本地文档解析引擎 (Document Parser)
 * 纯本地离线解析 Markdown、TXT、DOCX、PPTX、PDF 的纯文本与标题层级
 * 零第三方重量级依赖，利用 Web 标准 DecompressionStream
 */

export interface DocumentIndexSegment {
  kind: "page" | "slide" | "section" | "paragraph" | "sheet";
  index: number;
  label: string;
  text: string;
}

export interface ParsedDocument {
  title: string;
  markdown: string;
  wordCount: number;
  sections: Array<{ title: string; content: string }>;
  indexSegments?: DocumentIndexSegment[];
}

/**
 * 解析本地文件（Markdown, TXT, DOCX, PPTX, PDF）
 */
export async function parseDocumentFile(
  name: string,
  buffer: ArrayBuffer
): Promise<ParsedDocument> {
  const ext = name.split(".").pop()?.toLowerCase() || "";
  const baseTitle = name.replace(/\.[^/.]+$/, "");

  if (ext === "md" || ext === "markdown" || ext === "txt") {
    const text = new TextDecoder("utf-8").decode(buffer);
    return parseMarkdownOrText(baseTitle, text);
  }

  if (ext === "docx") {
    return parseDocxBuffer(baseTitle, buffer);
  }

  if (ext === "pdf") {
    return await parsePdfBuffer(baseTitle, buffer);
  }

  if (ext === "pptx") {
    return parsePptxBuffer(baseTitle, buffer);
  }

  if (ext === "doc" || ext === "ppt" || ext === "xls") {
    throw new Error(`.${ext} 是旧版二进制格式，请另存为 .${ext}x 后再导入`);
  }

  throw new Error(`不支持的文件格式: .${ext}，当前支持 .md, .txt, .docx, .pptx, .pdf 与图片`);
}

/**
 * 解析纯文本或 Markdown
 */
export function parseMarkdownOrText(fallbackTitle: string, text: string): ParsedDocument {
  const lines = text.split(/\r?\n/);
  let title = fallbackTitle;
  
  // 尝试从首行一级标题获取标题
  for (const line of lines) {
    const trimmed = line.trim();
    if (trimmed.startsWith("# ")) {
      title = trimmed.replace(/^#\s+/, "").trim() || fallbackTitle;
      break;
    }
  }

  const sections: Array<{ title: string; content: string }> = [];
  let currentSectionTitle = title;
  let currentLines: string[] = [];

  for (const line of lines) {
    const match = line.match(/^#{1,3}\s+(.+)$/);
    if (match) {
      if (currentLines.length > 0) {
        sections.push({
          title: currentSectionTitle,
          content: currentLines.join("\n").trim(),
        });
        currentLines = [];
      }
      currentSectionTitle = match[1].trim();
    }
    currentLines.push(line);
  }

  if (currentLines.length > 0) {
    sections.push({
      title: currentSectionTitle,
      content: currentLines.join("\n").trim(),
    });
  }

  const cleanMd = text.trim();
  return {
    title,
    markdown: cleanMd,
    wordCount: countWords(cleanMd),
    sections: sections.length > 0 ? sections : [{ title, content: cleanMd }],
  };
}

/**
 * 解析 DOCX 文件（读取 ZIP 中的 word/document.xml）
 */
export async function parseDocxBuffer(
  fallbackTitle: string,
  buffer: ArrayBuffer
): Promise<ParsedDocument> {
  const bytes = new Uint8Array(buffer);
  const xml = await extractFileFromZip(bytes, "word/document.xml");
  if (!xml) {
    throw new Error("无法读取 DOCX 内容：压缩包中缺少 word/document.xml");
  }

  return parseDocxXml(fallbackTitle, xml);
}

interface ZipEntry {
  compression: number;
  flags: number;
  dataOffset: number;
  dataEnd: number;
}

/** 从 ZIP 字节流中解压指定文件名（纯原生实现）。 */
export async function extractFileFromZip(bytes: Uint8Array, targetPath: string): Promise<string | null> {
  return readZipText(bytes, readZipEntries(bytes).get(targetPath));
}

export function listZipEntries(bytes: Uint8Array): string[] {
  return [...readZipEntries(bytes).keys()];
}

function readZipEntries(bytes: Uint8Array): Map<string, ZipEntry> {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const decoder = new TextDecoder();
  const entries = new Map<string, ZipEntry>();

  function readLocalHeader(offset: number, compressedSize?: number): number {
    if (offset + 30 > bytes.length || view.getUint32(offset, true) !== 0x04034b50) {
      throw new Error("ZIP 本地文件头无效");
    }
    const flags = view.getUint16(offset + 6, true);
    if (compressedSize === undefined && (flags & 8) !== 0) {
      throw new Error("ZIP 数据描述符缺少中央目录");
    }
    const nameEnd = offset + 30 + view.getUint16(offset + 26, true);
    const dataOffset = nameEnd + view.getUint16(offset + 28, true);
    const dataEnd = dataOffset + (compressedSize ?? view.getUint32(offset + 18, true));
    if (dataEnd > bytes.length) throw new Error("ZIP 条目长度无效");
    const name = decoder.decode(bytes.subarray(offset + 30, nameEnd));
    if (entries.has(name)) throw new Error("ZIP 条目名称重复");
    entries.set(name, { compression: view.getUint16(offset + 8, true), flags, dataOffset, dataEnd });
    return dataEnd;
  }

  // 流式写入的 ZIP 把实际压缩长度写在中央目录，本地文件头里的长度可以为零。
  const end = findZipDirectoryEnd(view);
  if (end >= 0) {
    const count = view.getUint16(end + 10, true);
    const directoryStart = view.getUint32(end + 16, true);
    const directoryEnd = directoryStart + view.getUint32(end + 12, true);
    let offset = directoryStart;
    if (directoryEnd > end || view.getUint32(end + 4, true) !== 0
      || view.getUint16(end + 8, true) !== count) {
      throw new Error("ZIP 中央目录无效");
    }
    for (let index = 0; index < count; index++) {
      if (offset + 46 > directoryEnd || view.getUint32(offset, true) !== 0x02014b50) {
        throw new Error("ZIP 中央目录条目无效");
      }
      const localOffset = view.getUint32(offset + 42, true);
      const compressedSize = view.getUint32(offset + 20, true);
      if (readLocalHeader(localOffset, compressedSize) > directoryStart) {
        throw new Error("ZIP 条目超出数据区");
      }
      offset += 46 + view.getUint16(offset + 28, true) + view.getUint16(offset + 30, true)
        + view.getUint16(offset + 32, true);
      if (offset > directoryEnd) throw new Error("ZIP 中央目录条目长度无效");
    }
  } else {
    // 兼容只含本地文件头的旧测试夹具。
    let offset = 0;
    while (offset + 4 <= bytes.length && view.getUint32(offset, true) === 0x04034b50) {
      offset = readLocalHeader(offset);
    }
  }
  return entries;
}

function findZipDirectoryEnd(view: DataView): number {
  const minimum = Math.max(0, view.byteLength - 22 - 0xffff);
  for (let offset = view.byteLength - 22; offset >= minimum; offset--) {
    if (view.getUint32(offset, true) === 0x06054b50
      && offset + 22 + view.getUint16(offset + 20, true) === view.byteLength) {
      return offset;
    }
  }
  return -1;
}

async function readZipText(bytes: Uint8Array, entry: ZipEntry | undefined): Promise<string | null> {
  if (!entry) return null;
  if ((entry.flags & 1) !== 0) throw new Error("不支持加密的 ZIP 条目");
  const data = bytes.subarray(entry.dataOffset, entry.dataEnd);
  if (entry.compression === 0) return new TextDecoder().decode(data);
  if (entry.compression === 8) return decompressDeflateRaw(data);
  throw new Error(`不支持的 ZIP 压缩方式: ${entry.compression}`);
}

/** 解析 PPTX 幻灯片文字，按放映顺序拼成带页标题的 Markdown。 */
export async function parsePptxBuffer(
  fallbackTitle: string,
  buffer: ArrayBuffer
): Promise<ParsedDocument> {
  const bytes = new Uint8Array(buffer);
  const entries = readZipEntries(bytes);
  const presentation = await readZipText(bytes, entries.get("ppt/presentation.xml"));
  // 关系表缺失或损坏时退回文件名顺序：只为读出正文，不据此标定放映页。
  let slides = presentation === null
    ? listLegacySlidePaths(entries.keys())
    : presentationSlidePaths(presentation, await readZipText(bytes, entries.get("ppt/_rels/presentation.xml.rels")));
  let ordered = presentation !== null;
  if (!slides.some(path => path && entries.has(path)) && ordered) {
    slides = listLegacySlidePaths(entries.keys());
    ordered = false;
  }
  if (!slides.some(path => path && entries.has(path))) {
    throw new Error("无法读取 PPTX 内容：压缩包中找不到幻灯片");
  }

  const sections: Array<{ title: string; content: string }> = [];
  const indexSegments: DocumentIndexSegment[] = [];
  for (const [position, path] of slides.entries()) {
    if (!path) continue;
    const xml = await readZipText(bytes, entries.get(path));
    if (!xml) continue;
    const text = Array.from(xml.matchAll(/<a:t(?=[\s>])[^>]*>([^<]*)<\/a:t>/g))
      .map(match => decodeXmlEntities(match[1]).trim())
      .filter(Boolean)
      .join("\n");
    if (!text) continue;
    const index = position + 1;
    sections.push({ title: `第 ${index} 页`, content: text });
    if (ordered) {
      indexSegments.push({ kind: "slide", index, label: `第 ${index} 张幻灯片`, text });
    }
  }
  if (sections.length === 0) {
    throw new Error("这份 PPTX 里没有可提取的文字（可能全是图片）");
  }
  const title = sections[0].content.split("\n")[0]?.slice(0, 80) || fallbackTitle;
  const markdown = sections.map(section => `## ${section.title}\n\n${section.content}`).join("\n\n");
  return {
    title,
    markdown,
    wordCount: countWords(markdown),
    sections,
    ...(ordered && { indexSegments }),
  };
}

function listLegacySlidePaths(paths: Iterable<string>): string[] {
  // 文件名只给缺少 presentation.xml 的旧包提供正文顺序，不能用于定位放映页。
  const slides: Array<{ path: string; partNumber: number }> = [];
  for (const path of paths) {
    const match = /^ppt\/slides\/slide([1-9]\d*)\.xml$/.exec(path);
    if (match && Number.isSafeInteger(Number(match[1]))) {
      slides.push({ path, partNumber: Number(match[1]) });
    }
  }
  return slides.sort((a, b) => a.partNumber - b.partNumber).map(slide => slide.path);
}

const officeRelationshipNamespaces = [
  "http://schemas.openxmlformats.org/officeDocument/2006/relationships",
  "http://purl.oclc.org/ooxml/officeDocument/relationships",
];

function presentationSlidePaths(presentation: string, relationships: string | null): Array<string | undefined> {
  if (!relationships) return [];
  const part = presentation.replace(/<!--[\s\S]*?-->/g, "");
  const root = part.match(/<(?:[\w.-]+:)?presentation(?=[\s>])([^>]*)>/);
  const list = part.match(/<((?:[\w.-]+:)?sldIdLst)(?=[\s>])([^>]*)>([\s\S]*?)<\/\1\s*>/);
  if (!root || !list) return [];
  const namespaces = { ...xmlAttributes(root[1]), ...xmlAttributes(list[2]) };
  const targets = new Map<string, string | undefined>();
  for (const [, attributes] of relationships.replace(/<!--[\s\S]*?-->/g, "")
    .matchAll(/<(?:[\w.-]+:)?Relationship(?=[\s/>])([^>]*)>/g)) {
    const { Id, Type, Target, TargetMode } = xmlAttributes(attributes);
    if (!Id || !officeRelationshipNamespaces.some(namespace => Type === namespace + "/slide")) continue;
    if (targets.has(Id) || (TargetMode && TargetMode !== "Internal")) {
      targets.set(Id, undefined);
    } else {
      targets.set(Id, resolvePresentationTarget(Target));
    }
  }
  return Array.from(list[3].matchAll(/<(?:[\w.-]+:)?sldId(?=[\s/>])([^>]*)>/g), ([, attributes]) => {
    const slide = xmlAttributes(attributes);
    const relationshipId = Object.keys(slide).find(name => {
      const prefix = /^([\w.-]+):id$/.exec(name)?.[1];
      return prefix && officeRelationshipNamespaces.includes(slide["xmlns:" + prefix] ?? namespaces["xmlns:" + prefix]);
    });
    return relationshipId ? targets.get(slide[relationshipId]) : undefined;
  });
}

function resolvePresentationTarget(target: string | undefined): string | undefined {
  if (!target || /^(?:[\w+.-]+:|\/\/)|[\\?#\s]/.test(target)) return undefined;
  const path = new URL(target, "https://package.invalid/ppt/presentation.xml").pathname;
  return path.slice(1);
}

function xmlAttributes(attributes: string): Record<string, string> {
  return Object.fromEntries(Array.from(attributes.matchAll(/(?:^|\s)([\w:.-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')/g),
    ([, name, doubleQuoted, singleQuoted]) => [name, decodeXmlEntities(doubleQuoted ?? singleQuoted)]));
}

/** 单次还原 XML 实体，保留转义后本来就显示为实体的文本。 */
function decodeXmlEntities(text: string): string {
  const named: Record<string, string> = { lt: "<", gt: ">", quot: '"', apos: "'", amp: "&" };
  return text.replace(/&(lt|gt|quot|apos|amp|#\d+|#x[\da-fA-F]+);/g, (entity, value: string) => {
    if (value[0] !== "#") return named[value];
    const code = value[1] === "x" ? parseInt(value.slice(2), 16) : Number(value.slice(1));
    if (code > 0x10ffff || (code >= 0xd800 && code <= 0xdfff)) return entity;
    return String.fromCodePoint(code);
  });
}

/**
 * 使用 Web 标准 DecompressionStream 解压 raw deflate 数据
 */
async function decompressDeflateRaw(data: Uint8Array): Promise<string> {
  // If DecompressionStream supports "deflate-raw", use it
  try {
    const stream = new Response(new Blob([data as unknown as BlobPart])).body;
    if (stream && typeof DecompressionStream !== "undefined") {
      const decompressed = stream.pipeThrough(new DecompressionStream("deflate-raw"));
      return await new Response(decompressed).text();
    }
  } catch {
    // fallback if deflate-raw header needed
  }

  // Fallback: wrap with standard zlib header if needed
  try {
    const stream = new Response(new Blob([data as unknown as BlobPart])).body;
    if (stream && typeof DecompressionStream !== "undefined") {
      const decompressed = stream.pipeThrough(new DecompressionStream("deflate"));
      return await new Response(decompressed).text();
    }
  } catch (err) {
    throw new Error(`解压失败: ${String(err)}`);
  }

  throw new Error("当前环境不支持 DecompressionStream");
}

interface DocxParagraph {
  index: number;
  text: string;
  headingLevel: number;
  indexHeading: boolean;
}

/** 将 Word XML 转换为 Markdown 与层级小节。 */
export function parseDocxXml(fallbackTitle: string, xml: string): ParsedDocument {
  const paragraphs: DocxParagraph[] = [];
  const pRegex = /<w:p(?=[\s/>])[^>]*?(?:\/>|>([\s\S]*?)<\/w:p>)/g;
  let pMatch: RegExpExecArray | null;
  let index = 0;
  while ((pMatch = pRegex.exec(xml)) !== null) {
    index++;
    const pContent = pMatch[1] ?? "";
    const style = pContent.match(/<w:pStyle(?=[\s/>])([^>]*)>/i)?.[1];
    const val = style ? xmlAttributes(style)["w:val"]?.toLowerCase() ?? "" : "";
    let headingLevel = 0;
    if (val.includes("heading1") || val === "1") headingLevel = 1;
    else if (val.includes("heading2") || val === "2") headingLevel = 2;
    else if (val.includes("heading3") || val === "3") headingLevel = 3;

    const text = Array.from(pContent.matchAll(/<w:t(?=[\s>])[^>]*>([^<]*)<\/w:t>/g),
      match => decodeXmlEntities(match[1])).join("").trim();
    if (text) {
      const indexHeading = /^(?:heading[1-9]|[123])$/.test(val);
      paragraphs.push({ index, text, headingLevel, indexHeading });
    }
  }

  let title = fallbackTitle;
  const mdLines: string[] = [];
  const sections: Array<{ title: string; content: string }> = [];
  let currentSectionTitle = title;
  let currentSectionLines: string[] = [];

  for (let i = 0; i < paragraphs.length; i++) {
    const p = paragraphs[i];
    if (i === 0 && p.headingLevel > 0) {
      title = p.text;
    }

    if (p.headingLevel > 0) {
      if (currentSectionLines.length > 0) {
        sections.push({
          title: currentSectionTitle,
          content: currentSectionLines.join("\n\n").trim(),
        });
        currentSectionLines = [];
      }
      currentSectionTitle = p.text;
      const prefix = "#".repeat(p.headingLevel);
      mdLines.push(`${prefix} ${p.text}`);
    } else {
      mdLines.push(p.text);
      currentSectionLines.push(p.text);
    }
  }

  if (currentSectionLines.length > 0) {
    sections.push({
      title: currentSectionTitle,
      content: currentSectionLines.join("\n\n").trim(),
    });
  }

  const markdown = mdLines.join("\n\n").trim();
  return {
    title,
    markdown,
    wordCount: countWords(markdown),
    sections: sections.length > 0 ? sections : [{ title, content: markdown }],
    indexSegments: indexDocxParagraphs(paragraphs),
  };
}

function indexDocxParagraphs(paragraphs: DocxParagraph[]): DocumentIndexSegment[] {
  if (!paragraphs.some(paragraph => paragraph.indexHeading)) {
    return paragraphs.map(({ index, text }) => ({ kind: "paragraph", index, label: `第 ${index} 段`, text }));
  }

  const segments: DocumentIndexSegment[] = [];
  let start = 0;
  function addSection(end: number) {
    const index = segments.length + 1;
    const first = paragraphs[start];
    const heading = first.indexHeading ? first.text : "文档开头";
    const text = paragraphs.slice(start, end).map(paragraph => paragraph.text).join("\n\n");
    segments.push({ kind: "section", index, label: `第 ${index} 节 · ${heading}`, text });
  }
  for (let position = 1; position < paragraphs.length; position++) {
    if (paragraphs[position].indexHeading) {
      addSection(position);
      start = position;
    }
  }
  addSection(paragraphs.length);
  return segments;
}

/**
 * 解析 PDF 二进制文本
 */
export async function parsePdfBuffer(fallbackTitle: string, buffer: ArrayBuffer): Promise<ParsedDocument> {
  const bytes = new Uint8Array(buffer);
  const textRaw = new TextDecoder("latin1").decode(bytes);

  // 提取 PDF stream 内容与文本字符
  const textChunks: string[] = [];

  // 流的位置必须**按字节**定位，不能用正则去"截取"——流里可能有任意字节，
  // 正则的 \r?\n 会把流内的换行吃掉，解压就报 "incorrect header check"。
  // PDF 的做法是用对象头里声明的 /Length 精确取字节。
  const streamKeyword = "stream";
  let searchFrom = 0;
  while (true) {
    const idx = textRaw.indexOf(streamKeyword, searchFrom);
    if (idx < 0) break;
    const objStart = textRaw.lastIndexOf("<<", idx);
    const objHeader = objStart >= 0 ? textRaw.slice(objStart, idx) : "";
    // 跳过 "stream" 后的行尾
    let dataStart = idx + streamKeyword.length;
    if (textRaw[dataStart] === "\r") dataStart += 1;
    if (textRaw[dataStart] === "\n") dataStart += 1;
    const lengthMatch = objHeader.match(/\/Length\s+(\d+)/);
    const declared = lengthMatch ? Number(lengthMatch[1]) : -1;
    const endMarker = textRaw.indexOf("endstream", dataStart);
    // /Length 不可信时（有些生成器写错，或流里含 "endstream" 字样）退回按标记截取。
    // 真实 PDF 的 /Length 是准确的，按字节取才不会把流内的换行吃掉。
    const declaredEnd = declared >= 0 ? dataStart + declared : -1;
    const endMarkerEnd = endMarker >= 0 ? endMarker : bytes.length;
    let dataEnd: number;
    // 只有当声明长度落在这个流自己的 endstream 之前、且不是明显过短时才采信。
    // 有些生成器把 /Length 写错（偏小），照着取会截掉正文。
    const trustworthy = declaredEnd > dataStart
      && declaredEnd <= bytes.length
      && declaredEnd <= endMarkerEnd
      && endMarkerEnd - declaredEnd <= 2;
    dataEnd = trustworthy ? declaredEnd : endMarkerEnd;
    const rawBytes = bytes.slice(dataStart, Math.max(dataStart, dataEnd));

    if (/\/FlateDecode/.test(objHeader)) {
      // 真实世界的 PDF 几乎都用 FlateDecode 压缩内容流。不解压的话，
      // 抽出来的不是文档内容，而是 PDF 源码本身（"1.4 1 0 obj Type Catalog…"）。
      try {
        const inflated = await inflateBytes(rawBytes);
        textChunks.push(...extractPdfText(inflated));
      } catch {
        // 解压失败就按原样继续（总比抛错好，后面还有全文兜底）。
        textChunks.push(...extractPdfText(new TextDecoder("latin1").decode(rawBytes)));
      }
    } else {
      textChunks.push(...extractPdfText(new TextDecoder("latin1").decode(rawBytes)));
    }
    searchFrom = dataStart + rawBytes.length + 1;
  }

  let extracted = textChunks.join(" ").replace(/\s+/g, " ").trim();
  if (!extracted) {
    // 降级兜底：全文查找可打印 ASCII / UTF-8 片段
    const asciiMatches = textRaw.match(/[\w\s.,;:!?'"()\u4e00-\u9fa5]{4,}/g);
    if (asciiMatches) {
      extracted = asciiMatches.join(" ").replace(/\s+/g, " ").trim();
    }
  }

  const markdown = extracted || "（PDF 未包含可提取的纯文本流，可能是扫描件或受密码保护）";
  const title = fallbackTitle;

  return {
    title,
    markdown,
    wordCount: countWords(markdown),
    sections: [{ title, content: markdown }],
  };
}

/**
 * 解 zlib（带头）数据——PDF 的 /FlateDecode 用的是这个格式。
 *
 * 复用已有的 decompressDeflateRaw 助手：它先试 deflate-raw、失败再试 deflate，
 * 两个格式都覆盖得到。
 */
async function inflateBytes(data: Uint8Array): Promise<string> {
  return await decompressDeflateRaw(data);
}

/** 从一段 PDF 内容流里抽出文本片段。 */
function extractPdfText(rawStream: string): string[] {
  const textChunks: string[] = [];
  // 提取纯文本字符串: (Text) Tj 或者 [(T) 10 (ext)] TJ
  const tjRegex = /\(([^)]*)\)\s*Tj/g;
  let match: RegExpExecArray | null;
  while ((match = tjRegex.exec(rawStream)) !== null) {
    textChunks.push(decodePdfString(match[1]));
  }

  const arrayRegex = /\[([^\]]+)\]\s*TJ/g;
  let arrMatch: RegExpExecArray | null;
  while ((arrMatch = arrayRegex.exec(rawStream)) !== null) {
    const inner = arrMatch[1];
    const strParts = inner.match(/\(([^)]*)\)/g);
    if (strParts) {
      const joined = strParts.map(s => decodePdfString(s.slice(1, -1))).join("");
      textChunks.push(joined);
    }
  }
  return textChunks;
}

function decodePdfString(str: string): string {
  return str
    .replace(/\\n/g, "\n")
    .replace(/\\r/g, "\r")
    .replace(/\\t/g, "\t")
    .replace(/\\\(/g, "(")
    .replace(/\\\)/g, ")")
    .replace(/\\\\/g, "\\");
}

function countWords(str: string): number {
  return str.replace(/\s+/g, "").length;
}

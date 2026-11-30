import { describe, expect, it } from "vitest";
import {
  parseDocumentFile,
  parseMarkdownOrText,
  parseDocxXml,
  parsePdfBuffer,
} from "./documentParser";
import { createZipArchive } from "./markdownExport";

describe("documentParser", () => {
  it("parses Markdown with title and sections correctly", () => {
    const md = `# 项目架构设计\n\n这是引言段落。\n\n## 核心模块\n\n模块A与模块B。\n\n## 部署说明\n\n本地执行脚本。`;
    const doc = parseMarkdownOrText("默认标题", md);
    expect(doc.title).toBe("项目架构设计");
    expect(doc.sections.length).toBe(3);
    expect(doc.sections[0].title).toBe("项目架构设计");
    expect(doc.sections[1].title).toBe("核心模块");
    expect(doc.sections[2].title).toBe("部署说明");
    expect(doc.wordCount).toBeGreaterThan(10);
  });

  it("parses plain text with fallback title", () => {
    const txt = "这是一段简单的纯文本随手笔记，没有使用 Markdown 标题。";
    const doc = parseMarkdownOrText("随笔", txt);
    expect(doc.title).toBe("随笔");
    expect(doc.sections.length).toBe(1);
    expect(doc.markdown).toBe(txt);
  });

  it("parses Docx XML with Heading styles into structured Markdown", () => {
    const docxXml = `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p>
      <w:pPr><w:pStyle w:val="Heading1"/></w:pPr>
      <w:r><w:t>关于第二大脑的思考</w:t></w:r>
    </w:p>
    <w:p>
      <w:r><w:t>第一段正文：知识沉淀与原子化。</w:t></w:r>
    </w:p>
    <w:p>
      <w:pPr><w:pStyle w:val="Heading2"/></w:pPr>
      <w:r><w:t>离线优先原则</w:t></w:r>
    </w:p>
    <w:p>
      <w:r><w:t>数据保存在用户本地磁盘。</w:t></w:r>
    </w:p>
  </w:body>
</w:document>`;

    const doc = parseDocxXml("文档", docxXml);
    expect(doc.title).toBe("关于第二大脑的思考");
    expect(doc.markdown).toContain("# 关于第二大脑的思考");
    expect(doc.markdown).toContain("## 离线优先原则");
    expect(doc.markdown).toContain("知识沉淀与原子化");
    expect(doc.sections.length).toBe(2);
    expect(doc.indexSegments).toEqual([
      { kind: "section", index: 1, label: "第 1 节 · 关于第二大脑的思考", text: "关于第二大脑的思考\n\n第一段正文：知识沉淀与原子化。" },
      { kind: "section", index: 2, label: "第 2 节 · 离线优先原则", text: "离线优先原则\n\n数据保存在用户本地磁盘。" },
    ]);
  });

  it("preserves Word text before the first heading and indexes heading-only sections", () => {
    const doc = parseDocxXml("文档", `
      <w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
        <w:p><w:r><w:t>开头 &amp; 附注</w:t></w:r></w:p>
        <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>结论 &lt;预览&gt;</w:t></w:r></w:p>
        <w:p><w:pPr><w:pStyle w:val="Heading4"/></w:pPr><w:r><w:t>补充 &#x1F600;</w:t></w:r></w:p>
        <w:p><w:r><w:t>下一段</w:t></w:r></w:p>
      </w:body></w:document>`);
    expect(doc.title).toBe("文档");
    expect(doc.markdown).toBe("开头 & 附注\n\n# 结论 <预览>\n\n补充 😀\n\n下一段");
    expect(doc.indexSegments).toEqual([
      { kind: "section", index: 1, label: "第 1 节 · 文档开头", text: "开头 & 附注" },
      { kind: "section", index: 2, label: "第 2 节 · 结论 <预览>", text: "结论 <预览>" },
      { kind: "section", index: 3, label: "第 3 节 · 补充 😀", text: "补充 😀\n\n下一段" },
    ]);
  });

  it("locates headingless Word text by actual paragraph, decoding XML entities once", async () => {
    const zip = createZipArchive([{ path: "word/document.xml", data: `
      <w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
        <w:p><w:r><w:t>A &amp; B &lt;示例&gt;</w:t></w:r><w:r><w:t xml:space="preserve"> &#128512;</w:t></w:r></w:p>
        <w:p/>
        <w:p><w:r><w:t>&quot;Q&quot; &apos;P&apos; &amp;#65; &#38;lt; &#x4E2D;</w:t></w:r></w:p>
      </w:body></w:document>` }]);
    const doc = await parseDocumentFile("段落.docx", zip.buffer as ArrayBuffer);
    expect(doc.title).toBe("段落");
    expect(doc.markdown).toBe(`A & B <示例> 😀\n\n"Q" 'P' &#65; &lt; 中`);
    expect(doc.sections).toEqual([{ title: "段落", content: doc.markdown }]);
    expect(doc.indexSegments).toEqual([
      { kind: "paragraph", index: 1, label: "第 1 段", text: "A & B <示例> 😀" },
      { kind: "paragraph", index: 3, label: "第 3 段", text: `"Q" 'P' &#65; &lt; 中` },
    ]);
  });

  it("indexes PPTX by presentation relationships and keeps the blank slide position", async () => {
    const relationships = "http://schemas.openxmlformats.org/officeDocument/2006/relationships";
    const zip = createZipArchive([
      { path: "ppt/slides/slide1.xml", data: slideXml("最后 &#x1F600;") },
      { path: "ppt/slides/slide2.xml", data: slideXml("") },
      { path: "ppt/slides/slide3.xml", data: slideXml("最先 &amp; 最多") },
      { path: "ppt/slides/slide4.xml", data: slideXml("未被引用的幻灯片") },
      { path: "ppt/presentation.xml", data: `
        <p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:rel="${relationships}">
          <p:sldIdLst>
            <p:sldId id="260" rel:id="rId12"/>
            <p:sldId rel:id='rId6' id='259'/>
            <p:sldId id="258" rel:id="rId9"/>
          </p:sldIdLst>
        </p:presentation>` },
      { path: "ppt/_rels/presentation.xml.rels", data: `
        <Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
          <Relationship Target="slides/slide1.xml" Type="${relationships}/slide" Id="rId9"/>
          <Relationship Id="rId6" Type="${relationships}/slide" Target="/ppt/slides/slide2.xml"/>
          <Relationship Id="rId12" Type="${relationships}/slide" Target="./slides/slide3.xml"/>
          <Relationship Id="rId4" Type="${relationships}/slide" Target="slides/slide4.xml"/>
        </Relationships>` },
    ]);

    const doc = await parseDocumentFile("演示.pptx", withFirstZipDataDescriptor(zip));
    expect(doc.title).toBe("最先 & 最多");
    expect(doc.markdown).toBe("## 第 1 页\n\n最先 & 最多\n\n## 第 3 页\n\n最后 😀");
    expect(doc.sections).toEqual([{ title: "第 1 页", content: "最先 & 最多" }, { title: "第 3 页", content: "最后 😀" }]);
    expect(doc.indexSegments).toEqual([
      { kind: "slide", index: 1, label: "第 1 张幻灯片", text: "最先 & 最多" },
      { kind: "slide", index: 3, label: "第 3 张幻灯片", text: "最后 😀" },
    ]);
  });

  it("uses filename order for legacy PPTX text without publishing guessed slide positions", async () => {
    const zip = createZipArchive([
      { path: "ppt/slides/slide10.xml", data: slideXml("后读") },
      { path: "ppt/slides/slide2.xml", data: slideXml("先读") },
    ]);
    const doc = await parseDocumentFile("演示.pptx", zip.buffer as ArrayBuffer);
    expect(doc.markdown).toBe("## 第 1 页\n\n先读\n\n## 第 2 页\n\n后读");
    expect(doc.indexSegments).toBeUndefined();
  });

  it("reads text from a PPTX with a broken slide list without publishing guessed positions", async () => {
    const zip = createZipArchive([
      { path: "ppt/presentation.xml", data: "<p:presentation xmlns:p='http://schemas.openxmlformats.org/presentationml/2006/main'/>" },
      { path: "ppt/slides/slide1.xml", data: slideXml("无法确认位置") },
    ]);
    const doc = await parseDocumentFile("演示.pptx", zip.buffer as ArrayBuffer);
    expect(doc.markdown).toContain("无法确认位置");
    expect(doc.indexSegments).toBeUndefined();
  });

  it("parses PDF text streams and string escapes", async () => {
    const pdfData = `
%PDF-1.4
1 0 obj << /Length 50 >>
stream
BT
/F1 12 Tf
(KnowFlick Architecture Overview) Tj
[(Local ) 10 (First ) 10 (Design)] TJ
ET
endstream
endobj
%%EOF`;
    const buffer = new TextEncoder().encode(pdfData).buffer;
    const doc = await parsePdfBuffer("系统设计", buffer);
    expect(doc.title).toBe("系统设计");
    expect(doc.markdown).toContain("KnowFlick Architecture Overview");
    expect(doc.markdown).toContain("Local First Design");
  });

  it("parses FlateDecode compressed PDF streams（真实世界的 PDF 几乎都是压缩的）", async () => {
    // 不解压的话，抽出来的不是文档内容，而是 PDF 源码本身
    // （"1.4 1 0 obj Type Catalog…"）——用户导入绝大多数 PDF 会得到一堆乱码。
    // 这份 fixture 是一个真实结构的压缩 PDF（带 xref、/Filter /FlateDecode）。
    const base64 = [
"JVBERi0xLjQKMSAwIG9iago8PCAvVHlwZSAvQ2F0YWxvZyAvUGFnZXMgMiAwIFIgPj4KZW5kb2Jq",
"CjIgMCBvYmoKPDwgL1R5cGUgL1BhZ2VzIC9LaWRzIFszIDAgUl0gL0NvdW50IDEgPj4KZW5kb2Jq",
"CjMgMCBvYmoKPDwgL1R5cGUgL1BhZ2UgL1BhcmVudCAyIDAgUiAvTWVkaWFCb3ggWzAgMCA2MTIg",
"NzkyXSAvQ29udGVudHMgNCAwIFIgPj4KZW5kb2JqCjQgMCBvYmoKPDwgL0xlbmd0aCA2MyAvRmls",
"dGVyIC9GbGF0ZURlY29kZSA+PgpzdHJlYW0KeJxzClHQdzNUMDRSCElTMDdSMDcwUAhJUdDwzssv",
"d8vJTM5WcM7PLShKLS5OTVEIcHHTVAjJUnANAQCSzA+RCmVuZHN0cmVhbQplbmRvYmoKeHJlZgow",
"IDUKMDAwMDAwMDAwMCA2NTUzNSBmIAowMDAwMDAwMDA5IDAwMDAwIG4gCjAwMDAwMDAwNTggMDAw",
"MDAgbiAKMDAwMDAwMDExNSAwMDAwMCBuIAowMDAwMDAwMjAyIDAwMDAwIG4gCnRyYWlsZXIKPDwg",
"L1NpemUgNSAvUm9vdCAxIDAgUiA+PgpzdGFydHhyZWYKMzM2CiUlRU9GCg=="
    ].join("");
    const binary = atob(base64);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
    const doc = await parsePdfBuffer("压缩文档", bytes.buffer as ArrayBuffer);
    expect(doc.markdown).toContain("KnowFlick Compressed PDF");
    expect(doc.markdown).not.toContain("obj");
    expect(doc.markdown).not.toContain("endstream");
  });

  it("中文 PDF 的文本层抽不出中文（已知限制，不是待修 bug）", async () => {
    // 这条钉的是**边界**，不是缺陷回归：CJK 字体把文字存成 CID，要查 ToUnicode 表
    // 才能还原，现有解析器按字节直读，只能抽到零星标点。
    // 之所以要写：不写的话，下一个人看到「中文 PDF 导入后正文只有几个符号」
    // 会以为是解析器坏了、去修一条本来就知道修不了的路径；
    // 而真正的答案是走 OCR 通道（ocr_texts 按 PDFKit 真实页码存，已并入检索）。
    //
    // 若将来换了文本层解析器，这条会失败——那不是回归，是提醒把规格 §3 的口径
    // 和 OCR 的「中文靠 OCR 补」那句一起改掉。
    const pdf = [
      "%PDF-1.4",
      "1 0 obj << /Length 60 >>",
      "stream",
      "BT /F1 12 Tf (季度预算 1,240 万元) Tj ET",
      "endstream",
      "endobj",
      "%%EOF",
    ].join("\n");
    const doc = await parsePdfBuffer("中文样例", new TextEncoder().encode(pdf).buffer);
    expect(doc.markdown).not.toContain("季度预算");
    // 反而会把标点当成正文抽出来——这正是「宁可少一条定位、也不报错页」的由来。
    expect(doc.markdown.length).toBeGreaterThan(0);
  });

  it("rejects unsupported file extensions with clean message", async () => {
    const buffer = new ArrayBuffer(8);
    await expect(parseDocumentFile("test.exe", buffer)).rejects.toThrow("不支持的文件格式: .exe");
  });
});

function slideXml(text: string): string {
  return `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"
    xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
    <p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>${text}</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld>
  </p:sld>`;
}

/** 第一个条目的长度和 CRC 由数据描述符及中央目录提供，模拟流式生成的 Office ZIP。 */
function withFirstZipDataDescriptor(zip: Uint8Array): ArrayBuffer {
  const descriptorLength = 16;
  const view = new DataView(zip.buffer, zip.byteOffset, zip.byteLength);
  const end = zip.length - 22;
  const directory = view.getUint32(end + 16, true);
  const firstEntryEnd = 30 + view.getUint16(26, true) + view.getUint32(18, true);
  const result = new Uint8Array(zip.length + descriptorLength);
  result.set(zip.subarray(0, firstEntryEnd));
  result.set(zip.subarray(firstEntryEnd), firstEntryEnd + descriptorLength);

  const out = new DataView(result.buffer);
  out.setUint16(6, out.getUint16(6, true) | 8, true);
  out.setUint32(firstEntryEnd, 0x08074b50, true);
  result.copyWithin(firstEntryEnd + 4, 14, 26);
  result.fill(0, 14, 26);
  out.setUint32(end + descriptorLength + 16, directory + descriptorLength, true);

  const firstCentralEntry = directory + descriptorLength;
  out.setUint16(firstCentralEntry + 8, out.getUint16(firstCentralEntry + 8, true) | 8, true);
  for (let entry = firstCentralEntry; entry < end + descriptorLength;) {
    const offset = out.getUint32(entry + 42, true);
    if (offset > 0) out.setUint32(entry + 42, offset + descriptorLength, true);
    entry += 46 + out.getUint16(entry + 28, true);
  }
  return result.buffer;
}

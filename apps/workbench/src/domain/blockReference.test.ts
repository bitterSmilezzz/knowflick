import { describe, expect, it } from "vitest";
import { blockReferenceLine, blockSelection, pastedBlockReference, resolveBlockReference } from "./blockReference";
import { insertMarkdownBlock } from "./noteAttachmentInsert";
import { findBacklinks } from "./noteBacklink";
import { extractNoteReferences, noteReferenceLine } from "./noteReference";
import { auditReferences, removeReferenceFromBody } from "./referenceAudit";

const source = { id: "source", title: "原笔记", bodyMd: "# 开头 😀\n开场\n\n# 结论\n这是原来的结论。", kind: "note" as const };
const excerpt = "原来的结论";
const start = source.bodyMd.indexOf(excerpt);
const selection = { text: source.bodyMd, start, end: start + excerpt.length };
const markdown = blockReferenceLine(source, selection)!;
const fingerprint = extractNoteReferences(markdown)[0].blockFingerprint!;
const citing = { id: "citing", title: "引用笔记", bodyMd: markdown };

describe("块引用", () => {
  it("含 emoji 的正文可按选区生成引用，粘贴保留选区外的正文", () => {
    expect(markdown).toContain(`> 《原笔记》：${excerpt}`);
    expect(markdown).toContain("knowflick://note/source?bfp=");
    const pasted = pastedBlockReference(markdown.replaceAll("\n", "\r\n"));
    expect(pasted).toBe(markdown);
    expect(insertMarkdownBlock({ text: "前缀 替换 后缀", start: 3, end: 5 }, pasted!).text).toBe(`前缀 \n\n${markdown}\n\n 后缀`);
  });

  it("导入的 CRLF 原文与 textarea 的 LF 选区可以互转", () => {
    const bodyMd = source.bodyMd.replaceAll("\n", "\r\n");
    const line = blockReferenceLine({ ...source, bodyMd }, { ...selection, text: bodyMd });
    expect(line).toBe(markdown);
    const resolved = resolveBlockReference(bodyMd, fingerprint);
    expect(resolved.status).toBe("ok");
    if (resolved.status !== "ok") return;
    const range = blockSelection(bodyMd, resolved.block);
    expect(source.bodyMd.slice(range.start, range.end)).toBe("# 结论\n这是原来的结论。");
  });

  it("拒绝空选区、跨块选区及普通引用的特殊粘贴", () => {
    expect(blockReferenceLine(source, { ...selection, end: start })).toBeNull();
    expect(blockReferenceLine(source, { ...selection, start: 0 })).toBeNull();
    expect(pastedBlockReference(noteReferenceLine(source))).toBeNull();
    expect(pastedBlockReference(`${markdown}\n\n其他内容`)).toBeNull();
  });

  it("源块前面增加内容后按指纹定位，并换算到当前 textarea 选区", () => {
    const body = `# 新段 🌱\n新内容\n\n${source.bodyMd}`;
    const resolved = resolveBlockReference(body, fingerprint);
    expect(resolved.status).toBe("ok");
    if (resolved.status !== "ok") return;
    const range = blockSelection(body, resolved.block);
    expect(body.slice(range.start, range.end)).toBe("# 结论\n这是原来的结论。");
    expect(auditReferences([{ ...source, bodyMd: body }, citing])).toEqual([]);
    expect(findBacklinks([source, citing], source.id)).toMatchObject([{ noteId: citing.id }]);
  });

  it.each(["开头短段 😀", "结尾短段。"])("超长段落相邻的短块可复制和定位：%s", (excerpt) => {
    const bodyMd = `开头短段 😀\n\n${"字".repeat(1200)}\n\n结尾短段。`;
    const start = bodyMd.indexOf(excerpt);
    const line = blockReferenceLine({ ...source, bodyMd }, { text: bodyMd, start, end: start + excerpt.length });
    expect(line).toContain(excerpt);
    const fingerprint = extractNoteReferences(line!)[0].blockFingerprint!;
    const resolved = resolveBlockReference(bodyMd, fingerprint);
    expect(resolved.status).toBe("ok");
    if (resolved.status !== "ok") return;
    const range = blockSelection(bodyMd, resolved.block);
    expect(bodyMd.slice(range.start, range.end)).toBe(excerpt);
  });

  it("改写、局部移除及重复块都需要复核", () => {
    const rewritten = source.bodyMd.replace("原来的", "更新后的");
    expect(resolveBlockReference(rewritten, fingerprint)).toEqual({ status: "modified" });
    expect(resolveBlockReference("# 仅剩开头\n开场", fingerprint)).toEqual({ status: "modified" });
    expect(resolveBlockReference(`${source.bodyMd}\n\n# 结论\n这是原来的结论。`, fingerprint)).toEqual({ status: "modified" });
    expect(auditReferences([{ ...source, bodyMd: rewritten }, citing])).toMatchObject([
      { targetId: source.id, status: "changed", isBlockReference: true, excerpt },
    ]);
  });

  it("源笔记不存在或已清空时显示失效，删除体检项保留同源的整篇引用", () => {
    expect(resolveBlockReference(" \n", fingerprint)).toEqual({ status: "missing" });
    const wholeNoteRef = noteReferenceLine(source);
    const bodyMd = `${wholeNoteRef}\n\n${markdown}`;
    const issues = auditReferences([{ ...source, isDeleted: true }, { ...citing, bodyMd }]);
    const blockIssue = issues.find((issue) => issue.isBlockReference);
    expect(blockIssue).toMatchObject({ status: "missing", excerpt });
    expect(removeReferenceFromBody(bodyMd, source.id, blockIssue!.referenceKey)).toEqual({ body: `${wholeNoteRef}
`, removed: 1 });
  });
});

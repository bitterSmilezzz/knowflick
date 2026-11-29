import { describe, expect, it } from "vitest";
import {
  blockPreview,
  blockReferenceCandidates,
  blockReferenceLine,
  blockSelection,
  excerptOfBlock,
  REBIND_MIN_SCORE,
  pastedBlockReference,
  rebindBlockReference,
  resolveBlockReference,
  setBlockReferenceEmbed,
} from "./blockReference";
import { blockFingerprint } from "./blockIdentity";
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


describe("块引用悬浮预览", () => {
  const resolve = (body: string) => resolveBlockReference(body, blockFingerprint("这是原来的结论。"), excerpt);

  it("有效时给源块当前内容，而不是引用时的摘录", () => {
    // 真实情形：指纹按整块算，而引用行里的摘录被截到 120 字。
    // 所以「有效」时预览必须比摘录更长，否则等于把摘录又显示了一遍。
    const block = "甲".repeat(200);
    const truncated = "甲".repeat(120) + "…";
    const preview = blockPreview(resolveBlockReference(block, blockFingerprint(block), truncated), truncated);
    expect(preview.label).toBe("源块当前内容");
    expect([...preview.text].length).toBe(200);
    expect(preview.text).not.toBe(truncated);
  });

  it("被改时给最接近的一块，并说明它是修改后的样子", () => {
    const preview = blockPreview(resolve("# 结论\n这是原来的结论，只是换了说法。"), excerpt);
    expect(preview.label).toBe("源块已修改，这是最接近的一块");
    expect(preview.text).toContain("换了说法");
  });

  it("失效时只回摘录，并说清源块已删除", () => {
    const preview = blockPreview({ status: "missing", candidates: [] }, excerpt);
    expect(preview.label).toBe("源块已删除，只能看引用时的摘录");
    expect(preview.text).toBe(excerpt);
  });

  it("来源读不到时也不假装有内容", () => {
    expect(blockPreview(undefined, excerpt)).toEqual({
      label: "来源笔记暂不可读，只能看引用时的摘录", text: excerpt,
    });
  });

  it("超长源块截断，不把整段搬进浮层", () => {
    const long = "字".repeat(2000);
    const preview = blockPreview({ status: "ok", block: { index: 0, hash: "h", content: long } as never }, excerpt);
    expect([...preview.text].length).toBe(601);
    expect(preview.text.endsWith("…")).toBe(true);
  });
});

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

  it("局部改写判为可复核（带候选），整段删除判为失效", () => {
    // 改一句：摘录里大部分字还在 → modified，且候选指向被改后的那块。
    const rewritten = source.bodyMd.replace("原来的结论。", "更新后的结论。");
    const modified = resolveBlockReference(rewritten, fingerprint, excerpt);
    expect(modified.status).toBe("modified");
    if (modified.status !== "ok") {
      expect(modified.candidates[0]?.block.content).toContain("更新后的结论。");
      expect(modified.candidates[0]?.score).toBeGreaterThanOrEqual(REBIND_MIN_SCORE);
    }
    // 整段删掉：剩下的块里没有这段文字 → missing（不是「请复核」）。
    const deleted = resolveBlockReference("# 开头 😀\n开场", fingerprint, excerpt);
    expect(deleted.status).toBe("missing");
    expect(blockReferenceCandidates("# 开头 😀\n开场", excerpt)).toEqual([]);
    // 重复块：同指纹出现两次时定位有歧义，不能猜序号。
    const duplicated = resolveBlockReference(`${source.bodyMd}\n\n# 结论\n这是原来的结论。`, fingerprint, excerpt);
    expect(duplicated.status).toBe("modified");
    expect(auditReferences([{ ...source, bodyMd: rewritten }, citing])).toMatchObject([
      { targetId: source.id, status: "changed", isBlockReference: true, excerpt },
    ]);
    expect(auditReferences([{ ...source, bodyMd: "# 开头 😀\n开场" }, citing])).toMatchObject([
      { targetId: source.id, status: "missing", isBlockReference: true, excerpt },
    ]);
  });

  it("重绑把引用指到选中的新块，并同步摘录快照", () => {
    const rewritten = source.bodyMd.replace("原来的结论。", "更新后的结论。");
    const ref = extractNoteReferences(markdown)[0];
    const candidate = blockReferenceCandidates(rewritten, excerpt)[0];
    expect(candidate).toBeTruthy();
    const rebound = rebindBlockReference(citing.bodyMd, ref, candidate.block)!;
    const next = extractNoteReferences(rebound)[0];
    expect(next.blockFingerprint).toBe(blockFingerprint(candidate.block.content));
    expect(next.excerpt).toBe(excerptOfBlock(candidate.block.content));
    expect(resolveBlockReference(rewritten, next.blockFingerprint!, next.excerpt).status).toBe("ok");
    // 正文里没有这条引用时如实返回 null，不静默乱改。
    expect(rebindBlockReference("没有引用的正文", ref, candidate.block)).toBeNull();
  });

  it("嵌入开关写回 URI，且不影响旧引用与其它参数", () => {
    const ref = extractNoteReferences(markdown)[0];
    const embedded = setBlockReferenceEmbed(citing.bodyMd, ref, true)!;
    expect(embedded).toContain("&embed=1");
    const parsed = extractNoteReferences(embedded)[0];
    expect(parsed.embed).toBe(true);
    expect(parsed.blockFingerprint).toBe(ref.blockFingerprint);
    const restored = setBlockReferenceEmbed(embedded, parsed, false)!;
    expect(restored).not.toContain("embed=1");
    expect(restored).toBe(citing.bodyMd);
    // 整篇引用（没有 bfp）不参与块引用改写。
    const whole = noteReferenceLine(source);
    expect(setBlockReferenceEmbed(whole, { ...ref, blockFingerprint: undefined }, true)).toBeNull();
  });

  it("源笔记不存在或已清空时显示失效，删除体检项保留同源的整篇引用", () => {
    expect(resolveBlockReference(" \n", fingerprint, excerpt)).toEqual({ status: "missing", candidates: [] });
    const wholeNoteRef = noteReferenceLine(source);
    const bodyMd = `${wholeNoteRef}\n\n${markdown}`;
    const issues = auditReferences([{ ...source, isDeleted: true }, { ...citing, bodyMd }]);
    const blockIssue = issues.find((issue) => issue.isBlockReference);
    expect(blockIssue).toMatchObject({ status: "missing", excerpt });
    expect(removeReferenceFromBody(bodyMd, source.id, blockIssue!.referenceKey)).toEqual({ body: `${wholeNoteRef}
`, removed: 1 });
  });
});

import React from "react";
import { parseReferenceUri, readNoteReference, type NoteReference, type ReferenceSourceKind } from "../../domain/noteReference";
import { blockPreview, blockReferenceStatusLabel, type BlockCandidate, type BlockReferenceResolution } from "../../domain/blockReference";
import { attachmentKindOf } from "../../domain/attachmentKind";
import { parseColumnAligns } from "../../domain/tableAlign";
import { AttachmentView, type AttachmentPayload } from "./AttachmentView";
import "katex/dist/katex.min.css";
import { findMathSegments, MAX_MATH_NODES, renderMath } from "../../domain/mathRender";
import { MermaidBlock, MAX_MERMAID_NODES } from "./MermaidBlock";
import { parseTableAt } from "../../domain/tableFormula";
import { FormulaTable } from "./FormulaTable";

type OpenReference = (id: string, kind: ReferenceSourceKind, blockFingerprint?: string) => void;

/**
 * 块引用需要的宿主能力。给不齐时退化成「只显示摘录」——
 * 阅读面板、邮件摘要这类只读场景本来就不该能重绑或切嵌入。
 */
export interface BlockReferenceBridge {
  /** 当前状态：有效 / 源块已改（可重绑）/ 失效。 */
  resolve: (ref: NoteReference) => BlockReferenceResolution;
  /** 打开来源笔记并选中原块。 */
  onOpen: (ref: NoteReference) => void;
  /** 源笔记正文（嵌入模式要渲染它）。 */
  content?: (noteId: string) => string | undefined;
  /** 用户选中某个候选块重绑。 */
  onRebind?: (ref: NoteReference, candidate: BlockCandidate) => void;
  /** 切换嵌入模式（写回正文，随自动保存落盘）。 */
  onToggleEmbed?: (ref: NoteReference, embed: boolean) => void;
}

/**
 * 格式化行内元素（加粗、行内代码、超链接、库内附件图片）
 *
 * `resolveAttachment` 可选：给了且路径合法才渲染 <img>，否则回退为纯文本——
 * 拒绝外链图片（与下方链接的安全口径一致：非 http/https 不给可执行导航），
 * 也拒绝任何非 media/ 路径，避免被用来探测文件系统。
 */
/** 把一段纯文本里的 $...$ / $$...$$ / \[...\] 换成 KaTeX 节点；超预算或失败都保留源码。 */
function renderMathInline(text: string, budget: { math: number }): React.ReactNode {
  if (budget.math === 0) return text;
  const segments = findMathSegments(text).slice(0, budget.math);
  budget.math -= segments.length;
  if (segments.length === 0) return text;
  const out: React.ReactNode[] = [];
  let cursor = 0;
  segments.forEach((seg, idx) => {
    if (seg.start > cursor) out.push(text.slice(cursor, seg.start));
    const rendered = renderMath(seg.tex, seg.display);
    if (rendered.html) {
      out.push(
        <span key={`math-${idx}`} className="ws-math" dangerouslySetInnerHTML={{ __html: rendered.html }} />,
      );
    } else {
      out.push(<span key={`math-${idx}`} className="ws-math-error">{text.slice(seg.start, seg.end)}（{rendered.error}）</span>);
    }
    cursor = seg.end;
  });
  if (cursor < text.length) out.push(text.slice(cursor));
  return <>{out}</>;
}

function renderInline(
  text: string,
  resolveAttachment: ((path: string) => AttachmentPayload | null) | undefined,
  onOpenReference: OpenReference | undefined,
  budget: { math: number }
): React.ReactNode {
  // 正则匹配: **bold**, `code`, [label](url), ![alt](media/...)
  const regex = /(!\[[^\]]*\]\([^)]+\)|\*\*[^*]+\*\*|`[^`]+`|\[[^\]]+\]\([^)]+\))/g;
  const parts = text.split(regex);

  return parts.map((part, idx) => {
    const image = part.match(/^!\[([^\]]*)\]\(([^)]+)\)$/);
    if (image) {
      const [, alt, target] = image;
      const mediaPath = target.trim();
      // 只有库内相对路径才算附件：外链与路径穿越一律当普通文本（否则能用正文探测文件系统）。
      if (!resolveAttachment || !attachmentKindOf(mediaPath)) return <span key={idx}>{alt || mediaPath}</span>;
      const payload = resolveAttachment(mediaPath);
      if (!payload) return <span key={idx}>{`附件缺失：${mediaPath}`}</span>;
      return <AttachmentView key={idx} payload={payload} alt={alt || mediaPath} />;
    }
    if (part.startsWith("**") && part.endsWith("**") && part.length >= 4) {
      return <strong key={idx}>{part.slice(2, -2)}</strong>;
    }
    if (part.startsWith("`") && part.endsWith("`") && part.length >= 2) {
      return <code key={idx}>{part.slice(1, -1)}</code>;
    }
    const linkMatch = part.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
    if (linkMatch) {
      // 与引用检查共用解析器，内容指纹不参与原件定位。
      const reference = parseReferenceUri(linkMatch[2]);
      if (reference && onOpenReference) {
        return (
          <button
            key={idx}
            type="button"
            className="ws-md-note-link"
            onClick={() => reference.blockFingerprint
              ? onOpenReference(reference.id, reference.kind, reference.blockFingerprint)
              : onOpenReference(reference.id, reference.kind)}
          >
            {linkMatch[1]}
          </button>
        );
      }
      // Imported mail and AI summaries can contain arbitrary Markdown links.
      // Render unsupported schemes as text instead of executable navigation.
      try {
        if (!["https:", "http:"].includes(new URL(linkMatch[2]).protocol)) return <span key={idx}>{linkMatch[1]}</span>;
      } catch { return <span key={idx}>{linkMatch[1]}</span>; }
      return (
        <a key={idx} href={linkMatch[2]} target="_blank" rel="noreferrer">
          {linkMatch[1]}
        </a>
      );
    }
    return <React.Fragment key={idx}>{renderMathInline(part, budget)}</React.Fragment>;
  });
}

function displayMathAt(lines: readonly string[], start: number): { raw: string; next: number } | null {
  const opening = lines[start].trim();
  const close = opening.startsWith("$$") ? "$$" : opening.startsWith("\\[") ? "\\]" : null;
  if (!close) return null;
  for (let end = start; end < lines.length; end++) {
    const line = lines[end].trim();
    if (end > start && line.startsWith("```")) return null;
    if (!line.endsWith(close) || (end === start && line.length <= 2)) continue;
    const raw = lines.slice(start, end + 1).join("\n").trim();
    const [segment] = findMathSegments(raw);
    if (segment?.display && segment.start === 0 && segment.end === raw.length) return { raw, next: end + 1 };
    return null;
  }
  return null;
}

/** 结构化 Markdown 预览，原稿由调用方持有。 */
export function MarkdownRenderer({ text, resolveAttachment, onOpenReference, blockRef, embedDepth = 0, onToggleTodo }: {
  text: string;
  /** 给了才把正文里的 `![](media/…)` 渲染成附件（见 renderInline 的安全口径）。 */
  /** 返回按种类的载荷：图片/录音给 URL，笔迹给解析后的文档。 */
  resolveAttachment?: (path: string) => AttachmentPayload | null;
  /** 允许在正文中打开库内笔记或素材。 */
  onOpenReference?: OpenReference;
  /** 块引用的宿主能力（见 BlockReferenceBridge）；不给就只显示摘录与状态标签。 */
  blockRef?: BlockReferenceBridge;
  /** 嵌入链只展开一层：内层再遇到嵌入时只显示摘录，避免 A→B→A 无限递归。 */
  embedDepth?: number;
  /**
   * 勾选正文里的待办。给了才把 `- [ ]` 渲染成可点的复选框——
   * 没有它的地方（邮件摘要、阅读面板）待办只读，避免「看起来能点却点不动」。
   */
  onToggleTodo?: (line: number) => void;
}): React.ReactElement {
  if (!text) return <div className="ws-prose" />;

  const lines = text.split(/\r?\n/);
  const budget = { math: MAX_MATH_NODES };
  let diagrams = 0;
  const elements: React.ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];
    const trimmed = line.trim();

    if (!trimmed) {
      i++;
      continue;
    }

    // Mermaid 代码块：动态 import + strict 安全级别，失败时只显示源码与中文原因。
    if (trimmed === "```mermaid" || (trimmed.startsWith("```") && trimmed.slice(3).trim().toLowerCase() === "mermaid")) {
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith("```")) codeLines.push(lines[i++]);
      i++; // skip closing fence
      elements.push(<MermaidBlock key={`mermaid-${i}`} code={codeLines.join("\n")} enabled={++diagrams <= MAX_MERMAID_NODES} />);
      continue;
    }

    // 1. 代码块 ```
    if (trimmed.startsWith("```")) {
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith("```")) {
        codeLines.push(lines[i]);
        i++;
      }
      i++; // skip closing ```
      elements.push(
        <pre key={`code-${i}`}>
          <code>{codeLines.join("\n")}</code>
        </pre>
      );
      continue;
    }

    const display = displayMathAt(lines, i);
    if (display) {
      elements.push(<div key={`display-math-${i}`} className="ws-math-block">{renderMathInline(display.raw, budget)}</div>);
      i = display.next;
      continue;
    }

    // Consume all Markdown heading levels (including indented headings), so
    // unsupported '#' lines cannot stall the paragraph parser at the same index.
    const heading = trimmed.match(/^(#{1,6})\s+(.+)$/);
    if (heading) {
      elements.push(heading[1].length <= 2
        ? <h2 key={`heading-${i}`}>{renderInline(heading[2], resolveAttachment, onOpenReference, budget)}</h2>
        : <h3 key={`heading-${i}`}>{renderInline(heading[2], resolveAttachment, onOpenReference, budget)}</h3>);
      i++;
      continue;
    }
    const found = readNoteReference(lines, i);
    const ref = found?.reference;
    const fingerprint = ref?.blockFingerprint;
    if (found && ref && fingerprint && found.linkLine === i + 1) {
      const resolution = blockRef?.resolve(ref);
      const status = resolution?.status;
      const embeddedBody = ref.embed && resolution?.status === "ok" && embedDepth < 1
        ? blockRef?.content?.(ref.noteId)
        : undefined;
      const preview = blockPreview(resolution, ref.excerpt);
      elements.push(
        <blockquote key={`block-reference-${i}`} className="ws-md-block-reference">
          {embeddedBody !== undefined ? (
            <div className="ws-md-block-embed" aria-label="嵌入的源块内容">
              <MarkdownRenderer
                text={embeddedBody}
                resolveAttachment={resolveAttachment}
                onOpenReference={onOpenReference}
                embedDepth={embedDepth + 1}
              />
            </div>
          ) : (
            <p>《{ref.title}》：{ref.excerpt}</p>
          )}
          <div className="ws-md-block-reference-actions">
            {status ? <span>{blockReferenceStatusLabel(status)}</span> : null}
            {/* 嵌入位置取不到源块时，占位说明必须说清「看到的是引用时的摘录」。 */}
            {ref.embed && status !== "ok" ? <span className="ws-md-block-embed-missing">嵌入的源块不可用，下面是引用时的摘录</span> : null}
            {blockRef && status && status !== "missing" ? (
              <button type="button" className="ws-md-note-link" onClick={() => blockRef.onOpen(ref)}>
                {status === "modified" ? "打开来源笔记" : "回原件"}
              </button>
            ) : onOpenReference && status !== "missing" ? (
              <button type="button" className="ws-md-note-link" onClick={() => onOpenReference(ref.noteId, "note", fingerprint)}>
                打开来源笔记
              </button>
            ) : null}
            {blockRef?.onToggleEmbed && status === "ok" ? (
              <button type="button" className="ws-md-note-link" onClick={() => blockRef.onToggleEmbed?.(ref, !ref.embed)}>
                {ref.embed ? "只看摘录" : "嵌入显示"}
              </button>
            ) : null}
            {blockRef?.onRebind && resolution?.status === "modified"
              ? resolution.candidates.map((candidate) => (
                  <button
                    key={`rebind-${candidate.block.index}`}
                    type="button"
                    className="ws-md-note-link ws-md-block-rebind"
                    title={`把引用改到这一块：${candidate.block.content.slice(0, 60)}`}
                    onClick={() => blockRef.onRebind?.(ref, candidate)}
                  >
                    {`重绑到第 ${candidate.block.index + 1} 块`}
                  </button>
                ))
              : null}
          </div>
          {/* 悬浮预览（P1-4）：放在操作栏下方，避免悬停点击「回原件」时把按钮顶下移。
              常驻 DOM、由 CSS 在 hover 与 focus-within 时显示——这样键盘用户也够得着，
              服务端渲染也能断言内容真的在。文案由 domain 的 blockPreview 决定。
              嵌入模式不显示：源块已经整段内联渲染，再弹一次同一内容只是重复。 */}
          {embeddedBody === undefined ? (
            <div className="ws-md-block-preview" role="note" aria-label="源块预览">
              <span className="ws-md-block-preview-label">{preview.label}</span>
              <div className="ws-md-block-preview-body">{preview.text}</div>
            </div>
          ) : null}
        </blockquote>
      );
      i = found.linkLine + 1;
      continue;
    }

    // 3. 引用块 >
    if (trimmed.startsWith(">")) {
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i].trim().startsWith(">")) {
        if (quoteLines.length && readNoteReference(lines, i)?.reference.blockFingerprint) break;
        quoteLines.push(lines[i].replace(/^\s*>\s?/, ""));
        i++;
      }
      elements.push(
        <blockquote key={`quote-${i}`}>
          <p>{renderInline(quoteLines.join(" "), resolveAttachment, onOpenReference, budget)}</p>
        </blockquote>
      );
      continue;
    }

    // 4. 无序列表 - 或 *（含待办：`- [ ]` / `- [x]`）
    if (/^[-*]\s+/.test(trimmed)) {
      const listItems: { text: string; line: number; todo: boolean; done: boolean }[] = [];
      while (i < lines.length && /^[-*]\s+/.test(lines[i].trim())) {
        const raw = lines[i];
        const stripped = raw.trim().replace(/^[-*]\s+/, "");
        const todo = stripped.match(/^\[([ xX])\]\s+(.*)$/);
        listItems.push({
          text: todo ? todo[2] : stripped,
          line: i,
          todo: !!todo,
          done: !!todo && todo[1].toLowerCase() === "x",
        });
        i++;
      }
      elements.push(
        <ul key={`ul-${i}`}>
          {listItems.map((item, idx) => (
            <li key={idx} className={item.todo ? "ws-md-todo" : undefined}>
              {item.todo ? (
                <label className="ws-md-todo-label">
                  <input
                    type="checkbox"
                    checked={item.done}
                    // 没有 onToggleTodo 时保持只读：可点的复选框点不动比不可点更糟。
                    readOnly={!onToggleTodo}
                    disabled={!onToggleTodo}
                    aria-label={item.text}
                    onChange={() => onToggleTodo?.(item.line)}
                  />
                  <span className={item.done ? "ws-md-todo-text ws-md-todo-done" : "ws-md-todo-text"}>
                    {renderInline(item.text, resolveAttachment, onOpenReference, budget)}
                  </span>
                </label>
              ) : (
                renderInline(item.text, resolveAttachment, onOpenReference, budget)
              )}
            </li>
          ))}
        </ul>
      );
      continue;
    }

    // 5. 有序列表 1.
    if (/^\d+\.\s+/.test(trimmed)) {
      const listItems: string[] = [];
      while (i < lines.length && /^\d+\.\s+/.test(lines[i].trim())) {
        listItems.push(lines[i].trim().replace(/^\d+\.\s+/, ""));
        i++;
      }
      elements.push(
        <ol key={`ol-${i}`}>
          {listItems.map((item, idx) => (
            <li key={idx}>{renderInline(item, resolveAttachment, onOpenReference, budget)}</li>
          ))}
        </ol>
      );
      continue;
    }

    // 6. 表格：表头行 + 分隔行（`| --- |`）。列数不齐时按表头补齐——
    // 少一列的单元格在渲染时会被丢掉，用户看不出自己漏填了。
    const table = parseTableAt(lines, i);
    if (table) {
      const aligns = parseColumnAligns(lines[i + 1].trim()).slice(0, table.headers.length);
      while (aligns.length < table.headers.length) aligns.push(null);
      i += 2 + table.rows.length;
      elements.push(
        <FormulaTable
          key={`table-${i}`}
          table={table}
          aligns={aligns}
          headerNodes={table.headers.map((cell) => renderInline(cell, resolveAttachment, onOpenReference, budget))}
          rowNodes={table.rows.map((row) => row.map((cell) =>
            cell.startsWith("=") ? cell : renderInline(cell, resolveAttachment, onOpenReference, budget)))}
        />
      );
      continue;
    }

    // 7. 普通段落
    const paraLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() &&
      !/^#{1,6}\s+\S/.test(lines[i].trim()) &&
      !lines[i].trim().startsWith(">") &&
      !lines[i].trim().startsWith("```") &&
      !/^[-*]\s+/.test(lines[i].trim()) &&
      !/^\d+\.\s+/.test(lines[i].trim()) &&
      (paraLines.length === 0 || !displayMathAt(lines, i))
    ) {
      paraLines.push(lines[i]);
      i++;
    }
    elements.push(<p key={`p-${i}`}>{renderInline(paraLines.join("\n"), resolveAttachment, onOpenReference, budget)}</p>);
  }

  return <div className="ws-prose">{elements}</div>;
}

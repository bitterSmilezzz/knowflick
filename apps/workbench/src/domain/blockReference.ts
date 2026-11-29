import { blockFingerprint, blockReferenceUri, codepointToIndex, sliceBlocks, type BlockSlice } from "./blockIdentity";
import type { TextSelection } from "./markdownBlocks";
import { extractNoteReferences, type ReferenceSource } from "./noteReference";

export type BlockReferenceStatus = "ok" | "modified" | "missing";

export function blockReferenceLine(source: ReferenceSource, selection: TextSelection): string | null {
  if (source.kind !== "note" || selection.text !== source.bodyMd) return null;
  const rawStart = rawTextareaOffset(source.bodyMd, selection.start);
  const rawEnd = rawTextareaOffset(source.bodyMd, selection.end);
  const selected = source.bodyMd.slice(rawStart, rawEnd);
  const trimmed = selected.trim();
  if (!trimmed) return null;
  const prefix = source.bodyMd.slice(0, rawStart + selected.length - selected.trimStart().length);
  const start = [...prefix].length;
  const end = start + [...trimmed].length;
  const excerpt = trimmed.replace(/\s+/g, " ");
  const block = sliceBlocks(source.bodyMd).find((b) => b.charStart <= start && end <= b.charEnd);
  if (!block) return null;
  const title = source.title.trim().replace(/\s+/g, " ").replaceAll("》：", "》﹕") || "无标题笔记";
  const chars = [...excerpt];
  const snapshot = chars.length > 120 ? chars.slice(0, 120).join("") + "…" : excerpt;
  const uri = blockReferenceUri(source.id, blockFingerprint(block.content));
  return `> 《${title}》：${snapshot}\n> [回原件](${uri})`;
}

/** 仅接管单条块引用的粘贴，普通 Markdown 保持原生粘贴。 */
export function pastedBlockReference(text: string): string | null {
  const snippet = text.trim().replace(/\r\n/g, "\n");
  if (snippet.split("\n").length !== 2) return null;
  return extractNoteReferences(snippet)[0]?.blockFingerprint ? snippet : null;
}

export type BlockReferenceResolution =
  | { status: "ok"; block: BlockSlice }
  | { status: "modified" | "missing" };

/** 匹配必须唯一，同指纹的重复块不能靠序号猜测。 */
export function resolveBlockReference(body: string | undefined, fingerprint: string): BlockReferenceResolution {
  const blocks = sliceBlocks(body ?? "");
  if (blocks.length === 0) return { status: "missing" };
  const exact = blocks.filter((block) => blockFingerprint(block.content) === fingerprint);
  return exact.length === 1 ? { status: "ok", block: exact[0] } : { status: "modified" };
}

/** textarea 把 CRLF 显示为 LF，分块仍使用原始正文。 */
function rawTextareaOffset(body: string, offset: number): number {
  let raw = offset;
  for (const newline of body.matchAll(/\r\n/g)) {
    if (newline.index >= raw) break;
    raw++;
  }
  return raw;
}

export function blockSelection(body: string, block: BlockSlice): Pick<TextSelection, "start" | "end"> {
  const start = codepointToIndex(body, block.charStart);
  const end = codepointToIndex(body, block.charEnd);
  const raw = body.slice(start, end);
  const textareaOffset = (index: number) => body.slice(0, index).replace(/\r\n/g, "\n").length;
  return {
    start: textareaOffset(start + raw.length - raw.trimStart().length),
    end: textareaOffset(start + raw.trimEnd().length),
  };
}

export function blockReferenceStatusLabel(status: BlockReferenceStatus): string {
  if (status === "ok") return "引用有效";
  if (status === "modified") return "无法确认原块，请复核";
  return "块引用已失效";
}

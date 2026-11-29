import { blockFingerprint, blockReferenceUri, codepointToIndex, normalizeBlockText, sliceBlocks, type BlockSlice } from "./blockIdentity";
import type { TextSelection } from "./markdownBlocks";
import { readNoteReference, type NoteReference, type ReferenceSource } from "./noteReference";

export type BlockReferenceStatus = "ok" | "modified" | "missing";
/** 悬浮预览最多展示的字符数：块再长也不该把整段搬进浮层。 */
export const MAX_BLOCK_PREVIEW = 600;

export interface BlockPreview {
  /** 预览头的说明，讲清「看到的是哪一份内容」。 */
  label: string;
  text: string;
}

function truncatePreview(text: string): string {
  const flat = text.replace(/\r\n/g, "\n").trim();
  const chars = [...flat];
  return chars.length <= MAX_BLOCK_PREVIEW ? flat : `${chars.slice(0, MAX_BLOCK_PREVIEW).join("")}…`;
}

/**
 * 悬浮预览的文案。
 *
 * 为什么要预览：引用卡上只有引用时的摘录，用户想判断「还要不要回原件」时看不出来。
 * 预览给的是**源块现在**的样子——有效时直接读当前块，被改时给最接近的一块并说明，
 * 失效时只回摘录并说清无法预览。三种状态都写明白，不让用户以为看到的就是原文。
 */
export function blockPreview(resolution: BlockReferenceResolution | undefined, excerpt: string): BlockPreview {
  if (resolution?.status === "ok") {
    return { label: "源块当前内容", text: truncatePreview(resolution.block.content) };
  }
  if (resolution?.status === "modified") {
    const best = resolution.candidates[0];
    return best
      ? { label: "源块已修改，这是最接近的一块", text: truncatePreview(best.block.content) }
      : { label: "源块已修改，但没有找到接近的块", text: excerpt };
  }
  if (resolution?.status === "missing") {
    return { label: "源块已删除，只能看引用时的摘录", text: excerpt };
  }
  return { label: "来源笔记暂不可读，只能看引用时的摘录", text: excerpt };
}


/** 重绑候选：一个现存块 + 摘录在它里面的覆盖率。 */
export interface BlockCandidate {
  block: BlockSlice;
  /** 引用时摘录的文字有多大比例还在这块里（1 = 一字不差）。 */
  score: number;
}

export type BlockReferenceResolution =
  | { status: "ok"; block: BlockSlice }
  | { status: "modified" | "missing"; candidates: BlockCandidate[] };

/**
 * 判「改写」还是「删除」的阈值：摘录里过半的字还在某块中 → 视为被改写（可重绑），
 * 否则视为整段被删（失效）。取 0.5 是因为「改一句」与「删掉整段」在覆盖率上差别很大，
 * 而重绑要用户亲手确认——宁可多给一次复核，也不自动指到别处。
 */
export const REBIND_MIN_SCORE = 0.5;
export const MAX_REBIND_CANDIDATES = 3;

/** 摘录上限：块引用要能一眼看出引的是哪段，但不该把整段搬进来。 */
const MAX_BLOCK_EXCERPT = 120;

function flattenExcerpt(text: string, max = MAX_BLOCK_EXCERPT): string {
  const flat = text.replace(/\s+/g, " ").trim();
  const chars = [...flat];
  return chars.length <= max ? flat : `${chars.slice(0, max).join("")}…`;
}

/** 块内容 → 引用行里的摘录（生成与重绑共用一处口径）。 */
export function excerptOfBlock(content: string): string {
  return flattenExcerpt(content);
}

/**
 * 生成一条块引用（两行，与整篇引用同形态）。
 *
 * `selection` 必须来自**源笔记自己的正文**（`selection.text === source.bodyMd`）；
 * 越界、空选区、跨块选区一律返回 null，让调用方给出明确反馈，而不是生成坏引用。
 */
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
  const block = sliceBlocks(source.bodyMd).find((b) => b.charStart <= start && end <= b.charEnd);
  if (!block) return null;
  const title = source.title.trim().replace(/\s+/g, " ").replaceAll("》：", "》﹕") || "无标题笔记";
  const uri = blockReferenceUri(source.id, blockFingerprint(block.content));
  return `> 《${title}》：${flattenExcerpt(trimmed)}\n> [回原件](${uri})`;
}

/** 仅接管单条块引用的粘贴，普通 Markdown 保持原生粘贴。 */
export function pastedBlockReference(text: string): string | null {
  const snippet = text.trim().replace(/\r\n/g, "\n");
  if (snippet.split("\n").length !== 2) return null;
  const found = readNoteReference(snippet.split("\n"), 0);
  return found?.reference.blockFingerprint ? snippet : null;
}

function bigrams(text: string): Set<string> {
  const chars = [...normalizeBlockText(text)];
  if (chars.length === 0) return new Set();
  if (chars.length === 1) return new Set(chars);
  const out = new Set<string>();
  for (let i = 0; i < chars.length - 1; i++) out.add(chars[i] + chars[i + 1]);
  return out;
}

/** 摘录的文字有多大比例出现在块里：对块长不敏感，长块里被改一句仍能被认出。 */
function excerptCoverage(excerpt: string, blockText: string): number {
  const needle = bigrams(excerpt);
  if (needle.size === 0) return 0;
  const hay = bigrams(blockText);
  let hit = 0;
  for (const gram of needle) if (hay.has(gram)) hit++;
  return hit / needle.size;
}

/** 按摘录覆盖率给出重绑候选（分数高的在前，只留有意义的那几个）。 */
export function blockReferenceCandidates(
  bodyMd: string,
  excerpt: string,
  limit = MAX_REBIND_CANDIDATES,
): BlockCandidate[] {
  if (!excerpt.trim() || limit <= 0) return [];
  return sliceBlocks(bodyMd)
    .map((block) => ({ block, score: excerptCoverage(excerpt, block.content) }))
    .filter((candidate) => candidate.score > 0)
    .sort((a, b) => b.score - a.score || a.block.index - b.block.index)
    .slice(0, limit);
}

/**
 * 判定块引用当前状态。顺序：先按指纹找，找不到再按摘录覆盖率判「改写 / 删除」。
 *
 * 为什么不用整篇指纹来区分：整篇指纹只能说明「正文变没变」——
 * 原块被删、被改都会让它变，两者分不开。而用户要的是不同处置：
 * 改写 → 可以重绑；删除 → 只能看快照。所以判据必须是**摘录本身**。
 */
export function resolveBlockReference(
  body: string | undefined,
  fingerprint: string,
  excerpt = "",
): BlockReferenceResolution {
  const blocks = sliceBlocks(body ?? "");
  if (blocks.length === 0) return { status: "missing", candidates: [] };
  const exact = blocks.filter((block) => blockFingerprint(block.content) === fingerprint);
  if (exact.length === 1) return { status: "ok", block: exact[0] };
  // 同指纹出现多次：定位是歧义的，不能猜序号——交给用户选。
  if (exact.length > 1) return { status: "modified", candidates: exact.map((block) => ({ block, score: 1 })) };
  const candidates = blockReferenceCandidates(body ?? "", excerpt);
  const best = candidates[0]?.score ?? 0;
  return { status: best >= REBIND_MIN_SCORE ? "modified" : "missing", candidates };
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

/** 改 URI 里的参数，保留其余（`bfp` 与可选的 `embed`）。 */
function rewriteReferenceUri(uri: string, patch: { fingerprint?: string; embed?: boolean }): string {
  const at = uri.indexOf("?");
  const base = at === -1 ? uri : uri.slice(0, at);
  const params = new URLSearchParams(at === -1 ? "" : uri.slice(at + 1));
  if (patch.fingerprint) params.set("bfp", patch.fingerprint);
  if (patch.embed === true) params.set("embed", "1");
  if (patch.embed === false) params.delete("embed");
  const query = params.toString();
  return query ? `${base}?${query}` : base;
}

/**
 * 就地改写一条块引用（重绑 / 切换嵌入）。
 *
 * 定位口径：noteId + 块指纹 + 摘录都相同的第一处。正文里若有两条一模一样的引用，
 * 改第一条——它们对用户本就不可区分。
 * 找不到返回 null，由调用方如实说明，而不是静默不动。
 */
function rewriteBlockReference(
  bodyMd: string,
  ref: NoteReference,
  patch: { fingerprint?: string; excerpt?: string; embed?: boolean },
): string | null {
  const lines = bodyMd.split("\n");
  for (let i = 0; i < lines.length; i++) {
    const found = readNoteReference(lines, i);
    if (!found) continue;
    const current = found.reference;
    if (current.noteId !== ref.noteId) continue;
    if (current.blockFingerprint !== ref.blockFingerprint) continue;
    if (current.excerpt !== ref.excerpt) continue;
    const link = /^>\s*\[回原件\]\((.*)\)\s*$/.exec(lines[found.linkLine]);
    if (!link) return null;
    const next = [...lines];
    if (patch.excerpt !== undefined) next[i] = `> 《${current.title}》：${flattenExcerpt(patch.excerpt)}`;
    next[found.linkLine] = `> [回原件](${rewriteReferenceUri(link[1], patch)})`;
    return next.join("\n");
  }
  return null;
}

/** 重绑：把引用指到用户选中的那个现存块，并同步摘录快照。 */
export function rebindBlockReference(
  bodyMd: string,
  ref: NoteReference,
  candidate: Pick<BlockSlice, "content">,
): string | null {
  return rewriteBlockReference(bodyMd, ref, {
    fingerprint: blockFingerprint(candidate.content),
    excerpt: excerptOfBlock(candidate.content),
  });
}

/** 切换嵌入模式：`embed=1` 时正文里直接渲染源块当前内容（只读）。 */
export function setBlockReferenceEmbed(bodyMd: string, ref: NoteReference, embed: boolean): string | null {
  return rewriteBlockReference(bodyMd, ref, { embed });
}

export function blockReferenceStatusLabel(status: BlockReferenceStatus): string {
  if (status === "ok") return "引用有效";
  if (status === "modified") return "源块已修改，请复核";
  return "块引用已失效";
}

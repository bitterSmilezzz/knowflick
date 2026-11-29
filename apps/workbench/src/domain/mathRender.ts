/**
 * LaTeX 定界识别与 KaTeX 渲染（P1-6）。
 *
 * KaTeX 是本地 npm 依赖，渲染不发起网络请求。渲染失败时**不改写正文**，
 * 只把源码与中文错误原因交给界面显示——保存永远不被渲染问题阻塞。
 */
import katex from "katex";

export interface MathSegment {
  start: number;
  end: number;
  tex: string;
  display: boolean;
}

interface Delimiter { open: string; close: string; display: boolean }
const DELIMITERS: Delimiter[] = [
  { open: "$$", close: "$$", display: true },
  { open: "\\[", close: "\\]", display: true },
  { open: "$", close: "$", display: false },
];

function escaped(text: string, at: number): boolean {
  let start = at;
  while (start > 0 && text[start - 1] === "\\") start--;
  return (at - start) % 2 === 1;
}

/** 识别显示公式与行内公式，保留源码位置供降级使用。 */
export function findMathSegments(text: string): MathSegment[] {
  const segments: MathSegment[] = [];
  const starts = /\$\$|\\\[|\$/g;
  for (const match of text.matchAll(starts)) {
    const start = match.index;
    if (start < (segments.at(-1)?.end ?? 0) || escaped(text, start)) continue;
    const delimiter = DELIMITERS.find(({ open }) => open === match[0])!;
    const from = start + delimiter.open.length;
    const close = delimiter.display
      ? text.indexOf(delimiter.close, from)
      : inlineMathEnd(text, from);
    if (close < 0) continue;
    const tex = text.slice(from, close);
    if (!tex.trim() || escaped(text, close)) continue;
    segments.push({ start, end: close + delimiter.close.length, tex, display: delimiter.display });
  }
  return segments;
}

function inlineMathEnd(text: string, from: number): number {
  if (!text[from] || /\s/.test(text[from]) || text[from] === "$") return -1;
  for (let i = from; i < text.length && text[i] !== "\n"; i++) {
    if (text[i] !== "$" || escaped(text, i)) continue;
    return /\s/.test(text[i - 1]) || /\d/.test(text[i + 1] ?? "") ? -1 : i;
  }
  return -1;
}

export const MAX_MATH_NODES = 200;

export interface MathRenderResult { html: string | null; error: string | null }

/** KaTeX 错误是英文的，这里只把「哪种语法错」翻成中文，不暴露英文原文。 */
export function mathErrorReason(error: unknown): string {
  const raw = error instanceof Error ? error.message : String(error);
  if (/Expected .EOF.|unexpected|extra/i.test(raw)) return "公式有多余的符号或括号没闭合";
  if (/Unknown symbol|Undefined control sequence/i.test(raw)) return "公式里有不认识的符号";
  if (/Expected .group.|missing/i.test(raw)) return "公式缺少必要的参数";
  return "公式语法有误";
}

export function renderMath(tex: string, display: boolean): MathRenderResult {
  try {
    return {
      html: katex.renderToString(tex, { displayMode: display, throwOnError: true, strict: "ignore", trust: false, maxExpand: 1000, maxSize: 20 }),
      error: null,
    };
  } catch (error) {
    return { html: null, error: mathErrorReason(error) };
  }
}

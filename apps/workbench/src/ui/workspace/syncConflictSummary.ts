/**
 * 冲突行的「两端都写了什么」摘要（P3-1.3）。
 *
 * 为什么单独抽成纯函数：冲突列表原先只显示「本机 r2 / 远端 r3」，
 * 用户看不到任何一边的内容，却要他点「保留本机」或「已人工合并」——
 * 那不是人工合并，是盲选。规格要求「两端副本都要给用户看」。
 *
 * local_json / remote_json 是引擎落库的原文（分片体或备份结构），
 * 这里只做展示用的提取：解析失败时回落到截断原文，**不隐藏冲突**——
 * 看不见的冲突比看不懂的冲突更糟。
 */
export interface ConflictSideSummary {
  /** 端到端的可读标题；取不到时为空串。 */
  title: string;
  /** 正文摘要（已截断）。 */
  body: string;
  /** 解析失败时为 true：界面据此说明「原样保存，未解析」。 */
  raw: boolean;
}

const SUMMARY_LIMIT = 160;

function truncate(text: string): string {
  const flat = text.replace(/\r?\n+/g, " ").trim();
  return flat.length > SUMMARY_LIMIT ? `${flat.slice(0, SUMMARY_LIMIT)}…` : flat;
}

/** 从落库 JSON 里取出一端的内容摘要。 */
export function conflictSideSummary(json: string): ConflictSideSummary {
  if (!json || json === "null") return { title: "", body: "（这一端没有内容）", raw: false };
  let root: unknown;
  try {
    root = JSON.parse(json);
  } catch {
    return { title: "", body: truncate(json), raw: true };
  }
  if (!root || typeof root !== "object") return { title: "", body: truncate(json), raw: true };
  const node = root as Record<string, unknown>;
  // 分片体把实体放在 payload 里；冲突副本也可能直接存实体本身。两处都要认，
  // 否则「远端那一侧」永远是空的。
  const payload = node.payload && typeof node.payload === "object" ? node.payload as Record<string, unknown> : node;
  const title = typeof payload.title === "string" ? payload.title : typeof payload.name === "string" ? payload.name : "";
  const bodyValue = [payload.bodyMd, payload.body, payload.rawText, payload.contentMarkdown]
    .find((value) => typeof value === "string") as string | undefined;
  if (bodyValue === undefined) return { title, body: "（这一端没有正文）", raw: false };
  return { title, body: truncate(bodyValue), raw: false };
}

/** 两端并列：界面按顺序渲染，不合并成一句话。 */
export function conflictPair(localJson: string, remoteJson: string) {
  return {
    local: conflictSideSummary(localJson),
    remote: conflictSideSummary(remoteJson),
  };
}

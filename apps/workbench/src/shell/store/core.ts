import { invoke } from "../bridge/invoke";
import { inShell } from "../platform";
import { open } from "../bridge/dialog";
import { bytesToBase64 } from "../base64";
import type { KnowledgeCard } from "../../domain/card";

export interface DbStats {
  totalCards: number;
  totalMaterials: number;
  inboxMaterials: number;
  favoriteCards: number;
  seenCards: number;
  dueCards: number;
}

export interface StoreSnapshot {
  dir: string;
  cards: string | null;
  backup: string | null;
  backup2: string | null;
  settings: string | null;
  searchHistory: string | null;
}

export const SEARCH_HISTORY_STORAGE_KEY = "knowflick.searchHistory.v1";

export function loadStore(dir?: string): Promise<StoreSnapshot> {
  return invoke("load_store", { dir: dir ?? null });
}

export function saveCards(dir: string, text: string): Promise<void> {
  return invoke("save_cards", { dir, text });
}

export function saveSettings(dir: string, text: string): Promise<void> {
  return invoke("save_settings", { dir, text });
}

export async function saveSearchHistory(dir: string, text: string): Promise<void> {
  if (inShell()) {
    await invoke("save_search_history", { dir, text });
    return;
  }
  localStorage.setItem(SEARCH_HISTORY_STORAGE_KEY, text);
}

export function readArchive(path: string): Promise<{ cards: string; settings: string | null }> {
  return invoke("read_archive", { path });
}

export async function pickImportArchive(): Promise<string | null> {
  const selected = await open({
    directory: false,
    multiple: false,
    filters: [{ name: "KnowFlick 归档", extensions: ["zip", "json"] }],
  });
  return typeof selected === "string" ? selected : null;
}

export function readApiKey(dir: string): Promise<string> {
  return invoke("read_api_key", { dir });
}

export function writeApiKey(dir: string, value: string): Promise<void> {
  return invoke("write_api_key", { dir, value });
}

/** 原生拖放进窗口的文件：macOS 给的是路径，WebView 里的 File 拿不到路径，所以读回内容。 */
export interface DroppedFile {
  name: string;
  text: string;
  dataB64: string;
  size: number;
  mime: string;
}

export function readDroppedFile(path: string): Promise<DroppedFile> {
  return invoke("read_dropped_file", { path });
}

export function readTextFile(path: string): Promise<string> {
  return invoke("read_text_file", { path });
}

export function writeTextFile(path: string, contents: string): Promise<void> {
  return invoke("write_text_file", { path, contents });
}

/** 保存对话框：Markdown 单篇导出。文件类型写 md，别让用户以为导出的是备份包。 */
export async function pickMarkdownSavePath(defaultName = "笔记.md"): Promise<string | null> {
  const { save } = await import("../bridge/dialog");
  const selected = await save({
    defaultPath: defaultName,
    filters: [{ name: "Markdown 笔记", extensions: ["md", "markdown", "txt"] }],
  });
  return typeof selected === "string" ? selected : null;
}

export async function pickNoteFile(): Promise<string | null> {
  const selected = await open({
    directory: false,
    multiple: false,
    filters: [{ name: "笔记", extensions: ["md", "markdown", "txt", "json"] }],
  });
  return typeof selected === "string" ? selected : null;
}

export async function pickLibraryDir(): Promise<string | null> {
  const selected = await open({ directory: true, multiple: false });
  return typeof selected === "string" ? selected : null;
}

export function fetchClip(url: string): Promise<{ text: string; finalUrl: string }> {
  return invoke("fetch_clip", { url });
}

/**
 * 调一次对话补全。桌面端走 Rust（reqwest，规避 webview 的 CORS 限制）；
 * 浏览器体验模式没有 Rust 壳，改用 fetch 直连。
 *
 * 浏览器模式下服务商要放开 CORS 才通；不通时错误信息里说明原因，
 * 不要让用户对着一个网络错误猜。
 */
/**
 * 抹掉服务端错误原文里可能出现的凭据。
 *
 * 邮箱侧早就定了原则：「错误不回显密钥——不把服务端原文透给界面」
 * （见 docs/EMAIL_INTEGRATION.md）。AI 侧此前把响应原文前 200 字符直接显示，
 * 而部分服务商在 401 里会回显 API key（OpenAI 会截断，自建网关常常不截）。
 * 界面上的密钥一旦被截图或分享就泄露了，所以这里统一抹掉。
 */
export function redactSecrets(text: string): string {
  return text
    // 常见 key 前缀：sk-、sk-proj-、gsk_、xai-、Bearer 后面的整串
    .replace(/\b(sk|rk|gsk|xai|api)[-_][A-Za-z0-9_-]{8,}/gi, "[已隐藏的密钥]")
    .replace(/\bBearer\s+[A-Za-z0-9._-]{8,}/gi, "Bearer [已隐藏的密钥]")
    // 长随机串（32 位以上）多半是凭据，一并抹掉
    .replace(/\b[A-Za-z0-9_-]{32,}\b/g, "[已隐藏的长串]");
}

import type { LocalAiService, ProviderModelsResult } from "../../domain/aiPresets";
export type { LocalAiService, ProviderModelsResult };

/** 探测本机回环 AI 网关（magpie / Ollama / LM Studio / llama.cpp）；浏览器模式返回空数组。 */
export async function discoverLocalAi(): Promise<LocalAiService[]> {
  if (!inShell()) return [];
  const items = await invoke<LocalAiService[]>("discover_local_ai");
  return Array.isArray(items) ? items : [];
}

/** 获取指定 AI 供应商的模型列表（桌面壳走 Go httpx，浏览器模式返回空列表）。 */
export async function listProviderModels(baseURL: string, apiKey: string): Promise<ProviderModelsResult> {
  if (!inShell()) return { models: [], freeModels: [], endpoint: "" };
  const res = await invoke<ProviderModelsResult>("list_provider_models", { baseURL, apiKey });
  return {
    models: Array.isArray(res?.models) ? res.models : [],
    freeModels: Array.isArray(res?.freeModels) ? res.freeModels : [],
    endpoint: typeof res?.endpoint === "string" ? res.endpoint : "",
  };
}

export async function completeChat(endpoint: string, apiKey: string, body: string): Promise<string> {
  if (inShell()) {
    return invoke("complete_chat", { endpoint, apiKey, body });
  }
  const isAnthropic = endpoint.includes("anthropic.com");
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (isAnthropic) {
    headers["x-api-key"] = apiKey;
    headers["anthropic-version"] = "2023-06-01";
  } else if (apiKey) {
    headers.Authorization = `Bearer ${apiKey}`;
  }
  let response: Response;
  try {
    // 没有超时的请求会让界面一直停在「处理中」——用户既看不出在等什么，
    // 也没有退出的办法。桌面端 reqwest 已有 120 秒超时，这里对齐。
    response = await fetch(endpoint, {
      method: "POST",
      headers,
      body,
      signal: AbortSignal.timeout(120_000),
    });
  } catch (err) {
    const timedOut = err instanceof DOMException && (err.name === "TimeoutError" || err.name === "AbortError");
    throw new Error(
      timedOut
        ? "模型 120 秒没有响应，已中止。可以先检查网络或换一个更小的模型，已保存的内容不受影响。"
        : `浏览器模式无法直接请求该服务商（跨域被拒绝）：${String(err)}。请在桌面客户端使用，或换一个允许跨域的服务商。`
    );
  }
  const text = await response.text();
  if (!response.ok) {
    throw new Error(`API 返回 ${response.status}：${redactSecrets(text).slice(0, 200)}`);
  }
  const parsed = JSON.parse(text) as {
    choices?: Array<{ message?: { content?: string } }>;
    content?: Array<{ text?: string }>;
  };
  if (parsed.choices?.[0]?.message?.content) return parsed.choices[0].message.content;
  if (parsed.content?.[0]?.text) return parsed.content[0].text;
  return text;
}

export function exportArchive(dir: string, dest: string): Promise<void> {
  return invoke("export_archive", { dir, dest });
}

/** 把前端生成的字节写到用户选定路径（壳内备份导出；WebView 里没有浏览器下载）。 */
export async function writeFileBytes(dest: string, data: Uint8Array): Promise<string> {
  return invoke("write_file_bytes", { dest, dataB64: await bytesToBase64(data) });
}

export function exportCardsJson(dir: string, dest: string): Promise<void> {
  return invoke("export_cards_json", { dir, dest });
}

// 实现已搬到 `shell/platform.ts`（C3 第二批）：打开外链是平台动作，不是命令门面的一部分。
// **不在这里转出** —— 与 `inShell` 同一口径：留旧出口就是给回流留路。
// 三个界面文件（DesktopOnlyHint / EntryInspector / AsrModelPanel）已一并改从 platform 取。
export async function pickExportPath(defaultName = "knowflick-backup.zip"): Promise<string | null> {
  const { save } = await import("../bridge/dialog");
  const selected = await save({
    defaultPath: defaultName,
    filters: [
      { name: "ZIP 备份包（卡片 + 设置）", extensions: ["zip"] },
      { name: "JSON 卡片数据", extensions: ["json"] },
    ],
  });
  return typeof selected === "string" ? selected : null;
}

export function dbLoadCards(dir?: string, limit?: number, offset?: number): Promise<KnowledgeCard[]> {
  return invoke("db_load_cards", { dir: dir ?? null, limit: limit ?? null, offset: offset ?? null });
}

export function reviewHistoryPeriod(from: number, to: number, dir?: string): Promise<import("../../domain/reviewHistory").ReviewHistorySnapshot> {
  return invoke("review_history_period", { from, to, dir: dir ?? null });
}

/** 评分只持久化学习字段与这条历史；线上参数是 state + event（不是整张卡）。 */
export function reviewRecord(card: KnowledgeCard, event: import("../../domain/reviewHistory").ReviewEvent, dir?: string): Promise<boolean> {
  return invoke("review_record", {
    state: {
      id: card.id,
      reviewCount: card.reviewCount,
      masteryLevel: card.masteryLevel,
      lastReviewedAt: card.lastReviewedAt,
      repetition: card.repetition,
      intervalDays: card.intervalDays,
      easeFactor: card.easeFactor,
      stability: card.stability,
      difficulty: card.difficulty,
    },
    event,
    dir: dir ?? null,
  });
}

export function dbUpsertCard(card: KnowledgeCard, dir?: string): Promise<void> {
  return invoke("db_upsert_card", { dir: dir ?? null, card });
}

export function dbDeleteCard(id: string, dir?: string): Promise<void> {
  return invoke("db_delete_card", { dir: dir ?? null, id });
}

export function dbSearchCardsFts(query: string, dir?: string, limit?: number): Promise<KnowledgeCard[]> {
  return invoke("db_search_cards_fts", { dir: dir ?? null, query, limit: limit ?? null });
}

import { SEARCH_HISTORY_STORAGE_KEY, dbDeleteArtifact, dbListArtifacts, dbListMaterials, dbLoadCards, dbSaveArtifact, dbSaveMaterial, dbUpsertCard, loadStore, readApiKey, saveSettings, writeApiKey } from "../../../shell/store";
import type { Artifact, RawMaterial } from "../../../shell/store";
import { cardFromJson } from "../../../domain/card";
import type { KnowledgeCard } from "../../../domain/card";
import { encodeSettings, parseSettings } from "../../../domain/settings";
import type { SettingsFile } from "../../../domain/settings";
import { inShell } from "../../../shell/platform";
import { invoke } from "../../../shell/bridge/invoke";

export type { Artifact } from "../../../shell/store";

interface BrowserData { materials: RawMaterial[]; cards: KnowledgeCard[]; settings: string | null }

const browserKey = "knowflick.workspace.v1";

const browserArtifactsKey = "knowflick.workspace.artifacts";

function browserData(): BrowserData {
  const raw = localStorage.getItem(browserKey);
  if (!raw) return { materials: [], cards: [], settings: null };
  const parsed = JSON.parse(raw) as BrowserData;
  if (!Array.isArray(parsed.materials) || !Array.isArray(parsed.cards)) throw new Error("浏览器存储格式损坏，请先导出数据再处理");
  return parsed;
}

/**
 * 写入浏览器体验库。
 *
 * 整个库只有一个 localStorage key，配额约 6 MB，超了 setItem 直接抛
 * QuotaExceededError——用户看到的是一串英文异常，还可能以为内容存住了。
 * 这里翻译成明确的中文提示，并带上「哪些内容没能存下」的线索。
 */
function browserWrite(data: BrowserData) {
  const payload = JSON.stringify(data);
  try {
    localStorage.setItem(browserKey, payload);
  } catch (err) {
    if (err instanceof DOMException && err.name === "QuotaExceededError") {
      const sizeMb = (payload.length / 1024 / 1024).toFixed(1);
      throw new Error(
        `浏览器存储已满（当前约 ${sizeMb} MB，上限约 6 MB），这次改动没能保存。` +
          "导出备份后清理内容，或改用桌面客户端——那边有完整的本机数据库。"
      );
    }
    throw err;
  }
}

export interface WorkspaceSnapshot { dir: string; materials: RawMaterial[]; cards: KnowledgeCard[]; file: SettingsFile; apiKey: string; searchHistory: string | null }

export async function readWorkspace(): Promise<WorkspaceSnapshot> {
  if (!inShell()) {
    const data = browserData();
    return {
      dir: "",
      ...data,
      file: parseSettings(data.settings),
      apiKey: sessionStorage.getItem("knowflick.workspace.key") || "",
      searchHistory: localStorage.getItem(SEARCH_HISTORY_STORAGE_KEY),
    };
  }
  const snapshot = await loadStore();
  const cards: KnowledgeCard[] = [];
  for (let offset = 0; ; offset += 200) {
    const page = await dbLoadCards(snapshot.dir, 200, offset);
    cards.push(...page);
    if (page.length < 200) break;
  }
  return {
    dir: snapshot.dir,
    materials: await dbListMaterials(false, snapshot.dir, 10000),
    cards,
    file: parseSettings(snapshot.settings),
    apiKey: await readApiKey(snapshot.dir),
    searchHistory: snapshot.searchHistory,
  };
}

export async function storeMaterial(material: RawMaterial, dir: string): Promise<void> {
  if (inShell()) { await dbSaveMaterial(material, dir); return; }
  const data = browserData();
  browserWrite({ ...data, materials: [material, ...data.materials.filter(m => m.id !== material.id)] });
}

export async function storeCard(card: KnowledgeCard, dir: string): Promise<void> {
  if (inShell()) { await dbUpsertCard(card, dir); return; }
  const data = browserData();
  browserWrite({ ...data, cards: [card, ...data.cards.filter(c => c.id !== card.id)] });
}

function isArtifact(value: unknown): value is Artifact {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return false;
  const item = value as Partial<Artifact>;
  return typeof item.id === "string" && item.id.length > 0 &&
    typeof item.artifactType === "string" && typeof item.title === "string" &&
    typeof item.contentMarkdown === "string" &&
    Array.isArray(item.sourceCardIds) && item.sourceCardIds.every((id) => typeof id === "string") &&
    (item.sourceNoteIds === undefined || (Array.isArray(item.sourceNoteIds) && item.sourceNoteIds.every((id) => typeof id === "string"))) &&
    typeof item.createdAt === "number" && Number.isFinite(item.createdAt) &&
    typeof item.updatedAt === "number" && Number.isFinite(item.updatedAt) &&
    (item.isDeleted === undefined || typeof item.isDeleted === "boolean");
}

function browserArtifacts(): Artifact[] {
  const raw = localStorage.getItem(browserArtifactsKey);
  if (raw === null) return [];
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw) as unknown;
  } catch (err) {
    throw new Error(`浏览器产物存储无法解析：${err instanceof Error ? err.message : String(err)}`);
  }
  if (!Array.isArray(parsed) || !parsed.every(isArtifact)) {
    throw new Error("浏览器产物存储格式损坏；备份与恢复已停止，原数据未覆盖");
  }
  return parsed;
}

function writeBrowserArtifacts(artifacts: Artifact[]): void {
  try {
    localStorage.setItem(browserArtifactsKey, JSON.stringify(artifacts));
  } catch (err) {
    if (err instanceof DOMException && err.name === "QuotaExceededError") {
      throw new Error("浏览器存储已满，这次产物没有保存。导出备份后清理内容，或改用桌面客户端。");
    }
    throw err;
  }
}

/** 产物库的统一读取入口；浏览器数据损坏会抛错，供备份回执明确报告缺口。 */
export async function readArtifacts(dir: string): Promise<Artifact[]> {
  if (!inShell()) return browserArtifacts();
  const artifacts: Artifact[] = [];
  for (let offset = 0; ; offset += 200) {
    const page = await dbListArtifacts(200, dir, offset);
    artifacts.push(...page);
    if (page.length < 200) break;
  }
  return artifacts;
}

/** 保存新产物；浏览器与桌面都通过仓储层写入。 */
export async function storeArtifact(artifact: Artifact, dir: string): Promise<void> {
  if (inShell()) {
    await dbSaveArtifact(artifact, dir);
    return;
  }
  const existing = browserArtifacts();
  writeBrowserArtifacts([artifact, ...existing.filter((item) => item.id !== artifact.id)]);
}

/** 浏览器恢复按稳定 ID 合并：同 ID 完全相同则幂等跳过，冲突时保留本地内容。 */
export async function restoreBrowserArtifact(artifact: Artifact): Promise<boolean> {
  const artifacts = browserArtifacts();
  const matches = artifacts.filter((item) => item.id === artifact.id);
  if (matches.length > 1) throw new Error("本地存在多个同标识产物，未覆盖");
  const existing = matches[0];
  if (existing) {
    if (canonicalJson(existing) !== canonicalJson(artifact)) throw new Error("本地同标识产物内容不同，未覆盖");
    return false;
  }
  writeBrowserArtifacts([artifact, ...artifacts]);
  return true;
}

/** 删除产物：保持浏览器旧版的硬删除语义。 */
export async function deleteArtifact(id: string, dir: string): Promise<void> {
  if (inShell()) {
    await dbDeleteArtifact(id, dir);
    return;
  }
  writeBrowserArtifacts(browserArtifacts().filter((item) => item.id !== id));
}

// Key ordering must not make identical JSON look like a conflict.
function canonicalJson(value: unknown): string {
  return JSON.stringify(value, (_key, item: unknown) => {
    if (!item || typeof item !== "object" || Array.isArray(item)) return item;
    return Object.fromEntries(Object.entries(item).sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0));
  });
}

/** Browser restore keeps existing records unless they match the backup exactly. */
export async function restoreBrowserMaterial(material: RawMaterial): Promise<boolean> {
  const data = browserData();
  const matches = data.materials.filter((item) => item.id === material.id);
  if (matches.length > 1) throw new Error("本地存在多个同标识素材，未覆盖");
  const existing = matches[0];
  if (existing) {
    if (canonicalJson(existing) !== canonicalJson(material)) throw new Error("本地同标识素材内容不同，未覆盖");
    return false;
  }
  browserWrite({ ...data, materials: [material, ...data.materials] });
  return true;
}

export async function restoreBrowserCard(card: KnowledgeCard): Promise<boolean> {
  const data = browserData();
  const matches = data.cards.filter((item) => item.id === card.id);
  if (matches.length > 1) throw new Error("本地存在多个同标识卡片，未覆盖");
  const existing = matches[0];
  if (existing) {
    if (canonicalJson(cardFromJson(existing)) !== canonicalJson(card)) throw new Error("本地同标识卡片内容或学习进度不同，未覆盖");
    return false;
  }
  browserWrite({ ...data, cards: [card, ...data.cards] });
  return true;
}

export async function storeCardList(cards: KnowledgeCard[], dir: string): Promise<void> {
  if (inShell()) { await invoke("db_replace_cards", { dir, cards }); return; }
  browserWrite({ ...browserData(), cards });
}

export async function storePreferences(file: SettingsFile, key: string, dir: string): Promise<void> {
  if (inShell()) { await saveSettings(dir, encodeSettings(file)); await writeApiKey(dir, key); return; }
  browserWrite({ ...browserData(), settings: encodeSettings(file) });
  sessionStorage.setItem("knowflick.workspace.key", key);
}

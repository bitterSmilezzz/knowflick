import type { KnowledgeCard } from "../../domain/card";
import { askModel } from "../../domain/aiChat";
import { digest } from "../../domain/clipEngine";
import { emailBodyForAi } from "../../domain/mail";
import {
  formatBilibiliPayload,
  formatGitHubPayload,
  identifyPlatform,
  parseBilibiliBvid,
  parseGitHubRepo,
} from "../../domain/sniffer";
import type { AiSettings } from "../../domain/settings";
import type { RawMaterial } from "./backupRestore";
import { materialToCard, type Entry } from "./model";
import type { WorkspacePage } from "./workspaceRoutes";
import { userError } from "./userError";

export interface SaveEntryPorts {
  updateMaterial: (material: RawMaterial) => Promise<void>;
  updateCard: (card: KnowledgeCard) => Promise<void>;
  setNotice: (message: string) => void;
}

export interface ConvertMaterialPorts {
  cards: KnowledgeCard[];
  updateCard: (card: KnowledgeCard) => Promise<void>;
  updateMaterial: (material: RawMaterial) => Promise<void>;
  navigate: (page: WorkspacePage) => void;
  setSelectedId: (id: string) => void;
  setSource: (source: "material" | "card" | "all") => void;
  setNotice: (message: string) => void;
}

export interface AiTransformPorts {
  settings: AiSettings;
  apiKey: string;
  setPreview: (cards: KnowledgeCard[]) => void;
  setPreviewSelectedIds: (ids: Set<string>) => void;
  setPreviewSource: (material: RawMaterial) => void;
}

export interface FetchEntryPagePorts {
  inShell: () => boolean;
  sniffEnabled: boolean;
  fetchClip: (url: string) => Promise<{ text: string; finalUrl: string }>;
  updateMaterial: (material: RawMaterial) => Promise<void>;
  saveSnapshot: (materialId: string, rawHtml: string, extractedText: string) => Promise<unknown>;
  setNotice: (message: string) => void;
}

/** 保存正在编辑的素材或知识卡。 */
export async function saveEntryAction(
  entry: Entry,
  title: string,
  text: string,
  category: string,
  entryTags: string[],
  ports: SaveEntryPorts,
): Promise<void> {
  if (!title.trim() || !text.trim()) throw new Error("标题和正文不能为空");
  if (entry.kind === "material") {
    await ports.updateMaterial({
      ...(entry.original as RawMaterial),
      title: title.trim(),
      rawText: text,
      updatedAt: Date.now(),
    });
  } else {
    await ports.updateCard({
      ...(entry.original as KnowledgeCard),
      headline: title.trim(),
      details: text,
      summary: text.slice(0, 160),
      category,
      tags: entryTags,
      editedAt: Date.now(),
    });
  }
  ports.setNotice("修改已保存");
}

/** 将素材直接转化为知识卡（已有同源卡片时直接跳转）。 */
export async function convertMaterialToCardAction(
  entry: Entry,
  ports: ConvertMaterialPorts,
): Promise<void> {
  const m = entry.original as RawMaterial;
  let card = ports.cards.find((c) => c.materialId === m.id);
  if (!card) {
    card = materialToCard(m);
    await ports.updateCard(card);
  }
  await ports.updateMaterial({ ...m, inboxStatus: "processed", updatedAt: Date.now() });
  ports.navigate("library");
  ports.setSelectedId(card.id);
  ports.setSource("card");
  ports.setNotice("已保存为知识卡，原始素材仍可回溯");
}

/** 按实际等待秒数生成诚实的阶段提示文案（不伪造百分比进度）。 */
export function aiExtractProgressText(elapsedSec: number): string {
  const sec = Math.max(0, Math.floor(elapsedSec));
  if (sec < 5) return "正在发送正文到模型并等待生成…";
  if (sec < 15) return `模型正在整理知识点与卡片结构 · 已等待 ${sec} 秒`;
  return `正在生成完整卡片内容（通常 15–40 秒）· 已等待 ${sec} 秒`;
}

/**
 * 判断手写笔记是否仍只有占位文本（没有用户补充或转录的正文），
 * 避免直接发给大模型浪费调用、产出「无知识可提炼」空卡。
 */
export function isUntranscribedInk(material: Pick<RawMaterial, "sourceType" | "rawText" | "title">): boolean {
  if (material.sourceType !== "ink") return false;
  let body = material.rawText.trim();
  const title = material.title.trim();
  if (title && body.startsWith(title)) {
    body = body.slice(title.length).trim();
  }
  const stripped = body
    .replace(/（手写笔记[^）]*）/g, "")
    .replace(/\b\d+\s*笔手写笔记\b/g, "")
    .replace(/^\d+\s*笔手写笔记$/g, "")
    .replace(/手写笔记\s*[·・]?\s*\d{1,2}月\d{1,2}日(?:（\d+\s*笔）)?/g, "")
    .replace(/[\s。，、；：（）()·・-]+/g, "")
    .trim();
  return stripped.length === 0;
}

/** 调用模型把素材提炼为待检查的原子知识卡候选集。 */
export async function aiTransformEntryAction(
  entry: Entry,
  ports: AiTransformPorts,
): Promise<void> {
  const m = entry.original as RawMaterial;
  if (isUntranscribedInk(m)) {
    throw new Error("这篇手写笔记只有笔迹，还没有文字内容。请先点右下角「编辑」补充文字或要点后再提炼，以免产生空卡片。");
  }
  const result = await askModel(m.sourceType === "email" ? emailBodyForAi(m) : m.rawText, ports.settings, ports.apiKey);
  if (!result.length) throw new Error("没有生成有效卡片，素材未改动，请稍后重试");
  const mapped = result.map((c) => ({
    ...c,
    materialId: m.id,
    links: m.sourceUrl
      ? [{ title: "原始素材", url: m.sourceUrl }, ...c.links]
      : c.links,
  }));
  ports.setPreview(mapped);
  ports.setPreviewSelectedIds(new Set(mapped.map((c) => c.id)));
  ports.setPreviewSource(m);
}

/** 抓取网页/平台正文并保存快照；GitHub/B站优先走结构化嗅探并允许回落通用抓取。 */
export async function fetchEntryPageAction(
  entry: Entry,
  ports: FetchEntryPagePorts,
): Promise<void> {
  if (!ports.inShell()) {
    throw new Error("浏览器无法跨站抓取。请在桌面客户端抓取，或将正文粘贴到编辑器保存（桌面客户端下载见设置页）");
  }
  // 模块开关（T09）：嗅探器关闭时不发起抓取——执行层拒绝，不是只隐藏按钮
  if (!ports.sniffEnabled) {
    throw new Error("链接嗅探模块已关闭（设置 → 模块管理）。请在设置中重新启用「多平台智能链接嗅探器」，或直接粘贴正文保存。");
  }
  const platform = identifyPlatform(entry.url);
  if (platform === "github") {
    const repo = parseGitHubRepo(entry.url);
    if (repo) {
      try {
        const apiRes = await ports.fetchClip(`https://api.github.com/repos/${repo.owner}/${repo.repo}`);
        const apiJson = JSON.parse(apiRes.text);
        let readme = "";
        try {
          const readmeRes = await ports.fetchClip(`https://raw.githubusercontent.com/${repo.owner}/${repo.repo}/HEAD/README.md`);
          readme = readmeRes.text;
        } catch {
          try {
            const readmeRes = await ports.fetchClip(`https://raw.githubusercontent.com/${repo.owner}/${repo.repo}/master/README.md`);
            readme = readmeRes.text;
          } catch { /* empty */ }
        }
        const sniffed = formatGitHubPayload(entry.url, apiJson, readme);
        await ports.updateMaterial({
          ...(entry.original as RawMaterial),
          title: sniffed.title,
          rawText: sniffed.content,
          updatedAt: Date.now(),
        });
        ports.setNotice("GitHub 仓库信息与 README 已嗅探解析，可转化为知识卡");
        return;
      } catch {
        // fallback to general html clip below
      }
    }
  } else if (platform === "bilibili") {
    const bvid = parseBilibiliBvid(entry.url);
    if (bvid) {
      try {
        const apiRes = await ports.fetchClip(`https://api.bilibili.com/x/web-interface/view?bvid=${bvid}`);
        const apiJson = JSON.parse(apiRes.text);
        if (apiJson.data) {
          const sniffed = formatBilibiliPayload(entry.url, apiJson.data);
          await ports.updateMaterial({
            ...(entry.original as RawMaterial),
            title: sniffed.title,
            rawText: sniffed.content,
            updatedAt: Date.now(),
          });
          ports.setNotice("B站视频信息已成功解析并提取简介，可转化为知识卡");
          return;
        }
      } catch {
        // fallback
      }
    }
  }

  const response = await ports.fetchClip(entry.url);
  const page = digest(response.text, response.finalUrl);
  if (!page) throw new Error("未抽取到正文，素材已保留。可以点击编辑粘贴正文");
  await ports.updateMaterial({ ...(entry.original as RawMaterial), rawText: page.aiNote, updatedAt: Date.now() });
  // P1-2：只有这一刻手里才有网页原文。抓取成功即存快照——原页以后改版或 404，
  // 仍能读回当时的正文。存不成不阻塞抓取结果本身，但要如实说明。
  let snapshotNote = "";
  try {
    await ports.saveSnapshot(entry.id, response.text, page.aiNote);
    snapshotNote = "；已保存网页快照";
  } catch (snapshotError) {
    snapshotNote = `；快照未能保存：${userError(snapshotError)}`;
  }
  ports.setNotice(`网页正文已抓取并保存${snapshotNote}，可编辑后再提炼`);
}

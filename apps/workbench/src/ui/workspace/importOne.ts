/**
 * 单个文件的导入主体（批 2-C2 第三十一步）。
 *
 * 为什么还要抽这一层：四条分支的**判定层**早已各自搬走（`planJsonBackup` /
 * `imagePayload` / `emailPayload` / `docImportPolicy`），但**真正读写库的那 100 多行**
 * 一直留在 `Workspace.tsx` 的 `importOneFile` 里，没有任何直接测试。
 * 那正是最贵的一段：它一旦改错不会抛错，只会**静默少导或重复导入**，
 * 而门禁只能靠 tsc 与一套不覆盖导入的浏览器冒烟发现。
 *
 * 抽法：所有 IO 与环境判定都走注入的端口（`updateMaterial` / `saveMedia` / `enqueueOCR` …），
 * 纯函数（判定、文案、解析）直接 import。这样本模块可在 node 环境用真实 `File` 驱动。
 *
 * 本文件钉住的是**四条分支各自不同的登记时机**——这是全链路最容易「顺手统一」而改坏的地方：
 *  · 图片、邮件：**写库前**登记（同批里同一张图/同一封邮件只处理一次）；
 *  · 保留原件的文档：写库前检查、`importDocument` **成功后**才登记；
 *  · 文档内容哈希：`updateMaterial` **成功后**才登记，且**空哈希一律不跳过**；
 *  · 文档分支**先读字节、再判模块开关**（反过来的话「模块关闭 + 文件读不出来」的错误
 *    会从「读文件失败」变成「模块已关闭」，那是错误优先级的改变）。
 *  · OCR 自动入队失败**不能**让导入失败（回执不等识别结果）。
 */
import type { KnowledgeCard } from "../../domain/card";
import type { RawMaterial } from "../../domain/dto";
import { cardFromJson } from "../../domain/card";
import { imageMimeOf } from "../../domain/mediaMime";
import { findNearDuplicates, nearDupeMessages } from "../../domain/nearDuplicate";
import { autoEnqueueFailure, shouldAutoEnqueueOCR } from "../../domain/ocrQueue";
import { parseDocumentFile } from "../../domain/documentParser";
import { sha256Hex } from "../../domain/sha256";
import { parseEml } from "./emlParser";
import { buildEmailMaterial } from "./emailPayload";
import { buildImageMaterial, loadImageMedia } from "./imagePayload";
import {
  assertImportable,
  documentFallback,
  emlDedupeKey,
  imageDedupeKey,
  isAlreadySeen,
  isEmlFile,
  isImageFile,
  isJsonFile,
  planJsonBackup,
  rememberSeen,
  retainedFileKey,
  writeThenRemember,
} from "./importPolicy";
import { assertDocExtractorEnabled, planDocImport } from "./docImportPolicy";
import { applyJsonBackup } from "./jsonImport";
import { makeMaterial } from "./model";

/** 一篇文章/一张图的解析结果（与 documentParser 的返回对齐）。 */
export interface ParsedDocument {
  title: string;
  markdown: string;
  indexSegments?: unknown[];
}

export interface ImportOnePorts {
  /** 平台事实（桌面壳 true / 浏览器 false）。**每次调用取**，不要缓存成布尔值。 */
  inShell: () => boolean;
  /** 库目录（saveMedia / importDocument 要用）。 */
  dir: string;
  /** OCR 开关；关闭时**什么也不做**（不是只把按钮藏起来）。 */
  ocrEnabled: boolean;
  /**
   * 「文档提取」插件是否启用（Workspace 里由 `pluginEnabledIn(file.raw, "official-doc-extractor")` 派生）。
   * **它与 OCR 开关是两件事**——混用会让关掉 OCR 的人突然导不进 PDF。
   */
  docExtractorEnabled: boolean;
  /** 当前库里的素材（近似重复候选要拿它比对）。 */
  materials: readonly RawMaterial[];
  /** 落 `media/` 文件（桌面端）；浏览器端不得调用。 */
  saveMedia: (kind: "image", mime: string, bytes: Uint8Array, dir: string) => Promise<string>;
  updateMaterial: (material: RawMaterial) => Promise<void>;
  updateCard: (card: KnowledgeCard) => Promise<void>;
  /** 保留原件：把原件与本体重写进库，返回落库后的素材行。 */
  importDocument: (
    name: string,
    title: string,
    markdown: string,
    bytes: Uint8Array,
    indexSegments: unknown[],
  ) => Promise<RawMaterial>;
  /** 导入后把新素材塞进列表（保留原件时才用，与原实现的乐观更新一致）。 */
  setMaterials: (updater: (old: RawMaterial[]) => RawMaterial[]) => void;
  /** 自动 OCR 入队。 */
  enqueueOCR: (kind: "material", id: string, mediaPath: string, priority: number) => Promise<unknown>;
  /** OCR 入队失败时的日志（真实实现走 console.warn）。进导入结果的是成功回执。 */
  reportAutoEnqueueFailure: (message: string) => void;
}

/** 一次导入里跨文件共享的累计状态（与 Workspace 的 outcome 是同一份）。 */
export interface ImportOneState {
  ok: string[];
  skipped: string[];
  seen: Set<string>;
  nearDupeHints: string[];
}

/**
 * 处理单个文件。**成功时只往 state 里追加**，失败直接抛出给调用方
 * （`runImportBatch` 会兜住、记一条、继续下一个）。
 */
export async function importOneFile(f: File, state: ImportOneState, ports: ImportOnePorts): Promise<void> {
  const inShell = ports.inShell();
  // 大小上限与格式判定收在 importPolicy（有断言）；顺序仍是「大小在前」。
  assertImportable(f.name, f.size, { inShell });

  if (isImageFile(f.name)) {
    // f.type 不是总有的：浏览器对某些扩展名给不出 MIME（HEIC 尤其常见），
    // 给空时一律当成 PNG 会把 JPEG / HEIC 存成 .png 文件——内容与扩展名不符，
    // 有些查看器直接打不开。所以先按扩展名推断，再退回 f.type。
    const mime = imageMimeOf(f.name, f.type);
    const bytes = new Uint8Array(await f.arrayBuffer());
    // 存储方式（桌面端落文件 / 浏览器端内嵌）由 loadImageMedia 决定，
    // 它有断言钉住「桌面端必须调 saveMedia、浏览器端不得调」。
    const { mediaPath, payload } = await loadImageMedia({
      fileName: f.name, mime, bytes, inShell, dir: ports.dir, saveMedia: ports.saveMedia,
    });
    const m = buildImageMaterial(payload, makeMaterial, f.name);
    // 图片按「同名 + 同大小」判重：只比文本指纹会把不同的截图当成同一张。
    const imageKey = imageDedupeKey(f.name, bytes.byteLength);
    // 图片按原实现：**写库前**登记（同批里同一张图只处理一次）。
    if (isAlreadySeen(state.seen, imageKey, f.name, state.skipped)) return;
    rememberSeen(state.seen, imageKey);
    await ports.updateMaterial(m);
    state.ok.push(f.name);
    // 入口 1（自动）：入库成功即入队，回执**不等**识别结果。
    // 关上开关时什么也不做——开关要改变执行，不是只把界面按钮藏起来。
    if (shouldAutoEnqueueOCR({ inShell, mediaPath, ocrEnabled: ports.ocrEnabled })) {
      void ports
        .enqueueOCR("material", m.id, mediaPath as string, 1)
        .catch((err) => ports.reportAutoEnqueueFailure(autoEnqueueFailure(f.name, String(err))));
    }
    return;
  }

  if (isEmlFile(f.name)) {
    // 邮件文件：导回知识库是「数据完全归你所有」的自然一环。
    // 产出 sourceType="email" 的素材，才能进邮箱视图、参与来源洞察。
    const raw = new TextDecoder("utf-8").decode(new Uint8Array(await f.arrayBuffer()));
    // 先解析一次：去重键要用 messageId 与正文长度。
    const mail = parseEml(raw);
    // 素材构建与「空正文必须抛错」都在 emailPayload（有断言）。
    const m = buildEmailMaterial(mail, f.name);
    const key = emlDedupeKey(mail.messageId, f.name, mail.text.length);
    // 邮件同样**写库前**登记。
    if (isAlreadySeen(state.seen, key, f.name, state.skipped)) return;
    rememberSeen(state.seen, key);
    await ports.updateMaterial(m);
    state.ok.push(f.name);
    return;
  }

  // 不支持的格式已在 assertImportable 里拦下，这里只剩 JSON 与文档两支。
  if (isJsonFile(f.name)) {
    const text = await f.text();
    const data = JSON.parse(text) as unknown;
    // 分派（planJsonBackup）与执行（applyJsonBackup）都已抽成可测单元。
    // 端口类型用真实类型（parseCard → KnowledgeCard、updateCard 收 KnowledgeCard），所以不需要 as。
    await applyJsonBackup(planJsonBackup(data), state.ok, {
      updateMaterial: ports.updateMaterial,
      updateCard: ports.updateCard,
      parseCard: (raw) => cardFromJson(raw),
    });
    return;
  }

  // **顺序与原实现一致**：先读字节，再判模块开关（否则「模块关闭 + 文件读不出来」
  // 的错误会从「读文件失败」变成「模块已关闭」，那是错误优先级的改变）。
  const buffer = await f.arrayBuffer();
  assertDocExtractorEnabled(ports.docExtractorEnabled);
  const retainOriginal = planDocImport({ name: f.name, inShell }).kind === "retained";
  const bytes = new Uint8Array(buffer);
  const fileKey = retainOriginal ? retainedFileKey(f.name, sha256Hex(bytes)) : null;
  // 保留原件的文档：检查在写库前，**登记在 importDocument 成功之后**（原实现如此）。
  // 提前登记的话，写入抛错会让键留在 seen 里，同批后续同内容文件被误判「已跳过」。
  if (isAlreadySeen(state.seen, fileKey, f.name, state.skipped)) return;
  const doc = await parseDocumentFile(f.name, buffer).catch((error: unknown) => {
    if (!retainOriginal) throw error;
    // 解析失败但仍保留原件时，不假装有位置：分段留空，索引照常写素材行。
    return documentFallback(f.name) as ParsedDocument;
  });
  let m: RawMaterial;
  if (fileKey) {
    // 「写成功才登记」由 writeThenRemember 承载（有断言）；顺序不能反过来。
    m = await writeThenRemember(state.seen, fileKey, () =>
      ports.importDocument(f.name, doc.title, doc.markdown, bytes, doc.indexSegments ?? []),
    );
    ports.setMaterials((old) => [m, ...old.filter((x) => x.id !== m.id)]);
  } else {
    m = { ...makeMaterial({ title: doc.title, text: doc.markdown, url: "" }), sourceType: "document" };
    // contentHash 为空时**不得跳过**（isAlreadySeen 对空键一律返回 false）。
    if (isAlreadySeen(state.seen, m.contentHash ?? null, f.name, state.skipped)) return;
    // 登记只在写入成功后发生（抛错时键不能留在 seen 里，否则同批后续同内容文件会被误判已跳过）。
    await writeThenRemember(state.seen, m.contentHash ?? null, () => ports.updateMaterial(m));
  }
  state.ok.push(m.title);
  // C04 近似重复候选：只提示、不自动删——两个相似观点可能时间/立场/项目不同。
  const dupes = findNearDuplicates(
    m.rawText,
    ports.materials.filter((x) => x.id !== m.id).map((x) => ({ id: x.id, title: x.title, body: x.rawText })),
  );
  // 只提示、不自动删；限 3 条的口径在 nearDupeMessages 里（有断言）。
  state.nearDupeHints.push(...nearDupeMessages(m.title, dupes));
}

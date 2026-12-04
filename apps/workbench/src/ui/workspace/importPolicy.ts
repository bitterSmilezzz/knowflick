/**
 * 导入链路的**纯判定**（批 2-C2 第十九步）。
 *
 * 只抽「读文件名与字节数就能定」的部分，**不碰任何 IO**：
 * 这些判定原先散在 Workspace 的 importOneFile 里，夹在 arrayBuffer / saveMedia 之间，
 * 想测就只能连 File API 一起 mock，于是长期没有断言。
 *
 * 抽出的都是产品口径，改错不会报错、只会静默改变导入结果：
 *  · 大小上限（整包 32 MB / 图片 16 MB / 浏览器体验图片 1 MB）；
 *  · 支持哪些扩展名，以及「不支持时怎么告诉用户」；
 *  · 去重键的形状（图片按「名字 + 字节数」，邮件按「messageId + 正文长度」）——
 *    只比文本指纹会把不同的截图当成同一张；
 *  · 哪些文档要**保留原件**（只有桌面端 + PDF/DOCX/PPTX）；
 *  · 解析失败但保留原件时的兜底（不假装有位置）。
 */
import { documentFileKey } from "../../domain/contentHash";

const IMAGE_RE = /\.(png|jpe?g|webp|gif|heic)$/i;
const EML_RE = /\.eml$/i;
const SUPPORTED_RE = /\.(md|markdown|txt|json|docx|pptx|pdf|eml)$/i;
const RETAIN_RE = /\.(pdf|docx|pptx)$/i;

const MB = 1024 * 1024;

/** 一张图最多多大（后端 media 上限）。 */
export const IMAGE_LIMIT_BYTES = 16 * MB;
/** 单个文件的总上限。 */
export const FILE_LIMIT_BYTES = 32 * MB;
/** 浏览器体验里图片的上限：整库只有一个 localStorage key（约 6 MB）。 */
export const BROWSER_IMAGE_LIMIT_BYTES = 1 * MB;

/**
 * 导入前的可导入性校验：不合规就抛出**给用户看的中文原因**。
 *
 * 顺序不可换——大小检查在前：一个 40 MB 的 .xyz 文件应当说「超过 32 MB」，
 * 而不是先说格式不支持（用户改了格式还是传不上去）。
 */
export function assertImportable(name: string, size: number, opts: { inShell: boolean }): void {
  if (size > FILE_LIMIT_BYTES) throw new Error("超过 32 MB");
  if (IMAGE_RE.test(name)) {
    // 后端 media 的图片上限是 16 MB，先在这里用中文说清楚，
    // 免得用户等到写入阶段才收到一句英文报错。
    if (size > IMAGE_LIMIT_BYTES) throw new Error("图片超过 16 MB 上限");
    // 浏览器体验把图片内嵌成 data URL，而整库只有一个 localStorage key（约 6 MB）。
    // 一张大图会把配额吃满，之后连编辑都存不进去；这里按预算先拦。
    if (!opts.inShell && size > BROWSER_IMAGE_LIMIT_BYTES) {
      throw new Error("浏览器体验只存得住 1 MB 以内的图片；请改用桌面客户端，那边存原图");
    }
    return;
  }
  // EML 由自己的分支处理，不走「支持的文档格式」这条判定。
  if (EML_RE.test(name)) return;
  if (!SUPPORTED_RE.test(name)) {
    throw new Error("暂不支持这种格式（支持 Markdown、TXT、JSON、Word、PPT、PDF、EML、图片）");
  }
}

/** 这张图在「已导入」集合里的键：只比文本指纹会把不同截图当成同一张。 */
export function imageDedupeKey(name: string, byteLength: number): string {
  return `image:${name}:${byteLength}`;
}

/** 这封邮件在「已导入」集合里的键：messageId 缺失时退回文件名。 */
export function emlDedupeKey(messageId: string, name: string, textLength: number): string {
  return `eml:${messageId || name}:${textLength}`;
}

/** 是否保留原件：只有桌面端 + PDF/DOCX/PPTX（浏览器没有可写的库目录）。 */
export function shouldRetainOriginal(name: string, inShell: boolean): boolean {
  return inShell && RETAIN_RE.test(name);
}

/** 保留原件时的「同一份文件」键（文件名 + 内容哈希）。 */
export function retainedFileKey(name: string, sha256: string): string {
  return documentFileKey(name, sha256);
}

/**
 * 解析失败但保留原件时的兜底：标题退回文件名、正文留空。
 *
 * **不能假装有位置**（`indexSegments: undefined`）：编造分段会让检索命中一个不存在的位置。
 */
export function documentFallback(name: string): { title: string; markdown: string; indexSegments: undefined } {
  return { title: name.replace(/\.[^/.]+$/, ""), markdown: "", indexSegments: undefined };
}

/** 判断文件名是否走图片分支（导入主体也要用同一套判定，避免两处漂移）。 */
export function isImageFile(name: string): boolean {
  return IMAGE_RE.test(name);
}

/** 判断文件名是否走邮件分支。 */
export function isEmlFile(name: string): boolean {
  return EML_RE.test(name);
}

/** 判断文件名是否走 JSON 备份分支。 */
export function isJsonFile(name: string): boolean {
  return /\.json$/i.test(name);
}

/**
 * 「是不是已经在库里」——只做检查，**不登记**。
 *
 * 为什么把检查与登记分开（第二十步的返工）：原实现在两条路径上登记时机不同——
 * 图片/邮件在写库**之前**登记；保留原件的文档在 `importDocument` **之后**、
 * 文档内容哈希在 `updateMaterial` **之后**。若合成一步、一律提前登记，
 * 一旦写入抛错，键已经留在 `seen` 里：同一批里后续同内容文件会被判「与库里内容相同已跳过」，
 * 而它其实从未入库——原实现会再试一次。那是静默少导，比不跳过更糟。
 *
 * 返回 true 表示**这是重复项，调用方应当立即 return**（并已记入 skipped）。
 * `key` 为空（例如没有 contentHash 的素材）时**一律不跳过**——
 * 把空键当成「已存在」会让所有无指纹的内容互相判重，那是最坏的假跳过。
 */
export function isAlreadySeen(seen: Set<string>, key: string | null, name: string, skipped: string[]): boolean {
  if (!key) return false;
  if (seen.has(key)) {
    skipped.push(name);
    return true;
  }
  return false;
}

/** 登记一个键（**只在写入成功之后调用**，见 isAlreadySeen 的说明）。 */
export function rememberSeen(seen: Set<string>, key: string | null): void {
  if (key) seen.add(key);
}

/**
 * 「先写库、写成功才登记」（第二十步的时机契约，抽成可测单元）。
 *
 * 为什么必须由这个 helper 承载顺序：真实风险不在 `rememberSeen` 内部，而在**调用顺序**。
 * 若把登记挪到写入之前，`isAlreadySeen` + `rememberSeen` 的任何单元用例都照样绿，
 * 只有「写入失败」这条路径能暴露问题——而那条路径只有在这里才走得通。
 *
 * 语义：
 *  · 写入抛错 → **不登记**，错误继续抛给调用方（原来的行为是让上层收集、同批可重试）；
 *  · 写入成功 → 才登记，之后同批同键才算「已存在」。
 */
export async function writeThenRemember<T>(
  seen: Set<string>,
  key: string | null,
  write: () => Promise<T>,
): Promise<T> {
  const written = await write();
  rememberSeen(seen, key);
  return written;
}

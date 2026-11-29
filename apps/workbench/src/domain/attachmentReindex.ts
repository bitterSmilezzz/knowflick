/**
 * 文档索引重建的编排规则（P1-3.4）。
 *
 * 为什么放在领域层：'失败不阻塞、取消后其余保持原状、逐份计数' 是规则，
 * 不是界面细节。埋在组件里就只能靠点界面验证，而这条路径在浏览器体验里根本不触发
 * （没有桌面壳就没有文档原件），等于没有回归。
 *
 * 解析与落库都由调用方注入：解析在 TypeScript（documentParser），落库在 Go。
 * 这里只决定顺序、失败隔离与取消语义。
 */

export interface ReindexTarget {
  materialId: string;
  title: string;
  relativePath: string;
}

export interface ReindexIo {
  /** 读出原件字节（桌面端走宿主读文件）。 */
  readBytes(relativePath: string): Promise<Uint8Array>;
  /** 按文件名解析出定位分段；空数组表示这份文档没有可信位置。 */
  parse(fileName: string, bytes: Uint8Array): Promise<{ segments: unknown[] }>;
  /** 按素材重写分段索引，返回写入段数。 */
  replace(materialId: string, segments: unknown[]): Promise<number>;
}

export interface ReindexResult {
  /** 成功重建的份数。 */
  finished: number;
  /** 逐份失败清单：一份失败不影响其余。 */
  failed: Array<{ title: string; reason: string }>;
  /** 是否因调用方取消而提前结束。 */
  cancelled: boolean;
}

/** 从库内相对路径取文件名；取不到时退回标题加扩展名提示。 */
export function documentNameOf(target: ReindexTarget): string {
  const name = target.relativePath.split("/").pop();
  return name && /\.[A-Za-z0-9]+$/.test(name) ? name : target.title;
}

export async function rebuildAttachmentIndex(
  targets: readonly ReindexTarget[],
  io: ReindexIo,
  options: { onProgress?: (done: number, total: number) => void; isCancelled?: () => boolean } = {},
): Promise<ReindexResult> {
  const failed: Array<{ title: string; reason: string }> = [];
  let finished = 0;
  for (const [position, target] of targets.entries()) {
    if (options.isCancelled?.()) {
      return { finished, failed, cancelled: true };
    }
    try {
      const bytes = await io.readBytes(target.relativePath);
      const parsed = await io.parse(documentNameOf(target), bytes);
      await io.replace(target.materialId, parsed.segments);
      finished++;
    } catch (error) {
      failed.push({ title: target.title, reason: error instanceof Error ? error.message : String(error) });
    }
    options.onProgress?.(position + 1, targets.length);
  }
  return { finished, failed, cancelled: false };
}

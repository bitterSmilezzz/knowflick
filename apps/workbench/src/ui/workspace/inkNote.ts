/**
 * 手写笔记落库（批 2-C2 第四步）。
 *
 * 抽它的理由：这段逻辑有两条**与界面无关、值得单测**的判定——
 *  1. 浏览器体验没有可写目录 → `savedInline: true` + `mediaPath: null`，
 *     笔迹只能留在本页存储，**不能假装已存到本机**；
 *  2. 桌面端存附件失败要给出**可操作的中文原因**（哪个环节、为什么），
 *     而不是把底层 err 原样抛给用户。
 *
 * 依赖注入（不直接 import store），保持纯逻辑可测。
 */
import { inkTitle, type InkDocument } from "../../domain/ink";
import { makeMaterial } from "./model";

type Material = ReturnType<typeof makeMaterial>;

export interface InkDeps {
  dir: string;
  inShell: () => boolean;
  saveMedia: (kind: string, mime: string, bytes: Uint8Array, dir: string) => Promise<string>;
  storeMaterial: (material: Material) => Promise<void>;
}

/** 笔迹作为附件保存时的 MIME 类型（固定 JSON，便于日后重放笔迹）。 */
export const INK_MEDIA_MIME = "application/json";

/**
 * 构造手写笔记的素材记录。
 *
 * 纯函数：给定笔迹与附件路径，产出**唯一**一条素材记录。
 * 用例可以直接比对形状，不必跑 React。
 */
export function inkMaterialFor(
  doc: InkDocument,
  opts: { mediaPath: string | null; bytes: Uint8Array; inShell: boolean; now?: Date },
): Material {
  // now 可注入：用例要的是稳定标题，不能随当天日期变。
  const title = inkTitle(doc, opts.now ?? new Date());
  return {
    ...makeMaterial({
      title,
      text: `${title}\n\n（手写笔记，${doc.strokes.length} 笔；笔迹以附件保存，可在阅读区重看。）`,
      url: "",
    }),
    sourceType: "ink",
    mediaPath: opts.mediaPath,
    mediaSizeBytes: opts.bytes.byteLength,
    // savedInline 明确区分「已落盘」与「只在页面里」——恢复备份时据此判断。
    metadataJson: JSON.stringify({ ink: doc, savedInline: !opts.inShell }),
  } as Material;
}

/** 附件写入失败时的可操作提示（不把底层错误原样抛给用户）。 */
export function inkSaveFailure(err: unknown): string {
  const detail = err instanceof Error ? err.message : String(err);
  return `笔迹没能存到本机：${detail}`;
}

/**
 * 保存手写笔记：桌面端把笔迹写成附件，浏览器体验只进内存素材。
 *
 * 返回建好的素材，由调用方负责 setState 与导航——
 * 这样这个函数不依赖任何界面状态，能被直接调用与断言。
 */
export async function saveInkMaterial(doc: InkDocument, deps: InkDeps, now: Date = new Date()): Promise<Material> {
  const bytes = new TextEncoder().encode(JSON.stringify(doc));
  let mediaPath: string | null = null;
  if (deps.inShell()) {
    try {
      mediaPath = await deps.saveMedia("ink", INK_MEDIA_MIME, bytes, deps.dir);
    } catch (err) {
      throw new Error(inkSaveFailure(err));
    }
  }
  const material = inkMaterialFor(doc, { mediaPath, bytes, inShell: deps.inShell(), now });
  await deps.storeMaterial(material);
  return material;
}

/** 保存成功后的回执文案（桌面端要说明笔迹在本机，浏览器体验要说明只在页面里）。 */
export function inkSavedNotice(strokes: number, inShell: boolean): string {
  return `手写笔记已存入收件箱：${strokes} 笔${inShell ? "，笔迹保存在本机" : "（浏览器体验仅保存在本页存储）"}`;
}

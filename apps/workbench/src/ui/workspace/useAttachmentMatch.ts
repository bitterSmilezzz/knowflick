/**
 * 附件命中派生（批 2-C2 第二步）。
 *
 * 三件事都是纯计算：
 *  1. OCR 开关关掉时，OCR 解析器产出的命中要从列表里滤掉（否则关掉功能还能搜到图内文字，
 *     用户会以为开关没生效）；
 *  2. 素材列表按 materialId 归并（正文命中 + 附件命中要一起高亮）；
 *  3. 笔记侧的命中单独一组（笔记列表与素材列表的命中不能混）。
 *
 * 抽出来的理由：这三条判定写在 3000 行文件里时只能靠注释自证，
 * 而第 1 条是**用户能直接感知的功能开关**，最值得有断言。
 */
import { useMemo } from "react";
import type { AttachmentHit } from "../../shell/store";
import { OCR_ATTACHMENT_PARSER } from "../../shell/store";

// 纯函数版本（可单测，不依赖 React）。
export function visibleAttachmentHits(
  hits: readonly AttachmentHit[],
  ocrEnabled: boolean,
): AttachmentHit[] {
  if (ocrEnabled) return hits.slice();
  return hits.filter((hit) => hit.parser !== OCR_ATTACHMENT_PARSER);
}

export function materialIdsFrom(
  indexed: ReadonlySet<string>,
  hits: readonly AttachmentHit[],
): Set<string> {
  return new Set([
    ...indexed,
    ...hits.filter((hit) => hit.ownerKind !== "note").map((hit) => hit.materialId),
  ]);
}

export function noteIdsFrom(hits: readonly AttachmentHit[]): Set<string> {
  return new Set(hits.filter((hit) => hit.ownerKind === "note").map((hit) => hit.materialId));
}

/** Hook 版本：把三个 useMemo 收敛到一处（依赖关系随之明确）。 */
export function useAttachmentMatch(
  indexedMaterialIds: ReadonlySet<string>,
  indexedAttachmentHits: AttachmentHit[],
  ocrEnabled: boolean,
) {
  const attachmentHits = useMemo(
    () => visibleAttachmentHits(indexedAttachmentHits, ocrEnabled),
    [ocrEnabled, indexedAttachmentHits],
  );
  const matchedMaterialIds = useMemo(
    () => materialIdsFrom(indexedMaterialIds, attachmentHits),
    [indexedMaterialIds, attachmentHits],
  );
  const matchedNoteIds = useMemo(() => noteIdsFrom(attachmentHits), [attachmentHits]);
  return { attachmentHits, matchedMaterialIds, matchedNoteIds };
}

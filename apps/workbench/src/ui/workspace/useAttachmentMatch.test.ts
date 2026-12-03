import { describe, expect, it } from "vitest";
import { OCR_ATTACHMENT_PARSER } from "../../shell/store";
import { materialIdsFrom, noteIdsFrom, visibleAttachmentHits } from "./useAttachmentMatch";

const hit = (over: Partial<Record<string, unknown>> = {}) => ({
  materialId: "m1",
  parser: "plain",
  ownerKind: "material",
  ...over,
}) as never;

describe("附件命中派生", () => {
  it("OCR 开关关闭时，OCR 解析器的命中必须被滤掉", () => {
    const hits = [hit({ materialId: "m1", parser: "plain" }), hit({ materialId: "m2", parser: OCR_ATTACHMENT_PARSER })];
    expect(visibleAttachmentHits(hits, false).map((h) => (h as { materialId: string }).materialId)).toEqual(["m1"]);
    expect(visibleAttachmentHits(hits, true)).toHaveLength(2);
  });

  it("素材命中 = 已索引素材 ∪ 非笔记侧的附件命中", () => {
    const hits = [hit({ materialId: "m2", ownerKind: "material" }), hit({ materialId: "n1", ownerKind: "note" })];
    const ids = materialIdsFrom(new Set(["m0"]), hits);
    expect([...ids].sort()).toEqual(["m0", "m2"]);
  });

  it("笔记命中只收笔记侧，不与素材混", () => {
    const hits = [hit({ materialId: "m2", ownerKind: "material" }), hit({ materialId: "n1", ownerKind: "note" })];
    expect([...noteIdsFrom(hits)]).toEqual(["n1"]);
  });
});

import { describe, expect, it, vi } from "vitest";
import type { KnowledgeCard } from "../../domain/card";
import type { RawMaterial } from "../../domain/dto";
import { importOneFile, type ImportOnePorts, type ImportOneState } from "./importOne";

// 这批用例补的是**导入主体真正读写库的那一段**（批 2-C2 第三十一步）。
//
// 此前四条分支的判定层都有用例，但 importOneFile 的 IO 主体没有——删掉任一调用，
// helper 的断言仍会全绿。所以在 node 里用真实的 File 驱动，断言落在**副作用**上：
// 写了几次库、按什么顺序登记去重键、失败时键有没有留在 seen 里。
//
// 最要紧的是四条分支**登记时机各不相同**（原实现如此，不是可以统一的口径）：
// 图片/邮件写库前登记；保留原件的文档在 importDocument 成功后；文档内容哈希在
// updateMaterial 成功后；空哈希一律不跳过。任何一处被「顺手统一」都会静默少导。

const material = (id: string, text: string, title = `素材 ${id}`): RawMaterial => ({
  id,
  sourceType: "web",
  title,
  rawText: text,
  contentHash: `hash-${id}`,
  metadataJson: "{}",
  inboxStatus: "inbox",
  createdAt: 1,
  updatedAt: 1,
});

// 卡片夹具不需要：JSON 分支的 parseCard 走真实 cardFromJson，断言落在 updateCard 的实参上。

function makeState(): ImportOneState {
  return { ok: [], skipped: [], seen: new Set<string>(), nearDupeHints: [] };
}

function makePorts(overrides: Partial<ImportOnePorts> = {}): ImportOnePorts & {
  calls: { updateMaterial: RawMaterial[]; updateCard: KnowledgeCard[]; saved: unknown[]; enqueued: string[]; logged: string[] };
} {
  const calls = { updateMaterial: [] as RawMaterial[], updateCard: [] as KnowledgeCard[], saved: [] as unknown[], enqueued: [] as string[], logged: [] as string[] };
  const ports: ImportOnePorts = {
    inShell: () => true,
    dir: "/tmp/kf",
    ocrEnabled: true,
    docExtractorEnabled: true,
    materials: [],
    saveMedia: async (_kind, _mime, _bytes, _dir) => { calls.saved.push("img"); return "media/x.png"; },
    updateMaterial: async (m) => { calls.updateMaterial.push(m); },
    updateCard: async (c) => { calls.updateCard.push(c); },
    importDocument: async (_name, title, markdown) => {
      const m = material("doc-1", markdown, title);
      calls.updateMaterial.push(m);
      return m;
    },
    setMaterials: () => {},
    enqueueOCR: async (_kind, id) => { calls.enqueued.push(id); },
    reportAutoEnqueueFailure: (msg) => { calls.logged.push(msg); },
    ...overrides,
  };
  return Object.assign(ports, { calls });
}

const imageFile = (name = "shot.png", bytes = new Uint8Array([1, 2, 3]), type = "image/png") =>
  new File([bytes], name, { type });

const emlFile = (subject = "周报", body = "本周整理了三份材料") =>
  new File(
    [`From: a@example.com\r\nTo: b@example.com\r\nSubject: ${subject}\r\nDate: Fri, 4 Dec 2026 10:00:00 +0800\r\nMessage-ID: <m1@example.com>\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n${body}\r\n`],
    "mail.eml",
    { type: "message/rfc822" },
  );

describe("图片分支：写库前登记，桌面端落文件", () => {
  it("桌面端先 saveMedia 再写一行素材，并把文件名记进 ok", async () => {
    const ports = makePorts();
    const state = makeState();
    await importOneFile(imageFile(), state, ports);

    expect(ports.calls.saved).toHaveLength(1);          // 桌面端**必须**调 saveMedia
    expect(ports.calls.updateMaterial).toHaveLength(1); // 只写一行，不重复
    expect(ports.calls.updateMaterial[0].sourceType).toBe("image");
    expect(ports.calls.updateMaterial[0].mediaPath).toBe("media/x.png");
    expect(state.ok).toEqual(["shot.png"]);
    // 写库前登记：写完这一批，键已经在 seen 里，同批再来一次会被跳过。
    expect([...state.seen]).toEqual(["image:shot.png:3"]);
  });

  it("浏览器端不得调 saveMedia，并内嵌 dataUrl（否则用户重开看不到图）", async () => {
    const calls: unknown[] = [];
    const ports = makePorts({
      inShell: () => false,
      saveMedia: async () => { calls.push("saved"); return ""; },
    });
    await importOneFile(imageFile("tiny.png", new Uint8Array([7, 8])), makeState(), ports);
    expect(calls).toHaveLength(0);
    const row = ports.calls.updateMaterial[0];
    expect(row.mediaPath).toBeNull();
    expect(row.metadataJson).toContain("data:image/png;base64");
  });

  it("同一张图在一批里只处理一次（第二次进 skipped，不再写库）", async () => {
    const ports = makePorts();
    const state = makeState();
    const bytes = new Uint8Array([1, 2, 3]);
    await importOneFile(imageFile("same.png", bytes), state, ports);
    await importOneFile(imageFile("same.png", bytes), state, ports);

    expect(ports.calls.updateMaterial).toHaveLength(1);
    expect(state.skipped).toEqual(["same.png"]);
    expect(state.ok).toHaveLength(1);
  });

  it("写库抛错时键不出现在 seen 之外的后果要说清：图片是先登记后写的，失败会留下键", async () => {
    // 这不是缺陷，是**原实现的既有语义**：图片按「同名+同大小」判定，先登记是为了
    // 同批里同一张图只处理一次。用例钉住它，避免有人把图片改成「写后登记」而不自知。
    const ports = makePorts({ updateMaterial: async () => { throw new Error("磁盘满"); } });
    const state = makeState();
    await expect(importOneFile(imageFile("boom.png", new Uint8Array([9])), state, ports)).rejects.toThrow("磁盘满");
    expect([...state.seen]).toEqual(["image:boom.png:1"]);
    expect(state.ok).toEqual([]);
  });

  it("OCR 开关关掉时不得入队；开着时入队但**不等**识别结果", async () => {
    const off = makePorts({ ocrEnabled: false });
    await importOneFile(imageFile("a.png", new Uint8Array([1])), makeState(), off);
    expect(off.calls.enqueued).toHaveLength(0);

    const on = makePorts();
    await importOneFile(imageFile("b.png", new Uint8Array([1, 2])), makeState(), on);
    expect(on.calls.enqueued).toHaveLength(1);
  });

  it("OCR 入队失败只记日志，导入本身仍然成功（回执不等识别）", async () => {
    const ports = makePorts({
      enqueueOCR: async () => { throw new Error("识别服务不可用"); },
    });
    const state = makeState();
    await importOneFile(imageFile("c.png", new Uint8Array([1, 2, 3])), state, ports);
    expect(state.ok).toEqual(["c.png"]);
    // 失败只在事后落日志；这里等一个微任务让 catch 跑到。
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(ports.calls.logged[0]).toContain("c.png");
  });
});

describe("邮件分支：写库前登记，空正文拒绝", () => {
  it("解析出来的正文写进素材，sourceType 为 email", async () => {
    const ports = makePorts();
    const state = makeState();
    await importOneFile(emlFile(), state, ports);

    expect(ports.calls.updateMaterial).toHaveLength(1);
    expect(ports.calls.updateMaterial[0].sourceType).toBe("email");
    expect(ports.calls.updateMaterial[0].title).toBe("周报");
    expect(state.ok).toEqual(["mail.eml"]);
    expect([...state.seen][0]).toMatch(/^eml:/);
  });

  it("没有可读正文时抛错，**不静默收进一封空邮件**", async () => {
    const ports = makePorts();
    const state = makeState();
    await expect(importOneFile(emlFile("空邮件", ""), state, ports)).rejects.toThrow("没有可读正文");
    expect(ports.calls.updateMaterial).toHaveLength(0);
    expect(state.ok).toEqual([]);
  });

  it("同一封邮件在一批里只处理一次", async () => {
    const ports = makePorts();
    const state = makeState();
    await importOneFile(emlFile(), state, ports);
    await importOneFile(emlFile(), state, ports);
    expect(ports.calls.updateMaterial).toHaveLength(1);
    expect(state.skipped).toEqual(["mail.eml"]);
  });
});

describe("JSON 备份分支：素材与卡片各导一次", () => {
  it("工作区备份同时导素材与卡片，两类标题都进 ok", async () => {
    const ports = makePorts();
    const state = makeState();
    const backup = {
      format: "knowflick-workspace",
      materials: [material("m-1", "素材正文", "素材标题")],
      cards: [{ headline: "卡片标题", details: "卡片正文" }],
    };
    await importOneFile(new File([JSON.stringify(backup)], "backup.json", { type: "application/json" }), state, ports);

    expect(ports.calls.updateMaterial).toHaveLength(1);
    expect(ports.calls.updateCard).toHaveLength(1);
    expect(state.ok).toEqual(["素材标题", "卡片标题"]);
    // 顺序与原实现一致：先素材、再卡片。
    expect(ports.calls.updateMaterial[0].id).toBe("m-1");
  });

  it("只有素材的工作区备份**不抛**「须包含卡片数组」（素材已经进库）", async () => {
    const ports = makePorts();
    const state = makeState();
    const backup = { format: "knowflick-workspace", materials: [material("m-1", "素材正文", "素材标题")] };
    await expect(
      importOneFile(new File([JSON.stringify(backup)], "only-materials.json"), state, ports),
    ).resolves.toBeUndefined();
    expect(state.ok).toEqual(["素材标题"]);
  });

  it("既无素材也无卡片时给出中文原因", async () => {
    const ports = makePorts();
    await expect(importOneFile(new File(["{}"], "empty.json"), makeState(), ports)).rejects.toThrow("须包含卡片数组");
  });
});

describe("文档分支：先读字节再判开关，登记在写库成功之后", () => {
  const mdFile = (name = "notes.md", body = "# 标题\n\n正文内容") =>
    new File([body], name, { type: "text/markdown" });

  it("模块关闭时拒绝，并指路设置", async () => {
    const ports = makePorts({ docExtractorEnabled: false });
    await expect(importOneFile(mdFile(), makeState(), ports)).rejects.toThrow("模块");
    expect(ports.calls.updateMaterial).toHaveLength(0);
  });

  it("**先读字节、再判开关**：字节读不出来时报的是读文件失败，而不是「模块已关闭」", async () => {
    // 这条钉的是**错误优先级**。若把 assertDocExtractorEnabled 提到 arrayBuffer 之前，
    // 「模块关闭 + 文件读不出来」会让用户看到「模块已关闭」——他按提示去启用模块，
    // 回来仍然失败。构造一个 arrayBuffer 抛错的假 File 才能把两种情况分开。
    const unreadable = {
      name: "broken.md",
      size: 10,
      type: "text/markdown",
      arrayBuffer: async () => { throw new Error("读文件失败"); },
      text: async () => { throw new Error("读文件失败"); },
    } as unknown as File;
    const ports = makePorts({ docExtractorEnabled: false });
    await expect(importOneFile(unreadable, makeState(), ports)).rejects.toThrow("读文件失败");
  });

  it("模块开启时按内容哈希判重，且**写库成功后才登记**", async () => {
    const ports = makePorts();
    const state = makeState();
    await importOneFile(mdFile(), state, ports);
    expect(ports.calls.updateMaterial).toHaveLength(1);
    // 标题来自正文里的一级标题，**不是文件名**——解析器确实这么做的（实测）。
    expect(state.ok).toEqual(["标题"]);
    // 非保留原件：键是 contentHash，写入后才出现。
    expect([...state.seen]).toEqual([ports.calls.updateMaterial[0].contentHash]);
  });

  it("写库抛错时**键不得留在 seen 里**（否则同批后续同内容文件会被误判已跳过）", async () => {
    const ports = makePorts({ updateMaterial: async () => { throw new Error("写库失败"); } });
    const state = makeState();
    await expect(importOneFile(mdFile(), state, ports)).rejects.toThrow("写库失败");
    expect([...state.seen]).toEqual([]);
  });

  it("保留原件的文档走 importDocument，且分段为空时不编造位置", async () => {
    // 桌面端 + PDF → 保留原件：写库走 importDocument，并把分段（没有就是空数组）原样传下去。
    // 实测损坏的 PDF 会解析出**空正文**而不是抛错，所以这里断言的是「不编造位置」这条口径。
    let seenSegments: unknown[] | undefined;
    let seenMarkdown: string | undefined;
    const desktop = makePorts({
      importDocument: async (_name, title, markdown, _bytes, segments) => {
        seenSegments = segments;
        seenMarkdown = markdown;
        return material("doc-1", markdown, title);
      },
    });
    const state = makeState();
    await importOneFile(new File(["not a pdf"], "broken.pdf"), state, desktop);

    expect(seenSegments).toEqual([]);      // 空而不是编造出的页码
    // **实测行为**：无法解析的 PDF 不抛错，而是把原始字节当正文（这里就是 "not a pdf"）。
    // 记下来是因为它有真实后果：损坏文件的字节会进可检索正文，用户搜得到一串乱码而不是「解析失败」。
    // 这一条**不改生产行为**（那是另一件事，要有单独的验收与迁移计划），只钉住现状。
    expect(seenMarkdown).toBe("not a pdf");
    expect(state.ok).toEqual(["broken"]);  // 标题退回文件名（解析器给的就是它）
    // 保留原件路径登记的是文件键（文件名 + 内容哈希），且写成功之后才登记。
    // 键形状 = document:<文件名>:<内容哈希>（见 documentFileKey）。
    expect([...state.seen][0]).toMatch(/^document:broken\.pdf:/);
  });

  it("没有 contentHash 的文档**不得**被判重跳过（空键不是「已存在」）", async () => {
    // 若把「空键」当成已存在，所有无指纹的内容会互相判重——那是最坏的假跳过：
    // 文件明明没进库，用户却看到「与库里内容相同，已跳过」。
    const ports = makePorts({ materials: [] });
    const state = makeState();
    // 先放一个空键进 seen，模拟「已有无指纹内容」的情形。
    state.seen.add("");
    await importOneFile(new File(["# 无指纹\n\n正文"], "nohash.md"), state, ports);
    expect(ports.calls.updateMaterial).toHaveLength(1);
    expect(state.skipped).toEqual([]);
    expect(state.ok).toHaveLength(1);
  });

  it("近似重复只提示、不自动删，且提示带双方标题", async () => {
    const existing = material("old-1", "本周整理了三份材料并对比了两种方案", "旧素材");
    const ports = makePorts({ materials: [existing] });
    const state = makeState();
    const body = "# 近重复\n\n本周整理了三份材料并对比了两种方案。";
    await importOneFile(new File([body], "dupe.md"), state, ports);

    expect(ports.calls.updateMaterial).toHaveLength(1); // 没有因为相似而不导入
    expect(state.nearDupeHints.length).toBeGreaterThan(0);
    expect(state.nearDupeHints.join("\n")).toContain("旧素材");
    expect(state.nearDupeHints.join("\n")).toContain("请自行确认是否重复");
  });

  it("超过 32 MB 的文件在读写之前就被拒（不读字节）", async () => {
    const ports = makePorts();
    const huge = new File([new Uint8Array(33 * 1024 * 1024)], "huge.md");
    await expect(importOneFile(huge, makeState(), ports)).rejects.toThrow("超过 32 MB");
    expect(ports.calls.updateMaterial).toHaveLength(0);
  });
});

describe("保留原件与兜底：同一份 PDF 只导一次，列表乐观更新", () => {
  const pdfFile = (bytes = [1, 2, 3], name = "same.pdf") => new File([new Uint8Array(bytes)], name);

  it("同一份 PDF 两次导入只写一行，第二次进 skipped（键是「文件名 + 内容哈希」）", async () => {
    const ports = makePorts();
    const state = makeState();
    await importOneFile(pdfFile(), state, ports);
    await importOneFile(pdfFile(), state, ports);
    expect(ports.calls.updateMaterial).toHaveLength(1);
    expect(state.skipped).toEqual(["same.pdf"]);
  });

  it("保留原件时把新素材乐观地插到列表头部（同一个 id 不重复出现）", async () => {
    const before = [material("old", "旧素材")];
    const updated: RawMaterial[][] = [];
    const ports = makePorts({
      materials: before,
      setMaterials: (fn) => { updated.push(fn(before)); },
      importDocument: async (_n, title, markdown) => {
        const m = material("doc-1", markdown, title);
        ports.calls.updateMaterial.push(m);
        return m;
      },
    });
    await importOneFile(pdfFile([9, 9]), makeState(), ports);

    expect(updated).toHaveLength(1);
    expect(updated[0][0].id).toBe("doc-1");
    expect(updated[0].filter((x) => x.id === "doc-1")).toHaveLength(1);
    // 旧素材仍在，不被覆盖。
    expect(updated[0].some((x) => x.id === "old")).toBe(true);
  });

  it("不保留原件（浏览器端）的文档按 contentHash 判重：第二次跳过", async () => {
    const ports = makePorts({ inShell: () => false });
    const state = makeState();
    const md = new File(["# 同一份\n\n正文"], "same.md");
    await importOneFile(md, state, ports);
    await importOneFile(md, state, ports);
    expect(ports.calls.updateMaterial).toHaveLength(1);
    expect(state.skipped).toEqual(["same.md"]);
  });

  it("解析抛错且保留原件时退回兜底：标题=文件名、正文空、不编造位置", async () => {
    // 真实的 parseDocumentFile 对损坏 PDF 是「不抛错」，所以这里要**注入抛错**才能走到兜底。
    // 这条路径在产品里由「解析器真的抛了」触发，是必须留着的兜底。
    const fallbackRows: RawMaterial[] = [];
    const ports = makePorts({
      importDocument: async (_name, title, markdown, _bytes, segments) => {
        // 断言兜底的三项形态（documentFallback 的契约）。
        expect(title).toBe("broken2");
        expect(markdown).toBe("");
        expect(segments).toEqual([]);
        const m = material("doc-2", markdown, title);
        fallbackRows.push(m);
        return m;
      },
    });
    vi.spyOn(
      await import("../../domain/documentParser"),
      "parseDocumentFile",
    ).mockRejectedValueOnce(new Error("解析器抛错"));
    const state = makeState();
    await importOneFile(new File(["x"], "broken2.pdf"), state, ports);
    expect(fallbackRows).toHaveLength(1);
    expect(state.ok).toEqual(["broken2"]);
  });

  it("解析抛错且不保留原件时把错误原样抛给调用方（不静默吞掉）", async () => {
    vi.spyOn(
      await import("../../domain/documentParser"),
      "parseDocumentFile",
    ).mockRejectedValueOnce(new Error("解析器抛错"));
    const ports = makePorts({ inShell: () => false });
    await expect(importOneFile(new File(["x"], "broken3.md"), makeState(), ports)).rejects.toThrow("解析器抛错");
  });
});

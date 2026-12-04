import { describe, expect, it } from "vitest";
import {
  assertImportable,
  BROWSER_IMAGE_LIMIT_BYTES,
  documentFallback,
  emlDedupeKey,
  FILE_LIMIT_BYTES,
  IMAGE_LIMIT_BYTES,
  imageDedupeKey,
  isEmlFile,
  isImageFile,
  isBackupMaterialValid,
  isJsonFile,
  planJsonBackup,
  isAlreadySeen,
  rememberSeen,
  writeThenRemember,
  retainedFileKey,
  shouldRetainOriginal,
} from "./importPolicy";

const MB = 1024 * 1024;

describe("assertImportable：大小上限与格式判定", () => {
  it("超过 32 MB 一律拒绝，且**先说大小**而不是先说格式", () => {
    // 顺序有意义：一个 40 MB 的 .xyz 应当提示「超过 32 MB」——
    // 用户改了格式还是传不上去，说格式等于把人引到死路。
    expect(() => assertImportable("a.xyz", FILE_LIMIT_BYTES + 1, { inShell: true })).toThrow("超过 32 MB");
  });

  it("图片有单独的 16 MB 上限，且比整包上限更早给出更具体的原因", () => {
    expect(() => assertImportable("a.png", 17 * MB, { inShell: true })).toThrow("图片超过 16 MB 上限");
    // 恰好 16 MB 是允许的（边界不该被顺手排除）。
    expect(() => assertImportable("a.png", IMAGE_LIMIT_BYTES, { inShell: true })).not.toThrow();
  });

  it("浏览器体验里图片限 1 MB，并说明该改用桌面客户端", () => {
    // 整库只有一个 localStorage key（约 6 MB），一张大图会把配额吃满、
    // 之后连编辑都存不进去——所以要提前拦，而不是等写坏。
    expect(() => assertImportable("a.png", 2 * MB, { inShell: false })).toThrow("请改用桌面客户端");
    expect(() => assertImportable("a.png", BROWSER_IMAGE_LIMIT_BYTES, { inShell: false })).not.toThrow();
    // 桌面端不受 1 MB 限制（那边存原图）。
    expect(() => assertImportable("a.png", 2 * MB, { inShell: true })).not.toThrow();
  });

  it("不支持的格式要说清支持哪些", () => {
    expect(() => assertImportable("a.xyz", 100, { inShell: true })).toThrow("暂不支持这种格式");
    expect(() => assertImportable("a.xyz", 100, { inShell: true })).toThrow("Markdown");
  });

  it("EML 不走「支持的文档格式」那条判定（它有独立分支）", () => {
    // 若把 eml 交给格式白名单，邮件分支就永远进不去。
    expect(() => assertImportable("mail.eml", 100, { inShell: true })).not.toThrow();
    expect(isEmlFile("mail.eml")).toBe(true);
  });

  it("常见文档格式都放行", () => {
    // **不要写成 for 循环里逐个 expect**：数组一旦被清空，循环不执行、用例静默通过。
    // 这里先用 filter 收集「被拒的」，再用单个 expect 比对完整清单——
    // 清单被改空或漏掉一种格式，都会红。
    const names = ["a.md", "a.markdown", "a.txt", "a.json", "a.docx", "a.pptx", "a.pdf"];
    const rejected = names.filter((name) => {
      try {
        assertImportable(name, 100, { inShell: true });
        return false;
      } catch {
        return true;
      }
    });
    expect(rejected).toEqual([]);
    expect(names).toHaveLength(7);
  });
});

describe("去重键：形状决定「什么算同一份」", () => {
  it("图片按「文件名 + 字节数」判重", () => {
    // 只比文本指纹会把不同的截图当成同一张。
    expect(imageDedupeKey("截图.png", 123)).toBe("image:截图.png:123");
    expect(imageDedupeKey("截图.png", 124)).not.toBe(imageDedupeKey("截图.png", 123));
  });

  it("邮件优先用 messageId，缺失时退回文件名", () => {
    expect(emlDedupeKey("<id@x>", "mail.eml", 100)).toBe("eml:<id@x>:100");
    expect(emlDedupeKey("", "mail.eml", 100)).toBe("eml:mail.eml:100");
  });
});

describe("保留原件与解析失败兜底", () => {
  it("只有桌面端 + PDF/DOCX/PPTX 才保留原件", () => {
    // 浏览器没有可写的库目录，声称保留是假承诺。
    expect(shouldRetainOriginal("a.pdf", true)).toBe(true);
    expect(shouldRetainOriginal("a.docx", true)).toBe(true);
    expect(shouldRetainOriginal("a.pdf", false)).toBe(false);
    // Markdown 不保留原件（正文本身就是全部内容）。
    expect(shouldRetainOriginal("a.md", true)).toBe(false);
  });

  it("保留原件的键含文件名与内容哈希", () => {
    expect(retainedFileKey("a.pdf", "abc123")).toBe("document:a.pdf:abc123");
    // 同名不同内容必须是两个键，否则第二份会被当成重复跳过。
    expect(retainedFileKey("a.pdf", "abc123")).not.toBe(retainedFileKey("a.pdf", "def456"));
  });

  it("解析失败的兜底只留文件名、正文留空、**不编造分段**", () => {
    // 编造分段会让检索命中一个不存在的位置。
    const fb = documentFallback("报告.pdf");
    expect(fb.title).toBe("报告");
    expect(fb.markdown).toBe("");
    expect(fb.indexSegments).toBeUndefined();
  });
});

describe("分支判定与导入主体同源", () => {
  it("图片 / 邮件 / JSON 各自只命中自己的分支", () => {
    expect(isImageFile("a.PNG")).toBe(true);
    expect(isImageFile("a.pdf")).toBe(false);
    expect(isJsonFile("a.json")).toBe(true);
    expect(isJsonFile("a.eml")).toBe(false);
    expect(isEmlFile("a.EML")).toBe(true);
  });
});

describe("writeThenRemember：登记只能在写入成功之后", () => {
  it("写入成功 → 才登记，且返回写入结果", async () => {
    const seen = new Set<string>();
    const returned = await writeThenRemember(seen, "document:a.pdf:abc", async () => "material-id");
    expect(returned).toBe("material-id");
    expect(seen.has("document:a.pdf:abc")).toBe(true);
  });

  it("**写入抛错 → 不登记**，错误继续抛给调用方（同批仍可重试）", async () => {
    // 这一条才是真正锁住时机的地方：只测 rememberSeen 自己测不到调用顺序。
    const seen = new Set<string>();
    const key = "document:a.pdf:abc";
    await expect(
      writeThenRemember(seen, key, async () => {
        throw new Error("磁盘满了");
      }),
    ).rejects.toThrow("磁盘满了");
    expect(seen.has(key)).toBe(false);
    // 同一批里再遇到同内容文件：应被允许重试，而不是当作已跳过。
    const skipped: string[] = [];
    expect(isAlreadySeen(seen, key, "a.pdf", skipped)).toBe(false);
    expect(skipped).toEqual([]);
  });

  it("key 为空时不登记，也不影响写入结果", async () => {
    const seen = new Set<string>();
    const returned = await writeThenRemember(seen, null, async () => 42);
    expect(returned).toBe(42);
    expect(seen.size).toBe(0);
  });
});
describe("isAlreadySeen / rememberSeen：检查与登记必须分开", () => {
  it("首次见到：不跳过、也不登记（登记由调用方在写入成功后做）", () => {
    // 这一条正是返工的原因：原实现里「保留原件的文档」与「文档 contentHash」两处
    // 都是**写入成功后**才登记。若在这里就登记，写入抛错会让键留在 seen 里。
    const seen = new Set<string>();
    const skipped: string[] = [];
    expect(isAlreadySeen(seen, "image:a.png:100", "a.png", skipped)).toBe(false);
    expect(seen.has("image:a.png:100")).toBe(false);
    expect(skipped).toEqual([]);
  });

  it("rememberSeen 之后才算已存在；再次见到则跳过并记名", () => {
    const seen = new Set<string>();
    const skipped: string[] = [];
    rememberSeen(seen, "image:a.png:100");
    expect(isAlreadySeen(seen, "image:a.png:100", "a.png", skipped)).toBe(true);
    expect(skipped).toEqual(["a.png"]);
  });

  it("**写入抛错后 seen 不得含该键**（否则同批后续同内容文件被误判已跳过）", () => {
    // 模拟调用方的正确顺序：先检查 → 写库成功 → 才登记。
    const seen = new Set<string>();
    const skipped: string[] = [];
    const key = "document:a.pdf:abc";
    expect(isAlreadySeen(seen, key, "a.pdf", skipped)).toBe(false);
    // 写入失败 → 不调用 rememberSeen。
    expect(seen.has(key)).toBe(false);
    // 同一批里再遇到同内容文件：仍应被**允许再试**，而不是当作已跳过。
    expect(isAlreadySeen(seen, key, "a.pdf", skipped)).toBe(false);
    expect(skipped).toEqual([]);
  });

  it("**key 为空时一律不跳过**——最坏的假跳过是所有无指纹内容互相判重", () => {
    const seen = new Set<string>();
    const skipped: string[] = [];
    expect(isAlreadySeen(seen, null, "a.md", skipped)).toBe(false);
    expect(isAlreadySeen(seen, "", "b.md", skipped)).toBe(false);
    expect(skipped).toEqual([]);
    // 空键也不该被登记，否则下一次空键就会命中。
    rememberSeen(seen, null);
    rememberSeen(seen, "");
    expect(seen.size).toBe(0);
  });

  it("不同键各自独立", () => {
    const seen = new Set<string>();
    const skipped: string[] = [];
    expect(isAlreadySeen(seen, "k1", "a", skipped)).toBe(false);
    expect(isAlreadySeen(seen, "k2", "b", skipped)).toBe(false);
    rememberSeen(seen, "k1");
    expect(isAlreadySeen(seen, "k1", "a", skipped)).toBe(true);
    expect(isAlreadySeen(seen, "k2", "b", skipped)).toBe(false);
    expect(skipped).toEqual(["a"]);
  });
});

describe("planJsonBackup：JSON 备份的分派", () => {
  it("**工作区备份只有素材时**走 workspace 且 cards 为 null——不能当成 invalid", () => {
    // 素材已经落库，此时抛「须包含卡片数组」会让同一份文件既报成功又报失败。
    const plan = planJsonBackup({ format: "knowflick-workspace", materials: [{ id: "m1", title: "t", rawText: "" }] });
    expect(plan.kind).toBe("workspace");
    if (plan.kind === "workspace") {
      expect(plan.materials).toHaveLength(1);
      expect(plan.cards).toBeNull();
    }
  });

  it("**工作区备份同时带非空素材与卡片时，两者都要带出来**（一类都不能丢）", () => {
    // 这是本轮返工的原因：初版见到 cards 就只返回 cards，materials 被静默丢弃；
    // 而原实现里素材循环与卡片循环都会跑。
    const plan = planJsonBackup({
      format: "knowflick-workspace",
      materials: [{ id: "m1", title: "t", rawText: "x" }],
      cards: [{ headline: "h" }],
    });
    expect(plan.kind).toBe("workspace");
    if (plan.kind === "workspace") {
      expect(plan.materials).toHaveLength(1);
      expect(plan.cards).toHaveLength(1);
    }
  });

  it("裸数组按卡片导入", () => {
    const plan = planJsonBackup([{ headline: "h" }]);
    expect(plan.kind).toBe("cards");
  });

  it("既无素材也无卡片 → invalid（由调用方抛「须包含卡片数组」）", () => {
    expect(planJsonBackup({}).kind).toBe("invalid");
    expect(planJsonBackup(null).kind).toBe("invalid");
    // format 对了但 materials 不是数组：不能当成工作区备份。
    expect(planJsonBackup({ format: "knowflick-workspace", materials: "x" }).kind).toBe("invalid");
  });
});
describe("isBackupMaterialValid：备份素材行的最小校验", () => {
  it("缺 id / 缺正文 / 缺标题 任一都算无效", () => {
    expect(isBackupMaterialValid({ id: "", title: "t", rawText: "x" })).toBe(false);
    expect(isBackupMaterialValid({ id: "m1", title: "", rawText: "x" })).toBe(false);
    expect(isBackupMaterialValid({ id: "m1", title: "t" })).toBe(false);
    expect(isBackupMaterialValid({ id: "m1", title: "t", rawText: 1 })).toBe(false);
  });

  it("三项齐全才通过（rawText 允许空串，那是合法内容）", () => {
    expect(isBackupMaterialValid({ id: "m1", title: "t", rawText: "" })).toBe(true);
  });
});

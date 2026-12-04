import { describe, expect, it } from "vitest";
import { buildImageMaterial, buildImagePayload, loadImageMedia, toDataUrl } from "./imagePayload";
import { makeMaterial } from "./model";

/** 1×1 的假字节，长度可控。 */
const bytes = (n: number) => new Uint8Array(n).fill(7);

describe("toDataUrl：浏览器端的存储方式", () => {
  it("生成 data URL，前缀带真实 mime", () => {
    expect(toDataUrl(bytes(3), "image/png")).toBe(`data:image/png;base64,${btoa(String.fromCharCode(7, 7, 7))}`);
  });
});

describe("buildImagePayload：mediaPath 与 dataUrl 恰好一个非空", () => {
  it("**桌面端**：有 mediaPath、没有 dataUrl，元数据不带 dataUrl", () => {
    // 桌面端已经把图落到 media/ 文件，再把 base64 复制一份会白占库行空间。
    const p = buildImagePayload({ fileName: "a.png", mime: "image/png", bytes: bytes(4), mediaPath: "/lib/media/a.png", inShell: true });
    expect(p.mediaPath).toBe("/lib/media/a.png");
    expect(p.dataUrl).toBeNull();
    expect(p.metadataJson).not.toContain("dataUrl");
    expect(p.byteLength).toBe(4);
  });

  it("**浏览器端**：没有 mediaPath 就必须内嵌 dataUrl，否则重开看不到图", () => {
    const p = buildImagePayload({ fileName: "b.png", mime: "image/png", bytes: bytes(2), mediaPath: null, inShell: false });
    expect(p.mediaPath).toBeNull();
    expect(p.dataUrl).toContain("data:image/png;base64,");
    // 元数据里要带上它，素材行才能在没有文件系统时显示图片。
    expect(p.metadataJson).toContain("dataUrl");
  });

it("**桌面端即使 mediaPath 是空串，也不得内嵌 dataUrl**（不能用 mediaPath 真假反推分支）", () => {
    // saveMedia 直接返回宿主结果、没有非空保证；靠 mediaPath 反推会让桌面端多出
    // 一份 base64（白占库行）。分支必须由 inShell 决定。
    const p = buildImagePayload({ fileName: "d.png", mime: "image/png", bytes: bytes(3), mediaPath: "", inShell: true });
    expect(p.dataUrl).toBeNull();
    expect(p.metadataJson).not.toContain("dataUrl");
  });

  it("元数据始终含 mime 与文件名", () => {
    const p = buildImagePayload({ fileName: "c.heic", mime: "image/heic", bytes: bytes(1), mediaPath: "/x", inShell: true });
    expect(p.metadataJson).toContain("image/heic");
    expect(p.metadataJson).toContain("c.heic");
  });
});

describe("buildImageMaterial：叠加到素材上", () => {
  it("标题去掉扩展名，正文标明是图片素材，并带上 sourceType 与字节数", () => {
    const payload = buildImagePayload({ fileName: "照片.png", mime: "image/png", bytes: bytes(8), mediaPath: "/lib/media/x.png", inShell: true });
    const m = buildImageMaterial(payload, makeMaterial, "照片.png");
    expect(m.title).toBe("照片");
    // 正文要说清这是图片素材，而不是空正文（空正文在列表里像一个坏条目）。
    expect(m.rawText).toContain("图片素材");
    expect(m.rawText).toContain("照片.png");
    // 没有 sourceType=image，图片就不会进图片视图。
    expect(m.sourceType).toBe("image");
    expect(m.mediaSizeBytes).toBe(8);
    expect(m.mediaPath).toBe("/lib/media/x.png");
  });
});

describe("loadImageMedia：真正锁住「谁该调 saveMedia」", () => {
  it("**桌面端必须调 saveMedia 一次**，并把它的返回值作为 mediaPath", async () => {
    // 上一版这里只测 buildImagePayload 的两种输入，完全不经过调用点——
    // 把 Workspace 里那段改成恒为 null，断言仍会全绿（761f932f 那个形态）。
    const calls: string[] = [];
    const r = await loadImageMedia({
      fileName: "a.png", mime: "image/png", bytes: bytes(4), inShell: true, dir: "/lib",
      saveMedia: async (_kind, mime) => { calls.push(mime); return "/lib/media/a.png"; },
    });
    expect(calls).toEqual(["image/png"]);
    expect(r.mediaPath).toBe("/lib/media/a.png");
    expect(r.payload.dataUrl).toBeNull();
  });

  it("**浏览器端不得调 saveMedia**（那边没有可写库目录），改为内嵌 dataUrl", async () => {
    const calls: string[] = [];
    const r = await loadImageMedia({
      fileName: "b.png", mime: "image/png", bytes: bytes(2), inShell: false, dir: "/lib",
      saveMedia: async (_kind, mime) => { calls.push(mime); return "/never"; },
    });
    // 调了就说明走到了不存在的宿主能力。
    expect(calls).toEqual([]);
    expect(r.mediaPath).toBeNull();
    expect(r.payload.dataUrl).toContain("data:");
  });

  it("桌面端 saveMedia 回空串时也不内嵌 dataUrl（分支由 inShell 决定）", async () => {
    const r = await loadImageMedia({
      fileName: "c.png", mime: "image/png", bytes: bytes(3), inShell: true, dir: "/lib",
      saveMedia: async () => "",
    });
    expect(r.mediaPath).toBe("");
    expect(r.payload.dataUrl).toBeNull();
    expect(r.payload.metadataJson).not.toContain("dataUrl");
  });
});

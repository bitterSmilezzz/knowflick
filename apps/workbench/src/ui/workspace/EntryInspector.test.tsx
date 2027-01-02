import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { EntryInspector } from "./EntryInspector";
import { aiExtractProgressText, aiTransformEntryAction, isUntranscribedInk } from "./entryActions";
import type { Entry } from "./model";
import { cardFromJson } from "../../domain/card";

const noop = async () => {};
function entry(extra: Partial<Entry>): Entry {
  return {
    id: "m1", kind: "material", title: "手写笔记", text: "（手写笔记，2 笔）",
    searchText: "（手写笔记，2 笔）", category: "手写笔记", tags: [],
    date: Date.now(), url: "", ...extra,
    original: extra.original ?? {
      id: "m1", sourceType: "ink", title: "手写笔记", sourceUrl: null,
      rawText: "（手写笔记，2 笔）", contentHash: "", mediaPath: "media/ink/x.json",
      mediaSizeBytes: 10, metadataJson: JSON.stringify({
        savedInline: true,
        ink: { version: 1, width: 800, height: 400, strokes: [
          { points: [{ x: 0.1, y: 0.1 }, { x: 0.5, y: 0.6 }], width: 0.004, color: "ink" },
          { points: [{ x: 0.4, y: 0.4 }, { x: 0.9, y: 0.7 }], width: 0.004, color: "ink" },
        ] },
      }),
      inboxStatus: "inbox", createdAt: Date.now(), updatedAt: Date.now(),
    } as never,
  };
}

// 服务端渲染这三条在 Windows runner 上要 8 秒以上（macOS 上不到 1 秒），
// 默认 5 秒上限会把一个慢 runner 误判成功能坏了。
describe("阅读区附件", { timeout: 30_000 }, () => {
  it("手写笔记重开时重绘笔迹，而不是摆一个播放器", () => {
    const html = renderToStaticMarkup(<EntryInspector
      entry={entry({})}
      onSave={noop} onArchive={noop} onConvert={noop} onAi={noop}
      onFetch={noop} onFavorite={noop} busy={false} onSettings={() => {}} aiReady={false}
    />);
    expect(html).toContain("手写笔记，2 笔");
    expect(html).toContain("2 笔 · 保存在本机");
    expect(html).not.toContain("<audio");
  });


  it("附件命中显示到具体位置，不只列文件名", () => {
    const html = renderToStaticMarkup(<EntryInspector
      entry={entry({ original: {
        id: "d1", sourceType: "document", title: "季度复盘", sourceUrl: null,
        rawText: "季度复盘正文", contentHash: "h", mediaPath: "media/document/d1.pptx",
        mediaSizeBytes: 10, metadataJson: JSON.stringify({ mime: "application/vnd.openxmlformats-officedocument.presentationml.presentation", fileName: "季度复盘.pptx", fileSha256: "a".repeat(64) }),
        inboxStatus: "inbox", createdAt: Date.now(), updatedAt: Date.now(),
      } as never })}
      attachmentHits={[{ positionKind: "slide", positionIndex: 3, label: "第 3 张幻灯片", snippet: "预算 1,240 万" }]}
      onSave={noop} onArchive={noop} onConvert={noop} onAi={noop}
      onFetch={noop} onFavorite={noop} busy={false} onSettings={() => {}} aiReady={false}
    />);
    expect(html).toContain("附件命中位置");
    expect(html).toContain("第 3 张幻灯片");
    expect(html).toContain("预算 1,240 万");
  });

  it("录音显示播放器，手写显示重绘画面", () => {
    const audio = entry({
      title: "语音笔记",
      original: {
        id: "a1", sourceType: "audio", title: "语音笔记", sourceUrl: null,
        rawText: "转写", contentHash: "", mediaPath: "media/audio/x.webm",
        mediaSizeBytes: 8, metadataJson: JSON.stringify({ mime: "audio/webm", durationMs: 1000 }),
        inboxStatus: "inbox", createdAt: Date.now(), updatedAt: Date.now(),
      } as never,
    });
    const html = renderToStaticMarkup(<EntryInspector
      entry={audio}
      onSave={noop} onArchive={noop} onConvert={noop} onAi={noop}
      onFetch={noop} onFavorite={noop} busy={false} onSettings={() => {}} aiReady={false}
    />);
    // 服务端渲染不跑 useEffect，音频字节是异步读的；这里能锁住的是
    // 录音条目**不会**被当成手写重绘（正是修复前的错误分支）。
    expect(html).toContain("语音笔记");
    expect(html).not.toContain('role="img" aria-label="手写笔记');
  });

  it("卡片条目没有附件区", () => {
    const c = cardFromJson({ id: "c1", headline: "标题", details: "正文", category: "计算机", createdAt: Date.now() });
    const html = renderToStaticMarkup(<EntryInspector
      entry={{ id: "c1", kind: "card", title: "标题", text: "正文", searchText: "正文", category: "计算机", tags: [], date: Date.now(), url: "", original: c }}
      onSave={noop} onArchive={noop} onConvert={noop} onAi={noop}
      onFetch={noop} onFavorite={noop} busy={false} onSettings={() => {}} aiReady={false}
    />);
    expect(html).not.toContain("ws-attachment");
  });

  it("配好 AI 时提炼按钮锁定两态文案宽度，且按等待秒数返回诚实阶段提示", () => {
    const html = renderToStaticMarkup(<EntryInspector
      entry={entry({})}
      onSave={noop} onArchive={noop} onConvert={noop} onAi={noop}
      onFetch={noop} onFavorite={noop} busy={false} onSettings={() => {}} aiReady
    />);
    expect(html).toContain("ws-busy-label");
    expect(html).toContain("AI 提炼卡片");
    expect(html).toContain("正在提炼…");
    expect(aiExtractProgressText(0)).toBe("正在发送正文到模型并等待生成…");
    expect(aiExtractProgressText(4)).toBe("正在发送正文到模型并等待生成…");
    expect(aiExtractProgressText(5)).toBe("模型正在整理知识点与卡片结构 · 已等待 5 秒");
    expect(aiExtractProgressText(14)).toBe("模型正在整理知识点与卡片结构 · 已等待 14 秒");
    expect(aiExtractProgressText(15)).toBe("正在生成完整卡片内容（通常 15–40 秒）· 已等待 15 秒");
    expect(aiExtractProgressText(23.8)).toBe("正在生成完整卡片内容（通常 15–40 秒）· 已等待 23 秒");
    expect(aiExtractProgressText(-3)).toBe("正在发送正文到模型并等待生成…");
  });

  it("纯手写笔记未补充文字时阻止 AI 提炼并给出提示，补充文字后正常放行", async () => {
    expect(isUntranscribedInk({ sourceType: "ink", title: "手写笔记 · 12月29日（6 笔）", rawText: "手写笔记 · 12月29日（6 笔）\n\n（手写笔记，6 笔；笔迹以附件保存，可在阅读区重看。）" })).toBe(true);
    expect(isUntranscribedInk({ sourceType: "ink", title: "手写笔记 · 12月29日（2 笔）", rawText: "2 笔手写笔记" })).toBe(true);
    expect(isUntranscribedInk({ sourceType: "ink", title: "手写笔记", rawText: "（手写笔记，2 笔）" })).toBe(true);
    expect(isUntranscribedInk({ sourceType: "ink", title: "手写笔记", rawText: "   " })).toBe(true);
    expect(isUntranscribedInk({ sourceType: "ink", title: "手写笔记", rawText: "（手写笔记，2 笔）\nSQLite WAL 读写并发原理" })).toBe(false);
    expect(isUntranscribedInk({ sourceType: "manual", title: "随手记", rawText: "（手写笔记，2 笔）" })).toBe(false);

    const html = renderToStaticMarkup(<EntryInspector
      entry={entry({})}
      onSave={noop} onArchive={noop} onConvert={noop} onAi={noop}
      onFetch={noop} onFavorite={noop} busy={false} onSettings={() => {}} aiReady
    />);
    expect(html).toContain("data-ink-ai-guard");
    expect(html).toContain("暂无可提炼的文字");

    await expect(aiTransformEntryAction(entry({}), {
      settings: { enableAI: true, providerId: "local", baseURL: "http://127.0.0.1:3425/v1", model: "demo", appearance: "system", autoAiExtract: false, ocrEnabled: false, docExtractorEnabled: false, sniffEnabled: false, briefEnabled: false, soundEnabled: true, personalizationEnabled: false } as never,
      apiKey: "",
      setPreview: () => {},
      setPreviewSelectedIds: () => {},
      setPreviewSource: () => {},
    })).rejects.toThrow("只有笔迹，还没有文字内容");
  });
});

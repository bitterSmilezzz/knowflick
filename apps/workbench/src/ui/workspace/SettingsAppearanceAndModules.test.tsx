import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { SettingsAppearanceSection } from "./SettingsAppearanceSection";
import { SettingsModulesSection } from "./SettingsModulesSection";
import { listProviderModels } from "../../shell/store/core";

describe("SettingsAppearanceSection 与 SettingsModulesSection", () => {
  it("外观分区渲染主题三段开关、操作音效开关与同步 select", () => {
    const html = renderToStaticMarkup(
      <SettingsAppearanceSection
        currentTheme="DARK"
        soundEffectsEnabled={true}
        onChangeTheme={vi.fn()}
        onToggleSoundEffects={vi.fn()}
      />,
    );
    expect(html).toContain("界面外观");
    expect(html).toContain("跟随系统");
    expect(html).toContain("浅色");
    expect(html).toContain("深色");
    expect(html).toContain("ws-seg-active");
    expect(html).toContain('aria-label="操作音效"');
    expect(html).toContain('aria-label="主题外观"');
  });

  it("模块与插件分区渲染官方插件列表、权限标签与语音模型子面板", () => {
    const html = renderToStaticMarkup(
      <SettingsModulesSection
        rawSettings={{}}
        draftPlugins={{}}
        draftReviewEnabled={true}
        asrModel="tiny"
        setDraftPlugins={vi.fn()}
        setDraftReviewEnabled={vi.fn()}
      />,
    );
    expect(html).toContain("功能模块与官方插件");
    expect(html).toContain('data-plugin-toggle="official-review-fsrs"');
    expect(html).toContain('data-plugin="official-speech-asr"');
    expect(html).toContain("network:fetch");
  });

  it("浏览器模式调用 listProviderModels 安全返回空列表", async () => {
    const res = await listProviderModels("https://api.openai.com/v1", "sk-test");
    expect(res).toEqual({ models: [], freeModels: [], endpoint: "" });
  });
});

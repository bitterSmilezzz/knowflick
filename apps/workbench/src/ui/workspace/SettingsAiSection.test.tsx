import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { defaultSettings } from "../../domain/settings";
import { SettingsAiSection } from "./SettingsAiSection";

describe("SettingsAiSection 本机网关探测展示", () => {
  const service = {
    id: "magpie",
    name: "magpie 本机网关",
    baseURL: "http://127.0.0.1:3425/v1",
    defaultModel: "opencode-go/deepseek-v4.1-flash-free",
    models: ["opencode-go/deepseek-v4.1-flash-free", "opencode-go/deepseek-v4.1-flash"],
    freeModels: ["opencode-go/deepseek-v4.1-flash-free"],
    requiresKey: false,
  };

  it("展示探测到的本机服务、免费模型数与重新检测/一键填入入口", () => {
    const html = renderToStaticMarkup(
      <SettingsAiSection
        materials={[]}
        cards={[]}
        personalizationOn={true}
        onTogglePersonalization={vi.fn()}
        draftSettings={{ ...defaultSettings }}
        onPatchSettings={vi.fn()}
        draftKey=""
        onDraftKeyChange={vi.fn()}
        probeStatus="idle"
        probeMessage={null}
        onProbe={vi.fn()}
        localAiServices={[service]}
        localAiStatus="done"
        localAiAutoFilled="已自动填入「magpie 本机网关」，点击「保存设置」即可生效。"
        onRescanLocalAi={vi.fn()}
        onApplyLocalAi={vi.fn()}
      />,
    );

    expect(html).toContain("已检测到 1 个本机服务");
    expect(html).toContain("magpie 本机网关");
    expect(html).toContain("含 1 个免费");
    expect(html).toContain("一键填入");
    expect(html).toContain("重新检测");
    expect(html).toContain("已自动填入「magpie 本机网关」");
  });

  it("选中本机回环地址时显示免密提示并挂载可搜索模型下拉框", () => {
    const html = renderToStaticMarkup(
      <SettingsAiSection
        materials={[]}
        cards={[]}
        personalizationOn={true}
        onTogglePersonalization={vi.fn()}
        draftSettings={{ ...defaultSettings, providerId: "magpie", baseURL: service.baseURL, model: service.defaultModel }}
        onPatchSettings={vi.fn()}
        draftKey=""
        onDraftKeyChange={vi.fn()}
        probeStatus="idle"
        probeMessage={null}
        onProbe={vi.fn()}
        localAiServices={[service]}
        localAiStatus="done"
        onRescanLocalAi={vi.fn()}
        onApplyLocalAi={vi.fn()}
        fetchedModels={service.models}
        fetchedFreeModels={service.freeModels}
        modelsStatus="ready"
        onRefreshModels={vi.fn()}
      />,
    );

    expect(html).toContain("已填入");
    expect(html).toContain("当前为本机回环地址，通常无需填写密钥");
    expect(html).toContain('role="combobox"');
    expect(html).toContain('role="listbox"');
    expect(html).toContain("已获取 2 个模型");
    expect(html).toContain("opencode-go/deepseek-v4.1-flash-free");
    expect(html).toContain("opencode-go/deepseek-v4.1-flash");
    expect(html).toContain("免费");
    expect(html).toContain('aria-label="刷新模型列表"');
  });

  it("未检测到本机服务时给出低调提示，并展示预设模型数量与错误态", () => {
    const html = renderToStaticMarkup(
      <SettingsAiSection
        materials={[]}
        cards={[]}
        personalizationOn={true}
        onTogglePersonalization={vi.fn()}
        draftSettings={{ ...defaultSettings }}
        onPatchSettings={vi.fn()}
        draftKey=""
        onDraftKeyChange={vi.fn()}
        probeStatus="idle"
        probeMessage={null}
        onProbe={vi.fn()}
        localAiServices={[]}
        localAiStatus="done"
        onRescanLocalAi={vi.fn()}
        onApplyLocalAi={vi.fn()}
        modelsStatus="error"
        modelsError="密钥无效或无权限（HTTP 401）"
        onRefreshModels={vi.fn()}
      />,
    );

    expect(html).toContain("未检测到本机 AI 服务");
    expect(html).toContain("重新检测");
    expect(html).toContain("获取失败：密钥无效或无权限（HTTP 401）");
  });

  it("覆盖加载中、预设回退与无密钥远程提示分支", () => {
    const loadingHtml = renderToStaticMarkup(
      <SettingsAiSection
        materials={[]}
        cards={[]}
        personalizationOn={false}
        onTogglePersonalization={vi.fn()}
        draftSettings={{ ...defaultSettings, providerId: "openai", baseURL: "https://api.openai.com/v1", model: "gpt-4o-mini" }}
        onPatchSettings={vi.fn()}
        draftKey=""
        onDraftKeyChange={vi.fn()}
        probeStatus="error"
        probeMessage="连接超时"
        onProbe={vi.fn()}
        modelsStatus="loading"
        onRefreshModels={vi.fn()}
      />,
    );
    expect(loadingHtml).toContain("正在从供应商获取模型列表");
    expect(loadingHtml).toContain("获取中");
    expect(loadingHtml).toContain("连接超时");
    expect(loadingHtml).toContain("密钥单独存放于本机数据目录");

    const presetHtml = renderToStaticMarkup(
      <SettingsAiSection
        materials={[]}
        cards={[]}
        personalizationOn={true}
        onTogglePersonalization={vi.fn()}
        draftSettings={{ ...defaultSettings, providerId: "deepseek", baseURL: "https://api.deepseek.com", model: "deepseek-chat" }}
        onPatchSettings={vi.fn()}
        draftKey="sk-test"
        onDraftKeyChange={vi.fn()}
        probeStatus="success"
        probeMessage="连接成功"
        onProbe={vi.fn()}
        modelsStatus="idle"
        onRefreshModels={vi.fn()}
      />,
    );
    expect(presetHtml).toContain("当前为预设列表");
    expect(presetHtml).toContain("连接成功");

    const customEmptyHtml = renderToStaticMarkup(
      <SettingsAiSection
        materials={[]}
        cards={[]}
        personalizationOn={true}
        onTogglePersonalization={vi.fn()}
        draftSettings={{ ...defaultSettings, providerId: "custom", baseURL: "http://127.0.0.1:9999/v1", model: "" }}
        onPatchSettings={vi.fn()}
        draftKey=""
        onDraftKeyChange={vi.fn()}
        probeStatus="idle"
        probeMessage={null}
        onProbe={vi.fn()}
        localAiServices={[{ ...service, baseURL: "http://127.0.0.1:9999/v1", models: [], freeModels: [] }]}
        localAiStatus="scanning"
        onRescanLocalAi={vi.fn()}
        onApplyLocalAi={vi.fn()}
      />,
    );
    expect(customEmptyHtml).toContain("正在检测本机 AI 服务");
    expect(customEmptyHtml).toContain("点击「刷新」获取模型列表");
  });
});

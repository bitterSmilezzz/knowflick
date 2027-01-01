import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { connectorStatusLabels, filterSettingSections, sectionMatchesQuery, SETTINGS_GROUPS, SettingsNav } from "./SettingsNav";

describe("设置页内导航与搜索", () => {
  it("渲染 8 个分组与连接器状态", () => {
    const statuses = connectorStatusLabels({ aiReady: true, syncConfigured: false, mcpEnabled: true });
    expect(statuses).toEqual({ ai: "AI 已配置", sync: "同步未配置", mcp: "MCP 已启用" });
    expect(connectorStatusLabels({ aiReady: false, syncConfigured: true, mcpEnabled: false })).toEqual({ ai: "AI 未配置", sync: "同步已配置", mcp: "MCP 未启用" });
    expect(SETTINGS_GROUPS).toHaveLength(8);
    const html = renderToStaticMarkup(<SettingsNav query="" activeGroup="ai" statuses={statuses} onQueryChange={() => {}} onJump={() => {}} />);
    for (const group of SETTINGS_GROUPS) {
      expect(html).toContain(group.label);
    }
    expect(html).toContain("存储与索引");
    expect(html).toContain('aria-current="true"');
    expect(html).toContain("AI 已配置");
    expect(html).toContain("同步未配置");
    expect(html).toContain("MCP 已启用");
    expect(html).toContain("搜索设置");
  });

  it("关键词匹配与分组显隐", () => {
    expect(sectionMatchesQuery("多端同步与 WebDAV 备份", "")).toBe(true);
    expect(sectionMatchesQuery("多端同步与 WebDAV 备份", "  webdav ")).toBe(true);
    expect(sectionMatchesQuery("多端同步与 WebDAV 备份", "模型")).toBe(false);
    const sections = [
      { textContent: "界面外观 主题", hidden: false },
      { textContent: "AI 模型连接 密钥", hidden: false },
      { textContent: "数据主权与开放导出 备份", hidden: false },
    ];
    const fakeRoot = { querySelectorAll: () => sections } as unknown as ParentNode;
    expect(filterSettingSections(fakeRoot, "模型")).toBe(1);
    expect(sections[0].hidden).toBe(true);
    expect(sections[1].hidden).toBe(false);
    expect(sections[2].hidden).toBe(true);
    expect(filterSettingSections(fakeRoot, "")).toBe(3);
    expect(sections.every((item) => !item.hidden)).toBe(true);
    expect(filterSettingSections(null, "模型")).toBe(0);
  });
});

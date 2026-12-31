export interface SettingsGroupNav {
  id: string;
  label: string;
  statusKey?: "ai" | "sync" | "mcp";
}

export const SETTINGS_GROUPS: ReadonlyArray<SettingsGroupNav> = [
  { id: "appearance", label: "外观" },
  { id: "capture", label: "快速记录" },
  { id: "ai", label: "AI 模型", statusKey: "ai" },
  { id: "modules", label: "模块与插件" },
  { id: "data", label: "数据与同步", statusKey: "sync" },
  { id: "mcp", label: "MCP 接入", statusKey: "mcp" },
  { id: "about", label: "关于" },
];

export interface ConnectorStatus {
  ai: string;
  sync: string;
  mcp: string;
}

export function connectorStatusLabels(input: { aiReady: boolean; syncConfigured: boolean; mcpEnabled: boolean }): ConnectorStatus {
  return {
    ai: input.aiReady ? "AI 已配置" : "AI 未配置",
    sync: input.syncConfigured ? "同步已配置" : "同步未配置",
    mcp: input.mcpEnabled ? "MCP 已启用" : "MCP 未启用",
  };
}

export function sectionMatchesQuery(text: string, query: string): boolean {
  const normalized = query.trim().toLowerCase();
  if (!normalized) return true;
  return text.toLowerCase().includes(normalized);
}

/** 按关键词显隐设置分组；空关键词恢复全部显示。返回可见分组数量。 */
export function filterSettingSections(root: ParentNode | null, query: string): number {
  if (!root) return 0;
  const sections = Array.from(root.querySelectorAll<HTMLElement>("section[data-group]"));
  let visible = 0;
  for (const section of sections) {
    const matched = sectionMatchesQuery(section.textContent ?? "", query);
    section.hidden = !matched;
    if (matched) visible++;
  }
  return visible;
}

export function SettingsNav(props: {
  query: string;
  statuses: ConnectorStatus;
  onQueryChange: (value: string) => void;
  onJump: (groupId: string) => void;
}) {
  return (
    <nav className="ws-settings-nav" aria-label="设置分组导航">
      <div className="ws-row">
        <input
          aria-label="搜索设置"
          placeholder="搜索设置项（如 备份、模型、同步）"
          value={props.query}
          onChange={(e) => props.onQueryChange(e.target.value)}
        />
      </div>
      <div className="ws-row">
        {SETTINGS_GROUPS.map((group) => {
          const status = group.statusKey ? props.statuses[group.statusKey] : "";
          const ready = status !== "" && !status.includes("未");
          return (
            <button
              key={group.id}
              type="button"
              title={status || undefined}
              aria-label={status ? `${group.label}（${status}）` : group.label}
              onClick={() => props.onJump(group.id)}
            >
              {group.label}
              {status ? <span className="ws-settings-nav-dot" data-ready={ready ? "true" : "false"} aria-hidden="true" /> : null}
            </button>
          );
        })}
      </div>
    </nav>
  );
}

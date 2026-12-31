import { AI_PROVIDER_PRESETS, findPresetById } from "../../domain/aiPresets";
import type { KnowledgeCard } from "../../domain/card";
import type { RawMaterial } from "../../domain/dto";
import type { AiSettings } from "../../domain/settings";
import { Icon } from "./Icon";
import { SourceInsightPanel } from "./SourceInsightPanel";

export interface SettingsAiSectionProps {
  materials: RawMaterial[];
  cards: KnowledgeCard[];
  personalizationOn: boolean;
  onTogglePersonalization: (enabled: boolean) => void;
  draftSettings: AiSettings;
  onPatchSettings: (patch: Partial<AiSettings>) => void;
  draftKey: string;
  onDraftKeyChange: (value: string) => void;
  probeStatus: "idle" | "testing" | "success" | "error";
  probeMessage: string | null;
  onProbe: () => void;
}

/** 设置页「AI 模型连接」分组：来源洞察、服务商预设、接口地址/模型/密钥与连接测试。 */
export function SettingsAiSection({
  materials,
  cards,
  personalizationOn,
  onTogglePersonalization,
  draftSettings,
  onPatchSettings,
  draftKey,
  onDraftKeyChange,
  probeStatus,
  probeMessage,
  onProbe,
}: SettingsAiSectionProps) {
  return (
    <section data-group="ai" className="ws-settings-card">
      <SourceInsightPanel
        materials={materials}
        cards={cards}
        enabled={personalizationOn}
        onToggle={onTogglePersonalization}
      />

      <div className="ws-settings-card-head">
        <Icon name="sparkles" size={15} />
        <div>
          <h2>AI 模型连接</h2>
          <p className="ws-hint">用于素材提炼、知识问答与卡片标签建议</p>
        </div>
      </div>

      <div className="ws-settings-body">
        <label className="ws-field">
          <span>服务商预设</span>
          <select
            value={draftSettings.providerId || "deepseek"}
            onChange={(e) => {
              const pId = e.target.value;
              const preset = findPresetById(pId);
              if (preset && pId !== "custom") {
                onPatchSettings({
                  providerId: pId,
                  baseURL: preset.baseURL,
                  model: preset.defaultModel,
                });
              } else {
                onPatchSettings({ providerId: "custom" });
              }
            }}
          >
            {AI_PROVIDER_PRESETS.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        </label>

        <div className="ws-field-grid">
          <label className="ws-field">
            <span>接口地址 (Base URL)</span>
            <input
              type="text"
              value={draftSettings.baseURL}
              onChange={(e) => onPatchSettings({ baseURL: e.target.value })}
              placeholder="https://api.deepseek.com"
            />
          </label>

          <label className="ws-field">
            <span>模型名称</span>
            <input
              type="text"
              value={draftSettings.model}
              onChange={(e) => onPatchSettings({ model: e.target.value })}
              placeholder="deepseek-chat"
            />
          </label>
        </div>

        <label className="ws-field">
          <span>API 密钥 (API Key)</span>
          <input
            type="password"
            autoComplete="off"
            value={draftKey}
            onChange={(e) => onDraftKeyChange(e.target.value)}
            placeholder="sk-..."
          />
        </label>

        <p className="ws-hint">
          密钥单独存放于本机数据目录；浏览器体验模式仅在当前会话生效。
        </p>

        <div className="ws-probe-row">
          <button
            className="ws-bordered"
            type="button"
            onClick={onProbe}
            disabled={probeStatus === "testing"}
          >
            {probeStatus === "testing" ? "连接测试中…" : "测试连接"}
          </button>
          {probeStatus !== "idle" && probeMessage ? (
            <span
              className="ws-hint"
              role={probeStatus === "error" ? "alert" : "status"}
              data-probe-status={probeStatus}
            >
              {probeMessage}
            </span>
          ) : null}
        </div>
      </div>
    </section>
  );
}

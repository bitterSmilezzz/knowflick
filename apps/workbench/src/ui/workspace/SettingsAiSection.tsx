import { AI_PROVIDER_PRESETS, findPresetById } from "../../domain/aiPresets";
import { requiresKey } from "../../domain/ingest";
import type { KnowledgeCard } from "../../domain/card";
import type { RawMaterial } from "../../domain/dto";
import type { AiSettings } from "../../domain/settings";
import type { LocalAiService } from "../../shell/store";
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
  localAiServices?: LocalAiService[];
  localAiStatus?: "idle" | "scanning" | "done";
  localAiAutoFilled?: string | null;
  onRescanLocalAi?: () => void;
  onApplyLocalAi?: (service: LocalAiService) => void;
}

/** 判断 URL 是否为本地端点（避免 `new URL("")` 抛错）。 */
function isLocalEndpoint(baseURL: string): boolean {
  try {
    return !!baseURL.trim() && !requiresKey(baseURL);
  } catch {
    return false;
  }
}

/** 设置页「AI 模型连接」分组：来源洞察、本机网关自动探测、服务商预设、接口地址/模型/密钥与连接测试。 */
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
  localAiServices = [],
  localAiStatus = "idle",
  localAiAutoFilled = null,
  onRescanLocalAi,
  onApplyLocalAi,
}: SettingsAiSectionProps) {
  const matchedLocal = localAiServices.find((item) => item.baseURL === draftSettings.baseURL);
  const modelOptions = matchedLocal?.models ?? [];
  const localSelected = isLocalEndpoint(draftSettings.baseURL);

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
        {onRescanLocalAi ? (
          <div className="ws-local-ai-box" aria-live="polite">
            <div className="ws-local-ai-head">
              <span className="ws-local-ai-title">
                {localAiStatus === "scanning"
                  ? "正在检测本机 AI 服务…"
                  : localAiServices.length > 0
                    ? `已检测到 ${localAiServices.length} 个本机服务`
                    : "未检测到本机 AI 服务"}
              </span>
              <button
                type="button"
                className="ws-local-ai-rescan"
                onClick={onRescanLocalAi}
                disabled={localAiStatus === "scanning"}
              >
                重新检测
              </button>
            </div>
            {localAiServices.length > 0 ? (
              <ul className="ws-subpanel-list">
                {localAiServices.map((svc) => {
                  const applied = draftSettings.baseURL === svc.baseURL;
                  const metaParts = [svc.baseURL, `共 ${svc.models.length} 个模型`];
                  if (svc.freeModels.length > 0) metaParts.push(`含 ${svc.freeModels.length} 个免费`);
                  return (
                    <li key={svc.id} className="ws-subpanel-row">
                      <div className="ws-subpanel-main">
                        <strong>{svc.name}</strong>
                        <span className="ws-subpanel-meta">{metaParts.join(" · ")}</span>
                      </div>
                      <div className="ws-subpanel-actions">
                        <button
                          type="button"
                          className="ws-bordered"
                          disabled={applied}
                          onClick={() => onApplyLocalAi?.(svc)}
                        >
                          {applied ? "已填入" : "一键填入"}
                        </button>
                      </div>
                    </li>
                  );
                })}
              </ul>
            ) : localAiStatus === "done" ? (
              <p className="ws-hint">未发现 magpie / Ollama / LM Studio / llama.cpp，仍可在下方手动填写。</p>
            ) : null}
            {localAiAutoFilled ? (
              <p className="ws-hint" role="status">{localAiAutoFilled}</p>
            ) : null}
          </div>
        ) : null}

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
                  model: preset.defaultModel || draftSettings.model,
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
              list={modelOptions.length > 0 ? "ws-ai-model-options" : undefined}
              value={draftSettings.model}
              onChange={(e) => onPatchSettings({ model: e.target.value })}
              placeholder="deepseek-chat"
            />
            {modelOptions.length > 0 ? (
              <datalist id="ws-ai-model-options">
                {modelOptions.map((id) => (
                  <option key={id} value={id} />
                ))}
              </datalist>
            ) : null}
          </label>
        </div>

        <label className="ws-field">
          <span>API 密钥 (API Key)</span>
          <input
            type="password"
            autoComplete="off"
            value={draftKey}
            onChange={(e) => onDraftKeyChange(e.target.value)}
            placeholder={localSelected ? "本机服务通常无需密钥，可留空" : "sk-..."}
          />
        </label>

        <p className="ws-hint">
          {localSelected
            ? "当前为本机回环地址，通常无需填写密钥；点「保存设置」即可生效。"
            : "密钥单独存放于本机数据目录；浏览器体验模式仅在当前会话生效。"}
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

import { useEffect, useId, useMemo, useRef, useState } from "react";
import { AI_PROVIDER_PRESETS, findPresetById, type LocalAiService } from "../../domain/aiPresets";
import { requiresKey } from "../../domain/ingest";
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
  localAiServices?: LocalAiService[];
  localAiStatus?: "idle" | "scanning" | "done";
  localAiAutoFilled?: string | null;
  onRescanLocalAi?: () => void;
  onApplyLocalAi?: (service: LocalAiService) => void;
  /** 远端/本机拉取到的可用模型列表。 */
  fetchedModels?: string[];
  fetchedFreeModels?: string[];
  modelsStatus?: "idle" | "loading" | "ready" | "error";
  modelsError?: string | null;
  onRefreshModels?: (override?: { baseURL?: string; apiKey?: string }) => void;
}

/** 判断 URL 是否为本地端点（避免 `new URL("")` 抛错）。 */
function isLocalEndpoint(baseURL: string): boolean {
  try {
    return !!baseURL.trim() && !requiresKey(baseURL);
  } catch {
    return false;
  }
}

/** 设置页「AI 模型」分组：服务商预设、接口地址、可搜索模型选择框、密钥、连通性测试与本机探测。 */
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
  fetchedModels = [],
  fetchedFreeModels = [],
  modelsStatus = "idle",
  modelsError = null,
  onRefreshModels,
}: SettingsAiSectionProps) {
  const [dropdownOpen, setDropdownOpen] = useState(false);
  const [filterText, setFilterText] = useState("");
  const [highlightIndex, setHighlightIndex] = useState(0);
  const comboboxRef = useRef<HTMLDivElement>(null);
  const listboxId = useId();

  const matchedLocal = localAiServices.find((item) => item.baseURL === draftSettings.baseURL);
  const currentPreset = findPresetById(draftSettings.providerId || "deepseek");
  const localSelected = isLocalEndpoint(draftSettings.baseURL);

  const freeSet = useMemo(() => {
    const s = new Set<string>(fetchedFreeModels);
    for (const id of matchedLocal?.freeModels ?? []) s.add(id);
    return s;
  }, [fetchedFreeModels, matchedLocal]);

  // 模型候选优先级：实时拉取列表 > 已探测本机服务 > 服务商预设列表。
  const { options, sourceLabel } = useMemo(() => {
    if (fetchedModels.length > 0) {
      return { options: fetchedModels, sourceLabel: `已获取 ${fetchedModels.length} 个模型` };
    }
    if (matchedLocal && matchedLocal.models.length > 0) {
      return { options: matchedLocal.models, sourceLabel: `本机服务提供 ${matchedLocal.models.length} 个模型` };
    }
    const presetList = currentPreset?.availableModels ?? [];
    if (presetList.length > 0) {
      return {
        options: presetList,
        sourceLabel: localSelected || draftKey.trim()
          ? `当前为预设列表（${presetList.length} 个），可点右侧「刷新」拉取最新列表`
          : `当前为预设列表（${presetList.length} 个），填写 API 密钥后将自动获取完整列表`,
      };
    }
    return { options: [], sourceLabel: localSelected ? "点击「刷新」获取模型列表" : "填写 API 密钥后自动获取模型列表" };
  }, [fetchedModels, matchedLocal, currentPreset, localSelected, draftKey]);

  const filteredOptions = useMemo(() => {
    const q = filterText.trim().toLowerCase();
    if (!q) return options;
    return options.filter((id) => id.toLowerCase().includes(q));
  }, [options, filterText]);

  useEffect(() => {
    if (!dropdownOpen) return;
    const onPointerDown = (event: PointerEvent) => {
      if (comboboxRef.current && !comboboxRef.current.contains(event.target as Node | null)) {
        setDropdownOpen(false);
        setFilterText("");
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    return () => document.removeEventListener("pointerdown", onPointerDown);
  }, [dropdownOpen]);

  const pickModel = (id: string) => {
    onPatchSettings({ model: id });
    setDropdownOpen(false);
    setFilterText("");
  };

  return (
    <section data-group="ai" className="ws-settings-card">
      <div className="ws-settings-card-head">
        <div>
          <h2>AI 模型连接</h2>
          <p className="ws-hint">选择供应商并填写密钥后，自动拉取可用模型列表；用于素材提炼、问答与标签建议。</p>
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
                  model: preset.defaultModel || draftSettings.model,
                });
                onRefreshModels?.({ baseURL: preset.baseURL, apiKey: draftKey });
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

        <label className="ws-field">
          <span>接口地址 (Base URL)</span>
          <input
            type="text"
            value={draftSettings.baseURL}
            onChange={(e) => onPatchSettings({ baseURL: e.target.value })}
            placeholder="https://api.deepseek.com"
          />
        </label>

        <div className="ws-field ws-model-field" ref={comboboxRef}>
          <span id={`${listboxId}-label`}>模型名称</span>
          <div className="ws-model-input-row">
            <div className="ws-model-combobox">
              <input
                type="text"
                role="combobox"
                aria-labelledby={`${listboxId}-label`}
                aria-autocomplete="list"
                aria-expanded={dropdownOpen}
                aria-controls={listboxId}
                value={draftSettings.model}
                placeholder="选择或输入模型 ID"
                onFocus={() => {
                  if (options.length > 0) setDropdownOpen(true);
                }}
                onChange={(e) => {
                  const next = e.target.value;
                  onPatchSettings({ model: next });
                  setFilterText(next);
                  setHighlightIndex(0);
                  if (options.length > 0) setDropdownOpen(true);
                }}
                onKeyDown={(e) => {
                  if (e.key === "ArrowDown") {
                    e.preventDefault();
                    if (!dropdownOpen) {
                      setDropdownOpen(true);
                      setHighlightIndex(0);
                    } else if (filteredOptions.length > 0) {
                      setHighlightIndex((idx) => (idx + 1) % filteredOptions.length);
                    }
                  } else if (e.key === "ArrowUp") {
                    e.preventDefault();
                    if (dropdownOpen && filteredOptions.length > 0) {
                      setHighlightIndex((idx) => (idx - 1 + filteredOptions.length) % filteredOptions.length);
                    }
                  } else if (e.key === "Enter" && dropdownOpen && filteredOptions[highlightIndex]) {
                    e.preventDefault();
                    pickModel(filteredOptions[highlightIndex]);
                  } else if (e.key === "Escape" && dropdownOpen) {
                    e.preventDefault();
                    setDropdownOpen(false);
                    setFilterText("");
                  }
                }}
              />
              <button
                type="button"
                className="ws-model-chevron"
                aria-label="展开模型列表"
                aria-expanded={dropdownOpen}
                onClick={() => {
                  setFilterText("");
                  setDropdownOpen((prev) => !prev);
                }}
              >
                <Icon name="down" size={12} />
              </button>
            </div>
            {onRefreshModels ? (
              <button
                type="button"
                className="ws-bordered ws-model-refresh"
                aria-label="刷新模型列表"
                title="从当前供应商接口拉取可用模型列表"
                disabled={modelsStatus === "loading" || !draftSettings.baseURL.trim()}
                onClick={() => {
                  setFilterText("");
                  onRefreshModels({ baseURL: draftSettings.baseURL, apiKey: draftKey });
                }}
              >
                <Icon name="refresh" size={12} />
                <span>{modelsStatus === "loading" ? "获取中" : "刷新"}</span>
              </button>
            ) : null}
          </div>

          <div
            id={listboxId}
            className="ws-model-listbox"
            role="listbox"
            aria-label="可用模型列表"
            hidden={!dropdownOpen}
          >
            {filteredOptions.length === 0 ? (
              <div className="ws-model-empty">
                {options.length === 0 ? "暂无可选模型，请点右侧「刷新」或直接输入模型 ID" : "没有匹配的模型，按回车保留当前输入"}
              </div>
            ) : (
              filteredOptions.map((id, idx) => {
                const selected = draftSettings.model === id;
                const isFree = freeSet.has(id);
                return (
                  <button
                    key={id}
                    type="button"
                    role="option"
                    aria-selected={selected}
                    data-highlighted={idx === highlightIndex ? "true" : "false"}
                    className="ws-model-option"
                    onMouseEnter={() => setHighlightIndex(idx)}
                    onMouseDown={(e) => {
                      e.preventDefault();
                      pickModel(id);
                    }}
                  >
                    <span className="ws-model-option-id">{id}</span>
                    {isFree ? <span className="ws-model-option-tag">免费</span> : null}
                    {selected ? <Icon name="check" size={12} /> : null}
                  </button>
                );
              })
            )}
          </div>

          <span
            className="ws-model-meta"
            data-error={modelsStatus === "error" ? "true" : "false"}
            role={modelsStatus === "error" ? "alert" : undefined}
          >
            {modelsStatus === "loading"
              ? "正在从供应商获取模型列表…"
              : modelsStatus === "error" && modelsError
                ? `获取失败：${modelsError}`
                : sourceLabel}
          </span>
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
              <p className="ws-hint">未发现 magpie / Ollama / LM Studio / llama.cpp，仍可在上方手动填写。</p>
            ) : null}
            {localAiAutoFilled ? (
              <p className="ws-hint" role="status">{localAiAutoFilled}</p>
            ) : null}
          </div>
        ) : null}

        <div className="ws-local-ai-box">
          <SourceInsightPanel
            materials={materials}
            cards={cards}
            enabled={personalizationOn}
            onToggle={onTogglePersonalization}
          />
        </div>
      </div>
    </section>
  );
}

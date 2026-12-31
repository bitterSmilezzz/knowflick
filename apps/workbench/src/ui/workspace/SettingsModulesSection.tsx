import type { Dispatch, SetStateAction } from "react";
import { OFFICIAL_PLUGINS, PERMISSION_DESCRIPTIONS, type PluginSettingsMap } from "../../domain/pluginRegistry";
import { pluginEnabledIn, readPluginSettings, togglePluginIn } from "../../domain/pluginSettings";
import { AsrModelPanel } from "./AsrModelPanel";
import { Icon } from "./Icon";

export interface SettingsModulesSectionProps {
  rawSettings: Record<string, unknown>;
  draftPlugins: PluginSettingsMap;
  draftReviewEnabled: boolean;
  asrModel: string;
  setDraftPlugins: Dispatch<SetStateAction<PluginSettingsMap>>;
  setDraftReviewEnabled: (enabled: boolean) => void;
}

/** 设置页「功能模块与官方插件」区块。 */
export function SettingsModulesSection({
  rawSettings,
  draftPlugins,
  draftReviewEnabled,
  asrModel,
  setDraftPlugins,
  setDraftReviewEnabled,
}: SettingsModulesSectionProps) {
  return (
    <section data-group="modules" className="ws-settings-card">
      <div className="ws-settings-card-head">
        <Icon name="layers" size={15} />
        <div>
          <h2>功能模块与官方插件</h2>
          <p className="ws-hint">
            插件按清单声明权限后按需启用；关闭的插件不加载代码、不注册监听、不占用内存
          </p>
        </div>
      </div>

      <div className="ws-plugin-list">
        {OFFICIAL_PLUGINS.map((plugin) => {
          const enabled =
            plugin.id === "official-review-fsrs"
              ? draftReviewEnabled
              : pluginEnabledIn(
                  { ...rawSettings, plugins: { ...readPluginSettings(rawSettings), ...draftPlugins } },
                  plugin.id,
                  false,
                );
          const unavailable = plugin.availability !== "ready";
          return (
            <div className="ws-plugin-item" key={plugin.id} data-plugin={plugin.id}>
              <div className="ws-settings-row">
                <div className="ws-settings-label">
                  <strong>
                    {plugin.name}
                    {unavailable ? (
                      <em className="ws-plugin-badge" data-plugin-availability={plugin.availability}>
                        {plugin.availability === "needs-download" ? "需下载模型" : "待接入"}
                      </em>
                    ) : null}
                  </strong>
                  <span>{plugin.description}</span>
                  {plugin.availabilityNote ? (
                    <span className="ws-plugin-note">{plugin.availabilityNote}</span>
                  ) : null}
                  <span className="ws-plugin-perms">
                    {plugin.permissions.map((perm) => (
                      <em key={perm} title={PERMISSION_DESCRIPTIONS[perm]}>
                        {perm}
                      </em>
                    ))}
                  </span>
                </div>
                <div className="ws-settings-control">
                  <label className="ws-switch-label" aria-label={`启用${plugin.name}`}>
                    <input
                      type="checkbox"
                      role="switch"
                      aria-label={`启用${plugin.name}`}
                      aria-checked={enabled}
                      data-plugin-toggle={plugin.id}
                      className="ws-switch-input"
                      checked={enabled}
                      onChange={(e) => {
                        if (plugin.id === "official-review-fsrs") {
                          setDraftReviewEnabled(e.target.checked);
                        } else {
                          setDraftPlugins((prev) =>
                            togglePluginIn({ plugins: prev }, plugin.id, e.target.checked),
                          );
                        }
                      }}
                    />
                    <span className="ws-switch-slider" />
                  </label>
                </div>
              </div>
              {plugin.id === "official-speech-asr" ? (
                <div className="ws-plugin-subpanel">
                  <AsrModelPanel
                    model={asrModel}
                    onModelChange={(next) => {
                      setDraftPlugins((prev) => ({
                        ...prev,
                        "official-speech-asr": {
                          enabled: prev["official-speech-asr"]?.enabled ?? false,
                          preferences: {
                            ...(prev["official-speech-asr"]?.preferences ?? {}),
                            model: next,
                          },
                        },
                      }));
                    }}
                  />
                </div>
              ) : null}
            </div>
          );
        })}
      </div>
    </section>
  );
}

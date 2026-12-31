import type { AiSettings } from "../../domain/settings";
import { Icon } from "./Icon";

export interface SettingsAppearanceSectionProps {
  currentTheme: string;
  soundEffectsEnabled: boolean;
  onChangeTheme: (paperTheme: AiSettings["paperTheme"]) => void;
  onToggleSoundEffects: (enabled: boolean) => void;
}

/** 设置页「界面外观」分组：色彩主题与操作音效。 */
export function SettingsAppearanceSection({
  currentTheme,
  soundEffectsEnabled,
  onChangeTheme,
  onToggleSoundEffects,
}: SettingsAppearanceSectionProps) {
  return (
    <section data-group="appearance" className="ws-settings-card">
      <div className="ws-settings-card-head">
        <Icon name="settings" size={15} />
        <div>
          <h2>界面外观</h2>
          <p className="ws-hint">选择适合长时间阅读与整理的视觉模式</p>
        </div>
      </div>

      <div className="ws-settings-row">
        <div className="ws-settings-label">
          <strong>色彩主题</strong>
          <span>自适应系统深浅或固定一种模式</span>
        </div>
        <div className="ws-settings-control">
          <div className="ws-segmented-control" role="radiogroup" aria-label="界面外观选择">
            {(
              [
                ["SYSTEM", "跟随系统"],
                ["LIGHT", "浅色"],
                ["DARK", "深色"],
              ] as const
            ).map(([val, label]) => (
              <button
                key={val}
                type="button"
                role="radio"
                aria-checked={currentTheme === val}
                className={currentTheme === val ? "ws-seg-active" : ""}
                onClick={() => onChangeTheme(val)}
              >
                {label}
              </button>
            ))}
          </div>
          {/* Keep select in DOM for automation & accessibility */}
          <select
            className="ws-hidden-select"
            aria-label="主题外观"
            tabIndex={-1}
            value={currentTheme}
            onChange={(e) => onChangeTheme(e.target.value)}
          >
            <option value="SYSTEM">跟随系统</option>
            <option value="LIGHT">浅色</option>
            <option value="DARK">深色</option>
          </select>
        </div>
      </div>

      <div className="ws-settings-row">
        <div className="ws-settings-label">
          <strong>操作音效</strong>
          <span>复习评分时的轻提示音。与 Android 端共用同一个设置项</span>
        </div>
        <div className="ws-settings-control">
          <label className="ws-switch-label">
            <input
              type="checkbox"
              role="switch"
              aria-label="操作音效"
              aria-checked={soundEffectsEnabled}
              className="ws-switch-input"
              checked={soundEffectsEnabled}
              onChange={(e) => onToggleSoundEffects(e.target.checked)}
            />
            <span className="ws-switch-slider" />
          </label>
        </div>
      </div>
    </section>
  );
}

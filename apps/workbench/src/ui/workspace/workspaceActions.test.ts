import { describe, expect, it } from "vitest";
import { DEFAULT_ASR_MODEL } from "../../domain/asr";
import { kfBackupBytes, restoreKfBackup } from "../../domain/systemBackup";
import { parseSettings } from "../../domain/settings";
import { buildRestorePreviewLines, resolveBackupScopeWarning } from "./backupRestoreRunner";
import { resolveAsrModel } from "./mediaCaptureActions";

describe("workspace action helpers", () => {
  it("resolveAsrModel 优先读插件配置并回退默认模型", () => {
    expect(resolveAsrModel({})).toBe(DEFAULT_ASR_MODEL);
    expect(
      resolveAsrModel({
        plugins: {
          "official-speech-asr": {
            preferences: { model: "base" },
          },
        },
      }),
    ).toBe("base");
  });

  it("buildRestorePreviewLines 构造含格式版本、条数、设置与不可撤销提示的预览", () => {
    const bytes = kfBackupBytes([], [], parseSettings(null));
    const restored = restoreKfBackup(bytes);
    const warning = resolveBackupScopeWarning(restored);
    const lines = buildRestorePreviewLines("demo.kfbackup", restored, warning);
    expect(lines[0]).toContain("demo.kfbackup");
    expect(lines.some((l) => l.includes("笔记 0 篇") && l.includes("卡片 0 张"))).toBe(true);
    expect(lines[lines.length - 1]).toContain("不可撤销");
  });
});

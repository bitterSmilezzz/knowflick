/**
 * 设置页（批 2-C2 第十五步）。
 *
 * 为什么抽它：这一支原本在 Workspace 里内联了 64 行，其中有 10 个**就地构造的回调**
 * （备份到目录、WebDAV 上传、导出 Anki、导出备份、保存偏好…）。
 * 那正是 C2 结构目标要消掉的东西：页面逻辑长在路由里，Workspace 越来越厚。
 *
 * 边界（写清楚，避免下次又被搬回去）：
 *  · **状态归调用方**：dir / file / apiKey / cards / materials / reviewEnabled /
 *    口令与 MCP 开关都由 Workspace 持有——它们与别的页面共用，不能藏在这里。
 *  · **副作用的出口归调用方**：notice / error / navigate / exportBackup /
 *    exportCardsJsonForAndroid 以回调传入，本组件不决定「错误怎么显示」也不碰路由。
 *  · **设置页自己的动作留在这里**：备份组包、WebDAV 结果映射、Anki 导出都在本组件内，
 *    因为只有设置页需要它们；挪回 Workspace 等于让它替所有页面背这些依赖。
 *
 * props 类型从 `WorkspaceSettings` **type-only 取**，不手写第二份：
 * 手写的那份迟早漂移，而漂移方向通常是「组件加了参数、页壳没传」。
 */
import type { ComponentProps } from "react";
import { WorkspaceSettings } from "./WorkspaceSettings";
import { backupArchiveArgs, backupCompleteness, backupToDirectoryReceipt, backupVersion, collectBackupSnapshot, readCurrentSettings, webdavUploadResult } from "./backupCollect";
import { downloadAnkiTsv, downloadMarkdownVault } from "../../domain/markdownExport";
import { createKfBackupArchive } from "../../domain/systemBackup";
import {backupCopyToDirectory, webdavUploadBackup} from "../../shell/store";
import { inShell } from "../../shell/platform";

type SettingsProps = ComponentProps<typeof WorkspaceSettings>;

/** 调用方持有、本组件只读的状态。 */
type SettingsState = Pick<
  SettingsProps,
  "dir" | "file" | "apiKey" | "reviewEnabled" | "materials" | "cards" | "backupPassphrase" | "mcpServerEnabled"
>;

export type SettingsPageProps = SettingsState & {
  /** 保存偏好（同时更新 file 与 apiKey）。 */
  onSave: SettingsProps["onSave"];
  onBackupPassphraseChange?: SettingsProps["onBackupPassphraseChange"];
  /** 返回列表（由 Workspace 决定回哪一页，本组件不碰路由）。 */
  onBack: () => void;
  /** 触发整库恢复的文件选择——input 的 ref 在 Workspace 手里。 */
  onPickRestoreFile: () => void;
  /** 导出备份（壳内走原生保存框；浏览器模式无入口）。 */
  onExportBackup: () => void;
  /** 导出与安卓同格式的 cards.json。 */
  onExportCardsJson?: () => void;
  /** 副作用的唯一出口：成功提示与错误提示。 */
  notify: {
    notice: (text: string) => void;
    error: (text: string) => void;
  };
};

export function SettingsPage({
  dir, file, apiKey, reviewEnabled, materials, cards, backupPassphrase, mcpServerEnabled,
  onSave, onBackupPassphraseChange, onBack, onPickRestoreFile, onExportBackup, onExportCardsJson, notify,
}: SettingsPageProps) {
  return (
    <WorkspaceSettings
      dir={dir}
      file={file}
      apiKey={apiKey}
      reviewEnabled={reviewEnabled}
      materials={materials}
      cards={cards}
      onSave={onSave}
      onBack={onBack}
      onExportMarkdown={() => downloadMarkdownVault(materials, cards)}
      onExportKfBackup={onExportBackup}
      onRestoreKfBackup={onPickRestoreFile}
      onBackupToDirectory={inShell() ? () => {
        void (async () => {
          // 挑目录（dialog 插件）——用户自选存储，无我方云依赖（R3 第一步）
          const { open } = await import("../../shell/bridge/dialog");
          const selected = await open({ multiple: false, directory: true });
          if (typeof selected !== "string") return;
          const [snapshot, currentFile] = await Promise.all([collectBackupSnapshot(dir), readCurrentSettings(dir)]);
          const archive = createKfBackupArchive(...backupArchiveArgs(snapshot, currentFile));
          const result = await backupCopyToDirectory(selected, archive);
          const gaps = backupCompleteness(snapshot);
          notify.notice(
            backupToDirectoryReceipt({
              fileName: result.fileName, bytes: result.bytes, sha256: result.sha256,
              gaps, version: backupVersion(snapshot),
            })
          );
        })().catch((err) => notify.error(`备份到目录失败：${err instanceof Error ? err.message : String(err)}`));
      } : undefined}
      onWebdavUpload={inShell() ? async (target) => {
        // 后端自己从库里组包并（按口令）加密——备份字节不经过 WebView。
        // 前端只算「这次备份是不是完整」的说明，与实际上传对象同源同版本。
        const [snapshot] = await Promise.all([collectBackupSnapshot(dir)]);
        const gaps = backupCompleteness(snapshot);
        const result = await webdavUploadBackup(target.url, target.username || null, target.password || null, target.passphrase || null, target.remember);
        // 版本用**后端上报的**——那是从真正传上去的包里读出来的；前端算的只是兜底。
        return webdavUploadResult(result, gaps, backupVersion(snapshot));
      } : undefined}
      backupPassphrase={backupPassphrase}
      onBackupPassphraseChange={onBackupPassphraseChange}
      onExportCardsJson={onExportCardsJson}
      onExportAnkiTsv={() => {
        // Anki 词表是纯文本，浏览器里也能直接下载。
        downloadAnkiTsv(cards);
        notify.notice(`已导出 ${cards.length} 张卡片的 Anki 词表 (.tsv)`);
      }}
      mcpServerEnabled={mcpServerEnabled}
    />
  );
}

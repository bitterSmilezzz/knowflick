import type { MutableRefObject } from "react";
import { BACKUP_BROWSER_FORMAT_GAP, BACKUP_V11_FORMAT_GAP } from "../../domain/systemBackup";
import { inShell } from "../../shell/platform";
import { confirmDialog } from "./AppDialog";
import { webdavBackupReceipt } from "./backupCollect";
import { DesktopOnlyHint } from "./DesktopOnlyHint";
import { SettingsSyncSection, type SyncConflictItem, type SyncDeviceItem } from "./SettingsSyncSection";

export interface SettingsDataSectionProps {
  dir: string;
  onExportMarkdown?: () => void;
  onExportAnkiTsv?: () => void;
  onExportKfBackup?: () => void;
  onBackupToDirectory?: () => void;
  onWebdavUpload?: (input: { url: string; username: string; password: string; remember: boolean; passphrase: string }) => Promise<{ fileName: string; sha256: string; bytes: number; gaps: string[]; version?: number; encrypted?: boolean }>;
  onRestoreKfBackup?: () => void;
  onExportCardsJson?: () => void;
  webdavReady: boolean;
  webdavBusy: boolean;
  webdavUrl: string;
  webdavUser: string;
  webdavPass: string;
  webdavRemember: boolean;
  webdavEncrypt: boolean;
  webdavMessage: string;
  backupPassphrase?: string;
  setWebdavBusy: (busy: boolean) => void;
  setWebdavMessage: (message: string) => void;
  setWebdavUrl: (value: string) => void;
  setWebdavUser: (value: string) => void;
  setWebdavPass: (value: string) => void;
  setWebdavRemember: (value: boolean) => void;
  setWebdavEncrypt: (value: boolean) => void;
  onBackupPassphraseChange?: (value: string) => void;
  syncPassphrase: string;
  syncPassphraseDraft: string;
  onSyncPassphraseDraftChange: (value: string) => void;
  onSaveSyncPassphrase: () => void;
  onClearSyncPassphrase: () => void;
  onRunSyncNow: () => void;
  onResealRemote: () => void;
  onRefreshSyncState: () => void;
  androidImportBusy: boolean;
  onImportFromAndroid: () => void;
  syncMessage: string;
  syncConflicts: SyncConflictItem[];
  conflictTitles: MutableRefObject<Map<string, string>>;
  conflictDrafts: MutableRefObject<Map<string, string>>;
  onResolveSyncConflict: (id: string, resolution: "keep_local" | "keep_remote" | "merged", body?: string, title?: string) => void;
  syncDevices: SyncDeviceItem[];
  onRevokeSyncDevice: (deviceId: string) => void;
  syncSnapshots: string[];
  syncSnapshotBusy: boolean;
  onRestoreMergeSnapshot: (path: string) => void;
}

/** 设置页「数据主权与开放导出」区块（导出、WebDAV 单向备份、恢复与双向同步）。 */
export function SettingsDataSection({
  dir,
  onExportMarkdown,
  onExportAnkiTsv,
  onExportKfBackup,
  onBackupToDirectory,
  onWebdavUpload,
  onRestoreKfBackup,
  onExportCardsJson,
  webdavReady,
  webdavBusy,
  webdavUrl,
  webdavUser,
  webdavPass,
  webdavRemember,
  webdavEncrypt,
  webdavMessage,
  backupPassphrase,
  setWebdavBusy,
  setWebdavMessage,
  setWebdavUrl,
  setWebdavUser,
  setWebdavPass,
  setWebdavRemember,
  setWebdavEncrypt,
  onBackupPassphraseChange,
  syncPassphrase,
  syncPassphraseDraft,
  onSyncPassphraseDraftChange,
  onSaveSyncPassphrase,
  onClearSyncPassphrase,
  onRunSyncNow,
  onResealRemote,
  onRefreshSyncState,
  androidImportBusy,
  onImportFromAndroid,
  syncMessage,
  syncConflicts,
  conflictTitles,
  conflictDrafts,
  onResolveSyncConflict,
  syncDevices,
  onRevokeSyncDevice,
  syncSnapshots,
  syncSnapshotBusy,
  onRestoreMergeSnapshot,
}: SettingsDataSectionProps) {
  return (
    <section data-group="data" className="ws-settings-card">
      <div className="ws-settings-card-head">
        <div>
          <h2>数据与同步</h2>
          <p className="ws-hint">导出通用格式备份、恢复本机存档或配置 WebDAV 多端同步。</p>
        </div>
      </div>

      <div className="ws-settings-body">
        <div className="ws-settings-action-list">
          <div className="ws-settings-action-row">
            <div className="ws-settings-label">
              <strong>导出备份包 (.kfbackup)</strong>
              <span>包含素材、卡片、笔记、设置与知识库关系</span>
            </div>
            <button type="button" className="ws-bordered" data-action="export-kfbackup" onClick={onExportKfBackup}>
              导出备份包
            </button>
          </div>
          <div className="ws-settings-action-row">
            <div className="ws-settings-label">
              <strong>导出 Markdown 知识库</strong>
              <span>带 Frontmatter 分目录输出，可直接用 Obsidian 打开</span>
            </div>
            <button type="button" className="ws-bordered" onClick={onExportMarkdown}>
              导出 Markdown
            </button>
          </div>
          <div className="ws-settings-action-row">
            <div className="ws-settings-label">
              <strong>导出 Anki 词表 (.tsv)</strong>
              <span>正面主张 / 背面解析 / 分类，可直接导入 Anki</span>
            </div>
            <button type="button" className="ws-bordered" data-action="export-anki-tsv" onClick={onExportAnkiTsv}>
              导出 Anki
            </button>
          </div>
          <div className="ws-settings-action-row">
            <div className="ws-settings-label">
              <strong>从备份包恢复</strong>
              <span>合并恢复保留同标识本地内容并报告冲突；含设置时替换当前设置</span>
            </div>
            <button
              type="button"
              className="ws-bordered"
              data-action="restore-kfbackup"
              onClick={() => {
                void (async () => {
                  if (!(await confirmDialog({
                    title: "从备份包恢复？",
                    message: "合并恢复会保留同标识的本地内容并报告冲突，但备份里带了设置会替换当前设置。此操作不可撤销。",
                    confirmLabel: "选择备份包",
                    destructive: true,
                  }))) return;
                  onRestoreKfBackup?.();
                })();
              }}
            >
              从备份包恢复…
            </button>
          </div>
          {onBackupToDirectory ? (
            <div className="ws-settings-action-row">
              <div className="ws-settings-label">
                <strong>备份到指定目录</strong>
                <span>生成带日期序号的快照文件与 SHA-256 校验文件</span>
              </div>
              <button type="button" className="ws-bordered" data-action="backup-to-directory" onClick={onBackupToDirectory}>
                选择目录…
              </button>
            </div>
          ) : null}
          {onExportCardsJson ? (
            <div className="ws-settings-action-row">
              <div className="ws-settings-label">
                <strong>导出 cards.json</strong>
                <span>与 Android 端共用同一份线格式</span>
              </div>
              <button type="button" className="ws-bordered" data-action="export-cards-json" onClick={onExportCardsJson}>
                导出 JSON
              </button>
            </div>
          ) : null}
        </div>
        {!onExportCardsJson ? (
          <DesktopOnlyHint text="导出 cards.json 需要桌面客户端（浏览器体验没有本地文件系统）。" />
        ) : null}
        {onWebdavUpload ? (
          <div className="mail-section" data-section="webdav">
            <div className="mail-section-heading"><h3>WebDAV 备份目标</h3></div>
            <div className="ws-settings-webdav-grid">
              <label className="ws-field">
                <span>服务器地址（如 https://dav.example.com/knowflick）</span>
                <input
                  aria-label="WebDAV 地址"
                  placeholder="https://你的服务/目录"
                  value={webdavUrl}
                  onChange={(e) => setWebdavUrl(e.target.value)}
                />
              </label>
              <div className="ws-settings-webdav-pair">
                <label className="ws-field">
                  <span>用户名</span>
                  <input aria-label="WebDAV 用户名" value={webdavUser} onChange={(e) => setWebdavUser(e.target.value)} />
                </label>
                <label className="ws-field">
                  <span>应用密码</span>
                  <input type="password" aria-label="WebDAV 应用密码" disabled={!webdavReady || webdavBusy} value={webdavPass} onChange={(e) => setWebdavPass(e.target.value)} />
                </label>
              </div>
              <label className="ws-settings-inline-check">
                <input type="checkbox" checked={webdavRemember} disabled={!webdavReady || webdavBusy} onChange={(e) => setWebdavRemember(e.target.checked)} />
                <span>上传成功后在本机记住应用密码</span>
              </label>
              <label className="ws-settings-inline-check">
                <input
                  type="checkbox"
                  aria-label="上传前用口令加密"
                  checked={webdavEncrypt}
                  onChange={(e) => setWebdavEncrypt(e.target.checked)}
                />
                <span>上传前用口令加密</span>
              </label>
              {webdavEncrypt ? (
                <label className="ws-field">
                  <span>备份口令（不保存，忘记就解不开）</span>
                  <input
                    type="password"
                    aria-label="备份口令"
                    value={backupPassphrase ?? ""}
                    onChange={(e) => onBackupPassphraseChange?.(e.target.value)}
                  />
                </label>
              ) : null}
              <div className="ws-probe-row">
                <button
                  type="button"
                  className="ws-bordered"
                  data-action="webdav-upload"
                  disabled={webdavBusy || !webdavReady || !webdavUrl.trim()}
                  onClick={() => {
                    setWebdavBusy(true);
                    setWebdavMessage("");
                    void (async () => {
                      try {
                        const result = await onWebdavUpload({
                          url: webdavUrl.trim(),
                          username: webdavUser.trim(),
                          password: webdavPass,
                          remember: webdavRemember,
                          passphrase: webdavEncrypt ? (backupPassphrase ?? "") : "",
                        });
                        setWebdavMessage(webdavBackupReceipt(result));
                      } catch (err) {
                        setWebdavMessage(`上传失败：${err instanceof Error ? err.message : String(err)}`);
                      } finally {
                        setWebdavBusy(false);
                      }
                    })();
                  }}
                >
                  {webdavBusy ? "上传中…" : "备份到 WebDAV…"}
                </button>
                {webdavMessage ? <span className="ws-hint" role="status">{webdavMessage}</span> : null}
              </div>
              {!webdavReady ? <p className="ws-hint">正在读取本机凭据…</p> : null}
              <p className="ws-hint">
                这是单向备份（每次上传一个新的版本化快照），不是双向同步；
                地址与用户名随设置保存。勾选记住后，应用密码在上传成功时存入本机凭据文件。
              </p>
            </div>
          </div>
        ) : null}
        <SettingsSyncSection
          dir={dir}
          webdavReady={webdavReady}
          webdavBusy={webdavBusy}
          syncPassphrase={syncPassphrase}
          syncPassphraseDraft={syncPassphraseDraft}
          onSyncPassphraseDraftChange={onSyncPassphraseDraftChange}
          onSaveSyncPassphrase={onSaveSyncPassphrase}
          onClearSyncPassphrase={onClearSyncPassphrase}
          onRunSyncNow={onRunSyncNow}
          onResealRemote={onResealRemote}
          onRefreshSyncState={onRefreshSyncState}
          androidImportBusy={androidImportBusy}
          onImportFromAndroid={onImportFromAndroid}
          syncMessage={syncMessage}
          syncConflicts={syncConflicts}
          conflictTitles={conflictTitles}
          conflictDrafts={conflictDrafts}
          onResolveSyncConflict={onResolveSyncConflict}
          syncDevices={syncDevices}
          onRevokeSyncDevice={onRevokeSyncDevice}
          syncSnapshots={syncSnapshots}
          syncSnapshotBusy={syncSnapshotBusy}
          onRestoreMergeSnapshot={onRestoreMergeSnapshot}
        />
        <details className="ws-adv">
          <summary>查看备份与导出格式说明</summary>
          <p className="ws-hint" style={{ margin: "8px 0 0" }}>
            Markdown 归档带 YAML Frontmatter，按分类与收件箱分目录，可直接在 Obsidian 打开；
            .kfbackup 包含素材、卡片、设置、认知产物、笔记当前版本与知识库关系。桌面 v10 前置快照齐全时包含搜索历史，v11 还包含回收站；浏览器 v12 分支包含最近搜索历史，不含桌面项目、目标、画像、逐次复习、订阅、邮箱和回收站数据。搜索词、订阅名称及邮箱地址、用户名、服务器、文件夹和邮件标识可能含私人信息；带查询参数、片段或账号密码的订阅地址不会入包。邮箱密码和可能含服务器内容的错误文本不会迁移，恢复后需重新输入密码；已启用的订阅和邮箱自动同步可能联网。被排除的记录和素材缺口会写入回执。恢复会替换当前设置；同标识的不同素材、卡片及桌面产物会保留本地内容并报告冲突。{inShell() ? BACKUP_V11_FORMAT_GAP : BACKUP_BROWSER_FORMAT_GAP}，不能作为完整备份。新包最高采用桌面 v11 或浏览器 v12 格式，旧版工作台无法恢复。「备份到指定目录」生成带日期序号的文件与 SHA-256 校验文件（这是备份，不是双向同步）；
            cards.json 是与安卓端同一份线格式，拷过去就能打开；
            .tsv 是 Anki 可直接导入的词表（正面主张 / 背面解析 / 分类）。
          </p>
        </details>
      </div>
    </section>
  );
}

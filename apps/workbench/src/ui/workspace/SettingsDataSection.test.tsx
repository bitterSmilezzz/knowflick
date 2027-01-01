import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { SettingsDataSection } from "./SettingsDataSection";

const baseProps = {
  dir: "/tmp/kf-test",
  webdavReady: true,
  webdavBusy: false,
  webdavUrl: "https://dav.example.com/kf",
  webdavUser: "alice",
  webdavPass: "",
  webdavRemember: false,
  webdavEncrypt: true,
  webdavMessage: "已上传",
  backupPassphrase: "",
  setWebdavBusy: vi.fn(),
  setWebdavMessage: vi.fn(),
  setWebdavUrl: vi.fn(),
  setWebdavUser: vi.fn(),
  setWebdavPass: vi.fn(),
  setWebdavRemember: vi.fn(),
  setWebdavEncrypt: vi.fn(),
  onBackupPassphraseChange: vi.fn(),
  syncPassphrase: "",
  syncPassphraseDraft: "",
  onSyncPassphraseDraftChange: vi.fn(),
  onSaveSyncPassphrase: vi.fn(),
  onClearSyncPassphrase: vi.fn(),
  onRunSyncNow: vi.fn(),
  onResealRemote: vi.fn(),
  onRefreshSyncState: vi.fn(),
  androidImportBusy: false,
  onImportFromAndroid: vi.fn(),
  syncMessage: "",
  syncConflicts: [],
  conflictTitles: { current: new Map<string, string>() },
  conflictDrafts: { current: new Map<string, string>() },
  onResolveSyncConflict: vi.fn(),
  syncDevices: [],
  onRevokeSyncDevice: vi.fn(),
  syncSnapshots: [],
  syncSnapshotBusy: false,
  onRestoreMergeSnapshot: vi.fn(),
};

describe("SettingsDataSection 行内操作列表与 WebDAV", () => {
  it("桌面端渲染导出/恢复行、目录备份、cards.json 与 WebDAV 加密口令", () => {
    const html = renderToStaticMarkup(
      <SettingsDataSection
        {...baseProps}
        onExportKfBackup={vi.fn()}
        onExportMarkdown={vi.fn()}
        onExportAnkiTsv={vi.fn()}
        onRestoreKfBackup={vi.fn()}
        onBackupToDirectory={vi.fn()}
        onExportCardsJson={vi.fn()}
        onWebdavUpload={vi.fn()}
      />,
    );
    expect(html).toContain("ws-settings-action-list");
    expect(html).toContain("导出备份包");
    expect(html).toContain("导出 Markdown");
    expect(html).toContain("导出 Anki");
    expect(html).toContain("从备份包恢复");
    expect(html).toContain("选择目录…");
    expect(html).toContain("导出 JSON");
    expect(html).toContain('aria-label="WebDAV 地址"');
    expect(html).toContain('aria-label="备份口令"');
    expect(html).toContain("已上传");
  });

  it("浏览器模式隐藏桌面专属项并显示提示", () => {
    const html = renderToStaticMarkup(<SettingsDataSection {...baseProps} webdavReady={false} />);
    expect(html).toContain("导出 cards.json 需要桌面客户端");
    expect(html).not.toContain("ws-settings-webdav-grid");
  });
});

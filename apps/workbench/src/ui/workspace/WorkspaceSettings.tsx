import { useState, useEffect, useRef, type FormEvent } from "react";
import { normalizePaperTheme, personalizationEnabled, setPersonalization, type SettingsFile, type AiSettings } from "../../domain/settings";
import { AI_PROVIDER_PRESETS, findPresetById } from "../../domain/aiPresets";
import { probeConnection } from "../../domain/aiChat";
import { OFFICIAL_PLUGINS, PERMISSION_DESCRIPTIONS } from "../../domain/pluginRegistry";
import { pluginEnabledIn, readPluginSettings, togglePluginIn, writePluginSettings } from "../../domain/pluginSettings";
import { McpGrantPanel } from "./McpGrantPanel";
import { AttachmentIndexPanel } from "./AttachmentIndexPanel";
import { OCRBackfillPanel } from "./OCRBackfillPanel";
import { PropertySchemaPanel } from "./PropertySchemaPanel";
import { TagTreePanel } from "./TagTreePanel";
import { ViewsPanel } from "./ViewsPanel";
import { NoteTypesPanel } from "./NoteTypesPanel";
import { NoteFilterPanel } from "./NoteFilterPanel";
import { SnapshotUsagePanel } from "./SnapshotUsagePanel";
import { DEFAULT_ASR_MODEL } from "../../domain/asr";
import { AsrModelPanel } from "./AsrModelPanel";
import { LocalEmbedPanel } from "./LocalEmbedPanel";
import { VectorIndexPanel } from "./VectorIndexPanel";
import { TaskQueuePanel } from "./TaskQueuePanel";
import { readSyncPassphrase, readWebdavCredential, syncRepushAll, writeSyncPassphrase, type RawMaterial } from "../../shell/store";
import { inShell } from "../../shell/platform";
import type { KnowledgeCard } from "../../domain/card";
import { SourceInsightPanel } from "./SourceInsightPanel";
import { Icon } from "./Icon";
import { DesktopOnlyHint } from "./DesktopOnlyHint";
import { invoke } from "../../shell/bridge/invoke";
import { importAndroidNotes, syncListConflicts, syncListDevices, syncListSnapshots, syncRestoreMergeSnapshot, syncResolveConflictWithBody, syncRevokeDevice, syncRun, type SyncConflictInfo, type SyncDeviceInfo } from "../../shell/store";
import { DisplacedRevisionsPanel } from "./DisplacedRevisionsPanel";
import { open } from "../../shell/bridge/dialog";
import { readTextFile } from "../../shell/store";
import { androidImportMessage } from "./androidImportMessage";
import { conflictPair } from "./syncConflictSummary";
import { userError } from "./userError";
import { webdavBackupReceipt } from "./backupCollect";
import { BACKUP_BROWSER_FORMAT_GAP, BACKUP_V11_FORMAT_GAP } from "../../domain/systemBackup";
import { appVersion } from "../../shell/bridge/app";
import { BusyLabel } from "./BusyLabel";
import { connectorStatusLabels, filterSettingSections, SettingsNav } from "./SettingsNav";

export interface WorkspaceSettingsProps {
  dir: string;
  file: SettingsFile;
  apiKey: string;
  reviewEnabled: boolean;
  materials: RawMaterial[];
  cards: KnowledgeCard[];
  onSave: (file: SettingsFile, key: string, reviewEnabled: boolean) => Promise<void>;
  onBack: () => void;
  onExportMarkdown?: () => void;
  onExportKfBackup?: () => void;
  onRestoreKfBackup?: () => void;
  /** 导出与安卓同格式的 cards.json（跨端契约）。 */
  onExportCardsJson?: () => void;
  /** 导出 Anki TSV（与安卓端同格式，可直接导入 Anki）。 */
  onExportAnkiTsv?: () => void;
  /** R3：备份到指定目录（版本化文件名 + SHA-256，挑目录的对话框在此触发）。 */
  onBackupToDirectory?: () => void;
  /** R3：上传备份包到 WebDAV（组包与导出同语义；返回文件名/SHA-256/大小）。 */
  onWebdavUpload?: (target: { url: string; username: string; password: string; passphrase: string; remember: boolean }) => Promise<{ fileName: string; sha256: string; bytes: number; gaps: string[]; version?: number; encrypted?: boolean }>;
  /** R3：备份口令（上传前加密与恢复解密共用）。口令不落盘，只在本次会话里有效。 */
  backupPassphrase?: string;
  onBackupPassphraseChange?: (value: string) => void;
  /** T09/KF-012：MCP 模块是否启用（关闭时设置页如实说明外部连接会被阻断）。 */
  mcpServerEnabled?: boolean;
}

export function WorkspaceSettings({
  dir,
  file,
  apiKey,
  reviewEnabled,
  materials,
  cards,
  onSave,
  onBack,
  onExportMarkdown,
  onExportKfBackup,
  onRestoreKfBackup,
  onBackupToDirectory,
  onWebdavUpload,
  backupPassphrase,
  onBackupPassphraseChange,
  onExportCardsJson,
  onExportAnkiTsv,
  mcpServerEnabled,
}: WorkspaceSettingsProps) {
  const [draftSettings, setDraftSettings] = useState<AiSettings>(file.settings);
  const [draftKey, setDraftKey] = useState(apiKey);
  const [draftReviewEnabled, setDraftReviewEnabled] = useState(reviewEnabled);
  const [draftPlugins, setDraftPlugins] = useState(() =>
    readPluginSettings(file.raw)
  );
  const [settingsQuery, setSettingsQuery] = useState("");
  // R3 WebDAV：非敏感配置存 settings.raw.sync，应用密码存独立凭据文件
  // （与 apiKey 同模式——不进 settings.json、不进任何导出格式）。
  const sync = (file.raw.sync ?? {}) as { webdavUrl?: string; webdavUser?: string };
  const [webdavUrl, setWebdavUrl] = useState(sync.webdavUrl ?? "");
  const [webdavUser, setWebdavUser] = useState(sync.webdavUser ?? "");
  const [webdavPass, setWebdavPass] = useState("");
  const [webdavBusy, setWebdavBusy] = useState(false);
  const [webdavMessage, setWebdavMessage] = useState("");
  // 同步（P3）：与 WebDAV 共用地址与账号配置，但语义是双向合并，状态单独持有。
  const [syncMessage, setSyncMessage] = useState("");
  // 同步通道加密口令（P3-3）：与 WebDAV 凭据分开存，读到空串表示未启用加密。
  const [syncPassphrase, setSyncPassphrase] = useState("");
  const [syncPassphraseDraft, setSyncPassphraseDraft] = useState("");
  const [syncConflicts, setSyncConflicts] = useState<SyncConflictInfo[]>([]);
  const [syncDevices, setSyncDevices] = useState<SyncDeviceInfo[]>([]);
  const [syncSnapshots, setSyncSnapshots] = useState<string[]>([]);
  const [syncSnapshotBusy, setSyncSnapshotBusy] = useState(false);
  // 每条冲突的合并草稿。用 ref 而不是 state：输入时不该重渲染整个设置页，
  // 但这意味着**只能读到最后一次输入**——按钮点击时才取值，够用。
  const conflictDrafts = useRef(new Map<string, string>());
  const conflictTitles = useRef(new Map<string, string>());

  /** 刷新同步状态：冲突、设备、可回退快照三样一起取。 */
  const refreshSyncState = async () => {
    if (!inShell()) return;
    try {
      const [conflicts, devices, snapshots] = await Promise.all([
        syncListConflicts(dir),
        syncListDevices(dir),
        syncListSnapshots(dir),
      ]);
      setSyncConflicts(conflicts);
      setSyncDevices(devices);
      setSyncSnapshots(snapshots);
    } catch (err) {
      setSyncMessage(userError(err));
    }
  };

  const restoreMergeSnapshot = async (snapshotPath: string) => {
    if (!inShell()) {
      setSyncMessage("回退合并快照只在桌面工作台可用");
      return;
    }
    const base = snapshotPath.split(/[/\\]/).pop() ?? snapshotPath;
    if (!window.confirm(`用快照「${base}」覆盖本库备份里出现的笔记与素材？合并后新建的本地行不会删除；未出现在快照里的卡片等不会动。`)) return;
    setSyncSnapshotBusy(true);
    setSyncMessage("");
    try {
      const counts = await syncRestoreMergeSnapshot(snapshotPath, dir);
      setSyncMessage(`已回退到合并前：笔记 ${counts.notes} 篇、素材 ${counts.materials} 条、历史修订 ${counts.revisions} 行。`);
      await refreshSyncState();
    } catch (err) {
      setSyncMessage(userError(err, "回退合并快照失败"));
    } finally {
      setSyncSnapshotBusy(false);
    }
  };

  /** 跑一次同步。回执要能看出「拉到了什么、推出去了什么」，不能只说成功。 */
  /**
   * 保存同步口令。空输入 = **不修改**（避免误点把已设的口令清掉）；
   * 关闭加密是独立动作（clearSyncPassphrase），因为后果不同（远端密文将无法解密）。
   */
  const saveSyncPassphrase = async () => {
    if (!inShell()) return;
    const value = syncPassphraseDraft.trim();
    if (!value) {
      setSyncMessage("口令不能为空；如要关闭加密，请点「关闭通道加密」。");
      return;
    }
    try {
      await writeSyncPassphrase(dir, value);
      setSyncPassphrase(value);
      setSyncPassphraseDraft("");
      // 不能说「重新上传同名分片后即变成密文」——引擎 Push 见到同名对象就 Skip，
      // 同名分片永远不会被重传，那句话在当前逻辑下不成立。
      setSyncMessage("已保存同步口令。新推送的分片以密文上行；远端已有的明文分片仍可读，改动后会以新版本号上传为密文（边读边迁）。要让远端已有的明文一次全部变成密文，点下面的「加密远端已有分片」——它就地覆盖，不只覆盖本机推过的那些。");
    } catch (err) {
      setSyncMessage("保存同步口令失败：" + userError(err));
    }
  };

  /** 关闭通道加密（写空口令），回到明文兼容。 */
  const clearSyncPassphrase = async () => {
    if (!inShell()) return;
    try {
      await writeSyncPassphrase(dir, "");
      setSyncPassphrase("");
      setSyncMessage("已关闭通道加密：同步回到明文上行。远端已有的密文分片将无法解密，请先确认没有其他设备依赖该口令。");
    } catch (err) {
      setSyncMessage("关闭通道加密失败：" + userError(err));
    }
  };

  /**
   * 「加密远端已有分片」：把远端**已经存在**的明文分片就地加密（同名覆盖）。
   *
   * 为什么不是「重推本机内容」：分片名由内容与来源设备共同决定，
   * 本机重新生成只能覆盖本机推过的那一个；别的设备传的、历史修订传的天然覆盖不了。
   * 走远端就地加密才能一次覆盖全部——这也是唯一能兑现「服务端只见密文」的做法。
   */
  const resealRemote = async () => {
    if (!inShell()) return;
    // 没有口令时后端会拒绝（加密后自己也读不回来），这里也先挡一下，省一次往返。
    if (!syncPassphrase) {
      setSyncMessage("请先设置同步口令——没有口令无法加密，加完也读不回来。");
      return;
    }
    setWebdavBusy(true);
    setSyncMessage("正在加密远端已有分片…");
    try {
      const receipt = await syncRepushAll(webdavUrl, webdavUser, webdavPass, dir);
      setSyncMessage(
        `已加密远端已有分片：远端共 ${receipt.shardObjects} 个分片，本次加密 ${receipt.sealed} 个` +
          `${receipt.alreadySealed > 0 ? `，${receipt.alreadySealed} 个本就是密文（跳过）` : ""}` +
          `${receipt.failed > 0 ? `，${receipt.failed} 个失败，可再点一次重试` : ""}` +
          // 目录里的非分片文件原样没碰：说清楚，否则用户会以为「全目录都加密了」。
          `${receipt.notShards > 0 ? `；另有 ${receipt.notShards} 个非同步分片文件保持原样` : ""}`
      );
      await refreshSyncState();
    } catch (err) {
      setSyncMessage(userError(err));
    } finally {
      setWebdavBusy(false);
    }
  };

  const runSyncNow = async () => {
    if (!inShell()) {
      setSyncMessage("同步只在桌面工作台可用");
      return;
    }
    setWebdavBusy(true);
    setSyncMessage("正在同步…");
    try {
      const receipt = await syncRun(webdavUrl, webdavUser, webdavPass, dir);
      setSyncMessage(
        `同步完成：应用远端 ${receipt.pulled.applied} 条、跳过 ${receipt.pulled.skipped} 条、冲突 ${receipt.pulled.conflicts} 条；` +
        `推送 ${receipt.pushed.uploaded} 条、跳过 ${receipt.pushed.skipped} 条` +
        `${receipt.backfilled ? `；本次纳入 ${receipt.backfilled} 条既有内容` : ""}` +
        // 「边读边迁」唯一的可行动信号：远端还有明文分片，用户才知道加密尚未对所有内容生效。
        `${receipt.plainShards > 0 ? `；其中 ${receipt.plainShards} 个旧明文分片仍可读，改动后将按密文上传` : ""}`
      );
      await refreshSyncState();
    } catch (err) {
      setSyncMessage(userError(err));
    } finally {
      setWebdavBusy(false);
    }
  };

  // 冲突处理必须真的动内容：keep_remote 采纳远端、merged 写入合并后的正文。
  // 「只标记已处理」会让冲突从列表里消失而内容没变——那是假动作，所以默认不走那条。
  const resolveSyncConflict = async (id: string, resolution: "keep_local" | "keep_remote" | "merged", mergedBody = "", mergedTitle = "") => {
    try {
      if (resolution === "keep_local") {
        await syncResolveConflictWithBody(id, "keep_local", "", "", dir);
      } else {
        if (resolution === "merged" && !mergedBody.trim()) {
          setSyncMessage("请先把两端的正文并成一份再点「已人工合并」；空着提交等于只把冲突藏起来。");
          return;
        }
        await syncResolveConflictWithBody(id, resolution, mergedTitle, mergedBody, dir);
      }
      await refreshSyncState();
    } catch (err) {
      setSyncMessage(userError(err));
    }
  };

  /** 从安卓导入：选两份 JSON 后走专用恢复写入，回执分五类报。 */
  const [androidImportBusy, setAndroidImportBusy] = useState(false);
  const importFromAndroid = async () => {
    if (!inShell()) {
      setSyncMessage("导入安卓导出只在桌面客户端可用");
      return;
    }
    setAndroidImportBusy(true);
    try {
      // 复用已有的原生对话框与读文件命令，不自造选择器：
      // 选两个文件是两次 prompt，中间用户取消就整体放弃（不要只导一半）。
      const notesPath = await open({ title: "选择安卓导出的 notes.json", filters: [{ name: "JSON", extensions: ["json"] }] });
      if (!notesPath || typeof notesPath !== "string") return;
      const revisionsPath = await open({ title: "选择安卓导出的 note_revisions.json", filters: [{ name: "JSON", extensions: ["json"] }] });
      if (!revisionsPath || typeof revisionsPath !== "string") return;
      const notes = await readTextFile(notesPath);
      const revisions = await readTextFile(revisionsPath);
      const report = await importAndroidNotes(notes, revisions, dir);
      setSyncMessage(androidImportMessage(report));
    } catch (err) {
      setSyncMessage(userError(err));
    } finally {
      setAndroidImportBusy(false);
    }
  };

  const revokeSyncDevice = async (id: string) => {
    try {
      await syncRevokeDevice(id, dir);
      await refreshSyncState();
      // 撤销只能停通道，撤不掉已下载的内容——回执里必须说清楚。
      setSyncMessage("已撤销该设备的同步通道；它上面已经下载过的内容仍在。");
    } catch (err) {
      setSyncMessage(userError(err));
    }
  };
  const [webdavReady, setWebdavReady] = useState(false);
  const [webdavRemember, setWebdavRemember] = useState(false);
  // 上传前是否用口令加密：勾上后备份字节先加密再上行，对象名带 .enc。
  const [webdavEncrypt, setWebdavEncrypt] = useState(false);
  useEffect(() => {
    if (!inShell()) return;
    let active = true;
    setWebdavPass("");
    setWebdavReady(false);
    setWebdavRemember(false);
    void readSyncPassphrase(dir).then((stored) => setSyncPassphrase(stored)).catch(() => {});
    void readWebdavCredential(dir).then((stored) => {
      if (active) setWebdavPass(stored || "");
    }).catch(() => {
      if (active) setWebdavMessage("无法读取已保存的应用密码，请重新输入。");
    }).finally(() => {
      if (active) setWebdavReady(true);
    });
    return () => { active = false; };
  }, [dir]);
  useEffect(() => {
    if (!webdavMessage || webdavMessage.includes("部分备份")) return;
    const timer = window.setTimeout(() => setWebdavMessage(""), 6000);
    return () => window.clearTimeout(timer);
  }, [webdavMessage]);
  const [personalizationOn, setPersonalizationOnState] = useState(() => personalizationEnabled(file.raw));
  const [draftRaw, setDraftRaw] = useState<Record<string, unknown>>(() => file.raw);
  const asrModel =
    (draftPlugins["official-speech-asr"]?.preferences?.model as string | undefined) ?? DEFAULT_ASR_MODEL;
  const [shortcutStatus, setShortcutStatus] = useState<{ shortcut: string; registered: boolean; error: string | null } | null>(null);
  useEffect(() => {
    let disposed = false;
    if (inShell()) void invoke<{ shortcut: string; registered: boolean; error: string | null }>("get_shortcut_status")
      .then(status => { if (!disposed) setShortcutStatus(status); })
      .catch(err => { if (!disposed) setShortcutStatus({ shortcut: "Alt+Space", registered: false, error: String(err) }); });
    return () => { disposed = true; };
  }, []);

  const [isSaving, setIsSaving] = useState(false);
  const [saveStatus, setSaveStatus] = useState<"idle" | "success" | "error">("idle");
  const [saveMessage, setSaveMessage] = useState<string | null>(null);

  const [probeStatus, setProbeStatus] = useState<"idle" | "testing" | "success" | "error">("idle");
  const [probeMessage, setProbeMessage] = useState<string | null>(null);

  // Re-seed the draft when the loaded settings change. The dependency is the
  // stored text, not the object: `file` is a new object on every render, and
  // depending on it would wipe the user's unsaved toggle immediately.
  const fileSettingsText = file.settings ? JSON.stringify(file.settings) : "";
  const fileRawText = JSON.stringify(file.raw);
  useEffect(() => {
    setDraftSettings(file.settings);
    setDraftKey(apiKey);
    setDraftReviewEnabled(reviewEnabled);
    setDraftPlugins(readPluginSettings(file.raw));
    setDraftRaw(file.raw);
    setPersonalizationOnState(personalizationEnabled(file.raw));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fileSettingsText, fileRawText, apiKey, reviewEnabled]);

  const handleProbe = async () => {
    if (probeStatus === "testing") return;
    setProbeStatus("testing");
    setProbeMessage("正在向服务商发起连通性测试…");
    try {
      if (!inShell()) throw new Error("请在桌面客户端测试 AI 连接；浏览器体验不发送模型请求");
      await probeConnection(draftSettings, draftKey);
      setProbeStatus("success");
      setProbeMessage("连接成功：服务商响应正常");
    } catch (err: unknown) {
      setProbeStatus("error");
      const msg = err instanceof Error ? err.message : String(err) || "连接失败";
      setProbeMessage(msg);
    }
  };

  const togglePersonalization = (enabled: boolean) => {
    setPersonalizationOnState(enabled);
    // The flag lives in the settings draft, so it is written on save and never
    // applied behind the user's back. Mutating `file.raw` in place would not
    // re-render and would be lost on the next settings load.
    setDraftRaw(previous => setPersonalization(previous, enabled));
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (isSaving) return;

    setIsSaving(true);
    setSaveStatus("idle");
    setSaveMessage(null);

    const pluginMap = {
      ...draftPlugins,
      "official-review-fsrs": {
        ...(draftPlugins["official-review-fsrs"] ?? {}),
        enabled: draftReviewEnabled,
      },
    };

    const updatedFile: SettingsFile = {
      ...file,
      settings: {
        ...draftSettings,
      },
      raw: writePluginSettings(draftRaw, pluginMap),
    };

    try {
      await onSave(updatedFile, draftKey, draftReviewEnabled);
      // The parent now holds the saved settings; mirror it into the local state
      // so the panel next to the switch shows the saved result immediately.
      setPersonalizationOnState(personalizationEnabled(updatedFile.raw));
      setSaveStatus("success");
      setSaveMessage("设置已成功保存");
    } catch (err: unknown) {
      setSaveStatus("error");
      const msg = err instanceof Error ? err.message : String(err) || "保存设置失败，请重试";
      setSaveMessage(msg);
    } finally {
      setIsSaving(false);
    }
  };

  const currentTheme = normalizePaperTheme(draftSettings.paperTheme);

  return (
    <>
      <div className="ws-reader-scroll">
        <div className="ws-reader-inner" data-page="settings" style={{ maxWidth: 680 }}>
          <header className="ws-settings-header">
            <div>
              <h1>工作台设置</h1>
              <p className="ws-hint">管理知识库外观偏好、模型服务商连接与内置功能模块。</p>
            </div>
          </header>

          {saveStatus !== "idle" && saveMessage ? (
            <div
              role={saveStatus === "error" ? "alert" : "status"}
              className="ws-feedback"
              data-status={saveStatus}
              style={{ border: 0, padding: "8px 0", marginBottom: 12 }}
            >
              <span>{saveMessage}</span>
            </div>
          ) : null}

          <SettingsNav
            query={settingsQuery}
            statuses={connectorStatusLabels({
              aiReady: !!draftKey.trim(),
              syncConfigured: !!webdavUrl.trim(),
              mcpEnabled: !!mcpServerEnabled,
            })}
            onQueryChange={(value) => {
              setSettingsQuery(value);
              filterSettingSections(typeof document === "undefined" ? null : document, value);
            }}
            onJump={(groupId) => {
              if (typeof document === "undefined") return;
              const target = document.querySelector<HTMLElement>(`section[data-group="${groupId}"]`);
              target?.scrollIntoView?.({ behavior: "smooth", block: "start" });
            }}
          />
          <form id="ws-settings-form" className="ws-settings-form" onSubmit={(e) => void handleSubmit(e)}>
            {/* 第一组：外观 */}
            <section data-group="appearance" className="ws-settings-card">
              <div className="ws-settings-card-head">
                <Icon name="star" size={15} />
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
                        onClick={() => setDraftSettings((prev) => ({ ...prev, paperTheme: val }))}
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
                    onChange={(e) =>
                      setDraftSettings((prev) => ({ ...prev, paperTheme: e.target.value }))
                    }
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
                      aria-checked={draftSettings.soundEffectsEnabled}
                      className="ws-switch-input"
                      checked={draftSettings.soundEffectsEnabled}
                      onChange={(e) => setDraftSettings((prev) => ({ ...prev, soundEffectsEnabled: e.target.checked }))}
                    />
                    <span className="ws-switch-slider" />
                  </label>
                </div>
              </div>
            </section>

            <section className="ws-settings-card" data-group="capture">
              <div className="ws-settings-card-head"><Icon name="edit" size={15} /><h2>快速记录</h2></div>
              <div className="ws-settings-body">
                {/* 这段文案曾写「关闭主窗口后仍可从系统托盘呼出胶囊」——两半都不成立：
                    ① Go 壳没有任何系统托盘实现（`grep -in tray apps/workbench-go --include='*.go'` 零命中）；
                    ② 主窗口选项是 ApplicationShouldTerminateAfterLastWindowClosed: true，
                      关闭主窗口就是退出应用，不是「仍可从别处呼出」。
                    改成实测成立的写法：胶囊只能靠 ⌥Space 或本页按钮打开。 */}
                <p className="ws-hint">{inShell() ? "胶囊靠 Option+Space 或下面的按钮打开；关闭主窗口会结束应用（单窗口模型，没有常驻托盘）。" : "全局快捷键仅在桌面客户端可用。"}</p>
                <DesktopOnlyHint text="" />
                {shortcutStatus ? <p className="ws-hint" role={shortcutStatus.registered ? "status" : "alert"}>
                  {shortcutStatus.registered ? `${/Mac/.test(navigator.platform) ? "Option+Space" : shortcutStatus.shortcut} 已注册` : `全局快捷键未注册：${shortcutStatus.error ?? "快捷键可能被其他应用占用"}。可用下面的「打开闪念胶囊」按钮打开。`}
                </p> : null}
                {inShell() ? <button type="button" className="ws-bordered" onClick={() => {
                  void invoke("toggle_capsule").catch(err => { setSaveStatus("error"); setSaveMessage(userError(err)); });
                }}>打开闪念胶囊</button> : null}
              </div>
            </section>

            {/* 第二组：AI 连接 */}
            <section data-group="ai" className="ws-settings-card">
              <SourceInsightPanel
                materials={materials}
                cards={cards}
                enabled={personalizationOn}
                onToggle={togglePersonalization}
              />

              <div className="ws-settings-card-head">
                <Icon name="ask" size={15} />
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
                        setDraftSettings((prev) => ({
                          ...prev,
                          providerId: pId,
                          baseURL: preset.baseURL,
                          model: preset.defaultModel,
                        }));
                      } else {
                        setDraftSettings((prev) => ({ ...prev, providerId: "custom" }));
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
                      onChange={(e) =>
                        setDraftSettings((prev) => ({ ...prev, baseURL: e.target.value }))
                      }
                      placeholder="https://api.deepseek.com"
                    />
                  </label>

                  <label className="ws-field">
                    <span>模型名称</span>
                    <input
                      type="text"
                      value={draftSettings.model}
                      onChange={(e) =>
                        setDraftSettings((prev) => ({ ...prev, model: e.target.value }))
                      }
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
                    onChange={(e) => setDraftKey(e.target.value)}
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
                    onClick={() => void handleProbe()}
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

            {/* 第三组：官方插件矩阵 (PLUGIN_SPECIFICATION.md §4) */}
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
                          { ...file.raw, plugins: { ...readPluginSettings(file.raw), ...draftPlugins } },
                          plugin.id,
                          false
                        );
                  const unavailable = plugin.availability !== "ready";
                  return (
                    <div className="ws-settings-row" key={plugin.id} data-plugin={plugin.id}>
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
                        {plugin.id === "official-speech-asr" ? (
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
                        ) : null}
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
                                  togglePluginIn({ plugins: prev }, plugin.id, e.target.checked)
                                );
                              }
                            }}
                          />
                          <span className="ws-switch-slider" />
                        </label>
                      </div>
                    </div>
                  );
                })}
              </div>
            </section>

            {/* 第四组：数据主权与开放导出 (M4) */}
            <section data-group="data" className="ws-settings-card">
              <div className="ws-settings-card-head">
                <Icon name="archive" size={15} />
                <div>
                  <h2>数据主权与开放导出</h2>
                  <p className="ws-hint">数据完全归你所有，支持导出为通用格式与外部工具互通</p>
                </div>
              </div>

              <div className="ws-settings-body">
                <div style={{ display: "flex", gap: "10px", flexWrap: "wrap" }}>
                  <button
                    type="button"
                    className="ws-bordered"
                    onClick={onExportMarkdown}
                  >
                    导出 Markdown 知识库 (Obsidian 友好)
                  </button>
                  <button
                    type="button"
                    className="ws-bordered"
                    data-action="export-anki-tsv"
                    onClick={onExportAnkiTsv}
                  >
                    导出 Anki 词表 (.tsv)
                  </button>
                  <button
                    type="button"
                    className="ws-bordered"
                    data-action="export-kfbackup"
                    onClick={onExportKfBackup}
                  >
                    导出备份包 (.kfbackup)
                  </button>
                  {onBackupToDirectory ? (
                    <button
                      type="button"
                      className="ws-bordered"
                      data-action="backup-to-directory"
                      onClick={onBackupToDirectory}
                    >
                      备份到指定目录…
                    </button>
                  ) : null}
                  {onWebdavUpload ? (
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
                  ) : null}
                  <button
                    type="button"
                    className="ws-bordered"
                    data-action="restore-kfbackup"
                    // 恢复是不可逆动作：这里先确认，再交给宿主选文件。
                    // 选完文件后 restoreFromBackup 还有一次按文件名的确认——
                    // 两道都保留：这一道问「要不要开始」，那一道问「是不是这个文件」。
                    onClick={() => {
                      if (!window.confirm("从备份包恢复？合并恢复会保留同标识的本地内容并报告冲突，但备份里带了设置会替换当前设置。此操作不可撤销。")) return;
                      onRestoreKfBackup?.();
                    }}
                  >
                    从备份包恢复…
                  </button>
                  {onExportCardsJson ? (
                    <button
                      type="button"
                      className="ws-bordered"
                      data-action="export-cards-json"
                      onClick={onExportCardsJson}
                    >
                      导出 cards.json（给安卓用）
                    </button>
                  ) : (
                    // 浏览器体验没有本地文件系统，导不出文件——说清楚原因，
                    // 好过让这个按钮凭空消失。
                    <>
                      <span className="ws-hint">导出 cards.json 需要桌面客户端（浏览器体验没有本地文件系统）。</span>
                      <DesktopOnlyHint text="" />
                    </>
                  )}
                </div>
                {onWebdavUpload ? (
                  <div className="mail-section" data-section="webdav" style={{ marginTop: 12 }}>
                    <div className="mail-section-heading"><h3>WebDAV 备份目标</h3></div>
                    <div style={{ display: "grid", gap: 8 }}>
                      <label className="ws-hint" style={{ display: "grid", gap: 4 }}>
                        服务器地址（如 https://dav.example.com/knowflick）
                        <input
                          aria-label="WebDAV 地址"
                          placeholder="https://你的服务/目录"
                          value={webdavUrl}
                          onChange={(e) => setWebdavUrl(e.target.value)}
                        />
                      </label>
                      <div style={{ display: "flex", gap: 8 }}>
                        <label className="ws-hint" style={{ display: "grid", gap: 4, flex: 1 }}>
                          用户名
                          <input aria-label="WebDAV 用户名" value={webdavUser} onChange={(e) => setWebdavUser(e.target.value)} />
                        </label>
                        <label className="ws-hint" style={{ display: "grid", gap: 4, flex: 1 }}>
                          应用密码
                          <input type="password" aria-label="WebDAV 应用密码" disabled={!webdavReady || webdavBusy} value={webdavPass} onChange={(e) => setWebdavPass(e.target.value)} />
                        </label>
                      </div>
                      <label className="ws-hint" style={{ display: "flex", gap: 8, alignItems: "center" }}>
                        <input type="checkbox" checked={webdavRemember} disabled={!webdavReady || webdavBusy} onChange={(e) => setWebdavRemember(e.target.checked)} />
                        上传成功后在本机记住应用密码
                      </label>
                      <label className="ws-hint" style={{ display: "flex", gap: 8, alignItems: "center" }}>
                        <input
                          type="checkbox"
                          aria-label="上传前用口令加密"
                          checked={webdavEncrypt}
                          onChange={(e) => setWebdavEncrypt(e.target.checked)}
                        />
                        上传前用口令加密
                      </label>
                      {webdavEncrypt ? (
                        <label className="ws-hint" style={{ display: "grid", gap: 4 }}>
                          备份口令（不保存，忘记就解不开）
                          <input
                            type="password"
                            aria-label="备份口令"
                            value={backupPassphrase ?? ""}
                            onChange={(e) => onBackupPassphraseChange?.(e.target.value)}
                          />
                        </label>
                      ) : null}
                      {webdavMessage ? <p className="ws-hint" role="status">{webdavMessage}</p> : null}
                      {!webdavReady ? <p className="ws-hint">正在读取本机凭据…</p> : null}
                      <p className="ws-hint" style={{ margin: 0 }}>
                        这是单向备份（每次上传一个新的版本化快照），不是双向同步；
                        地址与用户名随设置保存。勾选记住后，应用密码在上传成功时存入本机凭据文件。
                      </p>
                    </div>
                  </div>
                ) : null}
                {/* 同步（P3-1/P3-4）：与上面的单向备份分开写清楚，两者的失败后果不同——
                    备份传错只是多一份文件，同步出错会改动本机数据。 */}
                <section data-section="sync" aria-label="多端同步" style={{ display: "grid", gap: 8, marginTop: 16 }}>
                  <h4 style={{ margin: 0 }}>多端同步</h4>
                  <p className="ws-hint" style={{ margin: 0 }}>
                    与上面的「上传备份」不是一回事：同步是双向的，会把远端的改动合到本机。
                    开始编辑后才有同步身份；每次同步前会在库目录的 sync-snapshots 里留一份可回退的 .kfbackup。
                    {syncPassphrase ? (
                      <>
                        已启用<b>通道加密</b>：分片以密文上行，服务端只见密文。
                        口令丢失后远端密文无法解开——<b>本机库不受影响</b>，但换设备需要同一口令。
                      </>
                    ) : (
                      <>
                        目前是<b>明文同步</b>——分片不以密文上行。
                        在下面设置同步口令即可开启加密。<b>注意</b>：远端已有的明文分片不会被自动改写
                        （对象名按明文内容寻址，同名就跳过），所以它们是<b>边读边迁</b>：只读不改的内容仍是明文，
                        改动过的实体会以新版本号上传为密文。要让远端已有的明文<b>一次全部</b>变成密文，用下面的
                        「加密远端已有分片」：它把远端现有分片<b>就地加密、同名覆盖</b>，
                        所以别的设备上传的、更早历史修订的分片都一并覆盖。
                        同步目录里不属于同步分片的文件（例如备份包）原样不动。
                      </>
                    )}
                  </p>
                  <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
                    <input
                      type="password"
                      aria-label="同步加密口令"
                      data-field="sync-passphrase"
                      placeholder={syncPassphrase ? "已设置（留空表示不修改）" : "设置后即开启通道加密"}
                      value={syncPassphraseDraft}
                      onChange={(e) => setSyncPassphraseDraft(e.target.value)}
                      style={{ flex: "1 1 200px", minWidth: 160 }}
                    />
                    <button
                      type="button"
                      data-action="sync-save-passphrase"
                      disabled={!inShell() || webdavBusy}
                      onClick={() => void saveSyncPassphrase()}
                    >
                      保存口令
                    </button>
                    {syncPassphrase ? (
                      <button type="button" data-action="sync-clear-passphrase" disabled={!inShell() || webdavBusy} onClick={() => void clearSyncPassphrase()}>
                        关闭通道加密
                      </button>
                    ) : null}
                  </div>
                  {/* 撤销设备的边界写在这里、不在设备列表里：没有设备列表时用户同样需要知道
                      「撤销 = 停通道，不是收回数据」。藏进列表等于只在特定状态下才说真话。 */}
                  <p className="ws-hint" style={{ margin: 0 }}>
                    撤销设备只能停掉同步通道，撤不掉已经下载到那台机器上的内容。
                  </p>
                  <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
                    <button type="button" data-action="sync-run" disabled={!inShell() || !webdavReady || webdavBusy} onClick={() => void runSyncNow()}>
                      立即同步
                    </button>
                    {/* 始终渲染：入口「有时出现有时消失」比「灰着但说明原因」更难理解。
                        未设口令时禁用并给出下一步（与「立即同步」同一口径）。 */}
                    <button
                      type="button"
                      data-action="sync-repush-all"
                      disabled={!inShell() || !webdavReady || webdavBusy || !syncPassphrase}
                      title={syncPassphrase ? "把远端已有的明文分片就地加密：跨设备、历史修订一次全覆盖；名字不合规的文件原样不碰" : "先设置同步口令才能加密——没有口令加不了密，加完也读不回来"}
                      onClick={() => void resealRemote()}
                    >
                      加密远端已有分片
                    </button>
                    <button type="button" data-action="sync-refresh" disabled={!inShell() || !webdavReady} onClick={() => void refreshSyncState()}>
                      刷新同步状态
                    </button>
                    <button type="button" data-action="import-android-notes" disabled={!inShell() || androidImportBusy} onClick={() => void importFromAndroid()}>
                      {androidImportBusy ? "正在导入…" : "从安卓导入笔记"}
                    </button>
                    {syncMessage ? <span className="ws-hint" role="status">{syncMessage}</span> : null}
                  </div>
                  {syncConflicts.length > 0 ? (
                    <div style={{ display: "grid", gap: 6 }}>
                      <p className="ws-hint" style={{ margin: 0 }}>
                        {syncConflicts.length} 条冲突待处理——两端都改过同一条内容，本机数据没有被覆盖。
                      </p>
                      {syncConflicts.map((item) => {
                        // 两端内容并排给出来：只显示修订号的话，用户点的「保留本机」
                        // 其实是盲选——他不知道另一边写了什么。
                        const pair = conflictPair(item.localJson, item.remoteJson);
                        return (
                          <div key={item.id} style={{ display: "grid", gap: 4, padding: "6px 0", borderTop: "1px solid var(--ws-border, rgba(0,0,0,0.08))" }}>
                            <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
                              <code>{item.entityKind}/{item.entityId}</code>
                              <span className="ws-hint">本机 r{item.localRev} / 远端 r{item.remoteRev}</span>
                              <button type="button" disabled={!inShell()} onClick={() => void resolveSyncConflict(item.id, "keep_local")}>保留本机</button>
                              <button type="button" disabled={!inShell()} onClick={() => void resolveSyncConflict(item.id, "keep_remote")}>采用远端</button>
                            </div>
                            <label className="ws-hint" style={{ display: "grid", gap: 4 }}>
                              合并后的标题（留空则沿用本机标题）
                              <input
                                aria-label="合并后的标题"
                                defaultValue=""
                                onChange={(e) => { conflictTitles.current.set(item.id, e.target.value); }}
                                disabled={!inShell()}
                              />
                            </label>
                            <label className="ws-hint" style={{ display: "grid", gap: 4 }}>
                              合并后的正文（把两端并成一份后粘进来，再点「已人工合并」）
                              <textarea
                                aria-label="合并后的正文"
                                rows={3}
                                defaultValue=""
                                onChange={(e) => { conflictDrafts.current.set(item.id, e.target.value); }}
                                disabled={!inShell()}
                              />
                            </label>
                            <div>
                              <button
                                type="button"
                                disabled={!inShell()}
                                onClick={() => void resolveSyncConflict(item.id, "merged", conflictDrafts.current.get(item.id) ?? "", conflictTitles.current.get(item.id) ?? "")}
                              >
                                已人工合并
                              </button>
                            </div>
                            <div data-conflict-side="local" style={{ display: "grid", gap: 2 }}>
                              <span className="ws-hint">本机这一版{pair.local.title ? " · " + pair.local.title : ""}{pair.local.raw ? " · 原样保存，未解析" : ""}</span>
                              <span className="ws-hint" style={{ wordBreak: "break-word" }}>{pair.local.body}</span>
                            </div>
                            <div data-conflict-side="remote" style={{ display: "grid", gap: 2 }}>
                              <span className="ws-hint">远端那一版{pair.remote.title ? " · " + pair.remote.title : ""}{pair.remote.raw ? " · 原样保存，未解析" : ""}</span>
                              <span className="ws-hint" style={{ wordBreak: "break-word" }}>{pair.remote.body}</span>
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  ) : null}
                  {syncDevices.length > 0 ? (
                    <div style={{ display: "grid", gap: 4 }}>
                      {syncDevices.map((device) => (
                        <div key={device.id} style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
                          <code>{device.id}</code>
                          <span className="ws-hint">{device.revokedAt ? "已撤销" : "可同步"}</span>
                          {device.revokedAt ? null : (
                            <button type="button" disabled={!inShell()} onClick={() => void revokeSyncDevice(device.id)}>撤销</button>
                          )}
                        </div>
                      ))}
                    </div>
                  ) : null}
                  {inShell() ? <DisplacedRevisionsPanel key={dir} dir={dir} /> : null}
                  {syncSnapshots.length > 0 ? (
                    <div style={{ display: "grid", gap: 6 }}>
                      <p className="ws-hint" style={{ margin: 0 }}>可回退的合并前快照 {syncSnapshots.length} 份（最新在前）。回退会强制覆盖快照里出现的笔记与素材，不是「跳过已有」的合并恢复。</p>
                      <ul className="ws-mcp-grant-list">{syncSnapshots.map((p) => {
                        const name = p.split(/[/\\]/).pop() ?? p;
                        return <li key={p}><span><code>{name}</code></span><button type="button" className="ws-bordered" disabled={syncSnapshotBusy || !inShell()} onClick={() => void restoreMergeSnapshot(p)}>回退到此快照</button></li>;
                      })}</ul>
                    </div>
                  ) : null}
                </section>
                <p className="ws-hint" style={{ margin: 0 }}>
                  Markdown 归档带 YAML Frontmatter，按分类与收件箱分目录，可直接在 Obsidian 打开；
                  `.kfbackup` 包含素材、卡片、设置、认知产物、笔记当前版本与知识库关系。桌面 v10 前置快照齐全时包含搜索历史，v11 还包含回收站；浏览器 v12 分支包含最近搜索历史，不含桌面项目、目标、画像、逐次复习、订阅、邮箱和回收站数据。搜索词、订阅名称及邮箱地址、用户名、服务器、文件夹和邮件标识可能含私人信息；带查询参数、片段或账号密码的订阅地址不会入包。邮箱密码和可能含服务器内容的错误文本不会迁移，恢复后需重新输入密码；已启用的订阅和邮箱自动同步可能联网。被排除的记录和素材缺口会写入回执。恢复会替换当前设置；同标识的不同素材、卡片及桌面产物会保留本地内容并报告冲突。{inShell() ? BACKUP_V11_FORMAT_GAP : BACKUP_BROWSER_FORMAT_GAP}，不能作为完整备份。新包最高采用桌面 v11 或浏览器 v12 格式，旧版工作台无法恢复。「备份到指定目录」生成带日期序号的文件与 SHA-256 校验文件（这是备份，不是双向同步）；
                  `cards.json` 是与安卓端同一份线格式，拷过去就能打开；
                  `.tsv` 是 Anki 可直接导入的词表（正面主张 / 背面解析 / 分类）。
                </p>
              </div>
            </section>

            <SnapshotUsagePanel />

            <AttachmentIndexPanel dir={dir} />

            <OCRBackfillPanel dir={dir} enabled={pluginEnabledIn(file.raw, "official-image-ocr")} />

            <PropertySchemaPanel />

            <TagTreePanel />

            <ViewsPanel />

            <NoteTypesPanel />

            <NoteFilterPanel />

            <LocalEmbedPanel />

            <VectorIndexPanel dir={dir} providerId={file.settings.providerId} baseURL={file.settings.baseURL} apiKey={apiKey} />

            <TaskQueuePanel dir={dir} />

            {/* 第五组：MCP 外部 Agent 接入 (PLUGIN_SPECIFICATION.md §6) */}
            <section data-group="mcp" className="ws-settings-card">
              <div className="ws-settings-card-head">
                <Icon name="code" size={15} />
                <div>
                  <h2>MCP 外部代理接入</h2>
                  <p className="ws-hint">
                    让 Cursor / Claude Code / DeepSeek Harness 把这个知识库当作统一外部记忆库调用
                  </p>
                </div>
              </div>

              <div className="ws-settings-body">
                {mcpServerEnabled === false ? (
                  <p className="ws-hint" role="status">
                    MCP 模块已停用——外部 Agent 的请求会被拒绝（在模块管理里重新启用即可恢复）。
                  </p>
                ) : null}
                <McpGrantPanel dir={dir} enabled={mcpServerEnabled !== false} />
              </div>
            </section>

            {/* 关于：版本、隐私与许可。原先在旧顶栏右侧的「版本与隐私」折叠区，随旧壳移除迁到这里。 */}
            <section data-group="about" className="ws-settings-card">
              <div className="ws-settings-card-head">
                <Icon name="brief" size={15} />
                <div>
                  <h2>关于 KnowFlick</h2>
                </div>
              </div>
              <div className="ws-settings-body">
                <p className="ws-hint">KnowFlick Workbench {appVersion}</p>
                <p className="ws-hint">
                  <a href="https://github.com/bitterSmilezzz/knowflick/blob/main/docs/PRIVACY.md" target="_blank" rel="noreferrer">隐私与数据说明</a>
                  {" · "}
                  <a href="https://github.com/bitterSmilezzz/knowflick/blob/main/THIRD_PARTY_NOTICES.md" target="_blank" rel="noreferrer">第三方组件与许可</a>
                </p>
              </div>
            </section>
          </form>
        </div>
      </div>

      <footer className="ws-reader-foot ws-settings-foot">
        <span>{isSaving ? "正在保存…" : "修改在点击保存后立即生效"}</span>
        <div className="ws-editor-actions">
          <button type="button" onClick={onBack} disabled={isSaving}>
            返回
          </button>
          <button
            className="ws-primary"
            type="submit"
            form="ws-settings-form"
            disabled={isSaving}
          >
            <BusyLabel busy={isSaving} idle="保存设置" busyText="正在保存…" />
          </button>
        </div>
      </footer>
    </>
  );
}

import { useState, useEffect, useRef, type FormEvent } from "react";
import { defaultSettings, normalizePaperTheme, personalizationEnabled, setPersonalization, type SettingsFile, type AiSettings } from "../../domain/settings";
import { probeConnection } from "../../domain/aiChat";
import { requiresKey } from "../../domain/ingest";
import { findPresetById } from "../../domain/aiPresets";
import { pluginEnabledIn, readPluginSettings, writePluginSettings } from "../../domain/pluginSettings";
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
import { LocalEmbedPanel } from "./LocalEmbedPanel";
import { VectorIndexPanel } from "./VectorIndexPanel";
import { TaskQueuePanel } from "./TaskQueuePanel";
import { discoverLocalAi, listProviderModels, readSyncPassphrase, readWebdavCredential, syncRepushAll, writeSyncPassphrase, type LocalAiService, type RawMaterial } from "../../shell/store";
import { inShell } from "../../shell/platform";
import type { KnowledgeCard } from "../../domain/card";
import { SettingsAppearanceSection } from "./SettingsAppearanceSection";
import { SettingsAiSection } from "./SettingsAiSection";
import { SettingsModulesSection } from "./SettingsModulesSection";
import { SettingsDataSection } from "./SettingsDataSection";
import { DesktopOnlyHint } from "./DesktopOnlyHint";
import { invoke } from "../../shell/bridge/invoke";
import { importAndroidNotes, syncListConflicts, syncListDevices, syncListSnapshots, syncRestoreMergeSnapshot, syncResolveConflictWithBody, syncRevokeDevice, syncRun, type SyncConflictInfo, type SyncDeviceInfo } from "../../shell/store";
import { open } from "../../shell/bridge/dialog";
import { readTextFile } from "../../shell/store";
import { androidImportMessage } from "./androidImportMessage";
import { userError } from "./userError";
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
  const [activeGroup, setActiveGroup] = useState<string>("appearance");
  const [matchCount, setMatchCount] = useState<number | null>(null);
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
  const [localAiServices, setLocalAiServices] = useState<LocalAiService[]>([]);
  const [localAiStatus, setLocalAiStatus] = useState<"idle" | "scanning" | "done">("idle");
  const [localAiAutoFilled, setLocalAiAutoFilled] = useState<string | null>(null);
  const [fetchedModels, setFetchedModels] = useState<string[]>([]);
  const [fetchedFreeModels, setFetchedFreeModels] = useState<string[]>([]);
  const [modelsStatus, setModelsStatus] = useState<"idle" | "loading" | "ready" | "error">("idle");
  const [modelsError, setModelsError] = useState<string | null>(null);
  const localAiAutoApplied = useRef(false);
  const localAiScanSeq = useRef(0);
  const modelsSeq = useRef(0);

  const fetchModelsFor = async (baseURL: string, key: string) => {
    const trimmedUrl = baseURL.trim();
    if (!inShell() || !trimmedUrl) return;
    let needsKey = true;
    try {
      needsKey = requiresKey(trimmedUrl);
    } catch {
      return;
    }
    if (needsKey && !key.trim()) return;
    const seq = ++modelsSeq.current;
    setModelsStatus("loading");
    setModelsError(null);
    try {
      const result = await listProviderModels(trimmedUrl, key);
      if (seq !== modelsSeq.current) return;
      setFetchedModels(result.models);
      setFetchedFreeModels(result.freeModels);
      setModelsStatus("ready");
    } catch (err) {
      if (seq !== modelsSeq.current) return;
      setFetchedModels([]);
      setFetchedFreeModels([]);
      setModelsStatus("error");
      setModelsError(userError(err, "获取模型列表失败"));
    }
  };

  const applyLocalAiService = (service: LocalAiService, isAuto = false) => {
    const presetId = findPresetById(service.id) ? service.id : "custom";
    setDraftSettings((prev) => ({
      ...prev,
      providerId: presetId,
      baseURL: service.baseURL,
      model: service.defaultModel || prev.model,
    }));
    setFetchedModels(service.models);
    setFetchedFreeModels(service.freeModels);
    setModelsStatus(service.models.length > 0 ? "ready" : "idle");
    setModelsError(null);
    const modelLabel = service.defaultModel
      ? `（${service.freeModels.includes(service.defaultModel) ? "免费模型 " : ""}${service.defaultModel}）`
      : "";
    setLocalAiAutoFilled(
      isAuto
        ? `已自动填入「${service.name}」${modelLabel}，点击「保存设置」即可生效。`
        : `已填入「${service.name}」${modelLabel}，点击「保存设置」即可生效。`,
    );
  };

  const scanLocalAi = async (allowAutoFill: boolean) => {
    if (!inShell()) return;
    const seq = ++localAiScanSeq.current;
    setLocalAiStatus("scanning");
    try {
      const services = await discoverLocalAi();
      if (seq !== localAiScanSeq.current) return;
      setLocalAiServices(services);
      setLocalAiStatus("done");
      if (
        allowAutoFill &&
        !localAiAutoApplied.current &&
        services.length > 0 &&
        !apiKey.trim() &&
        !draftKey.trim() &&
        file.settings.providerId === defaultSettings.providerId &&
        file.settings.baseURL === defaultSettings.baseURL &&
        file.settings.model === defaultSettings.model
      ) {
        localAiAutoApplied.current = true;
        applyLocalAiService(services[0], true);
      }
    } catch {
      if (seq !== localAiScanSeq.current) return;
      setLocalAiServices([]);
      setLocalAiStatus("done");
    }
  };

  useEffect(() => {
    if (!inShell()) return;
    void scanLocalAi(true);
    return () => { localAiScanSeq.current += 1; };
    // 仅在打开设置页时自动探测一次，避免用户编辑表单过程中反复触发。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 供应商地址或密钥就绪后防抖自动拉取模型列表。
  useEffect(() => {
    if (!inShell()) return;
    const trimmedUrl = draftSettings.baseURL.trim();
    if (!trimmedUrl) {
      setFetchedModels([]);
      setFetchedFreeModels([]);
      setModelsStatus("idle");
      setModelsError(null);
      return;
    }
    let needsKey = true;
    try {
      needsKey = requiresKey(trimmedUrl);
    } catch {
      return;
    }
    if (needsKey && !draftKey.trim()) {
      setFetchedModels([]);
      setFetchedFreeModels([]);
      setModelsStatus("idle");
      setModelsError(null);
      return;
    }
    const timer = window.setTimeout(() => {
      void fetchModelsFor(trimmedUrl, draftKey);
    }, 550);
    return () => {
      window.clearTimeout(timer);
    };
  }, [draftSettings.baseURL, draftKey]);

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
  let draftIsLocal = false;
  try {
    draftIsLocal = !!draftSettings.baseURL.trim() && !requiresKey(draftSettings.baseURL);
  } catch {
    draftIsLocal = false;
  }

  const searching = settingsQuery.trim().length > 0;
  const showPane = (id: string) => searching || activeGroup === id;

  return (
    <>
      <div className="ws-reader-scroll">
        <div className="ws-reader-inner" data-page="settings">
          <div className="ws-settings-shell">
            <SettingsNav
              query={settingsQuery}
              activeGroup={activeGroup}
              statuses={connectorStatusLabels({
                aiReady: !!draftKey.trim() || (draftIsLocal && !!draftSettings.model.trim()),
                syncConfigured: !!webdavUrl.trim(),
                mcpEnabled: !!mcpServerEnabled,
              })}
              onQueryChange={(value) => {
                setSettingsQuery(value);
                const root = typeof document === "undefined" ? null : document.getElementById("ws-settings-form");
                if (!value.trim()) {
                  filterSettingSections(root, "");
                  setMatchCount(null);
                } else {
                  setMatchCount(filterSettingSections(root, value));
                }
              }}
              onJump={(groupId) => {
                setSettingsQuery("");
                setMatchCount(null);
                setActiveGroup(groupId);
                const root = typeof document === "undefined" ? null : document.getElementById("ws-settings-form");
                filterSettingSections(root, "");
                const scroller = root?.closest(".ws-reader-scroll");
                if (scroller) scroller.scrollTop = 0;
              }}
            />

            <div className="ws-settings-main">
              {saveStatus !== "idle" && saveMessage ? (
                <div
                  role={saveStatus === "error" ? "alert" : "status"}
                  className="ws-feedback ws-settings-feedback"
                  data-status={saveStatus}
                >
                  <span>{saveMessage}</span>
                </div>
              ) : null}

              {searching && matchCount === 0 ? (
                <div className="ws-settings-empty" role="status">
                  没有找到与「{settingsQuery.trim()}」匹配的设置项
                </div>
              ) : null}

              <form id="ws-settings-form" className="ws-settings-form" onSubmit={(e) => void handleSubmit(e)}>
                <div className="ws-settings-pane-stack" hidden={!showPane("appearance")}>
                  <SettingsAppearanceSection
                    currentTheme={currentTheme}
                    soundEffectsEnabled={draftSettings.soundEffectsEnabled}
                    onChangeTheme={(paperTheme) => setDraftSettings((prev) => ({ ...prev, paperTheme }))}
                    onToggleSoundEffects={(enabled) => setDraftSettings((prev) => ({ ...prev, soundEffectsEnabled: enabled }))}
                  />
                </div>

                <div className="ws-settings-pane-stack" hidden={!showPane("capture")}>
                  <section className="ws-settings-card" data-group="capture">
                    <div className="ws-settings-card-head">
                      <div>
                        <h2>快速记录</h2>
                        <p className="ws-hint">全局呼出闪念胶囊的快捷键状态与手动入口。</p>
                      </div>
                    </div>
                    <div className="ws-settings-body">
                      {/* 这段文案曾写「关闭主窗口后仍可从系统托盘呼出胶囊」——两半都不成立：
                          ① Go 壳没有任何系统托盘实现；
                          ② ApplicationShouldTerminateAfterLastWindowClosed: true，关闭主窗口即结束应用。 */}
                      {inShell() ? (
                        <p className="ws-hint">胶囊靠 Option+Space 或下面的按钮打开；关闭主窗口会结束应用（单窗口模型，没有常驻托盘）。</p>
                      ) : (
                        <DesktopOnlyHint text="全局快捷键仅在桌面客户端可用。" />
                      )}
                      {shortcutStatus ? <p className="ws-hint" role={shortcutStatus.registered ? "status" : "alert"}>
                        {shortcutStatus.registered ? `${/Mac/.test(navigator.platform) ? "Option+Space" : shortcutStatus.shortcut} 已注册` : `全局快捷键未注册：${shortcutStatus.error ?? "快捷键可能被其他应用占用"}。可用下面的「打开闪念胶囊」按钮打开。`}
                      </p> : null}
                      {inShell() ? <div className="ws-probe-row"><button type="button" className="ws-bordered" onClick={() => {
                        void invoke("toggle_capsule").catch(err => { setSaveStatus("error"); setSaveMessage(userError(err)); });
                      }}>打开闪念胶囊</button></div> : null}
                    </div>
                  </section>
                </div>

                <div className="ws-settings-pane-stack" hidden={!showPane("ai")}>
                  <SettingsAiSection
                    materials={materials}
                    cards={cards}
                    personalizationOn={personalizationOn}
                    onTogglePersonalization={togglePersonalization}
                    draftSettings={draftSettings}
                    onPatchSettings={(patch) => {
                      setLocalAiAutoFilled(null);
                      setDraftSettings((prev) => ({ ...prev, ...patch }));
                    }}
                    draftKey={draftKey}
                    onDraftKeyChange={setDraftKey}
                    probeStatus={probeStatus}
                    probeMessage={probeMessage}
                    onProbe={() => void handleProbe()}
                    localAiServices={inShell() ? localAiServices : undefined}
                    localAiStatus={inShell() ? localAiStatus : undefined}
                    localAiAutoFilled={inShell() ? localAiAutoFilled : undefined}
                    onRescanLocalAi={inShell() ? () => void scanLocalAi(false) : undefined}
                    onApplyLocalAi={inShell() ? (svc) => applyLocalAiService(svc, false) : undefined}
                    fetchedModels={fetchedModels}
                    fetchedFreeModels={fetchedFreeModels}
                    modelsStatus={modelsStatus}
                    modelsError={modelsError}
                    onRefreshModels={inShell() ? (override) => {
                      void fetchModelsFor(override?.baseURL ?? draftSettings.baseURL, override?.apiKey ?? draftKey);
                    } : undefined}
                  />
                </div>

                <div className="ws-settings-pane-stack" hidden={!showPane("modules")}>
                  <SettingsModulesSection
                    rawSettings={file.raw}
                    draftPlugins={draftPlugins}
                    draftReviewEnabled={draftReviewEnabled}
                    asrModel={asrModel}
                    setDraftPlugins={setDraftPlugins}
                    setDraftReviewEnabled={setDraftReviewEnabled}
                  />
                </div>

                <div className="ws-settings-pane-stack" hidden={!showPane("data")}>
                  <SettingsDataSection
                    dir={dir}
                    onExportMarkdown={onExportMarkdown}
                    onExportAnkiTsv={onExportAnkiTsv}
                    onExportKfBackup={onExportKfBackup}
                    onBackupToDirectory={onBackupToDirectory}
                    onWebdavUpload={onWebdavUpload}
                    onRestoreKfBackup={onRestoreKfBackup}
                    onExportCardsJson={onExportCardsJson}
                    webdavReady={webdavReady}
                    webdavBusy={webdavBusy}
                    webdavUrl={webdavUrl}
                    webdavUser={webdavUser}
                    webdavPass={webdavPass}
                    webdavRemember={webdavRemember}
                    webdavEncrypt={webdavEncrypt}
                    webdavMessage={webdavMessage}
                    backupPassphrase={backupPassphrase}
                    setWebdavBusy={setWebdavBusy}
                    setWebdavMessage={setWebdavMessage}
                    setWebdavUrl={setWebdavUrl}
                    setWebdavUser={setWebdavUser}
                    setWebdavPass={setWebdavPass}
                    setWebdavRemember={setWebdavRemember}
                    setWebdavEncrypt={setWebdavEncrypt}
                    onBackupPassphraseChange={onBackupPassphraseChange}
                    syncPassphrase={syncPassphrase}
                    syncPassphraseDraft={syncPassphraseDraft}
                    onSyncPassphraseDraftChange={setSyncPassphraseDraft}
                    onSaveSyncPassphrase={() => void saveSyncPassphrase()}
                    onClearSyncPassphrase={() => void clearSyncPassphrase()}
                    onRunSyncNow={() => void runSyncNow()}
                    onResealRemote={() => void resealRemote()}
                    onRefreshSyncState={() => void refreshSyncState()}
                    androidImportBusy={androidImportBusy}
                    onImportFromAndroid={() => void importFromAndroid()}
                    syncMessage={syncMessage}
                    syncConflicts={syncConflicts}
                    conflictTitles={conflictTitles}
                    conflictDrafts={conflictDrafts}
                    onResolveSyncConflict={(id, resolution, body, title) => void resolveSyncConflict(id, resolution, body, title)}
                    syncDevices={syncDevices}
                    onRevokeSyncDevice={(deviceId) => void revokeSyncDevice(deviceId)}
                    syncSnapshots={syncSnapshots}
                    syncSnapshotBusy={syncSnapshotBusy}
                    onRestoreMergeSnapshot={(p) => void restoreMergeSnapshot(p)}
                  />
                </div>

                <div className="ws-settings-pane-stack" hidden={!showPane("storage")}>
                  <section className="ws-settings-card" data-group="advanced-tools">
                    <div className="ws-settings-card-head">
                      <div>
                        <h2>存储维护与笔记结构</h2>
                        <p className="ws-hint">按需展开管理快照、索引、字段、标签层级、视图与筛选（仅桌面客户端）。</p>
                      </div>
                    </div>
                    <div className="ws-settings-body ws-settings-subpanels">
                      <details className="ws-settings-disclosure">
                        <summary>网页快照占用与清理</summary>
                        <div className="ws-settings-disclosure-body"><SnapshotUsagePanel /></div>
                      </details>
                      <details className="ws-settings-disclosure">
                        <summary>文档附件索引重建</summary>
                        <div className="ws-settings-disclosure-body"><AttachmentIndexPanel dir={dir} /></div>
                      </details>
                      <details className="ws-settings-disclosure">
                        <summary>已有附件 OCR 补识别</summary>
                        <div className="ws-settings-disclosure-body"><OCRBackfillPanel dir={dir} enabled={pluginEnabledIn(file.raw, "official-image-ocr")} /></div>
                      </details>
                      <details className="ws-settings-disclosure">
                        <summary>自定义笔记字段</summary>
                        <div className="ws-settings-disclosure-body"><PropertySchemaPanel /></div>
                      </details>
                      <details className="ws-settings-disclosure">
                        <summary>标签层级管理</summary>
                        <div className="ws-settings-disclosure-body"><TagTreePanel /></div>
                      </details>
                      <details className="ws-settings-disclosure">
                        <summary>保存的笔记视图</summary>
                        <div className="ws-settings-disclosure-body"><ViewsPanel /></div>
                      </details>
                      <details className="ws-settings-disclosure">
                        <summary>笔记类型与模板</summary>
                        <div className="ws-settings-disclosure-body"><NoteTypesPanel /></div>
                      </details>
                      <details className="ws-settings-disclosure">
                        <summary>高级筛选规则</summary>
                        <div className="ws-settings-disclosure-body"><NoteFilterPanel /></div>
                      </details>
                    </div>
                  </section>

                  <LocalEmbedPanel />

                  <VectorIndexPanel dir={dir} providerId={file.settings.providerId} baseURL={file.settings.baseURL} apiKey={apiKey} />

                  <TaskQueuePanel dir={dir} />
                </div>

                <div className="ws-settings-pane-stack" hidden={!showPane("mcp")}>
                  <section data-group="mcp" className="ws-settings-card">
                    <div className="ws-settings-card-head">
                      <div>
                        <h2>MCP 外部代理接入</h2>
                        <p className="ws-hint">
                          让 Cursor / Claude Code / DeepSeek Harness 把这个知识库当作统一外部记忆库调用。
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
                </div>

                <div className="ws-settings-pane-stack" hidden={!showPane("about")}>
                  <section data-group="about" className="ws-settings-card">
                    <div className="ws-settings-card-head">
                      <div>
                        <h2>关于 KnowFlick</h2>
                        <p className="ws-hint">KnowFlick Workbench {appVersion}</p>
                      </div>
                    </div>
                    <div className="ws-settings-body">
                      <p className="ws-hint">
                        <a href="https://github.com/bitterSmilezzz/knowflick/blob/main/docs/PRIVACY.md" target="_blank" rel="noreferrer">隐私与数据说明</a>
                        {" · "}
                        <a href="https://github.com/bitterSmilezzz/knowflick/blob/main/THIRD_PARTY_NOTICES.md" target="_blank" rel="noreferrer">第三方组件与许可</a>
                      </p>
                    </div>
                  </section>
                </div>
              </form>
            </div>
          </div>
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

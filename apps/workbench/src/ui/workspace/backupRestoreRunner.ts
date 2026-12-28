import { mergeSearchHistory, validateSearchHistorySnapshot } from "../../domain/searchHistory";
import {
  BACKUP_BROWSER_FORMAT_GAP,
  BACKUP_FORMAT_GAP,
  BACKUP_V5_FORMAT_GAP,
  BACKUP_V6_FORMAT_GAP,
  BACKUP_V6_NO_R4_GAP,
  BACKUP_V7_FORMAT_GAP,
  BACKUP_V7_NO_R4_GAP,
  BACKUP_V8_FORMAT_GAP,
  BACKUP_V8_NO_R4_GAP,
  BACKUP_V9_FORMAT_GAP,
  BACKUP_V9_NO_R4_GAP,
  BACKUP_V10_FORMAT_GAP,
  BACKUP_V10_NO_R4_GAP,
  BACKUP_V11_FORMAT_GAP,
  BACKUP_V11_NO_R4_GAP,
  mailSourcesWithoutOriginal,
  r4SourceBinding,
  restoreKfBackup,
  type RestoredBackup,
} from "../../domain/systemBackup";
import { confirmDialog } from "./AppDialog";
import {
  executeRestore,
  restoreFailuresToMarkdown,
  summarizeRestore,
  type RestoreSink,
} from "./backupRestore";

/** 根据恢复包包含的数据段与 profile 生成如实的缺口与风险说明。 */
export function resolveBackupScopeWarning(restored: RestoredBackup): string {
  const gap =
    restored.manifest.profile === "browser"
      ? BACKUP_BROWSER_FORMAT_GAP
      : restored.deletedRecords !== undefined
        ? restored.r4 === undefined
          ? BACKUP_V11_NO_R4_GAP
          : BACKUP_V11_FORMAT_GAP
        : restored.searchHistory !== undefined
          ? restored.r4 === undefined
            ? BACKUP_V10_NO_R4_GAP
            : BACKUP_V10_FORMAT_GAP
          : restored.reviewHistory !== undefined
            ? restored.r4 === undefined
              ? BACKUP_V9_NO_R4_GAP
              : BACKUP_V9_FORMAT_GAP
            : restored.mail !== undefined
              ? restored.r4 === undefined
                ? BACKUP_V8_NO_R4_GAP
                : BACKUP_V8_FORMAT_GAP
              : restored.subscriptions !== undefined
                ? restored.r4 === undefined
                  ? BACKUP_V7_NO_R4_GAP
                  : BACKUP_V7_FORMAT_GAP
                : restored.noteRevisions !== undefined
                  ? restored.r4 === undefined
                    ? BACKUP_V6_NO_R4_GAP
                    : BACKUP_V6_FORMAT_GAP
                  : restored.r4 === undefined
                    ? BACKUP_FORMAT_GAP
                    : BACKUP_V5_FORMAT_GAP;

  const mailSourceGaps = mailSourcesWithoutOriginal(restored.mail, restored.deletedRecords);
  return (
    `${gap}` +
    `${restored.subscriptions?.excludedCount ? `；${restored.subscriptions.excludedCount} 条订阅未纳入备份` : ""}` +
    `${mailSourceGaps ? `；${mailSourceGaps} 条邮件去重记录所指素材已删除或缺失且原件未纳入备份` : ""}` +
    `${restored.mail ? "；邮箱密码不在备份中，恢复后需重新输入；自动同步账号可能联网" : ""}` +
    `${restored.manifest.schemaVersion === 1 ? "；旧版备份可能还不含笔记、知识库和附件" : ""}` +
    `${restored.uncheckedMediaPaths?.length ? `；${restored.uncheckedMediaPaths.length} 个旧版附件没有字节校验和，完整性未验证` : ""}`
  );
}

/** 构造备份恢复前展示给用户的结构化预览文案（首行为标题）。 */
export function buildRestorePreviewLines(
  fileName: string,
  restored: RestoredBackup,
  scopeWarning: string,
): string[] {
  const exportedText = restored.manifest.exportedAt
    ? new Date(restored.manifest.exportedAt).toLocaleString("zh-CN")
    : "未知时间";
  return [
    `确认从「${fileName}」恢复？`,
    `格式：v${restored.manifest.schemaVersion}${restored.manifest.profile === "browser" ? "（浏览器版）" : ""} · 备份时间：${exportedText}`,
    `内容：笔记 ${restored.notes.length} 篇 · 卡片 ${restored.cards.length} 张 · 素材 ${restored.materials.length} 条 · 产物 ${restored.artifacts.length} 个 · 附件 ${restored.media.size} 个`,
    `设置：${restored.settings ? "包含设置，将替换当前设置" : "不含设置，当前设置保留"}`,
    `提示：${scopeWarning}`,
    "这是合并恢复：同标识记录保留本地内容并报告冲突。此操作不可撤销。",
  ];
}

export interface BackupRestoreRunnerPorts {
  dir: string;
  backupPassphrase: string;
  inShell: () => boolean;
  setBusyLabel: (label: string) => void;
  setError: (message: string) => void;
  setStickyNotice: (message: string) => void;
  isEncryptedBackup: (bytes: Uint8Array) => boolean;
  decryptBackup: (passphrase: string, bytes: Uint8Array) => Promise<Uint8Array>;
  validateR4: (snapshot: Exclude<RestoredBackup["r4"], undefined>, dir: string) => Promise<unknown>;
  validateSubscriptions: (snapshot: NonNullable<RestoredBackup["subscriptions"]>, dir: string) => Promise<unknown>;
  validateMail: (snapshot: NonNullable<RestoredBackup["mail"]>, dir: string) => Promise<unknown>;
  validateReviewHistory: (snapshot: NonNullable<RestoredBackup["reviewHistory"]>, dir: string) => Promise<unknown>;
  stageMedia: (rel: string, bytes: Uint8Array) => Promise<string>;
  updateMaterial: (
    binding: ReturnType<typeof r4SourceBinding>,
    material: RestoredBackup["materials"][number],
  ) => ReturnType<RestoreSink["updateMaterial"]>;
  updateCard: (
    binding: ReturnType<typeof r4SourceBinding>,
    card: RestoredBackup["cards"][number],
  ) => ReturnType<RestoreSink["updateCard"]>;
  saveArtifact: RestoreSink["saveArtifact"];
  saveSettings: NonNullable<RestoreSink["saveSettings"]>;
  restoreR4: NonNullable<RestoreSink["restoreR4"]>;
  restoreSubscriptions: NonNullable<RestoreSink["restoreSubscriptions"]>;
  restoreMail: NonNullable<RestoreSink["restoreMail"]>;
  restoreReviewHistory: NonNullable<RestoreSink["restoreReviewHistory"]>;
  readExistingSearchHistory: () => Promise<string | null>;
  persistSearchHistory: (history: string[]) => Promise<void>;
  replaceSearchHistory: (history: string[]) => void;
  restoreDeletedRecords: NonNullable<RestoreSink["restoreDeletedRecords"]>;
  restoreSnapshots: NonNullable<RestoreSink["restoreSnapshots"]>;
  restoreOcrCorrections: NonNullable<RestoreSink["restoreOcrCorrections"]>;
  restoreProperties: NonNullable<RestoreSink["restoreProperties"]>;
  restoreNoteMeta: NonNullable<RestoreSink["restoreNoteMeta"]>;
  restoreNote: (
    binding: ReturnType<typeof r4SourceBinding>,
    note: RestoredBackup["notes"][number],
  ) => ReturnType<NonNullable<RestoreSink["restoreNote"]>>;
  restoreNoteHistory: (
    binding: ReturnType<typeof r4SourceBinding>,
    note: RestoredBackup["notes"][number],
    revisions: NonNullable<RestoredBackup["noteRevisions"]>,
  ) => ReturnType<NonNullable<RestoreSink["restoreNote"]>>;
  refreshArtifacts: () => Promise<void>;
  reloadSettings: () => Promise<void>;
  reloadWorkspace: () => Promise<void>;
  onMarkWritesStarted: () => void;
}

/**
 * 执行 `.kfbackup` 完整只读预览 → 确认 → 合并恢复 → 回执流程。
 *
 * 所有宿主命令通过端口注入，避免界面编排模块直接依赖 `shell/store`。
 */
export async function runBackupRestoreFlow(
  chosen: File,
  ports: BackupRestoreRunnerPorts,
): Promise<void> {
  ports.setBusyLabel("正在读取并预览备份…");
  let buffer: Uint8Array = new Uint8Array(await chosen.arrayBuffer());
  if (ports.isEncryptedBackup(buffer)) {
    if (!ports.backupPassphrase) {
      throw new Error("这是口令加密的备份，请先在「设置 → 备份与恢复」里填入备份口令");
    }
    buffer = await ports.decryptBackup(ports.backupPassphrase, buffer);
  }
  const isZip = /\.kfbackup$/i.test(chosen.name) || (buffer[0] === 0x50 && buffer[1] === 0x4b);
  const restored = restoreKfBackup(isZip ? buffer : new TextDecoder().decode(buffer));
  const desktopOnlyData =
    restored.r4 !== undefined ||
    restored.noteRevisions !== undefined ||
    restored.mail !== undefined ||
    restored.reviewHistory !== undefined ||
    restored.deletedRecords !== undefined ||
    restored.noteMeta !== undefined ||
    (restored.searchHistory !== undefined && restored.manifest.profile !== "browser");
  if (desktopOnlyData && !ports.inShell()) {
    throw new Error("此备份包含桌面数据，请使用桌面工作台恢复");
  }
  if (restored.r4 !== undefined) await ports.validateR4(restored.r4, ports.dir);
  if (restored.subscriptions !== undefined) await ports.validateSubscriptions(restored.subscriptions, ports.dir);
  if (restored.mail !== undefined) await ports.validateMail(restored.mail, ports.dir);
  if (restored.reviewHistory !== undefined) await ports.validateReviewHistory(restored.reviewHistory, ports.dir);

  const scopeWarning = resolveBackupScopeWarning(restored);
  const previewLines = buildRestorePreviewLines(chosen.name, restored, scopeWarning);
  if (
    !(await confirmDialog({
      title: previewLines[0],
      message: previewLines.slice(1).join("\n"),
      confirmLabel: "确认恢复",
      destructive: true,
    }))
  ) {
    return;
  }

  ports.setBusyLabel("正在恢复备份…");
  const historyByNote = new Map<string, NonNullable<typeof restored.noteRevisions>>();
  for (const revision of restored.noteRevisions ?? []) {
    const history = historyByNote.get(revision.noteId) ?? [];
    history.push(revision);
    historyByNote.set(revision.noteId, history);
  }

  ports.onMarkWritesStarted();
  const report = await executeRestore(restored, ports.dir, ports.stageMedia, {
    updateMaterial: (m) =>
      ports.updateMaterial(
        restored.r4 === undefined ? { protected: false, fingerprint: null } : r4SourceBinding(restored.r4, "material", m.id),
        m,
      ),
    updateCard: (c) =>
      ports.updateCard(
        restored.r4 === undefined ? { protected: false, fingerprint: null } : r4SourceBinding(restored.r4, "card", c.id),
        c,
      ),
    saveArtifact: ports.saveArtifact,
    saveSettings: restored.settings ? ports.saveSettings : undefined,
    restoreR4: restored.r4 !== undefined ? ports.restoreR4 : undefined,
    restoreSubscriptions: restored.subscriptions !== undefined ? ports.restoreSubscriptions : undefined,
    restoreMail: restored.mail !== undefined ? ports.restoreMail : undefined,
    restoreReviewHistory: restored.reviewHistory !== undefined ? ports.restoreReviewHistory : undefined,
    restoreSearchHistory:
      restored.searchHistory !== undefined
        ? async (imported) => {
            let existing: string[];
            try {
              const raw = await ports.readExistingSearchHistory();
              existing = raw === null ? [] : validateSearchHistorySnapshot(JSON.parse(raw) as unknown);
            } catch {
              throw new Error("本机搜索历史损坏或无法读取，未覆盖本机记录");
            }
            const merged = mergeSearchHistory(existing, imported);
            try {
              await ports.persistSearchHistory(merged.history);
            } catch {
              throw new Error("搜索历史合并写入失败");
            }
            ports.replaceSearchHistory(merged.history);
            return {
              added: merged.added,
              skipped: merged.skipped,
              alreadyPresent: merged.alreadyPresent,
              overLimit: merged.overLimit,
            };
          }
        : undefined,
    restoreDeletedRecords: restored.deletedRecords !== undefined ? ports.restoreDeletedRecords : undefined,
    restoreSnapshots: restored.snapshots !== undefined ? ports.restoreSnapshots : undefined,
    restoreOcrCorrections: restored.ocrCorrections !== undefined ? ports.restoreOcrCorrections : undefined,
    restoreProperties: restored.noteProperties !== undefined ? ports.restoreProperties : undefined,
    restoreNoteMeta: restored.noteMeta !== undefined ? ports.restoreNoteMeta : undefined,
    restoreNote:
      restored.noteRevisions !== undefined
        ? (note) =>
            ports.restoreNoteHistory(
              restored.r4 === undefined ? { protected: false, fingerprint: null } : r4SourceBinding(restored.r4, "note", note.id),
              note,
              historyByNote.get(note.id) ?? [],
            )
        : restored.r4 !== undefined
          ? (note) => ports.restoreNote(r4SourceBinding(restored.r4!, "note", note.id), note)
          : undefined,
  });

  const summary = summarizeRestore(report);
  try {
    await ports.refreshArtifacts();
  } catch {
    // 保留当前缓存；产物页和下次备份会显示仓储读取错误。
  }
  if (report.failures.length > 0) {
    console.warn("[备份恢复] 部分条目未能写入：", report.failures);
  }
  if (report.partial) {
    const md = restoreFailuresToMarkdown(report);
    ports.setError(
      `备份恢复是部分完成：${summary}。${report.failures.length} 条未能写入。${scopeWarning}` +
        "——本地内容已经改变，不会自动回滚。失败明细已复制到剪贴板（也可在控制台查看）。",
    );
    try {
      await navigator.clipboard?.writeText(md);
    } catch {
      /* 剪贴板不可用时不阻断 */
    }
    try {
      const blob = new Blob([md], { type: "text/markdown" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = "knowflick-restore-failures.md";
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 2000);
    } catch {
      /* 下载不可用时至少还有剪贴板与控制台 */
    }
  } else {
    ports.setStickyNotice(`备份恢复完成：${summary}。${scopeWarning}，这些内容无法从此包恢复。`);
  }
  if (restored.settings) {
    await ports.reloadSettings();
  }
  await ports.reloadWorkspace();
}

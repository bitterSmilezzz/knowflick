/**
 * 兼容入口：按职责拆分为无环子模块 `constants` / `validators` / `archive`。
 * 保留本 barrel 使既有导入路径与动态 `import('/src/domain/systemBackup.ts')` 冒烟零改动。
 */
export {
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
  legacyFnvChecksum,
  snapshotCountMismatch,
  type BackupManifest,
  type DeletedRecordsSnapshot,
  type DeletedRestoreCounts,
  type MailRestoreCounts,
  type MailSnapshot,
  type OCRCorrectionRow,
  type RestoredBackup,
  type SubscriptionSnapshot,
} from "./systemBackup/constants";
export {
  countBackupNoteMeta,
  countBackupProperties,
  mailSourcesWithoutOriginal,
  r4SourceBinding,
  validateOCRCorrections,
  validateSnapshots,
} from "./systemBackup/validators";
export {
  createKfBackupArchive,
  downloadKfBackup,
  kfBackupBytes,
  restoreKfBackup,
  stripSecrets,
  unpackZipStore,
  unpackZipStoreBinary,
} from "./systemBackup/archive";

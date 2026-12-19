// 本文件内部要用 inShell 做「壳内走命令 / 浏览器走降级」的分支，所以这里 as 成值导入；
// 对外的公开出口在下方 `export { inShell }`（re-export 自 platform.ts）。
import { inShell } from "./platform";
import { invoke } from "./bridge/invoke";
import { open } from "./bridge/dialog";
import { base64ToBytes, bytesToBase64 } from "./base64";
import type { KnowledgeCard } from "../domain/card";
import type { CaptureFragmentInput, CaptureFragmentResult, FragmentKind, FragmentRecord, FragmentStatus } from "../domain/fragment";
import type {
  LearningAdjustment, LearningCoverage, LearningGoal, LearningGoalInput, LearningPlan, PlanProgress, ReadinessReport,
  MockAnswer, MockAnswerInput, MockExam, MockExamInput, TutorInput,
  QuestionAttempt, QuestionAttemptInput, QuestionFilter, QuizQuestion, QuestionInput, SyllabusNode, SyllabusNodeInput,
  CandidateFilter, CandidateSearchInput, StoredAuthorityCandidate,
} from "../domain/learning";
import type { FeedItem, FeedItemCounts, FeedItemFilter, FeedItemState, FeedSource, FeedSourceInput } from "../domain/feeds";
import type {
  MediaBlobInfo, MediaCleanupResult, MediaUsageReport, MeetingPackExport, RecordingUploadInfo, SyncRunV2Result,
} from "../domain/media";

// 形状定义在 domain/dto.ts（T11）：宿主从领域层取，domain 不再依赖宿主。
export type { RawMaterial } from "../domain/dto";
import type { RawMaterial } from "../domain/dto";

export interface DbStats {
  totalCards: number;
  totalMaterials: number;
  inboxMaterials: number;
  favoriteCards: number;
  seenCards: number;
  dueCards: number;
}

export interface StoreSnapshot {
  dir: string;
  cards: string | null;
  backup: string | null;
  backup2: string | null;
  settings: string | null;
  searchHistory: string | null;
}

export const SEARCH_HISTORY_STORAGE_KEY = "knowflick.searchHistory.v1";

// 平台判定已搬到 `shell/platform.ts`（C3 第一批）：它是平台事实、不是命令门面的一部分。
// **刻意不在这里 re-export** —— 留下旧出口等于给「从命令门面问平台事实」留一条回流路，
// 而守卫只能拦住「新增文件」，拦不住「有人图省事又写回 store」。搬迁已覆盖全部调用点（含测试）。

export function loadStore(dir?: string): Promise<StoreSnapshot> {
  return invoke("load_store", { dir: dir ?? null });
}

export function saveCards(dir: string, text: string): Promise<void> {
  return invoke("save_cards", { dir, text });
}

export function saveSettings(dir: string, text: string): Promise<void> {
  return invoke("save_settings", { dir, text });
}

export async function saveSearchHistory(dir: string, text: string): Promise<void> {
  if (inShell()) {
    await invoke("save_search_history", { dir, text });
    return;
  }
  localStorage.setItem(SEARCH_HISTORY_STORAGE_KEY, text);
}

export function readArchive(path: string): Promise<{ cards: string; settings: string | null }> {
  return invoke("read_archive", { path });
}

export async function pickImportArchive(): Promise<string | null> {
  const selected = await open({
    directory: false,
    multiple: false,
    filters: [{ name: "KnowFlick 归档", extensions: ["zip", "json"] }],
  });
  return typeof selected === "string" ? selected : null;
}

export function readApiKey(dir: string): Promise<string> {
  return invoke("read_api_key", { dir });
}

export function writeApiKey(dir: string, value: string): Promise<void> {
  return invoke("write_api_key", { dir, value });
}

/** 原生拖放进窗口的文件：macOS 给的是路径，WebView 里的 File 拿不到路径，所以读回内容。 */
export interface DroppedFile {
  name: string;
  text: string;
  dataB64: string;
  size: number;
  mime: string;
}

export function readDroppedFile(path: string): Promise<DroppedFile> {
  return invoke("read_dropped_file", { path });
}

export function readTextFile(path: string): Promise<string> {
  return invoke("read_text_file", { path });
}

/** 把文本写到用户选定的位置（单篇笔记导出用；与 readTextFile 对称）。 */
/** 一篇笔记的历史修订（元信息）。桌面端才读得到——浏览器体验没有修订表。 */
export function noteHistoryList(dir: string, id: string): Promise<import("../domain/note").NoteRevisionSummary[]> {
  return invoke("note_history_list", { dir, id });
}

/** 读某一版完整内容；不存在时返回 null。 */
export function noteHistoryRead(dir: string, id: string, revision: number): Promise<import("../domain/note").NoteRevision | null> {
  return invoke("note_history_read", { dir, id, revision });
}

export function writeTextFile(path: string, contents: string): Promise<void> {
  return invoke("write_text_file", { path, contents });
}

/** 保存对话框：Markdown 单篇导出。文件类型写 md，别让用户以为导出的是备份包。 */
export async function pickMarkdownSavePath(defaultName = "笔记.md"): Promise<string | null> {
  const { save } = await import("./bridge/dialog");
  const selected = await save({
    defaultPath: defaultName,
    filters: [{ name: "Markdown 笔记", extensions: ["md", "markdown", "txt"] }],
  });
  return typeof selected === "string" ? selected : null;
}

export async function pickNoteFile(): Promise<string | null> {
  const selected = await open({
    directory: false,
    multiple: false,
    filters: [{ name: "笔记", extensions: ["md", "markdown", "txt", "json"] }],
  });
  return typeof selected === "string" ? selected : null;
}

export async function pickLibraryDir(): Promise<string | null> {
  const selected = await open({ directory: true, multiple: false });
  return typeof selected === "string" ? selected : null;
}

export function fetchClip(url: string): Promise<{ text: string; finalUrl: string }> {
  return invoke("fetch_clip", { url });
}

/**
 * 调一次对话补全。桌面端走 Rust（reqwest，规避 webview 的 CORS 限制）；
 * 浏览器体验模式没有 Rust 壳，改用 fetch 直连。
 *
 * 浏览器模式下服务商要放开 CORS 才通；不通时错误信息里说明原因，
 * 不要让用户对着一个网络错误猜。
 */
/**
 * 抹掉服务端错误原文里可能出现的凭据。
 *
 * 邮箱侧早就定了原则：「错误不回显密钥——不把服务端原文透给界面」
 * （见 docs/EMAIL_INTEGRATION.md）。AI 侧此前把响应原文前 200 字符直接显示，
 * 而部分服务商在 401 里会回显 API key（OpenAI 会截断，自建网关常常不截）。
 * 界面上的密钥一旦被截图或分享就泄露了，所以这里统一抹掉。
 */
export function redactSecrets(text: string): string {
  return text
    // 常见 key 前缀：sk-、sk-proj-、gsk_、xai-、Bearer 后面的整串
    .replace(/\b(sk|rk|gsk|xai|api)[-_][A-Za-z0-9_-]{8,}/gi, "[已隐藏的密钥]")
    .replace(/\bBearer\s+[A-Za-z0-9._-]{8,}/gi, "Bearer [已隐藏的密钥]")
    // 长随机串（32 位以上）多半是凭据，一并抹掉
    .replace(/\b[A-Za-z0-9_-]{32,}\b/g, "[已隐藏的长串]");
}

export async function completeChat(endpoint: string, apiKey: string, body: string): Promise<string> {
  if (inShell()) {
    return invoke("complete_chat", { endpoint, apiKey, body });
  }
  const isAnthropic = endpoint.includes("anthropic.com");
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (isAnthropic) {
    headers["x-api-key"] = apiKey;
    headers["anthropic-version"] = "2023-06-01";
  } else if (apiKey) {
    headers.Authorization = `Bearer ${apiKey}`;
  }
  let response: Response;
  try {
    // 没有超时的请求会让界面一直停在「处理中」——用户既看不出在等什么，
    // 也没有退出的办法。桌面端 reqwest 已有 120 秒超时，这里对齐。
    response = await fetch(endpoint, {
      method: "POST",
      headers,
      body,
      signal: AbortSignal.timeout(120_000),
    });
  } catch (err) {
    const timedOut = err instanceof DOMException && (err.name === "TimeoutError" || err.name === "AbortError");
    throw new Error(
      timedOut
        ? "模型 120 秒没有响应，已中止。可以先检查网络或换一个更小的模型，已保存的内容不受影响。"
        : `浏览器模式无法直接请求该服务商（跨域被拒绝）：${String(err)}。请在桌面客户端使用，或换一个允许跨域的服务商。`
    );
  }
  const text = await response.text();
  if (!response.ok) {
    throw new Error(`API 返回 ${response.status}：${redactSecrets(text).slice(0, 200)}`);
  }
  const parsed = JSON.parse(text) as {
    choices?: Array<{ message?: { content?: string } }>;
    content?: Array<{ text?: string }>;
  };
  if (parsed.choices?.[0]?.message?.content) return parsed.choices[0].message.content;
  if (parsed.content?.[0]?.text) return parsed.content[0].text;
  return text;
}

export function exportArchive(dir: string, dest: string): Promise<void> {
  return invoke("export_archive", { dir, dest });
}

/** 把前端生成的字节写到用户选定路径（壳内备份导出；WebView 里没有浏览器下载）。 */
export async function writeFileBytes(dest: string, data: Uint8Array): Promise<string> {
  return invoke("write_file_bytes", { dest, dataB64: await bytesToBase64(data) });
}

export function exportCardsJson(dir: string, dest: string): Promise<void> {
  return invoke("export_cards_json", { dir, dest });
}

// 实现已搬到 `shell/platform.ts`（C3 第二批）：打开外链是平台动作，不是命令门面的一部分。
// **不在这里转出** —— 与 `inShell` 同一口径：留旧出口就是给回流留路。
// 三个界面文件（DesktopOnlyHint / EntryInspector / AsrModelPanel）已一并改从 platform 取。

export async function pickExportPath(defaultName = "knowflick-backup.zip"): Promise<string | null> {
  const { save } = await import("./bridge/dialog");
  const selected = await save({
    defaultPath: defaultName,
    filters: [
      { name: "ZIP 备份包（卡片 + 设置）", extensions: ["zip"] },
      { name: "JSON 卡片数据", extensions: ["json"] },
    ],
  });
  return typeof selected === "string" ? selected : null;
}

export function dbLoadCards(dir?: string, limit?: number, offset?: number): Promise<KnowledgeCard[]> {
  return invoke("db_load_cards", { dir: dir ?? null, limit: limit ?? null, offset: offset ?? null });
}

export interface DatabaseBackupSnapshot {
  materials: RawMaterial[];
  cards: KnowledgeCard[];
  notes: unknown[];
  noteRevisions: import("../domain/note").NoteRevision[];
  subscriptions: import("../domain/systemBackup").SubscriptionSnapshot | null;
  subscriptionsError: string | null;
  mail: import("../domain/systemBackup").MailSnapshot | null;
  mailError: string | null;
  reviewHistory: import("../domain/reviewHistory").ReviewHistorySnapshot | null;
  reviewHistoryError: string | null;
  knowledgeBases: import("../domain/note").KnowledgeBase[];
  membership: Record<string, number>;
  artifacts: Artifact[];
  artifactsError: string | null;
  deletedRecords: import("../domain/systemBackup").DeletedRecordsSnapshot | null;
  deletedRecordsError: string | null;
  /** 网页快照行（P1-2）；空表是 []，读失败是 null + 错误原因。 */
  snapshots: unknown[] | null;
  snapshotsError: string | null;
  /** 笔记属性定义与取值（P2-1，用户数据）。 */
  noteProperties: unknown | null;
  notePropertiesError: string | null;
  /** OCR 人工纠错行（P1-1.3）：用户亲手改的文字，重新识别不可能再生。 */
  ocrCorrections: unknown[] | null;
  ocrCorrectionsError: string | null;
  /** 标签/别名/视图/类型/核实记录（P2-3~P2-7）：用户亲手建的结构数据。 */
  noteMeta: unknown | null;
  noteMetaError: string | null;
  r4: unknown | null;
  r4Error: string | null;
}

export function backupCaptureDatabase(dir?: string): Promise<DatabaseBackupSnapshot> {
  return invoke("backup_capture_database", { dir: dir ?? null });
}

export function backupValidateR4(snapshot: unknown, dir?: string): Promise<void> {
  return invoke("backup_validate_r4", { snapshot, dir: dir ?? null });
}

export function backupRestoreR4(snapshot: unknown, dir?: string): Promise<number> {
  return invoke("backup_restore_r4", { snapshot, dir: dir ?? null });
}

export function backupValidateSubscriptions(snapshot: unknown, dir?: string): Promise<void> {
  return invoke("backup_validate_subscriptions", { snapshot, dir: dir ?? null });
}

export function backupRestoreSubscriptions(snapshot: unknown, dir?: string): Promise<number> {
  return invoke("backup_restore_subscriptions", { snapshot, dir: dir ?? null });
}

export function backupValidateMail(snapshot: unknown, dir?: string): Promise<void> {
  return invoke("backup_validate_mail", { snapshot, dir: dir ?? null });
}

export function backupRestoreMail(snapshot: unknown, dir?: string): Promise<import("../domain/systemBackup").MailRestoreCounts> {
  return invoke("backup_restore_mail", { snapshot, dir: dir ?? null });
}

export function reviewHistoryPeriod(from: number, to: number, dir?: string): Promise<import("../domain/reviewHistory").ReviewHistorySnapshot> {
  return invoke("review_history_period", { from, to, dir: dir ?? null });
}

/** 评分只持久化学习字段与这条历史；线上参数是 state + event（不是整张卡）。 */
export function reviewRecord(card: KnowledgeCard, event: import("../domain/reviewHistory").ReviewEvent, dir?: string): Promise<boolean> {
  return invoke("review_record", {
    state: {
      id: card.id,
      reviewCount: card.reviewCount,
      masteryLevel: card.masteryLevel,
      lastReviewedAt: card.lastReviewedAt,
      repetition: card.repetition,
      intervalDays: card.intervalDays,
      easeFactor: card.easeFactor,
      stability: card.stability,
      difficulty: card.difficulty,
    },
    event,
    dir: dir ?? null,
  });
}

export function backupValidateReviewHistory(snapshot: unknown, dir?: string): Promise<void> {
  return invoke("backup_validate_review_history", { snapshot, dir: dir ?? null });
}

export function backupRestoreReviewHistory(snapshot: unknown, dir?: string): Promise<import("../domain/reviewHistory").ReviewRestoreCounts> {
  return invoke("backup_restore_review_history", { snapshot, dir: dir ?? null });
}

export function backupRestoreMaterial(binding: { protected: boolean; fingerprint: string | null }, material: RawMaterial, dir?: string): Promise<boolean> {
  return invoke("backup_restore_material", { ...binding, material, dir: dir ?? null });
}

export function backupRestoreCard(binding: { protected: boolean; fingerprint: string | null }, card: KnowledgeCard, dir?: string): Promise<boolean> {
  return invoke("backup_restore_card", { ...binding, card, dir: dir ?? null });
}

export function backupRestoreArtifact(artifact: Artifact, dir?: string): Promise<boolean> {
  return invoke("backup_restore_artifact", { artifact, dir: dir ?? null });
}

export function backupRestoreDeletedRecords(snapshot: import("../domain/systemBackup").DeletedRecordsSnapshot, dir?: string): Promise<import("../domain/systemBackup").DeletedRestoreCounts> {
  return invoke("backup_restore_deleted_records", { snapshot, dir: dir ?? null });
}

export function backupRestoreNote(binding: { protected: boolean; fingerprint: string | null }, note: import("../domain/note").Note, dir?: string): Promise<NoteRestoreActionShell> {
  return invoke("backup_restore_note", { ...binding, note: { ...note, tagsJson: JSON.stringify(note.tags) }, dir: dir ?? null });
}

export function backupRestoreNoteHistory(binding: { protected: boolean; fingerprint: string | null }, note: import("../domain/note").Note, history: import("../domain/note").NoteRevision[], dir?: string): Promise<NoteRestoreActionShell> {
  return invoke("backup_restore_note_history", { ...binding, note: { ...note, tagsJson: JSON.stringify(note.tags) }, history, dir: dir ?? null });
}

export function dbUpsertCard(card: KnowledgeCard, dir?: string): Promise<void> {
  return invoke("db_upsert_card", { dir: dir ?? null, card });
}

export function dbDeleteCard(id: string, dir?: string): Promise<void> {
  return invoke("db_delete_card", { dir: dir ?? null, id });
}

export function dbSearchCardsFts(query: string, dir?: string, limit?: number): Promise<KnowledgeCard[]> {
  return invoke("db_search_cards_fts", { dir: dir ?? null, query, limit: limit ?? null });
}

// ---------- 笔记与知识库（R1，契约 docs/NOTES_MODEL.md） ----------

export interface NoteSaveOutcomeShell { id: string; revision: number; created: boolean }

export function noteUpsert(note: object, baseRevision: number, dir?: string): Promise<NoteSaveOutcomeShell> {
  return invoke("note_upsert", { dir: dir ?? null, note, baseRevision });
}

export function noteEnsureFromMaterial(materialId: string, dir?: string): Promise<NoteSaveOutcomeShell> {
  return invoke("note_ensure_from_material", { dir: dir ?? null, materialId });
}

export type { CaptureFragmentInput, CaptureFragmentResult } from "../domain/fragment";

export function triggerFeedPoll(sourceId: string, dir?: string): Promise<string> {
  return invoke("trigger_feed_poll", { dir: dir ?? null, sourceId });
}

export function triggerFeedDigest(period: "daily" | "weekly" = "daily", sourceIds: string[] = [], model = "", dir?: string): Promise<string> {
  return invoke("trigger_feed_digest", { dir: dir ?? null, period, sourceIds, model });
}

export interface MediaTranscodeInput {
  inputPath: string;
  outputPath: string;
  bitrateKbps?: number;
  sampleRate?: number;
  channels?: number;
}

export function triggerMediaTranscode(input: MediaTranscodeInput, dir?: string): Promise<string> {
  return invoke("trigger_media_transcode", {
    dir: dir ?? null,
    inputPath: input.inputPath,
    outputPath: input.outputPath,
    bitrateKbps: input.bitrateKbps ?? 0,
    sampleRate: input.sampleRate ?? 0,
    channels: input.channels ?? 0,
  });
}

export interface MeetingTranscribeInput {
  noteId: string;
  audioPath: string;
  sourceRef?: string;
  model?: string;
}

export function triggerMeetingTranscribe(input: MeetingTranscribeInput, dir?: string): Promise<string> {
  return invoke("trigger_meeting_transcribe", {
    dir: dir ?? null,
    noteId: input.noteId,
    audioPath: input.audioPath,
    sourceRef: input.sourceRef ?? "",
    model: input.model ?? "",
  });
}

export interface MeetingMinutesInput {
  noteId: string;
  noteTitle?: string;
  templateId: string;
  model?: string;
  sourceRef?: string;
  transcriptRev?: number;
}

export function triggerMeetingMinutes(input: MeetingMinutesInput, dir?: string): Promise<string> {
  return invoke("trigger_meeting_minutes", {
    dir: dir ?? null,
    noteId: input.noteId,
    noteTitle: input.noteTitle ?? "",
    templateId: input.templateId,
    model: input.model ?? "",
    sourceRef: input.sourceRef ?? "",
    transcriptRev: input.transcriptRev ?? 0,
  });
}

export function captureFragment(input: CaptureFragmentInput, dir?: string): Promise<CaptureFragmentResult> {
  return invoke("capture_fragment", { dir: dir ?? null, input });
}

export interface BackupCopyResult {
  fileName: string;
  sha256: string;
  bytes: number;
  sidecar: string;
  /** WebDAV 上传时由后端回报：内容是否口令加密。 */
  encrypted?: boolean;
  /** WebDAV 上传时由后端回报：**实际上传的包**的备份格式版本。 */
  version?: number;
}

/** R3：把打包好的备份字节写到用户指定目录（版本化文件名 + SHA-256 sidecar）。 */
export function backupCopyToDirectory(targetDir: string, archiveBytes: Uint8Array): Promise<BackupCopyResult> {
  return invoke("backup_copy_to_directory", {
    targetDir,
    archiveBytes: Array.from(archiveBytes),
  });
}

// ---------- 项目记忆（R4/D06 最小闭环） ----------

export interface Project {
  id: string;
  name: string;
  description: string;
  createdAt: number;
  updatedAt: number;
  archivedAt: number | null;
}

// 授权令牌只在创建时返回；列表不包含令牌或其摘要。
export interface McpGrantRequest {
  clientLabel: string;
  scope: "project" | "library";
  projectId: string | null;
  libraryRead: boolean;
  cardWrite: boolean;
  materialWrite: boolean;
}
export interface McpGrant extends McpGrantRequest {
  id: string;
  createdAt: number;
  revokedAt: number | null;
  policyVersion: number;
}
export function mcpGrantCreate(request: McpGrantRequest, dir?: string): Promise<{ grant: McpGrant; token: string }> {
  return invoke("mcp_grant_create", { request, dir: dir ?? null });
}
export function mcpGrantList(dir?: string): Promise<McpGrant[]> {
  return invoke("mcp_grant_list", { dir: dir ?? null });
}
export interface McpAuditEntry {
  id: number;
  grantId: string;
  clientLabel: string;
  occurredAt: number;
  operation: string;
  outcome: string;
}
export function mcpGrantRevoke(id: string, dir?: string): Promise<boolean> {
  return invoke("mcp_grant_revoke", { id, dir: dir ?? null });
}
export function mcpAuditList(limit = 100, dir?: string): Promise<McpAuditEntry[]> {
  return invoke("mcp_audit_list", { limit, dir: dir ?? null });
}

// ---------- 个人画像（R4/D05：可治理的声明） ----------

export interface ProfileClaim {
  id: string;
  kind: "fact" | "inference" | "statistic";
  content: string;
  evidenceJson: string;
  scope: string;
  createdAt: number;
  confirmedAt: number | null;
  expiresAt: number | null;
  deniedAt: number | null;
  supersededBy: string | null;
  status: "active" | "paused";
}

// ---------- 目标（R4/D04） ----------

export type { Goal } from "../domain/dto";
import type { Goal } from "../domain/dto";

export function goalCreate(goal: Omit<Goal, "createdAt" | "achievedAt" | "abandonedAt" | "reviewNote" | "evidenceCount">, dir?: string): Promise<number> {
  return invoke("goal_create_cmd", { goal, dir: dir ?? null });
}

export function goalListActive(dir?: string): Promise<Goal[]> {
  return invoke("goal_list_active", { dir: dir ?? null });
}

export type { GoalEvidenceItem } from "../domain/dto";
import type { GoalEvidenceItem } from "../domain/dto";

export function goalReviewSnapshot(from: number, to: number, dir?: string): Promise<{ goals: Goal[]; evidence: GoalEvidenceItem[] }> {
  return invoke("goal_review_snapshot", { from, to, dir: dir ?? null });
}

export function goalSetScope(id: string, scope: string | null, dir?: string): Promise<void> {
  return invoke("goal_set_scope_cmd", { id, scope, dir: dir ?? null });
}

export function goalLinkEvidence(goalId: string, evidenceId: string, kind: "note" | "material", dir?: string): Promise<number> {
  return invoke("goal_link_evidence_cmd", { goalId, evidenceId, kind, dir: dir ?? null });
}

export function goalAchieve(id: string, reviewNote: string, dir?: string): Promise<boolean> {
  return invoke("goal_achieve_cmd", { id, reviewNote, dir: dir ?? null });
}

export function goalAbandon(id: string, reviewNote: string, dir?: string): Promise<boolean> {
  return invoke("goal_abandon_cmd", { id, reviewNote, dir: dir ?? null });
}

export function profileClaimAdd(claim: Omit<ProfileClaim, "createdAt" | "confirmedAt" | "expiresAt" | "deniedAt" | "supersededBy" | "status">, dir?: string): Promise<number> {
  // Rust currently deserializes the full ProfileClaim DTO even though claim_add
  // owns the timestamp and always creates an active, unconfirmed claim.
  const payload: ProfileClaim = {
    ...claim,
    createdAt: Date.now(),
    confirmedAt: null,
    expiresAt: null,
    deniedAt: null,
    supersededBy: null,
    status: "active",
  };
  return invoke("profile_claim_add", { claim: payload, dir: dir ?? null });
}

export function profileClaimsActive(dir?: string): Promise<ProfileClaim[]> {
  return invoke("profile_claims_active", { dir: dir ?? null });
}

export function profileClaimsAll(dir?: string): Promise<ProfileClaim[]> {
  return invoke("profile_claims_all", { dir: dir ?? null });
}

export function profileClaimsForAnswer(projectId?: string, dir?: string): Promise<ProfileClaim[]> {
  return invoke("profile_claims_for_answer", { dir: dir ?? null, projectId: projectId ?? null });
}

export function profileClaimConfirm(id: string, dir?: string): Promise<boolean> {
  return invoke("profile_claim_confirm", { id, dir: dir ?? null });
}

export function profileClaimPause(id: string, dir?: string): Promise<boolean> {
  return invoke("profile_claim_pause", { id, dir: dir ?? null });
}

export function profileClaimResume(id: string, dir?: string): Promise<boolean> {
  return invoke("profile_claim_resume", { id, dir: dir ?? null });
}

export function profileClaimDeny(id: string, dir?: string): Promise<boolean> {
  return invoke("profile_claim_deny", { id, dir: dir ?? null });
}

export function profileClaimDelete(id: string, dir?: string): Promise<boolean> {
  return invoke("profile_claim_delete", { id, dir: dir ?? null });
}

export function profileDenialClearByEvidence(evidenceJson: string, dir?: string): Promise<boolean> {
  return invoke("profile_denial_clear_by_evidence", { evidenceJson, dir: dir ?? null });
}

export function projectCreate(id: string, name: string, description: string, dir?: string): Promise<void> {
  return invoke("project_create_cmd", { id, name, description, dir: dir ?? null });
}

export function projectList(includeArchived: boolean, dir?: string): Promise<Project[]> {
  return invoke("project_list", { includeArchived, dir: dir ?? null });
}

export function projectAddNote(projectId: string, noteId: string, dir?: string): Promise<void> {
  return invoke("project_add_note", { projectId, noteId, dir: dir ?? null });
}

export function projectRemoveNote(projectId: string, noteId: string, dir?: string): Promise<void> {
  return invoke("project_remove_note", { projectId, noteId, dir: dir ?? null });
}

/** 项目的一个成员笔记（R4/D06 界面入口）。 */
export interface ProjectMemberShell {
  noteId: string;
  title: string;
  excerpt: string;
  addedAt: number;
  isDeleted: boolean;
}

export function projectMemberList(projectId: string, dir?: string): Promise<ProjectMemberShell[]> {
  return invoke("project_member_list", { dir: dir ?? null, projectId });
}

/**
 * 笔记 → 项目归属索引（复盘限定项目范围时用来反查）。
 * 返回 [笔记 id, 项目 id] 列表——一篇笔记可对应多个项目。
 */
export function projectMemberIndex(dir?: string): Promise<[string, string][]> {
  return invoke("project_member_index", { dir: dir ?? null });
}

export function projectArchive(projectId: string, dir?: string): Promise<boolean> {
  return invoke("project_archive_cmd", { projectId, dir: dir ?? null });
}

export function projectExportSnapshot(projectId: string, dir?: string): Promise<import("../domain/projectSkill").ProjectSkillSnapshot> {
  return invoke("project_export_snapshot", { projectId, dir: dir ?? null });
}

export function projectExportMarkdown(projectId: string, dir?: string): Promise<string> {
  return invoke("project_export_markdown_cmd", { projectId, dir: dir ?? null });
}

export function readWebdavCredential(dir?: string): Promise<string> {
  return invoke("read_webdav_credential", { dir: dir ?? null });
}

// —— 同步通道加密口令（P3-3）：与 WebDAV 凭据同一机制，独立凭据文件、不进 settings.json。
//
// 口令为空 = 未启用加密（引擎按明文兼容既有远端分片）。
export function readSyncPassphrase(dir?: string): Promise<string> {
  return invoke("sync_read_passphrase", { dir: dir ?? null });
}

export function writeSyncPassphrase(dir: string, value: string): Promise<void> {
  return invoke("sync_write_passphrase", { dir, value });
}

/**
 * 「远端就地加密」回执：把远端**已存在**的明文分片用密文同名覆盖一遍。
 *
 * 计数口径互斥且可相加（objects = shardObjects + notShards）：
 * 目录里除分片外还可能有备份包等别的东西，混在一起报会让文案失准。
 */
export interface SyncRepushReceipt {
  /** 远端列举到的对象总数（含非分片文件）。 */
  objects: number;
  /** 其中符合分片命名规则的对象数——「远端共 N 个分片」用它。 */
  shardObjects: number;
  /** 本次就地加密的分片数。 */
  sealed: number;
  /** 本来就是密文、跳过的分片数（重复执行安全）。 */
  alreadySealed: number;
  /** 不符合分片命名规则、原样没碰的对象数。 */
  notShards: number;
  failed: number;
  shards: string[];
}

export function syncRepushAll(
  baseURL: string,
  username: string,
  secret: string,
  dir?: string,
  // backend 与 syncRun **同形**（可选、默认空串，Go 侧空串即 WebDAV）：
  // 不能硬编码 "webdav"——S3 用户会拿 WebDAV 去请求 S3 地址。
  backend = "",
): Promise<SyncRepushReceipt> {
  return invoke("sync_repush_all", { backend, baseURL, username, secret, dir: dir ?? null });
}

/**
 * 把当前库备份单向复制到 WebDAV。
 *
 * passphrase 非空时由**后端**先口令加密再上传：备份字节不经过 WebView，
 * 上传对象名带 .enc，口令不落盘（丢了就解不开，界面必须如实说）。
 */
export async function webdavUploadBackup(
  baseUrl: string,
  username: string | null,
  password: string | null,
  passphrase: string | null,
  remember = false,
): Promise<BackupCopyResult> {
  return invoke("webdav_upload_backup", {
    baseUrl,
    username,
    password,
    remember,
    passphrase,
  });
}

/** 加密备份的魔数：文件头是 KFENC + 版本 + 保留位。 */
export const E2EE_MAGIC = [0x4b, 0x46, 0x45, 0x4e, 0x43];

/** 判断一段字节是不是口令加密后的备份（而不是 zip 备份包）。 */
export function isEncryptedBackup(bytes: Uint8Array): boolean {
  return E2EE_MAGIC.every((value, index) => bytes[index] === value);
}

function toBase64(bytes: Uint8Array): string {
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary);
}

function fromBase64(text: string): Uint8Array {
  const binary = atob(text);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

/** 用口令解开加密备份；口令不对或数据损坏时由后端给出中文错误。 */
export async function e2eeDecryptBackup(passphrase: string, bytes: Uint8Array): Promise<Uint8Array> {
  const plain = await invoke<string>("e2ee_decrypt", { passphrase, blobB64: toBase64(bytes) });
  return fromBase64(plain);
}

export function readImportReport(dir?: string): Promise<string | null> {
  return invoke("read_import_report", { dir: dir ?? null });
}

export function saveImportReport(text: string, dir?: string): Promise<void> {
  return invoke("save_import_report", { dir: dir ?? null, text });
}

export function noteGet(id: string, dir?: string): Promise<object | null> {
  return invoke("note_get", { dir: dir ?? null, id });
}

/** 列表范围：active 正常 / deleted 仅回收站 / all 全量（与 notes.rs 的三段语义一致）。 */
export type NoteListScope = "active" | "deleted" | "all";

export function noteListScope(dir: string | null | undefined, scope: NoteListScope, limit: number, offset: number): Promise<object[]> {
  return invoke("note_list", { dir: dir ?? null, scope, limit, offset });
}

export function noteDelete(id: string, dir?: string): Promise<boolean> {
  return invoke("note_delete", { dir: dir ?? null, id });
}

/** 备份恢复专用写入：返回逐条处置（与 notes.rs NoteRestoreOutcome 同名）。 */
export type NoteRestoreActionShell = "created" | "updated" | "skippedLocalNewer" | "skippedDivergent" | "current";

export function noteRestoreUpsert(note: object, dir?: string): Promise<NoteRestoreActionShell> {
  return invoke("note_restore_upsert", { dir: dir ?? null, note });
}

export function noteRestore(id: string, dir?: string): Promise<boolean> {
  return invoke("note_restore", { dir: dir ?? null, id });
}

export function noteSearch(query: string, kbId: string | null, dir?: string, limit?: number): Promise<object[]> {
  return invoke("note_search", { dir: dir ?? null, query, kbId, limit: limit ?? null });
}

// ---------- 分块向量（R2 向量化分块：块级语义召回） ----------

export interface NoteChunkTextShell {
  noteId: string;
  chunkIndex: number;
  content: string;
  contentRevision: number;
}

export function noteListChunkTexts(limit: number, identity: EmbeddingIdentity, dir?: string): Promise<NoteChunkTextShell[]> {
  return invoke("note_list_chunk_texts", { dir: dir ?? null, limit, ...identity });
}

export function noteSaveChunkEmbeddings(
  items: Array<Pick<NoteChunkTextShell, "noteId" | "chunkIndex" | "contentRevision"> & { embedding: number[] }>,
  identity: EmbeddingIdentity,
  dir?: string,
): Promise<number> {
  return invoke("note_save_chunk_embeddings", {
    dir: dir ?? null,
    items: items.map((it) => ({
      note_id: it.noteId, chunk_index: it.chunkIndex, content_revision: it.contentRevision, embedding: it.embedding,
    })),
    ...identity,
  });
}

export interface NoteChunkVectorHitShell {
  noteId: string;
  chunkIndex: number;
  content: string;
  charStart: number;
  charEnd: number;
  noteTitle: string;
  score: number;
}

export function noteSearchChunksVector(
  queryEmbedding: number[],
  identity?: EmbeddingIdentity,
  limit?: number,
  projectId?: string,
  dir?: string,
): Promise<NoteChunkVectorHitShell[]> {
  return invoke("note_search_chunks_vector", {
    dir: dir ?? null,
    queryEmbedding,
    provider: identity?.provider ?? "",
    model: identity?.model ?? "",
    limit: limit ?? null,
    projectId: projectId ?? null,
  });
}

/** 块级向量召回（IVF 索引版）；命中结构同精确版，调用方可用精确版做回退。 */
export function noteSearchChunksVectorIndexed(
  queryEmbedding: number[],
  identity?: EmbeddingIdentity,
  limit?: number,
  nprobe?: number,
  dir?: string,
): Promise<NoteChunkVectorHitShell[]> {
  return invoke("note_search_chunks_vector_indexed", {
    dir: dir ?? null,
    queryEmbedding,
    provider: identity?.provider ?? "",
    model: identity?.model ?? "",
    limit: limit ?? null,
    nprobe: nprobe ?? 8,
  });
}

export interface KbMembershipRestoreEntry { kbId: string; noteId: string; addedAt: number }
export interface KbMembershipRestoreOutcomeShell { kbId: string; noteId: string; action: string; error: string | null }

/** 备份恢复专用：按包内 addedAt 挂成员关系（逐条处置，幂等）。 */
export function kbRestoreMembership(entries: KbMembershipRestoreEntry[], dir?: string): Promise<KbMembershipRestoreOutcomeShell[]> {
  return invoke("kb_restore_membership", { dir: dir ?? null, entries });
}

export function kbCreate(id: string, name: string, description: string, dir?: string): Promise<void> {
  return invoke("kb_create", { dir: dir ?? null, id, name, description });
}

export function kbList(dir?: string): Promise<object[]> {
  return invoke("kb_list", { dir: dir ?? null });
}

export function kbAddNote(kbId: string, noteId: string, dir?: string): Promise<void> {
  return invoke("kb_add_note", { dir: dir ?? null, kbId, noteId });
}

export function kbRemoveNote(kbId: string, noteId: string, dir?: string): Promise<void> {
  return invoke("kb_remove_note", { dir: dir ?? null, kbId, noteId });
}

export function kbMembership(dir?: string): Promise<Record<string, number>> {
  return invoke("kb_membership", { dir: dir ?? null });
}

export function dbSaveMaterial(material: RawMaterial, dir?: string): Promise<void> {
  return invoke("db_save_material", { dir: dir ?? null, material });
}

/** MCP 服务端入口的绝对路径（T10/KF-013）：安装用户复制配置用真实路径，不是仓库相对路径。 */
export interface McpServerPathsShell { scriptPath: string; libraryDir: string; scriptExists: boolean }

export function mcpServerPaths(dir?: string): Promise<McpServerPathsShell> {
  return invoke("mcp_server_paths", { dir: dir ?? null });
}

export function dbListMaterials(inboxOnly?: boolean, dir?: string, limit?: number, offset?: number): Promise<RawMaterial[]> {
  return invoke("db_list_materials", { dir: dir ?? null, inboxOnly: inboxOnly ?? true, limit: limit ?? null, offset: offset ?? null });
}

export function dbUpdateMaterialStatus(id: string, status: string, dir?: string): Promise<void> {
  return invoke("db_update_material_status", { dir: dir ?? null, id, status });
}

export function dbGetStats(dir?: string): Promise<DbStats> {
  return invoke("db_get_stats", { dir: dir ?? null });
}

export interface Artifact {
  id: string;
  artifactType: string;
  title: string;
  contentMarkdown: string;
  sourceCardIds: string[];
  /** R4/D07：创作草稿的证据可能来自笔记（与卡片分开存，视图分别渲染）。 */
  sourceNoteIds?: string[];
  dateScopeStart?: number | null;
  dateScopeEnd?: number | null;
  createdAt: number;
  updatedAt: number;
  isDeleted?: boolean;
}

export function dbDeleteArtifact(id: string, dir?: string): Promise<void> {
  return invoke("db_delete_artifact", { dir: dir ?? null, id });
}

export function dbSaveArtifact(artifact: Artifact, dir?: string): Promise<void> {
  return invoke("db_save_artifact", { dir: dir ?? null, artifact });
}

export function dbListArtifacts(limit?: number, dir?: string, offset?: number): Promise<Artifact[]> {
  return invoke("db_list_artifacts", { dir: dir ?? null, limit: limit ?? 50, offset: offset ?? null });
}

/** 向量空间身份（R2）：同维度不同 provider/model 的向量不混算。 */
export interface EmbeddingIdentity {
  provider: string;
  model: string;
}

export function dbSaveCardEmbedding(cardId: string, embedding: number[], identity?: EmbeddingIdentity, dir?: string): Promise<void> {
  return invoke("db_save_card_embedding", { dir: dir ?? null, cardId, embedding, provider: identity?.provider ?? "", model: identity?.model ?? "" });
}

export function dbSearchCardsVector(queryEmbedding: number[], identity?: EmbeddingIdentity, limit?: number, dir?: string): Promise<Array<[KnowledgeCard, number]>> {
  return invoke("db_search_cards_vector", { dir: dir ?? null, queryEmbedding, provider: identity?.provider ?? "", model: identity?.model ?? "", limit: limit ?? 10 });
}

export function dbSearchCardsHybrid(
  queryText: string,
  queryEmbedding?: number[] | null,
  identity?: EmbeddingIdentity,
  limit?: number,
  dir?: string,
  projectId?: string
): Promise<KnowledgeCard[]> {
  return invoke("db_search_cards_hybrid", {
    dir: dir ?? null,
    queryText,
    queryEmbedding: queryEmbedding ?? null,
    provider: identity?.provider ?? "",
    model: identity?.model ?? "",
    limit: limit ?? 10,
    projectId: projectId ?? null,
  });
}

export interface TaskQueueJobInfo {
  id: string;
  kind: string;
  state: string;
  attempts: number;
  maxAttempts: number;
  lastError: string;
  progress: number;
  progressMessage: string;
  updatedAt: number;
  createdAt: number;
}

export interface TaskQueueSummaryInfo {
  counts: Record<string, number>;
  failures: TaskQueueJobInfo[];
  paused: string[];
}

/** 任务队列诊断视图：各状态计数 + 失败（dead）任务清单。 */
export function taskQueueSummary(dir?: string): Promise<TaskQueueSummaryInfo> {
  return invoke("task_queue_summary", { dir: dir ?? null });
}

/** 重新排队一条失败到上限的任务；返回是否真的发生了变化。 */
export function retryTask(id: string, dir?: string): Promise<boolean> {
  return invoke("task_retry", { dir: dir ?? null, id });
}

/** 暂停某类后台任务的领取（在跑的任务照常完成；队列里该类任务等恢复后再领）。 */
export function pauseTaskKind(kind: string, dir?: string): Promise<void> {
  return invoke("task_pause_kind", { dir: dir ?? null, kind });
}

/** 恢复某类后台任务的领取；返回是否真的发生了变化。 */
export function resumeTaskKind(kind: string, dir?: string): Promise<boolean> {
  return invoke("task_resume_kind", { dir: dir ?? null, kind });
}

export function dbListUnembeddedCardIds(limit?: number, dir?: string): Promise<string[]> {
  return invoke("db_list_unembedded_card_ids", { dir: dir ?? null, limit: limit ?? 100 });
}

export function dbSaveCardEmbeddingsBatch(
  items: Array<{ cardId: string; embedding: number[] }>,
  identity?: EmbeddingIdentity,
  dir?: string
): Promise<void> {
  const payload = items.map((it) => ({ card_id: it.cardId, embedding: it.embedding }));
  return invoke("db_save_card_embeddings_batch", { dir: dir ?? null, items: payload, provider: identity?.provider ?? "", model: identity?.model ?? "" });
}

export function requestEmbeddings(
  endpoint: string,
  apiKey: string,
  model: string,
  input: string[]
): Promise<number[][]> {
  return invoke("request_embeddings", { endpoint, apiKey, model, input });
}

export function dbSearchMaterialsFts(query: string, limit?: number, dir?: string): Promise<RawMaterial[]> {
  return invoke("db_search_materials_fts", { dir: dir ?? null, query, limit: limit ?? 60 });
}

export function dbBackfillMaterialFts(dir?: string): Promise<number> {
  return invoke("db_backfill_material_fts", { dir: dir ?? null });
}

/** subscriptions 表的线上形状（camelCase，对应 Rust `SubscriptionDto`）。 */
export interface SubscriptionRow {
  id: string;
  type: string;
  title: string;
  targetUrl: string;
  intervalMinutes: number;
  lastPolledAt: number | null;
  isActive: boolean;
  createdAt: number;
}

export function dbListSubscriptions(dir?: string): Promise<SubscriptionRow[]> {
  return invoke("db_list_subscriptions", { dir: dir ?? null });
}

export function dbSaveSubscription(subscription: SubscriptionRow, dir?: string): Promise<void> {
  return invoke("db_save_subscription", { dir: dir ?? null, subscription });
}

export function dbMarkSubscriptionPolled(id: string, polledAt: number, dir?: string): Promise<void> {
  return invoke("db_mark_subscription_polled", { dir: dir ?? null, id, polledAt });
}

export function dbDeleteSubscription(id: string, dir?: string): Promise<void> {
  return invoke("db_delete_subscription", { dir: dir ?? null, id });
}

/** 本地语音转写（official-speech-asr）。 */
export interface AsrModelStatus {
  model: string;
  installed: boolean;
  path: string | null;
  sizeBytes: number;
  expectedBytes: number;
}

export interface TranscriptionResult {
  text: string;
  audioMs: number;
  elapsedMs: number;
  model: string;
}

export function asrModelStatus(model: string): Promise<AsrModelStatus> {
  return invoke("asr_model_status", { model });
}

export function asrDownloadModel(model: string): Promise<AsrModelStatus> {
  return invoke("asr_download_model", { model });
}

export function asrTranscribe(path: string, model?: string): Promise<TranscriptionResult> {
  return invoke("asr_transcribe", { path, model: model ?? null });
}

/**
 * 保存一条笔记附件（录音 / 手写），返回库内相对路径。
 * 文件名由宿主生成，前端只决定类型与内容。
 *
 * 字节在 IPC 边界转 base64（见 ./base64）：数字数组会把 5 MB 录音放大成
 * ~18 MB 的 JSON，备份导出读全部附件时跟着库一起长。
 */
export async function saveMedia(kind: "audio" | "ink" | "image", mime: string, data: Uint8Array, dir?: string): Promise<string> {
  return invoke("save_media", { dir: dir ?? null, kind, mime, dataB64: await bytesToBase64(data) });
}

/**
 * 导入一份文档原件并登记它的定位分段（P1-3）。
 *
 * segments 是解析器给出的「第 n 页 / 第 n 张幻灯片 / 第 n 节」文本，宿主在**同一个事务**里
 * 写素材、原件与分段索引；空数组表示这份文档没有可信位置（例如缺少放映关系表的 PPTX）。
 */
export async function importDocument(
  fileName: string, title: string, text: string, data: Uint8Array, segments: unknown[] = []
): Promise<RawMaterial> {
  return invoke("import_document", {
    fileName, title, text, segments: JSON.stringify(segments), dataB64: await bytesToBase64(data),
  });
}

/** 附件索引命中（P1-3）：materialId + 附件相对路径 + 页 / 幻灯片序号。 */
export const OCR_ATTACHMENT_PARSER = "ocr";

export interface AttachmentHit {
  ownerKind?: "material" | "note";
  materialId: string;
  materialTitle: string;
  relativePath: string;
  positionKind: string;
  positionIndex: number;
  label: string;
  parser: string;
  snippet: string;
}

/** 网页快照（P1-2）：剪藏那一刻的正文，用户数据，随备份迁移。 */
export interface SnapshotInfo {
  materialId: string;
  capturedAt: number;
  contentHash: string;
  htmlPath: string;
  textPath: string;
  htmlBytes: number;
  textBytes: number;
}

/** 读回来的快照内容；Missing 表示行还在但正文文件没了，不能当空文件。 */
export interface SnapshotBody extends SnapshotInfo {
  html: string;
  text: string;
}

/** 设置 → 存储里的单条快照。 */
export interface SnapshotEntry {
  materialId: string;
  capturedAt: number;
  contentHash: string;
  bytes: number;
  missing: boolean;
}

/** 按来源分组的占用。 */
export interface SnapshotUsage {
  totalBytes: number;
  totalCount: number;
  materials: Array<{
    materialId: string;
    title: string;
    sourceUrl: string | null;
    materialGone: boolean;
    materialInTrash: boolean;
    bytes: number;
    snapshots: SnapshotEntry[];
  }>;
}

export interface SnapshotDeleteResult {
  materialId: string;
  capturedAt: number;
  found: boolean;
  freedBytes: number;
}

export function saveSnapshot(materialID: string, html: string, text: string): Promise<SnapshotInfo> {
  return invoke("snapshot_save", { materialID, html, text });
}

export function readSnapshot(materialID: string, capturedAt = 0): Promise<SnapshotBody> {
  return invoke("snapshot_read", { materialID, capturedAt });
}

export function deleteSnapshot(materialID: string, capturedAt: number): Promise<SnapshotDeleteResult> {
  return invoke("snapshot_delete", { materialID, capturedAt });
}

export function listSnapshots(): Promise<SnapshotUsage> {
  return invoke("snapshot_list", {});
}

/**
 * 快照正文文件的库内路径。
 *
 * 快照不属于任何素材或笔记的引用闭包，导出备份时不显式问一次就无从得知，
 * 结果是「行迁过去了、正文没迁」——恢复后读不回当时的文字。
 */
export function snapshotMediaPaths(): Promise<string[]> {
  return invoke("snapshot_media_paths", {});
}

export function backupRestoreSnapshots(snapshot: unknown, dir?: string): Promise<[number, number]> {
  return invoke("backup_restore_snapshots", { dir: dir ?? null, snapshot });
}

/** 恢复 OCR 人工纠错；Go 侧会在同一事务里重建该页 FTS。 */
export function backupRestoreProperties(snapshot: unknown, dir?: string): Promise<unknown> {
  return invoke("backup_restore_properties", { snapshot, dir: dir ?? null });
}

/** 恢复标签/别名/视图/类型/核实记录（v15）。 */
export function backupRestoreNoteMeta(snapshot: unknown, dir?: string): Promise<unknown> {
  return invoke("backup_restore_note_meta", { snapshot, dir: dir ?? null });
}

/** 同步设备（P3-4.1）。 */
export interface SyncDeviceInfo {
  id: string;
  name: string;
  lastSeenAt: number;
  lastCursor: string | null;
  revokedAt: number | null;
}

/** 同步冲突（P3-1.3）：两端副本都要给用户看，不能只给摘要。 */
export interface SyncConflictInfo {
  id: string;
  entityKind: string;
  entityId: string;
  localJson: string;
  remoteJson: string;
  localRev: number;
  remoteRev: number;
  detectedAt: number;
}

/** 一次同步的回执。 */
export interface SyncRunReceipt {
  pulled: { applied: number; skipped: number; conflicts: number; shards: string[] };
  pushed: { uploaded: number; skipped: number; cursor: number; shards: string[] };
  backfilled: number;
  /** 本次拉到的旧明文分片数（设置口令之前上传的）。 */
  plainShards: number;
}

/** 导入安卓「导出给桌面」的两份 JSON 的回执（P3-5.3 之前的回传路径）。 */
export interface AndroidImportReport {
  Created: number;
  Updated: number;
  Current: number;
  SkippedLocalNewer: number;
  SkippedDivergent: number;
  Failed: Array<{ ID: string; Error: string }> | null;
}

/**
 * 导入安卓导出的笔记。
 *
 * 走专用恢复写入而不是普通编辑：保留修订号与时间，本地更新时跳过、同修订分歧拒绝。
 * 回执分五类计数——跳过与失败要分开报，用户得知道是「已在本地」（安全）
 * 还是「有分歧没覆盖」（要人工处理）。
 */
export function importAndroidNotes(notesJSON: string, revisionsJSON: string, dir?: string): Promise<AndroidImportReport> {
  return invoke("import_android_notes", { notesJSON, revisionsJSON, dir: dir ?? null });
}

/** 跑一次同步：补状态 → 拉取 → 推送（顺序在服务层固定）。 */
export function syncRun(baseURL: string, username: string, secret: string, dir?: string, backend = ""): Promise<SyncRunReceipt> {
  return invoke("sync_run", { backend, baseURL, username, secret, dir: dir ?? null });
}

export function syncListDevices(dir?: string): Promise<SyncDeviceInfo[]> {
  return invoke("sync_list_devices", { dir: dir ?? null });
}

export function syncRevokeDevice(id: string, dir?: string): Promise<void> {
  return invoke("sync_revoke_device", { id, dir: dir ?? null });
}

export function syncListConflicts(dir?: string): Promise<SyncConflictInfo[]> {
  return invoke("sync_list_conflicts", { dir: dir ?? null });
}

/**
 * 被「采用远端」覆盖掉的本地历史（最新在前）。
 *
 * 只在库里可查：这些内容**不在备份包里**。给出口是为了让用户真能取回自己写过的东西，
 * 而不是只有一句「我们替你留着」。
 */
export function syncListDisplacedRevisions(dir: string, before: number, limit: number): Promise<Array<{ id: number; noteId: string; revision: number; title: string; bodyMd: string; savedAt: number }>> {
  return invoke("sync_list_displaced_revisions", { before, limit, dir });
}

/**
 * 处理一条冲突并**把结果写进本库**。
 *
 * 这是唯一入口：早先还有个只写 `resolved_at` 的 `sync_resolve_conflict`，
 * 它标完冲突就从列表里消失而内容一个字都不动——「采用远端」点完从不生效。
 * 那个入口连同命令表登记一起删掉了：留着只会让后续调用方又踩一遍。
 */
export function syncResolveConflictWithBody(id: string, resolution: "keep_local" | "keep_remote" | "merged", title: string, bodyMd: string, dir?: string): Promise<void> {
  return invoke("sync_resolve_conflict_with_body", { id, resolution, title, bodyMd, dir: dir ?? null });
}

/** 可回退的合并前快照（最新在前）。 */
export interface MergeSnapshotRestoreCounts {
  notes: number;
  materials: number;
  revisions: number;
}
export function syncListSnapshots(dir?: string): Promise<string[]> {
  return invoke("sync_list_snapshots", { dir: dir ?? null });
}
export function syncRestoreMergeSnapshot(snapshotPath: string, dir?: string): Promise<MergeSnapshotRestoreCounts> {
  return invoke("sync_restore_merge_snapshot", { snapshotPath, dir: dir ?? null });
}

export function backupRestoreOcrCorrections(snapshot: unknown[], dir?: string): Promise<unknown> {
  return invoke("backup_restore_ocr_corrections", { dir: dir ?? null, snapshot });
}


/** 局部图谱（P2-6）。只查一跳邻居，节点有上限——不遍历全库。 */
export interface GraphNode {
  id: string;
  title: string;
  kind: "reference" | "backlink" | "tag" | "relation";
}
export interface GraphEdge {
  from: string;
  to: string;
  kind: string;
}
export interface GraphNeighbors {
  center: string;
  nodes: GraphNode[];
  edges: GraphEdge[];
  /** 超上限时为真，remaining 是「还有多少个未显示」。 */
  truncated: boolean;
  remaining: number;
}
/** 只为主笔记的一跳邻居；limit 默认 50，最多 200。 */
export function graphNeighbors(noteID: string, limit = 50): Promise<GraphNeighbors> {
  return invoke("graph_neighbors", { noteID, limit });
}

/** 对象类型（P2-5）。**类型不拥有字段**：propertyIds 只是引用，删类型不删字段与取值。 */
export interface NoteType {
  id: string;
  name: string;
  propertyIds: string;
  defaultView: string | null;
  createdAt: number;
  updatedAt: number;
}
export function listNoteTypes(): Promise<NoteType[]> { return invoke("type_list", {}); }
export function createNoteType(item: NoteType): Promise<void> { return invoke("type_create", { item }); }
/** 删类型：字段与取值都不删。 */
export function deleteNoteType(id: string): Promise<void> { return invoke("type_delete", { id }); }
/** 应用或移除类型；返回本次补齐的字段数。 */
export function applyNoteType(noteID: string, typeID: string, apply: boolean): Promise<number> {
  return invoke("note_type_set", { noteID, typeID, apply });
}

/** 内容验证（P2-7）。过期不改状态、不删内容——那是系统替用户下判断。 */
export type VerificationState = "unverified" | "pending" | "verified";
export interface Verification {
  targetKind: "note" | "material";
  targetId: string;
  state: VerificationState;
  owner: string;
  note: string;
  dueAt: number | null;
  updatedAt: number;
  /** 派生标记：到期了但状态没变。界面据此显示「该复核了」。 */
  dueForReview: boolean;
}
export interface VerificationLogRow {
  id: string;
  targetKind: string;
  targetId: string;
  fromState: string;
  toState: string;
  owner: string;
  note: string;
  changedAt: number;
}
export function getVerification(kind: "note" | "material", id: string): Promise<Verification> {
  return invoke("verification_get", { kind, id });
}
/** 设置核实状态；返回「是否真的发生了状态变化」（同状态重复设置不计）。 */
export function setVerification(verification: Verification): Promise<boolean> {
  return invoke("verification_set", { verification });
}
export function verificationLog(kind: "note" | "material", id: string, limit = 50): Promise<VerificationLogRow[]> {
  return invoke("verification_log", { kind, id, limit });
}
/** 到期但状态未变的内容（供提醒用；不改任何状态）。 */
export function dueVerifications(limit = 50): Promise<Verification[]> {
  return invoke("verification_due", { limit });
}

/** 临时筛选（P2-1.3）：不依赖已有视图，复用同一套求值与排序。 */
export function filterNotes(filterJson: string, sortJson = "[]"): Promise<ViewResult> {
  return invoke("note_filter", { filterJson, sortJson });
}

/** 保存的视图（P2-2）。**视图只存配置，不存数据副本**。 */
export type ViewKind = "table" | "kanban" | "calendar" | "gallery";
export interface NoteView {
  id: string;
  name: string;
  kind: ViewKind;
  filterJson: string;
  sortJson: string;
  groupProperty: string | null;
  dateProperty: string | null;
  imageProperty: string | null;
  columnsJson: string;
  createdAt: number;
  updatedAt: number;
}
export interface ViewRow {
  noteId: string;
  title: string;
  body: string;
  values: Record<string, unknown>;
}
export interface ViewGroup {
  optionId: string;
  label: string;
  rows: ViewRow[];
}
export interface ViewResult {
  view: NoteView;
  rows: ViewRow[];
  groups: ViewGroup[];
  total: number;
  hasMore: boolean;
  /** 未填日期的条数（日历必须单独报出，否则用户以为数据丢了）。 */
  undatedCount: number;
  /** 没有图片的条数（画廊同理）。 */
  unimagedCount: number;
}
export function listNoteViews(): Promise<NoteView[]> { return invoke("view_list", {}); }
export function createNoteView(view: NoteView): Promise<void> { return invoke("view_create", { view }); }
export function updateNoteView(view: NoteView): Promise<void> { return invoke("view_update", { view }); }
export function renameNoteView(id: string, name: string): Promise<void> { return invoke("view_rename", { id, name }); }
export function deleteNoteView(id: string): Promise<void> { return invoke("view_delete", { id }); }
/** 按视图求值。每次调用都现算，不缓存——缓存会让「改一处、处处更新」落空。 */
export function queryNoteView(id: string): Promise<ViewResult> { return invoke("view_query", { id }); }

/** 笔记别名（P2-3）。别名与标题同权参与检索，但标题仍唯一；别名允许重名。 */
export interface AliasHit {
  noteId: string;
  alias: string;
}
export function noteAliases(noteID: string): Promise<string[]> { return invoke("note_alias_list", { noteID }); }
export function addNoteAlias(noteID: string, alias: string): Promise<void> { return invoke("note_alias_add", { noteID, alias }); }
export function removeNoteAlias(noteID: string, alias: string): Promise<void> { return invoke("note_alias_remove", { noteID, alias }); }
/** 按别名匹配，返回「按别名命中」的标注（结果条据此说明命中来源）。 */
export function matchNoteAliases(query: string): Promise<AliasHit[]> { return invoke("note_alias_match", { query }); }

/** 标签（P2-4）。身份是完整路径：同名不同父是两个不同标签。 */
export interface TagRow {
  id: string;
  path: string;
  parentId: string | null;
}
export function listTags(): Promise<TagRow[]> { return invoke("tag_list", {}); }
export function createTag(path: string): Promise<string> { return invoke("tag_create", { path }); }
/** 改名会连带子树；返回被改写的标签数。 */
export function renameTag(id: string, path: string): Promise<number> { return invoke("tag_rename", { id, path }); }
/** 删标签：子标签升为顶级，不连坐删除。 */
export function deleteTag(id: string): Promise<void> { return invoke("tag_delete", { id }); }
export function setNoteTags(noteID: string, paths: string[]): Promise<number> { return invoke("note_tag_set", { noteID, paths }); }
export function noteTags(noteID: string): Promise<string[]> { return invoke("note_tags", { noteID }); }
/** 把旧 tags_json 迁到标签表（无损、幂等）。 */
export function migrateLegacyTags(): Promise<number> { return invoke("tag_migrate_legacy", {}); }

/** 笔记字段（P2-1）。kind 建好后不可改：换类型要新建字段再迁移值。 */
export type PropertyKind = "text" | "number" | "date" | "select" | "multiselect" | "relation" | "formula";
export interface NoteProperty {
  id: string;
  name: string;
  kind: PropertyKind;
  optionsJson: unknown;
  formulaJson: string | null;
  sortOrder: number;
  createdAt: number;
  updatedAt: number;
}
export interface NotePropertyValue {
  noteId: string;
  propertyId: string;
  valueJson: unknown;
  updatedAt: number;
  /**
   * 关系字段里**指向已不存在目标**的 id 列表（Go 侧读取时标注，见 P2-STRUCTURE-SPEC）。
   * 空或缺省表示全部目标都在。值本身不会被改写——目标恢复后标注会自动消失。
   */
  missingRelationIds?: string[];
}
export function listNoteProperties(): Promise<NoteProperty[]> { return invoke("property_list", {}); }
export function createNoteProperty(input: { id: string; name: string; kind: PropertyKind; optionsJson?: string; formulaJson?: string }): Promise<void> {
  return invoke("property_create", { ...input, optionsJson: input.optionsJson ?? "[]", formulaJson: input.formulaJson ?? "" });
}
export function updateNoteProperty(input: { id: string; name: string; optionsJson?: string; formulaJson?: string; sortOrder: number }): Promise<void> {
  return invoke("property_update", { ...input, optionsJson: input.optionsJson ?? "[]", formulaJson: input.formulaJson ?? "" });
}
export function deleteNoteProperty(id: string): Promise<void> { return invoke("property_delete", { id }); }
export function setNotePropertyValue(noteId: string, propertyId: string, value: unknown): Promise<boolean> {
  return invoke("property_set_value", { noteId, propertyId, value });
}
export function listNotePropertyValues(noteId: string): Promise<NotePropertyValue[]> { return invoke("property_values", { noteId }); }

/** 一页附件的识别状态（P1-1）。 */
export interface OCRStatusRow {
  relativePath: string;
  page: number;
  status: "queued" | "running" | "done" | "failed" | "cancelled";
  error: string;
  provider: string;
  confidence: number | null;
  text: string;
  correctedText: string;
  hasCorrection: boolean;
}

export function enqueueOCR(ownerKind: "material" | "note", ownerID: string, relativePath: string, page = 1): Promise<boolean> {
  return invoke("ocr_enqueue", { ownerKind, ownerID, relativePath, page });
}

/** 跑一批排队中的识别；引擎缺失时如实记为失败，返回计数。 */
export function runOCR(): Promise<{ done: number; failed: number }> {
  return invoke("ocr_run", {});
}

/** 取消一条内容下排队中与识别中的页（真正落库，不只是停住循环）。 */
export function cancelOCR(ownerKind: "material" | "note", ownerID: string): Promise<number> {
  return invoke("ocr_cancel", { ownerKind, ownerID });
}

/** 一次补识别入队的回执（页数，不是份数）。 */
export interface OCRBackfillCounts {
  queued: number;
  skipped: number;
  /** 读不出页数的附件数（PDF 损坏之类，与识别失败原因不同）。 */
  unreadable: number;
  /** 本机没有识别引擎而跳过的附件数（不是「文件坏」）。 */
  engineMissing: number;
  /** 入队本身失败的页数。 */
  enqueueFailed: number;
  /** 游标之后是否还有没扫过的页。 */
  hasMore: boolean;
  /** 续扫位置：原样传给下一次调用。 */
  cursor: string;
}

/**
 * 给库里已有的图片与 PDF 逐页补入识别队列。
 *
 * limit 是本次最多入队多少**页**；cursor 是上一批返回的续扫位置（空串等于从头开始）。
 */
export function enqueueOCRBackfill(limit: number, cursor = ""): Promise<OCRBackfillCounts> {
  return invoke("ocr_backfill", { limit, cursor });
}

/** 停掉全库排队中与识别中的页（补识别的「停止」；真正落库，不只是停住循环）。 */
export function cancelOCRAll(): Promise<number> {
  return invoke("ocr_cancel_all", {});
}

export function ocrStatus(ownerKind: "material" | "note", ownerID: string): Promise<OCRStatusRow[]> {
  return invoke("ocr_status", { ownerKind, ownerID });
}

export function saveOCRCorrection(ownerKind: "material" | "note", ownerID: string, relativePath: string, page: number, corrected: string): Promise<boolean> {
  return invoke("ocr_save_correction", { ownerKind, ownerID, relativePath, page, corrected });
}

/** 可重建索引的文档原件（P1-3.4）：needsRebuild 为真表示缺行、修订过期或解析器已换。 */
export interface AttachmentIndexTarget {
  materialId: string;
  title: string;
  relativePath: string;
  mime: string;
  parser: string;
  needsRebuild: boolean;
}

export function listAttachmentIndexTargets(): Promise<AttachmentIndexTarget[]> {
  return invoke("attachment_index_targets", {});
}

/** 按素材重写附件分段索引；返回写入段数（0 表示这份文档没有可索引文字）。 */
export function replaceAttachmentSegments(materialID: string, segments: unknown[]): Promise<number> {
  return invoke("attachment_replace_segments", { materialID, segments: JSON.stringify(segments) });
}

export function searchAttachmentTexts(query: string, limit = 20): Promise<AttachmentHit[]> {
  return invoke("attachment_search", { query, limit });
}

export async function backupRestoreMedia(relative: string, data: Uint8Array, dir?: string): Promise<string> {
  return invoke("backup_restore_media", { dir: dir ?? null, relative, dataB64: await bytesToBase64(data) });
}

/**
 * 库目录的「修改签名」——外部进程（MCP server 等）写库时用它发现改动。
 *
 * 界面刷新只有两个信号：本应用命令派发的 DOM 事件、浏览器 localStorage 的
 * storage 事件。独立进程写 SQLite 时两个都收不到，界面会停在旧状态。
 */
export function dbLibrarySignature(dir?: string): Promise<string> {
  return invoke("db_library_signature", { dir: dir ?? null });
}

export async function readMedia(relative: string, dir?: string): Promise<Uint8Array> {
  const b64 = await invoke<string>("read_media", { dir: dir ?? null, relative });
  return base64ToBytes(b64);
}

export async function pickAudioFile(): Promise<string | null> {
  const { open } = await import("./bridge/dialog");
  const selected = await open({
    multiple: false,
    filters: [{ name: "音频", extensions: ["wav", "m4a", "mp3", "aiff", "aif", "caf", "flac"] }],
  });
  return typeof selected === "string" ? selected : null;
}

/** 选择一张图片（笔记内插入附件用）。与 `pickAudioFile` 同一套对话框封装。 */
export async function pickImageFile(): Promise<string | null> {
  const { open } = await import("./bridge/dialog");
  const selected = await open({
    multiple: false,
    filters: [{ name: "图片", extensions: ["png", "jpg", "jpeg", "webp", "gif", "heic"] }],
  });
  return typeof selected === "string" ? selected : null;
}

/** 本地语义向量（fastembed / multilingual-e5-small，384 维）。 */
export interface LocalEmbedStatus {
  model: string;
  dim: number;
  downloaded: boolean;
  cacheDir: string;
}

export function localEmbedStatus(): Promise<LocalEmbedStatus> {
  return invoke("local_embed_status");
}

export function localEmbedWarmUp(): Promise<LocalEmbedStatus> {
  return invoke("local_embed_warm_up");
}

export function localEmbed(texts: string[], isQuery = false): Promise<number[][]> {
  return invoke("local_embed", { texts, isQuery });
}

export function dbListStaleEmbeddingCardIds(dim: number, identity?: EmbeddingIdentity, limit?: number, dir?: string): Promise<string[]> {
  return invoke("db_list_stale_embedding_card_ids", { dir: dir ?? null, dim, provider: identity?.provider ?? "", model: identity?.model ?? "", limit: limit ?? 100 });
}

// ---------- 学习域与题库（WP-08） ----------

export type {
  LearningAdjustment, LearningCoverage, LearningGoal, LearningGoalInput, LearningPlan, LearningPlanTask, PlanProgress, ReadinessReport,
  MockAnswer, MockAnswerInput, MockExam, MockExamInput, TutorInput, TutorSource,
  QuestionAttempt, QuestionAttemptInput, QuestionFilter, QuizQuestion, QuestionInput, SyllabusNode, SyllabusNodeInput,
  Authority, AuthorityCandidate, StoredAuthorityCandidate, CandidateSearchInput, CandidateFilter,
} from "../domain/learning";
export type {
  MediaKindUsage, MediaUsageReport, MediaCleanupResult, MediaBlobInfo, MeetingPackExport, RecordingUploadInfo, SyncRunV2Result,
} from "../domain/media";

export function listLearningGoals(includeArchived = false, dir?: string): Promise<LearningGoal[]> {
  return invoke("learning_goals", { dir: dir ?? null, includeArchived });
}

export function createLearningGoal(input: LearningGoalInput, dir?: string): Promise<LearningGoal> {
  return invoke("learning_goal_create", { dir: dir ?? null, input });
}

export function archiveLearningGoal(id: string, dir?: string): Promise<boolean> {
  return invoke("learning_goal_archive", { dir: dir ?? null, id });
}

export function listSyllabusNodes(goalId: string, dir?: string): Promise<SyllabusNode[]> {
  return invoke("syllabus_nodes", { dir: dir ?? null, goalId });
}

export function saveSyllabusNode(input: SyllabusNodeInput, dir?: string): Promise<SyllabusNode> {
  return invoke("syllabus_node_save", { dir: dir ?? null, input });
}

export function setLearningCoverage(nodeId: string, refKind: string, refId: string, state: string, dir?: string): Promise<void> {
  return invoke("learning_coverage_set", { dir: dir ?? null, nodeId, refKind, refId, state });
}

export function learningCoverage(nodeId: string, dir?: string): Promise<LearningCoverage[]> {
  return invoke("learning_coverage", { dir: dir ?? null, nodeId });
}

export function learningGoalCoverage(goalId: string, dir?: string): Promise<Record<string, Record<string, number>>> {
  return invoke("learning_goal_coverage", { dir: dir ?? null, goalId });
}

export function generateStudyPlan(
  goalId: string,
  options: { fromMs?: number; learnPerDay?: number; practicePerDay?: number; reviewPerDay?: number } = {},
  dir?: string,
): Promise<LearningPlan> {
  return invoke("study_plan_generate", {
    dir: dir ?? null,
    goalId,
    fromMs: options.fromMs ?? 0,
    learnPerDay: options.learnPerDay ?? 0,
    practicePerDay: options.practicePerDay ?? 0,
    reviewPerDay: options.reviewPerDay ?? 0,
  });
}

export function getStudyPlan(planId: string, dir?: string): Promise<LearningPlan | null> {
  return invoke("study_plan_get", { dir: dir ?? null, planId });
}

export function listStudyPlans(goalId: string, dir?: string): Promise<LearningPlan[]> {
  return invoke("study_plan_list", { dir: dir ?? null, goalId });
}

export function setStudyTaskStatus(taskId: string, status: string, dir?: string): Promise<boolean> {
  return invoke("study_task_status", { dir: dir ?? null, taskId, status });
}

export function recordStudyAdjustment(planId: string, reason: string, detailJson = "{}", dir?: string): Promise<void> {
  return invoke("study_adjustment_record", { dir: dir ?? null, planId, reason, detailJson });
}

export function listStudyAdjustments(planId: string, dir?: string): Promise<LearningAdjustment[]> {
  return invoke("study_adjustment_list", { dir: dir ?? null, planId });
}

export function listQuestions(filter: QuestionFilter = {}, dir?: string): Promise<QuizQuestion[]> {
  return invoke("question_list", { dir: dir ?? null, filter });
}

export function getQuestion(id: string, dir?: string): Promise<QuizQuestion | null> {
  return invoke("question_get", { dir: dir ?? null, id });
}

export function saveQuestion(input: QuestionInput, dir?: string): Promise<QuizQuestion> {
  return invoke("question_save", { dir: dir ?? null, input });
}

export function saveQuestionAttempt(input: QuestionAttemptInput, dir?: string): Promise<QuestionAttempt> {
  return invoke("question_attempt_save", { dir: dir ?? null, input });
}

export function listQuestionAttempts(questionId: string, limit = 50, dir?: string): Promise<QuestionAttempt[]> {
  return invoke("question_attempts", { dir: dir ?? null, questionId, limit });
}

export function wrongQuestionIds(limit = 100, dir?: string): Promise<string[]> {
  return invoke("wrong_question_ids", { dir: dir ?? null, limit });
}

// ---------- 信息流（WP-06） ----------

export type {
  FeedItem, FeedItemCounts, FeedItemFilter, FeedItemState, FeedSource, FeedSourceInput,
} from "../domain/feeds";

export function listFeedSources(includeDisabled = false, dir?: string): Promise<FeedSource[]> {
  return invoke("feed_sources", { dir: dir ?? null, includeDisabled });
}

export function saveFeedSource(input: FeedSourceInput, dir?: string): Promise<FeedSource> {
  return invoke("feed_source_save", { dir: dir ?? null, input });
}

export function listFeedItems(filter: FeedItemFilter = {}, dir?: string): Promise<FeedItem[]> {
  return invoke("feed_items", { dir: dir ?? null, filter });
}

export function setFeedItemState(itemId: string, state: FeedItemState, dir?: string): Promise<boolean> {
  return invoke("feed_item_state", { dir: dir ?? null, itemId, state });
}

export function feedItemCounts(sourceId = "", dir?: string): Promise<FeedItemCounts> {
  return invoke("feed_item_counts", { dir: dir ?? null, sourceId });
}

export function promoteFeedItem(itemId: string, dir?: string): Promise<CaptureFragmentResult> {
  return invoke("feed_item_promote", { dir: dir ?? null, itemId });
}


export function createMockExam(input: MockExamInput, dir?: string): Promise<MockExam> {
  return invoke("mock_exam_create", { dir: dir ?? null, input });
}

export function getMockExam(examId: string, dir?: string): Promise<MockExam | null> {
  return invoke("mock_exam_get", { dir: dir ?? null, examId });
}

export function listMockExams(limit = 50, dir?: string): Promise<MockExam[]> {
  return invoke("mock_exam_list", { dir: dir ?? null, limit });
}

export function submitMockExam(examId: string, answers: MockAnswerInput[], dir?: string): Promise<MockAnswer[]> {
  return invoke("mock_exam_submit", { dir: dir ?? null, examId, answers });
}

export function listMockAnswers(examId: string, dir?: string): Promise<MockAnswer[]> {
  return invoke("mock_exam_answers", { dir: dir ?? null, examId });
}


export function triggerTutorAnswer(input: TutorInput, model = "", dir?: string): Promise<string> {
  return invoke("trigger_tutor_answer", { dir: dir ?? null, input, model });
}


export function learningReadiness(goalId: string, dir?: string): Promise<ReadinessReport> {
  return invoke("learning_readiness", { dir: dir ?? null, goalId });
}


export function studyPlanProgress(planId: string, dir?: string): Promise<PlanProgress> {
  return invoke("study_plan_progress", { dir: dir ?? null, planId });
}

// ---------- 同步 v2 与媒体配额 / 会议包 / 权威候选（WP-03/06/07/08/09） ----------

export function runSyncV2(backend: string, baseURL: string, username: string, secret: string, dir?: string): Promise<SyncRunV2Result> {
  return invoke("sync_run_v2", { backend, baseURL, username, secret, dir: dir ?? null });
}

export function writeFeedCredential(name: string, value: string, dir?: string): Promise<void> {
  return invoke("feed_credential_write", { dir: dir ?? null, name, value });
}

export function triggerAuthorityCandidates(input: CandidateSearchInput, model = "", dir?: string): Promise<string> {
  return invoke("authority_candidates_trigger", { dir: dir ?? null, input, model });
}

export function listAuthorityCandidates(filter: CandidateFilter = {}, dir?: string): Promise<StoredAuthorityCandidate[]> {
  return invoke("authority_candidates_list", { dir: dir ?? null, filter });
}

export function confirmAuthorityCandidate(id: string, dir?: string): Promise<CaptureFragmentResult> {
  return invoke("authority_candidate_confirm", { dir: dir ?? null, id });
}

export function dismissAuthorityCandidate(id: string, dir?: string): Promise<StoredAuthorityCandidate> {
  return invoke("authority_candidate_dismiss", { dir: dir ?? null, id });
}

export function exportMeetingPack(noteId: string, dir?: string): Promise<MeetingPackExport> {
  return invoke("meeting_pack_export", { dir: dir ?? null, noteId });
}

export function mediaStorageUsage(limitBytes = 0, dir?: string): Promise<MediaUsageReport> {
  return invoke("media_storage_usage", { dir: dir ?? null, limitBytes });
}

export function generateImageThumbnail(sourceSha: string, maxSide = 320, dir?: string): Promise<MediaBlobInfo> {
  return invoke("media_thumbnail_generate", { dir: dir ?? null, sourceSHA: sourceSha, maxSide });
}

export function cleanupDerivedMedia(dir?: string): Promise<MediaCleanupResult> {
  return invoke("media_derived_cleanup", { dir: dir ?? null });
}

export interface SelectionAssistInput {
  noteId?: string;
  noteTitle?: string;
  selection: string;
  mode?: string;
  context?: string;
  model?: string;
}

export function triggerSelectionAssist(input: SelectionAssistInput, dir?: string): Promise<string> {
  return invoke("trigger_selection_assist", { dir: dir ?? null, input });
}

export async function uploadRecordingChunk(uploadId: string, mimeType: string, index: number, data: Uint8Array, dir?: string): Promise<number> {
  return invoke("recording_chunk_upload", { dir: dir ?? null, uploadID: uploadId, mimeType, index, dataB64: await bytesToBase64(data) });
}

export function finalizeRecordingUpload(uploadId: string, mimeType: string, totalChunks: number, dir?: string): Promise<string> {
  return invoke("recording_upload_finalize", { dir: dir ?? null, uploadID: uploadId, mimeType, totalChunks });
}

export function listRecordingUploads(dir?: string): Promise<RecordingUploadInfo[]> {
  return invoke("recording_uploads_list", { dir: dir ?? null });
}

export function discardRecordingUpload(uploadId: string, dir?: string): Promise<void> {
  return invoke("recording_upload_discard", { dir: dir ?? null, uploadID: uploadId });
}

export function listFragments(filter: { kind?: FragmentKind | ""; status?: FragmentStatus | ""; limit?: number } = {}, dir?: string): Promise<FragmentRecord[]> {
  return invoke("fragments_list", { dir: dir ?? null, filter });
}

export function setFragmentStatus(noteId: string, status: FragmentStatus, dir?: string): Promise<FragmentRecord> {
  return invoke("fragment_status_set", { dir: dir ?? null, noteID: noteId, status });
}

import type { Goal, GoalEvidenceItem, RawMaterial } from "../../domain/dto";
import { invoke } from "../bridge/invoke";
import type { DbStats } from "./core";
import type { KnowledgeCard } from "../../domain/card";

// 形状定义在 domain/dto.ts（T11）：宿主从领域层取，domain 不再依赖宿主。
export type { RawMaterial } from "../../domain/dto";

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
export type { Goal } from "../../domain/dto";

export function goalCreate(goal: Omit<Goal, "createdAt" | "achievedAt" | "abandonedAt" | "reviewNote" | "evidenceCount">, dir?: string): Promise<number> {
  return invoke("goal_create_cmd", { goal, dir: dir ?? null });
}

export function goalListActive(dir?: string): Promise<Goal[]> {
  return invoke("goal_list_active", { dir: dir ?? null });
}

export type { GoalEvidenceItem } from "../../domain/dto";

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

export function projectExportSnapshot(projectId: string, dir?: string): Promise<import("../../domain/projectSkill").ProjectSkillSnapshot> {
  return invoke("project_export_snapshot", { projectId, dir: dir ?? null });
}

export function projectExportMarkdown(projectId: string, dir?: string): Promise<string> {
  return invoke("project_export_markdown_cmd", { projectId, dir: dir ?? null });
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

/**
 * 库目录的「修改签名」——外部进程（MCP server 等）写库时用它发现改动。
 *
 * 界面刷新只有两个信号：本应用命令派发的 DOM 事件、浏览器 localStorage 的
 * storage 事件。独立进程写 SQLite 时两个都收不到，界面会停在旧状态。
 */
export function dbLibrarySignature(dir?: string): Promise<string> {
  return invoke("db_library_signature", { dir: dir ?? null });
}

export function dbListStaleEmbeddingCardIds(dim: number, identity?: EmbeddingIdentity, limit?: number, dir?: string): Promise<string[]> {
  return invoke("db_list_stale_embedding_card_ids", { dir: dir ?? null, dim, provider: identity?.provider ?? "", model: identity?.model ?? "", limit: limit ?? 100 });
}

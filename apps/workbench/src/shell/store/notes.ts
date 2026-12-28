import type { CaptureFragmentInput, CaptureFragmentResult, FragmentKind, FragmentRecord, FragmentStatus } from "../../domain/fragment";
import { invoke } from "../bridge/invoke";
import type { EmbeddingIdentity } from "./library";

/** 把文本写到用户选定的位置（单篇笔记导出用；与 readTextFile 对称）。 */
/** 一篇笔记的历史修订（元信息）。桌面端才读得到——浏览器体验没有修订表。 */
export function noteHistoryList(dir: string, id: string): Promise<import("../../domain/note").NoteRevisionSummary[]> {
  return invoke("note_history_list", { dir, id });
}

/** 读某一版完整内容；不存在时返回 null。 */
export function noteHistoryRead(dir: string, id: string, revision: number): Promise<import("../../domain/note").NoteRevision | null> {
  return invoke("note_history_read", { dir, id, revision });
}

// ---------- 笔记与知识库（R1，契约 docs/NOTES_MODEL.md） ----------
export interface NoteSaveOutcomeShell { id: string; revision: number; created: boolean }

export function noteUpsert(note: object, baseRevision: number, dir?: string): Promise<NoteSaveOutcomeShell> {
  return invoke("note_upsert", { dir: dir ?? null, note, baseRevision });
}

export function noteEnsureFromMaterial(materialId: string, dir?: string): Promise<NoteSaveOutcomeShell> {
  return invoke("note_ensure_from_material", { dir: dir ?? null, materialId });
}

export type { CaptureFragmentInput, CaptureFragmentResult } from "../../domain/fragment";

export function captureFragment(input: CaptureFragmentInput, dir?: string): Promise<CaptureFragmentResult> {
  return invoke("capture_fragment", { dir: dir ?? null, input });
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

export function listFragments(filter: { kind?: FragmentKind | ""; status?: FragmentStatus | ""; limit?: number } = {}, dir?: string): Promise<FragmentRecord[]> {
  return invoke("fragments_list", { dir: dir ?? null, filter });
}

export function setFragmentStatus(noteId: string, status: FragmentStatus, dir?: string): Promise<FragmentRecord> {
  return invoke("fragment_status_set", { dir: dir ?? null, noteID: noteId, status });
}

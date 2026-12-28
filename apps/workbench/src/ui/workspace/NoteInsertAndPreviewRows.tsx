import { attachmentKindOf } from "../../domain/attachmentKind";
import { rebindBlockReference, resolveBlockReference, setBlockReferenceEmbed } from "../../domain/blockReference";
import type { InkDocument } from "../../domain/ink";
import { dueStateOf, todoTextWithoutDue, type todosWithDue } from "../../domain/noteDue";
import type { NoteBacklink } from "../../domain/noteBacklink";
import { excerptOf, type ReferenceSource, type ReferenceSourceKind } from "../../domain/noteReference";
import { LocalGraphPanel } from "./LocalGraphPanel";
import { MarkdownRenderer } from "./MarkdownRenderer";
import { NoteAliasesPanel } from "./NoteAliasesPanel";
import { NoteBacklinks } from "./NoteBacklinks";
import { OCRPanel } from "./OCRPanel";
import { VerificationPanel } from "./VerificationPanel";

export interface AttachableMediaItem {
  path: string;
  label: string;
}

export interface NoteInsertAndPreviewRowsProps {
  dir: string;
  title: string;
  body: string;
  due: { overdue: number; today: number };
  dueItems: ReturnType<typeof todosWithDue>;
  refPickerOpen: boolean;
  refQuery: string;
  referenceCandidates: ReferenceSource[];
  backlinks: NoteBacklink[];
  attachableMedia: AttachableMediaItem[];
  hasAddAttachment: boolean;
  activeSessionNoteId: string | null;
  noteImages: string[];
  ocrEnabled: boolean;
  inkDocs: Map<string, InkDocument>;
  objectUrls: Map<string, string | null>;
  onToggleRefPicker: () => void;
  onRefQueryChange: (value: string) => void;
  onInsertReference: (source: ReferenceSource) => void;
  onOpenNoteById: (noteId: string) => void;
  onInsertAttachment: (path: string) => void;
  onAddImageAttachment: () => void;
  onToggleTodo: (line: number) => void;
  onOpenReference: (id: string, kind: ReferenceSourceKind, fingerprint?: string) => void;
  sourceBodyOf: (noteId: string) => string | undefined;
  onEdit: (nextTitle: string, nextBody: string) => void;
  onStatusNote: (message: string) => void;
}

/** 笔记编辑器下方的到期提醒、引用插入、反链、附件插入、附属面板与 Markdown 预览。 */
export function NoteInsertAndPreviewRows({
  dir,
  title,
  body,
  due,
  dueItems,
  refPickerOpen,
  refQuery,
  referenceCandidates,
  backlinks,
  attachableMedia,
  hasAddAttachment,
  activeSessionNoteId,
  noteImages,
  ocrEnabled,
  inkDocs,
  objectUrls,
  onToggleRefPicker,
  onRefQueryChange,
  onInsertReference,
  onOpenNoteById,
  onInsertAttachment,
  onAddImageAttachment,
  onToggleTodo,
  onOpenReference,
  sourceBodyOf,
  onEdit,
  onStatusNote,
}: NoteInsertAndPreviewRowsProps) {
  return (
    <>
      {due.overdue > 0 || due.today > 0 ? (
        <div className="nv-due" aria-label="到期提醒">
          <span className="nv-due-count">
            {[
              due.overdue > 0 ? `逾期 ${due.overdue} 件` : "",
              due.today > 0 ? `今天到期 ${due.today} 件` : "",
            ].filter(Boolean).join(" · ")}
          </span>
          <ul className="nv-due-list">
            {dueItems.map((item) => {
              const state = dueStateOf(item.due);
              if (state === "upcoming") return null;
              return (
                <li key={`${item.todo.line}-${item.due}`} className={`nv-due-item nv-due-${state}`}>
                  {`${state === "overdue" ? "逾期" : "今天"} · ${todoTextWithoutDue(item.todo.text)} · ${item.due}`}
                </li>
              );
            })}
          </ul>
        </div>
      ) : null}
      <div className="nv-insert-row" aria-label="引用其它笔记">
        <span className="nv-kbs-label">引用：</span>
        <button
          type="button"
          className="ws-bordered"
          onClick={onToggleRefPicker}
        >
          {refPickerOpen ? "收起引用列表" : "引用另一篇笔记"}
        </button>
        {refPickerOpen ? (
          <span className="nv-ref-picker">
            <input
              aria-label="搜索要引用的笔记"
              placeholder="搜索笔记标题或正文…"
              value={refQuery}
              onChange={(e) => onRefQueryChange(e.target.value)}
            />
            {referenceCandidates.length === 0 ? (
              <span className="ws-hint">没有可引用的笔记（库里只有这一篇，或没有匹配）。</span>
            ) : (
              referenceCandidates.map((n) => (
                <button
                  key={`${n.kind}-${n.id}`}
                  type="button"
                  className="nv-ref-item"
                  onClick={() => onInsertReference(n)}
                >
                  《{n.title || (n.kind === "material" ? "无标题素材" : "无标题笔记")}》
                  <span className="ws-hint">{n.kind === "material" ? "素材" : "笔记"}</span>
                  <span className="ws-hint">{excerptOf(n, 40)}</span>
                </button>
              ))
            )}
          </span>
        ) : null}
      </div>
      <NoteBacklinks
        links={backlinks}
        onOpen={onOpenNoteById}
      />
      {attachableMedia.length > 0 || hasAddAttachment ? (
        <div className="nv-insert-row" aria-label="插入附件引用">
          <span className="nv-kbs-label">插入附件引用：</span>
          {attachableMedia.length > 0 ? (
            <select
              className="nv-kb-select"
              aria-label="选择要引用的附件"
              value=""
              onChange={(e) => { if (e.target.value) onInsertAttachment(e.target.value); }}
            >
              <option value="">选择素材附件…</option>
              {attachableMedia.map((m) => (
                <option key={m.path} value={m.path}>{m.label}</option>
              ))}
            </select>
          ) : null}
          {hasAddAttachment ? (
            <button
              type="button"
              className="ws-bordered"
              onClick={onAddImageAttachment}
            >
              添加图片
            </button>
          ) : null}
          <span className="ws-hint">插入后以 `![附件](media/…)` 引用，保存即随笔记全文可搜。</span>
        </div>
      ) : null}
      {activeSessionNoteId && noteImages.length > 0 ? (
        <OCRPanel key={activeSessionNoteId} ownerKind="note" ownerID={activeSessionNoteId} attachments={noteImages} enabled={ocrEnabled} />
      ) : null}
      {activeSessionNoteId ? <NoteAliasesPanel key={activeSessionNoteId} noteId={activeSessionNoteId} /> : null}
      {activeSessionNoteId ? <VerificationPanel key={"verify-" + activeSessionNoteId} targetKind="note" targetId={activeSessionNoteId} /> : null}
      {activeSessionNoteId ? <LocalGraphPanel key={"graph-" + activeSessionNoteId} noteId={activeSessionNoteId} /> : null}
      <details className="nv-preview" aria-label="正文预览">
        <summary>预览</summary>
        <MarkdownRenderer
          text={body}
          onToggleTodo={onToggleTodo}
          resolveAttachment={(p) => {
            const kind = attachmentKindOf(p);
            if (!kind) return null;
            if (kind === "document") return { kind, path: p, dir };
            if (kind === "ink") {
              const doc = inkDocs.get(p);
              return doc ? { kind: "ink" as const, doc } : null;
            }
            const url = objectUrls.get(p);
            return url ? { kind, url } : null;
          }}
          onOpenReference={onOpenReference}
          blockRef={{
            resolve: (ref) => resolveBlockReference(sourceBodyOf(ref.noteId), ref.blockFingerprint ?? "", ref.excerpt),
            onOpen: (ref) => onOpenReference(ref.noteId, ref.kind, ref.blockFingerprint),
            content: (noteId) => sourceBodyOf(noteId),
            onRebind: (ref, candidate) => {
              const next = rebindBlockReference(body, ref, candidate.block);
              if (!next) {
                onStatusNote("这条引用已不在当前正文里，没有改动。");
                return;
              }
              onEdit(title, next);
              onStatusNote(`已重绑到第 ${candidate.block.index + 1} 块，引用现在指向改后的内容。`);
            },
            onToggleEmbed: (ref, embed) => {
              const next = setBlockReferenceEmbed(body, ref, embed);
              if (!next) {
                onStatusNote("这条引用已不在当前正文里，没有改动。");
                return;
              }
              onEdit(title, next);
              onStatusNote(embed ? "已改为嵌入显示，源块更新后这里跟着变。" : "已改回只显示引用时的摘录。");
            },
          }}
        />
      </details>
    </>
  );
}

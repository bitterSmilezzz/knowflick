import type { KnowledgeBase } from "../../domain/note";
import { Icon } from "./Icon";

export interface NoteKnowledgeBasesBarProps {
  selectedKbIds: string[];
  knowledgeBases: KnowledgeBase[];
  notInKbs: KnowledgeBase[];
  kbFormOpen: boolean;
  kbName: string;
  onRemoveFromKb: (kbId: string) => void;
  onAddToKb: (kbId: string) => void;
  onToggleKbForm: () => void;
  onKbNameChange: (name: string) => void;
  onCreateKb: () => void;
  onCloseKbForm: () => void;
}

/** 笔记所属知识库芯片条与就地新建库表单。 */
export function NoteKnowledgeBasesBar({
  selectedKbIds,
  knowledgeBases,
  notInKbs,
  kbFormOpen,
  kbName,
  onRemoveFromKb,
  onAddToKb,
  onToggleKbForm,
  onKbNameChange,
  onCreateKb,
  onCloseKbForm,
}: NoteKnowledgeBasesBarProps) {
  return (
    <div className="nv-kbs" aria-label="所属知识库">
      <span className="nv-kbs-label">知识库：</span>
      {selectedKbIds.length === 0 ? <span className="ws-hint">未加入任何库</span> : null}
      {selectedKbIds.map((kbId) => {
        const kb = knowledgeBases.find((k) => k.id === kbId);
        return (
          <span key={kbId} className="nv-kb-chip">
            {kb?.name ?? kbId}
            <button type="button" aria-label={`移出 ${kb?.name ?? kbId}`} onClick={() => onRemoveFromKb(kbId)}>
              <Icon name="close" size={12} />
            </button>
          </span>
        );
      })}
      {notInKbs.length > 0 ? (
        <select
          className="nv-kb-select"
          aria-label="加入知识库"
          value=""
          onChange={(e) => { if (e.target.value) onAddToKb(e.target.value); }}
        >
          <option value="">加入…</option>
          {notInKbs.map((k: KnowledgeBase) => (
            <option key={k.id} value={k.id}>{k.name}</option>
          ))}
        </select>
      ) : null}
      <button type="button" className="ws-bordered" onClick={onToggleKbForm}>新建库</button>
      {kbFormOpen ? (
        <span className="nv-kb-form">
          <input
            autoFocus
            aria-label="知识库名称"
            placeholder="例如：项目 A"
            value={kbName}
            onChange={(e) => onKbNameChange(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") { e.preventDefault(); onCreateKb(); }
              if (e.key === "Escape") onCloseKbForm();
            }}
          />
          <button type="button" className="ws-primary" disabled={!kbName.trim()} onClick={onCreateKb}>创建</button>
        </span>
      ) : null}
    </div>
  );
}

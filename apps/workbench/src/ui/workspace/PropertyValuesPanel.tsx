/**
 * 笔记/素材的属性取值编辑（P2-1.2 入口）。
 *
 * 只在桌面壳里渲染：浏览器体验没有属性存储，给一个点了没反应的输入框比不给更糟。
 * 规则（空值判定、日期/数字格式、公式只读）都在 domain/propertyValues.ts，那里有回归。
 */
import { useCallback, useEffect, useState } from "react";
import {
  listNoteProperties,
  listNotePropertyValues,
  setNotePropertyValue,
  type NoteProperty,
} from "../../shell/store";
import { inShell } from "../../shell/platform";
import {
  editableProperties,
  inputToValue,
  missingTargetsHint,
  valueToInput,
  type PropertyKind,
} from "../../domain/propertyValues";
import { userError } from "./userError";

interface Props {
  /** 这条内容对应的笔记 id；属性挂在笔记上，素材没有笔记时不显示。 */
  noteId?: string;
  /** 详情页阅读场景：没有自定义字段时不占一整块空提示。 */
  hideWhenEmpty?: boolean;
}

export function PropertyValuesPanel({ noteId, hideWhenEmpty = false }: Props) {
  const [defs, setDefs] = useState<NoteProperty[]>([]);
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  /** 关系字段 → 指向已不存在目标的 id 列表（Go 侧读取时标注）。 */
  const [missingTargets, setMissingTargets] = useState<Record<string, string[]>>({});
  const desktop = inShell();

  const load = useCallback(async () => {
    if (!desktop || !noteId) return;
    try {
      const [all, rows] = await Promise.all([listNoteProperties(), listNotePropertyValues(noteId)]);
      setDefs(all);
      const next: Record<string, string> = {};
      const missing: Record<string, string[]> = {};
      for (const row of rows) {
        const def = all.find((item) => item.id === row.propertyId);
        // valueJson 从 Go 侧来是 RawMessage：可能是字符串化的 JSON，也可能是原值。
        const raw = typeof row.valueJson === "string" ? safeParse(row.valueJson) : row.valueJson;
        if (def) next[def.id] = valueToInput(def.kind as PropertyKind, raw);
        // 缺失目标只影响提示文案，不改输入框里的值——值必须保持原样可编辑。
        if (row.missingRelationIds && row.missingRelationIds.length > 0) {
          missing[row.propertyId] = row.missingRelationIds;
        }
      }
      setDraft(next);
      setMissingTargets(missing);
    } catch (err) {
      setError(`读取属性失败：${userError(err)}`);
    }
  }, [desktop, noteId]);

  useEffect(() => { void load(); }, [load]);

  if (!desktop || !noteId) return null;
  const fields = editableProperties(defs.map((item) => ({ ...item, kind: item.kind as PropertyKind })));
  if (hideWhenEmpty && fields.length === 0 && !error && !message) return null;

  const saveOne = async (def: { id: string; name: string; kind: PropertyKind }) => {
    setError("");
    setMessage("");
    const parsed = inputToValue(def.kind, draft[def.id] ?? "");
    if (parsed.error) {
      setError(`${def.name}：${parsed.error}`);
      return;
    }
    setBusy(def.id);
    try {
      const saved = await setNotePropertyValue(noteId, def.id, parsed.value);
      // saved=false 表示空值（服务端删掉了那一行）——要如实说「已清空」而不是「已保存」。
      setMessage(parsed.empty || !saved ? `已清空「${def.name}」。` : `已保存「${def.name}」。`);
    } catch (err) {
      setError(`保存「${def.name}」失败：${userError(err)}`);
    } finally {
      setBusy("");
    }
  };

  return (
    <div className="mail-section" data-section="properties" style={{ marginTop: 12 }}>
      <div className="mail-section-heading"><h3>属性</h3></div>
      {fields.length === 0 ? (
        <p className="ws-hint" style={{ margin: 0 }}>
          还没有字段。先在设置的「笔记属性」里建字段，再回来填值。
        </p>
      ) : (
        <ul className="ws-subpanel-list" aria-label="属性取值">
          {fields.map((def) => (
            <li key={def.id}>
              <label className="ws-subpanel-main">
                <span className="ws-subpanel-meta">{def.name}</span>
                <input
                  type={def.kind === "date" ? "date" : def.kind === "number" ? "number" : "text"}
                  aria-label={def.name}
                  value={draft[def.id] ?? ""}
                  placeholder={def.kind === "date" ? "YYYY-MM-DD" : def.kind === "multiselect" ? "多个值用逗号分隔" : ""}
                  disabled={busy === def.id}
                  onChange={(event) => setDraft((old) => ({ ...old, [def.id]: event.target.value }))}
                />
              </label>
              <span className="ws-subpanel-actions">
                <button type="button" className="ws-md-note-link" disabled={busy === def.id} onClick={() => void saveOne(def)}>
                  保存
                </button>
              </span>
              {(() => {
                const hint = missingTargetsHint(missingTargets[def.id]);
                if (!hint) return null;
                return (
                  <p className="ws-hint" data-missing-targets={missingTargets[def.id].join(",")} role="status" style={{ margin: "2px 0 0", flexBasis: "100%" }}>
                    {hint}
                  </p>
                );
              })()}
            </li>
          ))}
        </ul>
      )}
      {error ? <p className="ws-hint" role="status">{error}</p> : null}
      {message ? <p className="ws-hint" role="status">{message}</p> : null}
    </div>
  );
}

function safeParse(text: string): unknown {
  try { return JSON.parse(text); } catch { return text; }
}

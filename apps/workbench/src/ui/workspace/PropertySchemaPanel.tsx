/**
 * 笔记字段管理（P2-1.1 入口）：建字段、删字段。
 *
 * 类型建好后不可改（服务层没有改 kind 的入口）——界面直接把这一点说出来，
 * 而不是给一个点了会失败的下拉框。
 */
import { useCallback, useEffect, useState } from "react";
import {createNoteProperty, deleteNoteProperty, listNoteProperties, type NoteProperty} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { userError } from "./userError";
import { useDeleteConfirm } from "./useDeleteConfirm";

const KINDS: Array<{ id: NoteProperty["kind"]; label: string }> = [
  { id: "text", label: "文本" },
  { id: "number", label: "数字" },
  { id: "date", label: "日期" },
  { id: "select", label: "单选" },
  { id: "multiselect", label: "多选" },
  { id: "relation", label: "关系" },
  { id: "formula", label: "公式" },
];

export function PropertySchemaPanel() {
  const [items, setItems] = useState<NoteProperty[]>([]);
  const [name, setName] = useState("");
  const [kind, setKind] = useState<NoteProperty["kind"]>("text");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const desktop = inShell();
  const confirm = useDeleteConfirm(async (id) => {
    try {
      await deleteNoteProperty(id);
      setMessage("已删除字段。删除后该字段的取值也一并删除，这条不可撤销。");
      await load();
    } catch (err) {
      setError(`删除字段失败：${userError(err)}`);
    }
  });

  const load = useCallback(async () => {
    if (!desktop) return;
    try { setItems(await listNoteProperties()); }
    catch (err) { setError(`读取字段失败：${userError(err)}`); }
  }, [desktop]);

  useEffect(() => { void load(); }, [load]);

  if (!desktop) {
    return <p className="ws-hint">笔记字段只在桌面客户端可用；浏览器体验不保存字段定义。</p>;
  }

  const create = async () => {
    setError("");
    setMessage("");
    const trimmed = name.trim();
    if (!trimmed) { setError("字段名不能为空。"); return; }
    if (items.some((item) => item.name === trimmed)) { setError(`已有叫「${trimmed}」的字段，请换一个名字。`); return; }
    try {
      await createNoteProperty({ id: `property-${Date.now().toString(36)}`, name: trimmed, kind });
      setName("");
      setMessage(`已新增字段「${trimmed}」。`);
      await load();
    } catch (err) {
      setError(`新增字段失败：${userError(err)}`);
    }
  };

  return (
    <section data-group="property-schema" className="ws-settings-card">
      <div className="ws-settings-card-head">
        <div>
          <h2>笔记字段</h2>
          <p className="ws-subpanel-note">
            为笔记添加结构化字段。类型建好后不能改；删除字段会同时删除其取值。
          </p>
        </div>
      </div>
      <div className="ws-subpanel-form">
        <input aria-label="新字段名" placeholder="字段名（如 作者）" value={name} onChange={(event) => setName(event.target.value)} />
        <select aria-label="字段类型" value={kind} onChange={(event) => setKind(event.target.value as NoteProperty["kind"])}>
          {KINDS.map((item) => <option key={item.id} value={item.id}>{item.label}</option>)}
        </select>
        <button type="button" className="ws-bordered" data-action="property-create" onClick={() => void create()}>新增字段</button>
      </div>
      {items.length === 0 ? (
        <p className="ws-subpanel-empty">还没有字段。建一个之后，在内容详情里就能填值。</p>
      ) : (
        <ul className="ws-subpanel-list" aria-label="字段清单">
          {items.map((item) => (
            <li key={item.id}>
              <span className="ws-subpanel-main">
                <span>{item.name}</span>
                <span className="ws-subpanel-meta">{KINDS.find((entry) => entry.id === item.kind)?.label ?? item.kind}</span>
              </span>
              <span className="ws-subpanel-actions">
                <button type="button" className="ws-md-note-link"
                  aria-pressed={confirm.isArmed(item.id)}
                  onClick={() => void confirm.request(item.id)}>
                  {confirm.isArmed(item.id) ? "确认删除" : "删除"}
                </button>
              </span>
            </li>
          ))}
        </ul>
      )}
      {error ? <p className="ws-hint" role="status">{error}</p> : null}
      {message ? <p className="ws-hint" role="status">{message}</p> : null}
    </section>
  );
}

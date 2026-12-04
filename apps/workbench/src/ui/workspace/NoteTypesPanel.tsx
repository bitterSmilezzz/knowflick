/**
 * 对象类型面板（P2-5.1 / P2-5.2 入口）。
 *
 * 类型 = 属性模板 + 默认视图。**类型不拥有字段**：应用时按名复用已有字段、
 * 移除类型不删已填的值、删类型不删字段——用户填的内容不是类型的附属品。
 *
 * 只在桌面壳渲染：浏览器体验没有类型存储。
 */
import { useCallback, useEffect, useState } from "react";
import {
  applyNoteType, createNoteType, deleteNoteType, listNoteProperties, listNoteTypes,
  type NoteProperty, type NoteType,
} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { userError } from "./userError";
import { useDeleteConfirm } from "./useDeleteConfirm";

interface Props {
  /** 当前笔记 id：有它才显示「应用/移除到这篇」。 */
  noteId?: string;
}

export function NoteTypesPanel({ noteId }: Props) {
  const [types, setTypes] = useState<NoteType[]>([]);
  const [props, setProps] = useState<NoteProperty[]>([]);
  const [name, setName] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const desktop = inShell();
  const confirm = useDeleteConfirm(async (id) => {
    try {
      await deleteNoteType(id);
      setMessage("已删除类型。字段与已填的值都还在——类型不拥有字段。");
      await load();
    } catch (err) { setError("删除类型失败：" + userError(err)); }
  });

  const load = useCallback(async () => {
    if (!desktop) return;
    try {
      const [nextTypes, nextProps] = await Promise.all([listNoteTypes(), listNoteProperties()]);
      setTypes(nextTypes);
      setProps(nextProps);
    } catch (err) { setError("读取类型失败：" + userError(err)); }
  }, [desktop]);

  useEffect(() => { void load(); }, [load]);

  if (!desktop) return <p className="ws-hint">对象类型只在桌面客户端可用。</p>;

  const create = async () => {
    setError(""); setMessage("");
    const trimmed = name.trim();
    if (!trimmed) { setError("类型名不能为空。"); return; }
    try {
      await createNoteType({
        id: "type-" + Date.now().toString(36),
        name: trimmed,
        propertyIds: JSON.stringify(picked),
        defaultView: null,
        createdAt: 0, updatedAt: 0,
      });
      setName(""); setPicked([]);
      setMessage("已新增类型「" + trimmed + "」。");
      await load();
    } catch (err) { setError("新增类型失败：" + userError(err)); }
  };

  const apply = async (type: NoteType, next: boolean) => {
    if (!noteId) return;
    setError(""); setMessage("");
    try {
      const created = await applyNoteType(noteId, type.id, next);
      setMessage(next
        ? "已应用类型；补齐了 " + created + " 个缺失字段（同名复用）。"
        : "已移除类型。已填的值一条没动，字段也都还在。");
      await load();
    } catch (err) { setError("应用类型失败：" + userError(err)); }
  };

  return (
    <section data-group="note-types" className="ws-settings-card">
      <div className="ws-settings-card-head">
        <div>
          <h2>对象类型</h2>
          <p className="ws-hint">
            类型 = 一组字段的模板。应用时<strong>按名复用已有字段</strong>，不会重复建同名；
            移除类型或删类型都<strong>不删已填的值</strong>——你填的内容不是类型的附属品。
          </p>
        </div>
      </div>
      <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
        <input aria-label="新类型名" placeholder="书" value={name} onChange={(e) => setName(e.target.value)} />
        <button type="button" className="ws-bordered" data-action="type-create" onClick={() => void create()}>新增类型</button>
      </div>
      {props.length > 0 ? (
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 6 }}>
          {props.map((item) => (
            <label key={item.id} className="ws-hint">
              <input type="checkbox" checked={picked.includes(item.id)}
                onChange={(e) => setPicked((old) => e.target.checked
                  ? [...old, item.id]
                  : old.filter((id) => id !== item.id))} />
              {item.name}
            </label>
          ))}
        </div>
      ) : (
        <p className="ws-hint">还没有字段。先在「笔记字段」里建几个，再把它们组成类型。</p>
      )}
      {types.length === 0 ? (
        <p className="ws-hint">还没有类型。</p>
      ) : (
        <ul className="ws-hint" aria-label="类型清单" style={{ margin: 0, paddingInlineStart: 18 }}>
          {types.map((type) => (
            <li key={type.id}>
              {type.name}
              {noteId ? (
                <>
                  {" "}
                  <button type="button" className="ws-md-note-link" onClick={() => void apply(type, true)}>应用到这篇</button>
                  <button type="button" className="ws-md-note-link" onClick={() => void apply(type, false)}>移除</button>
                </>
              ) : null}
              {" "}
              <button type="button" className="ws-md-note-link"
                aria-pressed={confirm.isArmed(type.id)}
                onClick={() => void confirm.request(type.id)}>
                {confirm.isArmed(type.id) ? "再点一次删除（字段与取值都保留）" : "删除类型"}
              </button>
            </li>
          ))}
        </ul>
      )}
      {error ? <p className="ws-hint" role="status">{error}</p> : null}
      {message ? <p className="ws-hint" role="status">{message}</p> : null}
    </section>
  );
}

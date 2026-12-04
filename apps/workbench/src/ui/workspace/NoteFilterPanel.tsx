/**
 * 临时筛选面板（P2-1.3 入口）。
 *
 * 为什么不并进视图面板：视图是「存下来的显示方式」，而这里只是「现在筛一下」。
 * 两者共用库层的 EvaluateViewFilter + SortViewRows，所以语义只有一份。
 *
 * 只在桌面壳渲染：浏览器体验没有属性存储。
 */
import { useState } from "react";
import {filterNotes, listNoteProperties, type NoteProperty, type ViewResult} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { userError } from "./userError";

export function NoteFilterPanel() {
  const [props, setProps] = useState<NoteProperty[]>([]);
  const [propertyId, setPropertyId] = useState("");
  const [op, setOp] = useState("eq");
  const [value, setValue] = useState("");
  const [desc, setDesc] = useState(false);
  const [result, setResult] = useState<ViewResult | null>(null);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const desktop = inShell();

  if (!desktop) return <p className="ws-hint">临时筛选只在桌面客户端可用。</p>;

  const loadProps = async () => {
    if (props.length > 0) return;
    try { setProps(await listNoteProperties()); }
    catch (err) { setError("读取字段：" + userError(err)); }
  };

  const run = async () => {
    setError(""); setMessage("");
    if (!propertyId) { setError("请先选一个字段。"); return; }
    // 条件值一律以 JSON 字符串提交：与服务端的 value_json 同一种表示。
    const filterJson = JSON.stringify({ conditions: [{ propertyId, op, value }] });
    const sortJson = JSON.stringify([{ propertyId, desc }]);
    try {
      const next = await filterNotes(filterJson, sortJson);
      setResult(next);
      setMessage("筛出 " + next.total + " 条" + (next.hasMore ? "（只显示前 " + next.rows.length + " 条）" : "") + "。");
    } catch (err) { setError("筛选失败：" + userError(err)); }
  };

  return (
    <section data-group="note-filter" className="ws-settings-card">
      <div className="ws-settings-card-head">
        <div>
          <h2>临时筛选</h2>
          <p className="ws-hint">
            按属性筛一下，不保存成视图。<strong>与视图共用同一套筛选与排序</strong>——
            同一组条件在两边得到同样的结果。排序时<strong>空值一律排在后面</strong>，不随升降序翻转。
          </p>
        </div>
      </div>
      <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
        <select aria-label="筛选字段" value={propertyId} onFocus={() => void loadProps()}
          onChange={(e) => setPropertyId(e.target.value)}>
          <option value="">选择字段</option>
          {props.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
        </select>
        <select aria-label="比较方式" value={op} onChange={(e) => setOp(e.target.value)}>
          <option value="eq">等于</option>
          <option value="contains">包含</option>
          <option value="gt">大于</option>
          <option value="lt">小于</option>
          <option value="isEmpty">为空</option>
        </select>
        <input aria-label="条件值" placeholder="条件值" value={value} onChange={(e) => setValue(e.target.value)} />
        <label className="ws-hint">
          <input type="checkbox" checked={desc} onChange={(e) => setDesc(e.target.checked)} /> 降序
        </label>
        <button type="button" className="ws-bordered" data-action="note-filter-run" onClick={() => void run()}>筛选</button>
      </div>
      {result && result.rows.length > 0 ? (
        <ul className="ws-hint" aria-label="筛选结果" style={{ margin: 0, paddingInlineStart: 18 }}>
          {result.rows.map((row) => <li key={row.noteId}>{row.title}</li>)}
        </ul>
      ) : null}
      {error ? <p className="ws-hint" role="status">{error}</p> : null}
      {message ? <p className="ws-hint" role="status">{message}</p> : null}
    </section>
  );
}

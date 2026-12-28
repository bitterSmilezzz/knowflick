/**
 * 保存的视图（P2-2.1 ~ P2-2.4）。
 *
 * 四种视图共用同一份求值结果：表格、看板、日历、画廊都渲染 `result`，
 * 各自只决定「怎么摆」。这样「改一处、处处更新」不靠同步机制，而是靠**不存第二份**。
 * 只在桌面壳渲染：浏览器体验没有视图存储。
 */
import { useCallback, useEffect, useState } from "react";
import {
  createNoteView, deleteNoteView, listNoteViews, queryNoteView, renameNoteView,
  type NoteView, type ViewResult, type ViewKind,
} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { userError } from "./userError";
import { useDeleteConfirm } from "./useDeleteConfirm";
import { promptDialog } from "./AppDialog";

const KIND_LABEL: Record<ViewKind, string> = {
  table: "表格", kanban: "看板", calendar: "日历", gallery: "画廊",
};

export function ViewsPanel() {
  const [views, setViews] = useState<NoteView[]>([]);
  const [activeId, setActiveId] = useState("");
  const [result, setResult] = useState<ViewResult | null>(null);
  const [name, setName] = useState("");
  const [kind, setKind] = useState<ViewKind>("table");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const desktop = inShell();
  const confirm = useDeleteConfirm(async (id) => {
    try {
      await deleteNoteView(id);
      setMessage("已删除视图。只删了显示方式，笔记与取值一条没动。");
      if (activeId === id) { setActiveId(""); setResult(null); }
      await load();
    } catch (err) { setError("删除视图失败：" + userError(err)); }
  });

  const load = useCallback(async () => {
    if (!desktop) return;
    try { setViews(await listNoteViews()); }
    catch (err) { setError("读取视图失败：" + userError(err)); }
  }, [desktop]);

  useEffect(() => { void load(); }, [load]);

  // 每次切换视图都重新求值：不复用上一次的结果，避免看到过期数据。
  useEffect(() => {
    if (!desktop || !activeId) { setResult(null); return; }
    let alive = true;
    void queryNoteView(activeId)
      .then((next) => { if (alive) setResult(next); })
      .catch((err: unknown) => { if (alive) setError("读取视图内容失败：" + userError(err)); });
    return () => { alive = false; };
  }, [desktop, activeId]);

  if (!desktop) return <p className="ws-hint">保存的视图只在桌面客户端可用。</p>;

  const create = async () => {
    setError("");
    setMessage("");
    const trimmed = name.trim();
    if (!trimmed) { setError("视图名不能为空。"); return; }
    try {
      await createNoteView({
        id: "view-" + Date.now().toString(36),
        name: trimmed,
        kind,
        filterJson: '{"conditions":[]}',
        sortJson: "[]",
        groupProperty: null,
        dateProperty: null,
        imageProperty: null,
        columnsJson: "[]",
        createdAt: 0,
        updatedAt: 0,
      });
      setName("");
      setMessage("已新增「" + KIND_LABEL[kind] + "」视图「" + trimmed + "」。");
      await load();
    } catch (err) { setError("新增视图失败：" + userError(err)); }
  };

  const rename = async (view: NoteView) => {
    const next = await promptDialog({
      title: "重命名视图",
      message: "输入新的视图名。",
      defaultValue: view.name,
      confirmLabel: "保存",
    });
    if (next === null) return;
    setError("");
    try {
      await renameNoteView(view.id, next);
      setMessage("已改名。");
      await load();
    } catch (err) { setError("改名失败：" + userError(err)); }
  };

  return (
    <section data-group="views" className="ws-settings-card">
      <div className="ws-settings-card-head">
        <div>
          <h2>保存的视图</h2>
          <p className="ws-hint">
            视图只是一份<strong>显示方式</strong>（筛选、排序、分组），<strong>不复制数据</strong>。
            改一处、所有视图跟着变；删视图只删这份显示方式，笔记与取值不受影响。
          </p>
        </div>
      </div>
      <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
        <input aria-label="新视图名" placeholder="在读的书" value={name} onChange={(event) => setName(event.target.value)} />
        <select aria-label="视图类型" value={kind} onChange={(event) => setKind(event.target.value as ViewKind)}>
          {(Object.keys(KIND_LABEL) as ViewKind[]).map((item) => <option key={item} value={item}>{KIND_LABEL[item]}</option>)}
        </select>
        <button type="button" className="ws-bordered" data-action="view-create" onClick={() => void create()}>新增视图</button>
      </div>
      {views.length === 0 ? (
        <p className="ws-hint">还没有视图。建一个表格视图，再用属性筛选它。</p>
      ) : (
        <ul className="ws-hint" aria-label="视图清单" style={{ margin: 0, paddingInlineStart: 18 }}>
          {views.map((view) => (
            <li key={view.id}>
              <button type="button" className="ws-md-note-link" aria-pressed={activeId === view.id}
                onClick={() => setActiveId(view.id)}>
                {view.name}（{KIND_LABEL[view.kind]}）
              </button>
              {" "}
              <button type="button" className="ws-md-note-link" onClick={() => void rename(view)}>改名</button>
              <button type="button" className="ws-md-note-link"
                aria-pressed={confirm.isArmed(view.id)}
                onClick={() => void confirm.request(view.id)}>
                {confirm.isArmed(view.id) ? "再点一次删除（只删显示方式）" : "删除"}
              </button>
            </li>
          ))}
        </ul>
      )}
      {result ? <ViewBody result={result} /> : null}
      {error ? <p className="ws-hint" role="status">{error}</p> : null}
      {message ? <p className="ws-hint" role="status">{message}</p> : null}
    </section>
  );
}

/** 按视图类型摆同一份 result。四种视图共用它，不各算一份数据。 */
export function ViewBody({ result }: { result: ViewResult }) {
  if (result.view.kind === "kanban") {
    return (
      <div data-view-body="kanban" style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
        {result.groups.map((group) => (
          <div key={group.optionId || "unset"} style={{ minWidth: 140 }}>
            <h4>{group.label}（{group.rows.length}）</h4>
            <ul className="ws-hint" style={{ margin: 0, paddingInlineStart: 18 }}>
              {group.rows.map((row) => <li key={row.noteId}>{row.title}</li>)}
            </ul>
          </div>
        ))}
      </div>
    );
  }
  if (result.view.kind === "calendar") {
    return (
      <div data-view-body="calendar">
        <p className="ws-hint" role="status">
          共 {result.total} 条{result.undatedCount ? "；另有 " + result.undatedCount + " 条没有日期（未排布）" : ""}
        </p>
        <ul className="ws-hint" style={{ margin: 0, paddingInlineStart: 18 }}>
          {result.rows.map((row) => <li key={row.noteId}>{row.title}</li>)}
        </ul>
      </div>
    );
  }
  if (result.view.kind === "gallery") {
    return (
      <div data-view-body="gallery">
        <p className="ws-hint" role="status">
          共 {result.total} 条{result.unimagedCount ? "；另有 " + result.unimagedCount + " 条没有图片（未展示）" : ""}
        </p>
        <ul className="ws-hint" style={{ margin: 0, paddingInlineStart: 18 }}>
          {result.rows.map((row) => <li key={row.noteId}>{row.title}</li>)}
        </ul>
      </div>
    );
  }
  return (
    <div data-view-body="table">
      <p className="ws-hint" role="status">共 {result.total} 条{result.hasMore ? "（只显示前 " + result.rows.length + " 条）" : ""}</p>
      <ul className="ws-hint" style={{ margin: 0, paddingInlineStart: 18 }}>
        {result.rows.map((row) => <li key={row.noteId}>{row.title}</li>)}
      </ul>
    </div>
  );
}

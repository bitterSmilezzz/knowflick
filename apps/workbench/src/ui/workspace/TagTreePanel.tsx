/**
 * 标签层级面板（P2-4.1 / P2-4.2 入口）。
 *
 * 只在桌面壳渲染：浏览器体验没有标签存储，给空列表比不给更糟。
 * 层级规则在 domain/tagTree.ts（同名不同父是两个、按路径排序），那里有回归。
 */
import { useCallback, useEffect, useState } from "react";
import {createTag, deleteTag, listTags, migrateLegacyTags, renameTag, type TagRow} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { tagIndent, tagTree } from "../../domain/tagTree";
import { userError } from "./userError";
import { useDeleteConfirm } from "./useDeleteConfirm";

export function TagTreePanel() {
  const [rows, setRows] = useState<TagRow[]>([]);
  const [name, setName] = useState("");
  const [renameTo, setRenameTo] = useState<Record<string, string>>({});
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const desktop = inShell();
  const confirm = useDeleteConfirm(async (id) => {
    try {
      await deleteTag(id);
      setMessage("已删除标签；它的子标签升为顶级，关联笔记不受影响。");
      await load();
    } catch (err) { setError("删除标签失败：" + userError(err)); }
  });

  const load = useCallback(async () => {
    if (!desktop) return;
    try { setRows(await listTags()); }
    catch (err) { setError("读取标签失败：" + userError(err)); }
  }, [desktop]);

  useEffect(() => { void load(); }, [load]);

  if (!desktop) return <p className="ws-hint">标签层级只在桌面客户端可用。</p>;
  const nodes = tagTree(rows);

  const create = async () => {
    setError("");
    setMessage("");
    const trimmed = name.trim();
    if (!trimmed) { setError("标签不能为空。"); return; }
    try {
      await createTag(trimmed);
      setName("");
      setMessage("已新增标签「" + trimmed + "」（缺失的上级会自动补齐）。");
      await load();
    } catch (err) { setError("新增标签失败：" + userError(err)); }
  };

  const rename = async (row: TagRow) => {
    setError("");
    setMessage("");
    const target = (renameTo[row.id] ?? "").trim();
    if (!target) { setError("请先填写新名字。"); return; }
    try {
      const changed = await renameTag(row.id, target);
      setMessage("已改名，连带更新了 " + changed + " 个标签（含子标签）；关联笔记不受影响。");
      setRenameTo((old) => ({ ...old, [row.id]: "" }));
      await load();
    } catch (err) { setError("改名失败：" + userError(err)); }
  };

  const migrate = async () => {
    setError("");
    setMessage("");
    try {
      const links = await migrateLegacyTags();
      setMessage("已把旧标签迁移成层级：" + links + " 条关联（重复执行不会重复计数）。");
      await load();
    } catch (err) { setError("迁移失败：" + userError(err)); }
  };

  return (
    <section data-group="tag-tree" className="ws-settings-card">
      <div className="ws-settings-card-head">
        <div>
          <h2>标签层级</h2>
          <p className="ws-subpanel-note">
            用斜杠建层级（如「工作/项目A」），同名不同父是两个标签。改名连带子标签，删除时子标签升为顶级。
          </p>
        </div>
      </div>
      <div className="ws-subpanel-form">
        <input aria-label="新标签路径" placeholder="工作/项目A" value={name} onChange={(event) => setName(event.target.value)} />
        <button type="button" className="ws-bordered" data-action="tag-create" onClick={() => void create()}>新增标签</button>
        <button type="button" className="ws-bordered" data-action="tag-migrate" onClick={() => void migrate()}>迁移旧标签</button>
      </div>
      {nodes.length === 0 ? (
        <p className="ws-subpanel-empty">还没有标签。新增一个，或把旧库里的扁平标签迁移过来。</p>
      ) : (
        <ul className="ws-subpanel-list" aria-label="标签层级">
          {nodes.map((node) => (
            <li key={node.id}>
              <span className="ws-subpanel-main">
                <span>{tagIndent(node.depth)}{node.leaf}</span>
                {node.path !== node.leaf ? <span className="ws-subpanel-meta">{node.path}</span> : null}
              </span>
              <span className="ws-subpanel-actions">
                <input
                  aria-label={"改名 " + node.path}
                  placeholder="新名称"
                  value={renameTo[node.id] ?? ""}
                  onChange={(event) => setRenameTo((old) => ({ ...old, [node.id]: event.target.value }))}
                />
                <button type="button" className="ws-md-note-link" onClick={() => void rename(node)}>改名</button>
                <button type="button" className="ws-md-note-link"
                  aria-pressed={confirm.isArmed(node.id)}
                  onClick={() => void confirm.request(node.id)}>
                  {confirm.isArmed(node.id) ? "确认删除" : "删除"}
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

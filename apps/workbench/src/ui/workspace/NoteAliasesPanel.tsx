/**
 * 笔记别名编辑（P2-3.1 入口）。
 *
 * 别名与标题同权参与检索：加完立刻能搜到（Go 侧在同一事务里重建 FTS 行）。
 * 只在桌面壳渲染——浏览器体验没有别名存储。
 */
import { useCallback, useEffect, useState } from "react";
import {addNoteAlias, noteAliases, removeNoteAlias} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { parseTagInput } from "../../domain/tagTree";
import { userError } from "./userError";

interface Props {
  noteId: string;
}

export function NoteAliasesPanel({ noteId }: Props) {
  const [aliases, setAliases] = useState<string[]>([]);
  const [draft, setDraft] = useState("");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const desktop = inShell();

  const load = useCallback(async () => {
    if (!desktop) return;
    try { setAliases(await noteAliases(noteId)); }
    catch (err) { setError("读取别名失败：" + userError(err)); }
  }, [desktop, noteId]);

  useEffect(() => { void load(); }, [load]);

  if (!desktop) return null;

  const add = async () => {
    setError("");
    setMessage("");
    // 复用标签的输入拆分：别名也允许一次填多个（逗号分隔）。
    const items = parseTagInput(draft);
    if (items.length === 0) { setError("别名不能为空。"); return; }
    try {
      for (const alias of items) await addNoteAlias(noteId, alias);
      setDraft("");
      setMessage("已添加 " + items.length + " 个别名，现在按别名也能搜到这篇笔记。");
      await load();
    } catch (err) { setError("添加别名失败：" + userError(err)); }
  };

  const remove = async (alias: string) => {
    setError("");
    setMessage("");
    try {
      await removeNoteAlias(noteId, alias);
      setMessage("已删除别名「" + alias + "」，按它已经搜不到了。");
      await load();
    } catch (err) { setError("删除别名失败：" + userError(err)); }
  };

  return (
    <section data-group="note-aliases" style={{ marginTop: 12 }}>
      <h3>别名</h3>
      <p className="ws-hint" style={{ margin: 0 }}>
        同一篇内容可以有多个常用叫法（如「周会」「2026-11 复盘」）。
        <strong>别名与标题同权参与检索</strong>，但标题仍唯一；别名允许与他人重名，
        重名时搜索会返回多条而不是只取第一条。
      </p>
      <div style={{ display: "flex", gap: 8, marginTop: 6 }}>
        <input
          aria-label="新别名"
          placeholder="周会（多个用逗号分隔）"
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
        />
        <button type="button" className="ws-bordered" data-action="alias-add" onClick={() => void add()}>添加别名</button>
      </div>
      {aliases.length === 0 ? (
        <p className="ws-hint">还没有别名。</p>
      ) : (
        <ul className="ws-hint" aria-label="别名清单" style={{ margin: 0, paddingInlineStart: 18 }}>
          {aliases.map((alias) => (
            <li key={alias}>
              {alias}
              {" "}
              <button type="button" className="ws-md-note-link" onClick={() => void remove(alias)}>删除</button>
            </li>
          ))}
        </ul>
      )}
      {error ? <p className="ws-hint" role="status">{error}</p> : null}
      {message ? <p className="ws-hint" role="status">{message}</p> : null}
    </section>
  );
}

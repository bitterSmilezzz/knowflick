import { useState } from "react";
import { syncListDisplacedRevisions } from "../../shell/store";
import { userError } from "./userError";

const pageSize = 20;
type Revision = Awaited<ReturnType<typeof syncListDisplacedRevisions>>[number];

export function DisplacedRevisionsPanel({ dir }: { dir: string }) {
  const [items, setItems] = useState<Revision[] | null>(null);
  const [hasMore, setHasMore] = useState(false);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");

  async function load(before = 0) {
    setBusy(true);
    setMessage("");
    try {
      const page = await syncListDisplacedRevisions(dir, before, pageSize + 1);
      const visible = page.slice(0, pageSize);
      setItems(before ? [...(items ?? []), ...visible] : visible);
      setHasMore(page.length > pageSize);
    } catch (err) {
      setMessage(userError(err));
    } finally {
      setBusy(false);
    }
  }

  async function copy(body: string) {
    try {
      await navigator.clipboard.writeText(body);
      setMessage("已复制正文");
    } catch {
      setMessage("复制失败，请选中正文后手动复制");
    }
  }

  return (
    <section aria-label="被覆盖的本地笔记版本" style={{ display: "grid", gap: 8 }}>
      <div>
        <button type="button" className="ws-bordered" disabled={busy} onClick={() => void load()}>
          {items === null ? "查看被覆盖的本地版本" : "刷新被覆盖的本地版本"}
        </button>
      </div>
      {busy ? <p className="ws-hint" role="status">正在读取本地版本…</p> : null}
      {message ? <p className="ws-hint" role="status">{message}</p> : null}
      {items?.length === 0 ? <p className="ws-hint">暂无被覆盖的本地版本</p> : null}
      {items?.length ? <p className="ws-hint">这些版本保存在当前资料库中。需要带走时可展开并复制正文。</p> : null}
      {items?.map((item) => (
        <details key={item.id} data-displaced-id={item.id}>
          <summary>{item.title || "无标题笔记"} · 修订 {item.revision}</summary>
          <p className="ws-hint">{item.noteId}</p>
          <pre style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere", maxHeight: "16rem", overflow: "auto" }}>{item.bodyMd}</pre>
          <button type="button" className="ws-bordered" onClick={() => void copy(item.bodyMd)}>复制正文</button>
        </details>
      ))}
      {hasMore && items?.length ? (
        <div><button type="button" className="ws-bordered" disabled={busy} onClick={() => void load(items[items.length - 1].id)}>查看更多版本</button></div>
      ) : null}
    </section>
  );
}

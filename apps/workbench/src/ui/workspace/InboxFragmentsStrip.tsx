import { useCallback, useEffect, useState } from "react";
import type { FragmentRecord } from "../../domain/fragment";
import { fragmentKindLabel } from "../../domain/fragment";
import { formatTimestamp } from "../../domain/scenes";
import { loadFragmentsAction } from "./repository";
import { Icon } from "./Icon";
import { inShell } from "../../shell/platform";

export function InboxFragmentsPanel(props: {
  fragments: FragmentRecord[];
  loading: boolean;
  error: string;
  onOpenFragments: () => void;
}) {
  if (!props.loading && !props.error && props.fragments.length === 0) return null;
  return (
    <section className="ws-fragments-strip" aria-label="收件箱碎片">
      <div className="ws-fragments-strip-row">
        <div className="ws-fragments-strip-main">
          <Icon name="card" size={13} />
          <span className="ws-fragments-strip-title">碎片收件箱</span>
          <span className="ws-fragments-strip-count">{props.fragments.length} 条待处理</span>
        </div>
        <button type="button" className="ws-fragments-strip-link" onClick={props.onOpenFragments}>
          打开碎片收件箱
        </button>
      </div>
      {props.error ? <div role="alert" className="ws-fragments-strip-error">{props.error}</div> : null}
      {props.loading ? (
        <p className="ws-fragments-strip-hint">正在读取碎片…</p>
      ) : props.fragments.length === 0 ? (
        <p className="ws-fragments-strip-hint">还没有碎片：点「存碎片」或收藏信息流条目即可。</p>
      ) : (
        <ul className="ws-fragments-strip-list" aria-label="收件箱碎片列表">
          {props.fragments.slice(0, 3).map((item) => (
            <li key={item.noteId}>
              【{fragmentKindLabel(item.kind)}】{item.site || item.sourceUrl || "本地碎片"} · {item.intent || "未填写意图"} · {formatTimestamp(item.capturedAt)}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export function InboxFragmentsStrip({ dir, onOpenFragments }: { dir?: string; onOpenFragments: () => void }) {
  const [fragments, setFragments] = useState<FragmentRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const refresh = useCallback(async () => {
    setLoading(true);
    // 碎片持久化在桌面 SQLite 中；纯浏览器预览没有 Wails runtime，直接展示空态，
    // 避免向用户暴露一条 Failed to fetch /wails/runtime.js 的英文报错。
    if (!inShell()) {
      setFragments([]);
      setError("");
      setLoading(false);
      return;
    }
    try {
      const list = await loadFragmentsAction({ status: "inbox" }, dir);
      setFragments(list);
      setError("");
    } catch (err) {
      setError(`读取收件箱碎片失败：${err instanceof Error ? err.message : String(err)}`);
    } finally {
      setLoading(false);
    }
  }, [dir]);
  useEffect(() => { void refresh(); }, [refresh]);
  return <InboxFragmentsPanel fragments={fragments} loading={loading} error={error} onOpenFragments={onOpenFragments} />;
}

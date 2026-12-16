import { useCallback, useEffect, useState } from "react";
import type { FeedItem, FeedItemCounts, FeedItemState, FeedSource } from "../../domain/feeds";
import { feedSourceKindLabel, feedStatusLabel, formatTimestamp } from "../../domain/scenes";
import { VirtualizedList } from "./VirtualizedList";
import {
  addFeedSourceFromForm,
  changeFeedItemState,
  loadFeedsData,
  pollFeedSource,
  promoteFeedItemWithNotice,
  runFeedDigest,
  saveFeedCredentialFromForm,
  toggleFeedSourceAction,
} from "./repository";

export {
  addFeedSourceFromForm, changeFeedItemState, pollFeedSource, promoteFeedItemWithNotice,
  runFeedDigest, saveFeedCredentialFromForm, toggleFeedSourceAction,
} from "./repository";

const EMPTY_COUNTS: FeedItemCounts = { unread: 0, read: 0, saved: 0, archived: 0 };

export interface FeedsPanelProps {
  sources: FeedSource[];
  items: FeedItem[];
  counts: FeedItemCounts;
  url: string;
  title: string;
  credentialRef: string;
  credentialValue: string;
  busy: boolean;
  error: string;
  notice: string;
  onUrlChange: (value: string) => void;
  onTitleChange: (value: string) => void;
  onCredentialRefChange: (value: string) => void;
  onCredentialValueChange: (value: string) => void;
  onAddSource: () => void;
  onSaveCredential: () => void;
  onPoll: (id: string) => void;
  onDigest: (period: "daily" | "weekly") => void;
  onMarkState: (id: string, state: FeedItemState) => void;
  onPromote: (id: string) => void;
  onToggleSource: (source: FeedSource) => void;
}

export function FeedsPanel(props: FeedsPanelProps) {
  const { sources, items, counts, busy, error, notice } = props;
  return (
    <section className="ws-panel" aria-label="信息流">
      <h2>信息流</h2>
      <p>未读 {counts.unread} · 已读 {counts.read} · 已收藏 {counts.saved} · 已归档 {counts.archived}</p>
      {notice ? <div role="status">{notice}</div> : null}
      {error ? <div role="alert">{error}</div> : null}
      <div className="ws-row">
        <input aria-label="订阅地址" placeholder="RSS / Atom 地址或 X 账号" value={props.url} onChange={(e) => props.onUrlChange(e.target.value)} />
        <input aria-label="订阅标题" placeholder="标题（可选）" value={props.title} onChange={(e) => props.onTitleChange(e.target.value)} />
        <button onClick={props.onAddSource} disabled={busy}>添加订阅源</button>
      </div>
      <div className="ws-row">
        <input aria-label="凭据引用名" placeholder="凭据引用名（如 x-openai.credential）" value={props.credentialRef} onChange={(e) => props.onCredentialRefChange(e.target.value)} />
        <input aria-label="凭据值" type="password" placeholder="X Bearer Token" value={props.credentialValue} onChange={(e) => props.onCredentialValueChange(e.target.value)} />
        <button onClick={props.onSaveCredential} disabled={busy}>保存凭据</button>
        <button onClick={() => props.onDigest("daily")} disabled={busy}>生成日报</button>
        <button onClick={() => props.onDigest("weekly")} disabled={busy}>生成周报</button>
      </div>
      {sources.length === 0 ? <p>还没有订阅源：先添加一个 RSS / Atom 地址或 X 账号。</p> : (
        <ul aria-label="订阅源列表">
          {sources.map((source) => (
            <li key={source.id}>
              <strong>{source.title || source.targetUrl}</strong>
              <span> · {feedSourceKindLabel(source.type)} · {feedStatusLabel(source.lastStatus)}{source.enabled ? "" : " · 已停用"}</span>
              {source.lastError ? <span>（{source.lastError}）</span> : null}
              <button onClick={() => props.onPoll(source.id)} disabled={busy || !source.enabled}>立即拉取</button>
              <button onClick={() => props.onToggleSource(source)} disabled={busy}>{source.enabled ? "停用" : "启用"}</button>
            </li>
          ))}
        </ul>
      )}
      {items.length === 0 ? <p>暂无信息流条目。</p> : (
        <VirtualizedList
          items={items}
          rowHeight={56}
          ariaLabel="信息流条目列表"
          itemKey={(item) => item.id}
          renderItem={(item) => (
            <>
              <strong>{item.title}</strong>
              <span> · {item.author || "未知来源"} · {formatTimestamp(item.publishedAt)}</span>
              <button onClick={() => props.onPromote(item.id)} disabled={busy}>提升为碎片</button>
              {item.state === "unread" ? <button onClick={() => props.onMarkState(item.id, "read")} disabled={busy}>标记已读</button> : null}
              {item.state !== "archived" ? <button onClick={() => props.onMarkState(item.id, "archived")} disabled={busy}>归档</button> : null}
            </>
          )}
        />
      )}
    </section>
  );
}

export function FeedsView({ dir, onNotice, onError }: { dir?: string; onNotice?: (message: string) => void; onError?: (message: string) => void }) {
  const [sources, setSources] = useState<FeedSource[]>([]);
  const [items, setItems] = useState<FeedItem[]>([]);
  const [counts, setCounts] = useState<FeedItemCounts>(EMPTY_COUNTS);
  const [url, setUrl] = useState("");
  const [title, setTitle] = useState("");
  const [credentialRef, setCredentialRef] = useState("");
  const [credentialValue, setCredentialValue] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const reportNotice = (message: string) => { setNotice(message); onNotice?.(message); };
  const reportError = useCallback((err: unknown) => {
    const message = err instanceof Error ? err.message : String(err);
    setError(message);
    onError?.(message);
  }, [onError]);
  const refresh = useCallback(async () => {
    try {
      const loaded = await loadFeedsData(dir);
      setSources(loaded.sources);
      setItems(loaded.items);
      setCounts(loaded.counts);
      setError("");
    } catch (err) { reportError(err); }
  }, [dir, reportError]);
  useEffect(() => { void refresh(); }, [refresh]);
  const run = async (action: () => Promise<string>) => {
    setBusy(true);
    try { reportNotice(await action()); await refresh(); } catch (err) { reportError(err); } finally { setBusy(false); }
  };
  const addSource = () => void run(async () => {
    const message = await addFeedSourceFromForm({ url, title }, dir);
    setUrl(""); setTitle("");
    return message;
  });
  const saveCredential = () => void run(async () => {
    const message = await saveFeedCredentialFromForm(credentialRef, credentialValue, dir);
    setCredentialValue("");
    return message;
  });
  const poll = (id: string) => void run(() => pollFeedSource(id, dir));
  const digest = (period: "daily" | "weekly") => void run(() => runFeedDigest(period, dir));
  const markState = (id: string, state: FeedItemState) => void run(() => changeFeedItemState(id, state, dir));
  const promote = (id: string) => void run(() => promoteFeedItemWithNotice(id, dir));
  const toggleSource = (source: FeedSource) => void run(() => toggleFeedSourceAction(source, dir));
  return (
    <FeedsPanel
      sources={sources} items={items} counts={counts} url={url} title={title}
      credentialRef={credentialRef} credentialValue={credentialValue} busy={busy} error={error} notice={notice}
      onUrlChange={setUrl} onTitleChange={setTitle} onCredentialRefChange={setCredentialRef} onCredentialValueChange={setCredentialValue}
      onAddSource={addSource} onSaveCredential={saveCredential} onPoll={poll} onDigest={digest} onMarkState={markState} onPromote={promote} onToggleSource={toggleSource}
    />
  );
}

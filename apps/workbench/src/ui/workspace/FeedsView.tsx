import { useCallback, useEffect, useState } from "react";
import { inShell } from "../../shell/platform";
import { describeFeedFilters, parseFeedFiltersJson } from "../../domain/feeds";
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
  saveFeedFiltersFromForm,
  toggleFeedSourceAction,
} from "./repository";

export {
  addFeedSourceFromForm, changeFeedItemState, pollFeedSource, promoteFeedItemWithNotice,
  runFeedDigest, saveFeedCredentialFromForm, saveFeedFiltersFromForm, toggleFeedSourceAction,
} from "./repository";

const EMPTY_COUNTS: FeedItemCounts = { unread: 0, read: 0, saved: 0, archived: 0 };

export interface FeedsPanelProps {
  sources: FeedSource[];
  items: FeedItem[];
  counts: FeedItemCounts;
  url: string;
  title: string;
  filterInclude: string;
  filterExclude: string;
  credentialRef: string;
  credentialValue: string;
  editingSourceId: string;
  editInclude: string;
  editExclude: string;
  busy: boolean;
  error: string;
  notice: string;
  onUrlChange: (value: string) => void;
  onTitleChange: (value: string) => void;
  onFilterIncludeChange: (value: string) => void;
  onFilterExcludeChange: (value: string) => void;
  onCredentialRefChange: (value: string) => void;
  onCredentialValueChange: (value: string) => void;
  onStartEditFilters: (source: FeedSource) => void;
  onEditIncludeChange: (value: string) => void;
  onEditExcludeChange: (value: string) => void;
  onCancelEditFilters: () => void;
  onSaveFilters: (source: FeedSource) => void;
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
    <div className="ws-flow" aria-label="信息流">
      <div className="ws-flow-head">
        <h2>信息流</h2>
        <p className="ws-hint">未读 {counts.unread} · 已读 {counts.read} · 已收藏 {counts.saved} · 已归档 {counts.archived}</p>
      </div>
      {!inShell() ? <div className="ws-desktop-banner">桌面客户端专属功能：浏览器体验模式不抓取订阅源，请打开桌面客户端管理信息流。</div> : null}
      {notice ? <div role="status" className="ws-flow-status">{notice}</div> : null}
      {error ? <div role="alert" className="ws-flow-alert">{error}</div> : null}

      <section className="ws-panel ws-step" aria-label="第一步：订阅源">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">1</span>
          <div>
            <h3>添加与管理订阅</h3>
            <p className="ws-hint">订阅 RSS / Atom 地址或 X 账号；低频筛选规则可展开配置。</p>
          </div>
        </div>
        <div className="ws-fields-2">
          <label className="ws-field-label">
            <span>订阅地址</span>
            <input aria-label="订阅地址" placeholder="RSS / Atom 地址或 X 账号" value={props.url} onChange={(e) => props.onUrlChange(e.target.value)} />
          </label>
          <label className="ws-field-label">
            <span>订阅标题（可选）</span>
            <input aria-label="订阅标题" placeholder="标题（可选）" value={props.title} onChange={(e) => props.onTitleChange(e.target.value)} />
          </label>
        </div>
        <details className="ws-adv">
          <summary>高级：关键词筛选规则</summary>
          <div className="ws-fields-2">
            <label className="ws-field-label">
              <span>包含关键词</span>
              <input aria-label="包含关键词" placeholder="逗号分隔" value={props.filterInclude} onChange={(e) => props.onFilterIncludeChange(e.target.value)} />
            </label>
            <label className="ws-field-label">
              <span>排除关键词</span>
              <input aria-label="排除关键词" placeholder="逗号分隔" value={props.filterExclude} onChange={(e) => props.onFilterExcludeChange(e.target.value)} />
            </label>
          </div>
        </details>
        <div className="ws-step-actions">
          <button type="button" className="ws-primary" onClick={props.onAddSource} disabled={busy}>添加订阅源</button>
        </div>
        {sources.length === 0 ? <p className="ws-hint">还没有订阅源：先添加一个 RSS / Atom 地址或 X 账号。</p> : (
          <ul className="ws-flow-list" aria-label="订阅源列表">
            {sources.map((source) => (
              <li key={source.id}>
                <strong>{source.title || source.targetUrl}</strong>
                <span> · {feedSourceKindLabel(source.type)} · {feedStatusLabel(source.lastStatus)}{source.enabled ? "" : " · 已停用"}</span>
                {source.lastError ? <span>（{source.lastError}）</span> : null}
                <span> · 筛选：{describeFeedFilters(source.filtersJson)}</span>
                <div className="ws-step-actions">
                  <button type="button" className="ws-bordered" onClick={() => props.onPoll(source.id)} disabled={busy || !source.enabled}>立即拉取</button>
                  <button type="button" className="ws-bordered" onClick={() => props.onToggleSource(source)} disabled={busy}>{source.enabled ? "停用" : "启用"}</button>
                  <button type="button" className="ws-bordered" onClick={() => props.onStartEditFilters(source)} disabled={busy}>编辑规则</button>
                </div>
                {props.editingSourceId === source.id ? (
                  <div className="ws-fields-2" aria-label={`筛选规则：${source.title || source.targetUrl}`}>
                    <label className="ws-field-label">
                      <span>编辑包含关键词</span>
                      <input aria-label="编辑包含关键词" placeholder="包含关键词（逗号分隔）" value={props.editInclude} onChange={(e) => props.onEditIncludeChange(e.target.value)} />
                    </label>
                    <label className="ws-field-label">
                      <span>编辑排除关键词</span>
                      <input aria-label="编辑排除关键词" placeholder="排除关键词（逗号分隔）" value={props.editExclude} onChange={(e) => props.onEditExcludeChange(e.target.value)} />
                    </label>
                    <div className="ws-step-actions">
                      <button type="button" className="ws-primary" onClick={() => props.onSaveFilters(source)} disabled={busy}>保存规则</button>
                      <button type="button" className="ws-bordered" onClick={props.onCancelEditFilters} disabled={busy}>取消</button>
                    </div>
                  </div>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="ws-panel ws-step" aria-label="第二步：阅读与提升">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">2</span>
          <div>
            <h3>阅读与提升为碎片</h3>
            <p className="ws-hint">条目默认轻量保留，有价值的条目可一键提升为笔记碎片。</p>
          </div>
        </div>
        {items.length === 0 ? <p className="ws-hint">暂无信息流条目。</p> : (
          <VirtualizedList
            items={items}
            rowHeight={56}
            ariaLabel="信息流条目列表"
            itemKey={(item) => item.id}
            renderItem={(item) => (
              <>
                <strong>{item.title}</strong>
                <span> · {item.author || "未知来源"} · {formatTimestamp(item.publishedAt)}</span>
                <button type="button" className="ws-bordered" onClick={() => props.onPromote(item.id)} disabled={busy}>提升为碎片</button>
                {item.state === "unread" ? <button type="button" className="ws-bordered" onClick={() => props.onMarkState(item.id, "read")} disabled={busy}>标记已读</button> : null}
                {item.state !== "archived" ? <button type="button" className="ws-bordered" onClick={() => props.onMarkState(item.id, "archived")} disabled={busy}>归档</button> : null}
              </>
            )}
          />
        )}
      </section>

      <section className="ws-panel ws-step" aria-label="第三步：摘要与凭据">
        <div className="ws-step-head">
          <span className="ws-step-no" aria-hidden="true">3</span>
          <div>
            <h3>生成摘要与凭据设置</h3>
            <p className="ws-hint">按日或按周汇总信息流；X 官方 API 令牌仅存入本机凭据库。</p>
          </div>
        </div>
        <div className="ws-step-actions">
          <button type="button" className="ws-primary" onClick={() => props.onDigest("daily")} disabled={busy}>生成日报</button>
          <button type="button" className="ws-bordered" onClick={() => props.onDigest("weekly")} disabled={busy}>生成周报</button>
        </div>
        <details className="ws-adv">
          <summary>高级：X 官方 API 凭据</summary>
          <div className="ws-fields-2">
            <label className="ws-field-label">
              <span>凭据引用名</span>
              <input aria-label="凭据引用名" placeholder="如 x-openai.credential" value={props.credentialRef} onChange={(e) => props.onCredentialRefChange(e.target.value)} />
            </label>
            <label className="ws-field-label">
              <span>凭据值</span>
              <input aria-label="凭据值" type="password" placeholder="X Bearer Token" value={props.credentialValue} onChange={(e) => props.onCredentialValueChange(e.target.value)} />
            </label>
          </div>
          <div className="ws-step-actions">
            <button type="button" className="ws-bordered" onClick={props.onSaveCredential} disabled={busy}>保存凭据</button>
          </div>
        </details>
      </section>
    </div>
  );
}

export function FeedsView({ dir, onNotice, onError }: { dir?: string; onNotice?: (message: string) => void; onError?: (message: string) => void }) {
  const [sources, setSources] = useState<FeedSource[]>([]);
  const [items, setItems] = useState<FeedItem[]>([]);
  const [counts, setCounts] = useState<FeedItemCounts>(EMPTY_COUNTS);
  const [url, setUrl] = useState("");
  const [title, setTitle] = useState("");
  const [filterInclude, setFilterInclude] = useState("");
  const [filterExclude, setFilterExclude] = useState("");
  const [credentialRef, setCredentialRef] = useState("");
  const [credentialValue, setCredentialValue] = useState("");
  const [editingSourceId, setEditingSourceId] = useState("");
  const [editInclude, setEditInclude] = useState("");
  const [editExclude, setEditExclude] = useState("");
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
    if (!inShell()) return;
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
    const message = await addFeedSourceFromForm({ url, title, include: filterInclude, exclude: filterExclude }, dir);
    setUrl(""); setTitle(""); setFilterInclude(""); setFilterExclude("");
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
  const startEditFilters = (source: FeedSource) => {
    const current = parseFeedFiltersJson(source.filtersJson);
    setEditingSourceId(source.id);
    setEditInclude(current.include);
    setEditExclude(current.exclude);
  };
  const cancelEditFilters = () => {
    setEditingSourceId("");
    setEditInclude("");
    setEditExclude("");
  };
  const saveFilters = (source: FeedSource) => void run(async () => {
    const message = await saveFeedFiltersFromForm(source, editInclude, editExclude, dir);
    cancelEditFilters();
    return message;
  });
  return (
    <FeedsPanel
      sources={sources} items={items} counts={counts} url={url} title={title}
      filterInclude={filterInclude} filterExclude={filterExclude}
      credentialRef={credentialRef} credentialValue={credentialValue}
      editingSourceId={editingSourceId} editInclude={editInclude} editExclude={editExclude}
      busy={busy} error={error} notice={notice}
      onUrlChange={setUrl} onTitleChange={setTitle} onFilterIncludeChange={setFilterInclude} onFilterExcludeChange={setFilterExclude}
      onCredentialRefChange={setCredentialRef} onCredentialValueChange={setCredentialValue}
      onStartEditFilters={startEditFilters} onEditIncludeChange={setEditInclude} onEditExcludeChange={setEditExclude}
      onCancelEditFilters={cancelEditFilters} onSaveFilters={saveFilters}
      onAddSource={addSource} onSaveCredential={saveCredential} onPoll={poll} onDigest={digest} onMarkState={markState} onPromote={promote} onToggleSource={toggleSource}
    />
  );
}

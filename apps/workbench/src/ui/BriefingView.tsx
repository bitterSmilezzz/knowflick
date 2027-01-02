import { useEffect, useState } from "react";
import type { KnowledgeCard } from "../domain/card";
import { generateCognitiveBriefing, type CognitiveBriefing } from "../domain/briefing";
import { inShell } from "../shell/platform";
import { Icon } from "./workspace/Icon";
import { ActionMenu } from "./workspace/ActionMenu";

export interface BriefingArtifact {
  id: string;
  artifactType: string;
  title: string;
  contentMarkdown: string;
  sourceCardIds: string[];
  dateScopeStart: number;
  dateScopeEnd: number;
  createdAt: number;
  updatedAt: number;
}

export interface BriefingViewProps {
  cards: KnowledgeCard[];
  onOpenCard: (cardId: string) => void;
  /** 注入产物读写回调（保持本组件零 shell/store 依赖）。 */
  loadArtifacts: () => Promise<BriefingArtifact[]>;
  saveArtifact: (artifact: BriefingArtifact) => Promise<void>;
}

export function BriefingView({ cards, onOpenCard, loadArtifacts, saveArtifact }: BriefingViewProps) {
  const [briefing, setBriefing] = useState<CognitiveBriefing>(() =>
    generateCognitiveBriefing(cards)
  );
  const [copied, setCopied] = useState(false);
  const [artifacts, setArtifacts] = useState<BriefingArtifact[]>([]);
  const [savingArtifact, setSavingArtifact] = useState(false);
  const [saveNotice, setSaveNotice] = useState("");

  useEffect(() => {
    let active = true;
    const runLoad = async () => {
      try {
        if (inShell()) {
          const list = await loadArtifacts();
          if (active) setArtifacts(list);
        } else {
          const raw = localStorage.getItem("knowflick.workspace.artifacts");
          if (raw && active) setArtifacts(JSON.parse(raw));
        }
      } catch (err) {
        console.error("读取产物库失败", err);
      }
    };
    void runLoad();
    return () => {
      active = false;
    };
  }, [loadArtifacts]);

  // 重新分析是纯本地重算（不依赖模型），但卡片没变时结果一样——
  // 没有反馈的话，按钮看起来就是「点了没反应」。
  const [regenerated, setRegenerated] = useState(false);
  const handleRegenerate = () => {
    setBriefing(generateCognitiveBriefing(cards));
    setRegenerated(true);
    window.setTimeout(() => setRegenerated(false), 2400);
  };

  const handleCopyMarkdown = async () => {
    try {
      await navigator.clipboard.writeText(briefing.markdown);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch (err) {
      console.error("复制失败", err);
    }
  };

  const handleSaveArtifact = async () => {
    if (savingArtifact) return;
    setSavingArtifact(true);
    try {
      const now = Date.now();
      const artifact: BriefingArtifact = {
        id: crypto.randomUUID(),
        artifactType: "briefing",
        title: `认知简报 · ${briefing.weekLabel}`,
        contentMarkdown: briefing.markdown,
        sourceCardIds: cards.slice(0, 10).map((c) => c.id),
        dateScopeStart: now - 7 * 86400 * 1000,
        dateScopeEnd: now,
        createdAt: now,
        updatedAt: now,
      };

      if (inShell()) {
        await saveArtifact(artifact);
      } else {
        const next = [artifact, ...artifacts.filter((a) => a.id !== artifact.id)];
        localStorage.setItem("knowflick.workspace.artifacts", JSON.stringify(next));
      }
      setArtifacts((prev) => [artifact, ...prev.filter((a) => a.id !== artifact.id)]);
      setSaveNotice("已存入认知产物库");
      setTimeout(() => setSaveNotice(""), 3000);
    } catch (err) {
      console.error("保存产物失败", err);
    } finally {
      setSavingArtifact(false);
    }
  };

  const categories = new Set(cards.map((c) => c.category).filter(Boolean));

  return (
    <div className="ws-reader-scroll">
      <div className="ws-reader-inner" style={{ maxWidth: 760 }}>
        <header className="ws-briefing-head">
          <div>
            <span className="ws-briefing-tag">每周认知复盘</span>
            <h1>认知洞察简报 · {briefing.weekLabel}</h1>
            <p className="ws-hint">
              基于三层知识模型自动生成：聚类近期新增、洞察长期趋势、挑选高价值待温故卡片。
            </p>
          </div>
          <div className="ws-editor-actions">
            {/* 第一层只留主操作「复制 Markdown」；重新分析 / 存入产物库收进「更多」。 */}
            <span className="ws-action-status" role="status">
              {regenerated ? "已按当前卡片重算" : saveNotice || (savingArtifact ? "正在存入产物库…" : "")}
            </span>
            <ActionMenu
              label="简报操作"
              menuLabel="简报操作菜单"
              items={[
                { key: "regenerate", label: "重新分析", icon: "brief", onSelect: handleRegenerate },
                {
                  key: "save-artifact",
                  label: savingArtifact ? "正在存入产物库…" : "存入产物库",
                  icon: "archive",
                  onSelect: () => void handleSaveArtifact(),
                },
              ]}
            />
            <button type="button" className="ws-primary" onClick={() => void handleCopyMarkdown()}>
              <Icon name={copied ? "check" : "copy"} size={14} /> {copied ? "已复制" : "复制 Markdown"}
            </button>
          </div>
        </header>

        {/* KPI Metrics */}
        <div className="ws-briefing-kpi-row">
          <div className="ws-briefing-kpi-card">
            <div className="kpi-head">
              <span className="kpi-label-wrap">
                <Icon name="card" size={14} />
                <span className="kpi-label">已沉淀知识卡</span>
              </span>
            </div>
            <strong className="kpi-value">{cards.length.toLocaleString()}</strong>
            <span className="kpi-sub">当前知识库总卡片</span>
          </div>
          <div className="ws-briefing-kpi-card">
            <div className="kpi-head">
              <span className="kpi-label-wrap">
                <Icon name="plus" size={14} />
                <span className="kpi-label">近期新增卡片</span>
              </span>
              {cards.length > 0 ? (
                <span className="kpi-share" title="占总卡片比例">
                  {Math.min(100, Math.round((briefing.newCapturedCount / cards.length) * 100))}%
                </span>
              ) : null}
            </div>
            <strong className="kpi-value">{briefing.newCapturedCount.toLocaleString()}</strong>
            <span className="kpi-sub">过去 7 天沉淀记录</span>
          </div>
          <div className="ws-briefing-kpi-card">
            <div className="kpi-head">
              <span className="kpi-label-wrap">
                <Icon name="folder" size={14} />
                <span className="kpi-label">覆盖分类数</span>
              </span>
            </div>
            <strong className="kpi-value">{categories.size.toLocaleString()}</strong>
            <span className="kpi-sub">活跃知识领域</span>
          </div>
        </div>

        {/* 3 Sections */}
        <div className="ws-briefing-sections">
          {briefing.sections.map((sec, idx) => (
            <section key={idx} className="ws-briefing-card">
              <div className="ws-briefing-card-header">
                <h2>{sec.title}</h2>
              </div>
              <div className="ws-briefing-card-body">
                {sec.items.length === 0 || (sec.items.length === 1 && !sec.items[0].id && !sec.items[0].subtitle && sec.items[0].title === "近期无新收录卡片") ? (
                  <p className="ws-hint" style={{ margin: "10px 0" }}>
                    {sec.items.length === 1 ? sec.items[0].title : "暂无数据，积累更多卡片或完成复习后将自动生成。"}
                  </p>
                ) : sec.items.map((it, itemIdx) => (
                  <div key={itemIdx} className="ws-briefing-item">
                    <div className="ws-briefing-item-info">
                      <strong>{it.title}</strong>
                      {it.subtitle ? <p>{it.subtitle}</p> : null}
                    </div>
                    {it.id ? (
                      <button
                        type="button"
                        className="ws-bordered"
                        style={{ height: 26, fontSize: 12, padding: "0 8px" }}
                        onClick={() => onOpenCard(it.id!)}
                      >
                        查看卡片
                      </button>
                    ) : null}
                  </div>
                ))}
              </div>
            </section>
          ))}
        </div>
      </div>
    </div>
  );
}

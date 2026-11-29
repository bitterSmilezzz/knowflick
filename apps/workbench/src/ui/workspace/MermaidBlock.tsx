import { useEffect, useState } from "react";

export const MAX_MERMAID_NODES = 20;

let renderSeq = 0;

let engine: Promise<typeof import("mermaid")["default"]> | undefined;
function diagramEngine() {
  engine ??= import("mermaid").then(({ default: mermaid }) => {
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: "strict",
      theme: "default",
      fontFamily: "inherit",
      htmlLabels: false,
      suppressErrorRendering: true,
    });
    return mermaid;
  });
  return engine;
}

// 图形源码可来自剪藏。文档内嵌的配置、图片节点与外部样式不能进入布局引擎。
function hasExternalContent(code: string): boolean {
  return /^\s*---\s*(?:\r?\n|$)/.test(code)
    || /%%\s*\{/.test(code)
    || /<\s*(?:script|img|image|iframe|object|embed|link|style)\b/i.test(code)
    || /@\s*\{[^}]*\b(?:img|image)\s*:/is.test(code)
    || /(?:url\s*\(|@import\b|(?:https?|file):\/\/|(?:^|[\s"'])(?:\/\/))/i.test(code);
}

function mermaidErrorReason(error: unknown): string {
  const raw = error instanceof Error ? error.message : String(error);
  if (/Parse error|Expecting|syntax/i.test(raw)) return "流程图语法有误";
  if (/Unsupported diagram/i.test(raw)) return "不支持这种流程图类型";
  return "流程图渲染失败";
}

/**
 * Mermaid 流程图（P1-6）：动态 import，首屏不加载；securityLevel=strict 禁点击回调与 JS。
 *
 * 渲染失败只显示**源码 + 中文原因**，不阻塞保存；服务端渲染/单测里 effect 不跑，
 * 因此先显示源码，真实浏览器里 effect 完成后再替换成 SVG。
 */
export function MermaidBlock({ code, enabled }: { code: string; enabled: boolean }): React.ReactElement {
  const [result, setResult] = useState<{ code: string; svg?: string; error?: string }>();
  const blocked = hasExternalContent(code);
  useEffect(() => {
    if (!enabled || blocked) return;
    let alive = true;
    void diagramEngine()
      .then(async (mermaid) => {
        if (!alive) return;
        const id = `kf-mermaid-${++renderSeq}`;
        const { svg } = await mermaid.render(id, code);
        if (alive) setResult({ code, svg });
      })
      .catch((error) => { if (alive) setResult({ code, error: mermaidErrorReason(error) }); });
    return () => { alive = false; };
  }, [code, enabled, blocked]);

  const current = result?.code === code ? result : undefined;
  const error = blocked ? "流程图包含外部资源或内嵌配置，已保留源码" : current?.error;
  if (!enabled) {
    return (
      <div className="ws-mermaid-block">
        <pre>{code}</pre>
        <p className="ws-mermaid-note">本篇流程图超过 {MAX_MERMAID_NODES} 个，已显示源码以保证首屏速度</p>
      </div>
    );
  }
  if (error) {
    return (
      <div className="ws-mermaid-block">
        <pre>{code}</pre>
        <p className="ws-mermaid-error" role="status">{error}</p>
      </div>
    );
  }
  if (current?.svg) return <div className="ws-mermaid-block" aria-label="流程图" dangerouslySetInnerHTML={{ __html: current.svg }} />;
  return <div className="ws-mermaid-block"><pre>{code}</pre></div>;
}

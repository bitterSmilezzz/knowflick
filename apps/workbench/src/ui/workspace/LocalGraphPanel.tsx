/**
 * 局部图谱面板（P2-6.1 ~ P2-6.3 入口）。
 *
 * B09 的硬约束：**局部加载，不能用全库图渲染阻塞主编辑器**。所以这里
 * 只为「当前这一篇」查一跳邻居，绝不请求整库；节点超上限时如实说还剩多少。
 *
 * 只在桌面壳渲染：浏览器体验没有图谱查询。
 */
import { useEffect, useState } from "react";
import {graphNeighbors, type GraphNode, type GraphNeighbors} from "../../shell/store";
import { inShell } from "../../shell/platform";
import { userError } from "./userError";

interface Props {
  noteId: string;
}

const KIND_LABEL: Record<GraphNode["kind"], string> = {
  reference: "引用",
  backlink: "被引",
  tag: "同标签",
  relation: "关系",
};

const LIMIT = 50;

/** 摘要文案（导出是为了让测试断言同一份文本）。 */
export function graphSummary(result: Pick<GraphNeighbors, "nodes" | "truncated" | "remaining">): string {
  if (result.nodes.length === 0) return "没有关联内容。";
  const parts = [result.nodes.length + " 个关联"];
  // 超上限必须说出来——悄悄截断会让用户以为「就这些」。
  if (result.truncated) parts.push("还有 " + result.remaining + " 个未显示");
  return parts.join("，") + "。";
}

export function LocalGraphPanel({ noteId }: Props) {
  const [result, setResult] = useState<GraphNeighbors | null>(null);
  const [error, setError] = useState("");
  const desktop = inShell();

  useEffect(() => {
    if (!desktop || !noteId) return;
    let alive = true;
    void graphNeighbors(noteId, LIMIT)
      .then((next) => { if (alive) setResult(next); })
      .catch((err: unknown) => { if (alive) setError("读取关联失败：" + userError(err)); });
    return () => { alive = false; };
  }, [desktop, noteId]);

  if (!desktop || !noteId) return null;

  return (
    <section data-group="local-graph" style={{ marginTop: 12 }}>
      <h3>关联</h3>
      <p className="ws-hint" style={{ margin: 0 }}>
        只显示这一篇的一跳邻居（引用、被引、同标签、关系），<strong>不会为整库画图</strong>——
        大库也不会卡住编辑器。
      </p>
      {error ? <p className="ws-hint" role="status">{error}</p> : null}
      {result ? (
        <>
          <p className="ws-hint" role="status" data-graph-summary>{graphSummary(result)}</p>
          {result.nodes.length > 0 ? (
            <ul className="ws-hint" aria-label="关联内容" style={{ margin: 0, paddingInlineStart: 18 }}>
              {result.nodes.map((node) => (
                <li key={node.kind + ":" + node.id}>
                  {node.title}
                  <span style={{ opacity: 0.7 }}>（{KIND_LABEL[node.kind]}）</span>
                </li>
              ))}
            </ul>
          ) : null}
        </>
      ) : null}
    </section>
  );
}

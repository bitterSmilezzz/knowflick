import { snippetFor } from "../../domain/noteSearchSnippet";
import { stripMarkdownForPreview } from "./HighlightText";

/**
 * 列表行的预览（R1）。搜索时显示**命中的那一段**并高亮命中词；没搜索时显示去掉 Markdown 标记的正文开头。
 */
export function NoteSearchPreview({ body, query }: { body: string; query: string }): React.ReactElement {
  const snippet = query.trim() ? snippetFor(body, query) : null;
  if (!snippet) {
    const clean = stripMarkdownForPreview(body);
    return <>{clean.slice(0, 60) || "空笔记"}</>;
  }
  return (
    <span className="nv-snippet">
      {snippet.before}
      <mark className="nv-snippet-hit">{snippet.match}</mark>
      {snippet.after}
    </span>
  );
}

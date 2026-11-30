/**
 * 标签层级的展示规则（P2-4.1）。
 *
 * 放领域层的理由：'按层级折叠、同名不同父是两个' 是规则，不是渲染细节；
 * 而标签在浏览器体验里没有存储，埋在组件里等于没有回归。
 */

export interface TagNode {
  id: string;
  path: string;
  parentId: string | null;
  depth: number;
  /** 末段名（折叠时显示这一级）。 */
  leaf: string;
}

/**
 * 把扁平路径整理成带深度的列表，按路径排序（父在子前）。
 *
 * **同名不同父是两个标签**——「工作/会议」与「生活/会议」的 leaf 都是「会议」，
 * 但它们 depth 与 path 不同，界面上必须靠路径区分，不能按 leaf 去重。
 */
export function tagTree(rows: readonly { id: string; path: string; parentId: string | null }[]): TagNode[] {
  return [...rows]
    .sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0))
    .map((row) => {
      const segments = row.path.split("/");
      return {
        id: row.id,
        path: row.path,
        parentId: row.parentId,
        depth: segments.length - 1,
        leaf: segments[segments.length - 1],
      };
    });
}

/** 折叠显示：depth 决定缩进层级，leaf 只显示本级名字。 */
export function tagIndent(depth: number, unit = "　"): string {
  // 全角空格缩进：纯文本界面里比横向像素稳，也不受字体宽度影响。
  return unit.repeat(Math.max(0, depth));
}

/**
 * 一段输入拆成标签路径列表。
 *
 * 逗号分隔（中英文都认），每段再 trim；空段丢弃。
 * 允许用户直接输入「工作/项目A」建层级——层级靠斜杠表达，不需要额外控件。
 */
export function parseTagInput(text: string): string[] {
  return text
    .split(/[,，]/)
    .map((item) => item.trim())
    .filter((item) => item.length > 0);
}

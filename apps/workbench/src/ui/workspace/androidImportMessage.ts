/**
 * 安卓导入回执的文案（P3-5.3 之前的回传路径）。
 *
 * 为什么单独抽出来：五类计数混成一句「成功 N 条」会让用户分不清
 * 「已在本地」（安全）与「有分歧没覆盖」（要人工处理）；失败也必须露出来。
 * 抽成纯函数才能在没有桌面壳的环境里钉住这些措辞。
 */
export function androidImportMessage(report: {
  Created: number; Updated: number; Current: number;
  SkippedLocalNewer: number; SkippedDivergent: number;
  Failed: Array<{ ID: string; Error: string }> | null;
}): string {
  const failed = report.Failed ?? [];
  return (
    `安卓导入完成：新增 ${report.Created} 篇、更新 ${report.Updated} 篇、已在本地 ${report.Current} 篇；` +
    `跳过（本地更新）${report.SkippedLocalNewer} 篇、跳过（有分歧）${report.SkippedDivergent} 篇` +
    (failed.length
      ? `；失败 ${failed.length} 篇：` + failed.slice(0, 3).map((f) => `${f.ID}（${f.Error}）`).join("、")
      : "")
  );
}

import { useState } from "react";
import {
  computeStatsRow,
  evaluateTableFormulas,
  STAT_LABELS,
  availableStats,
  type ParsedTable,
  type StatFunction,
} from "../../domain/tableFormula";

/**
 * 表格预览（P1-5）：单元格公式在渲染时求值，正文永远是公式原文。
 *
 * 统计行只是查看口径：开关与各列函数存在界面状态里，不写回笔记——
 * 写回会把「用户选了哪种聚合」和「用户在表里写的数据」混在一起，还会产生修订噪音。
 */
export function FormulaTable({ table, aligns, headerNodes, rowNodes }: {
  table: ParsedTable;
  aligns: ("left" | "center" | "right" | null)[];
  headerNodes: React.ReactNode[];
  rowNodes: React.ReactNode[][];
}): React.ReactElement {
  const [statsOpen, setStatsOpen] = useState(false);
  const [choices, setChoices] = useState<Record<string, StatFunction>>({});
  const result = evaluateTableFormulas(table);
  const stats = statsOpen ? computeStatsRow(table, choices) : null;
  const align = (idx: number) => aligns[idx] ?? undefined;
  return (
    <>
      <table className="ws-md-table">
        <thead>
          <tr>
            {headerNodes.map((node, idx) => (
              <th key={idx} align={align(idx)}>{node}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {table.rows.map((row, ridx) => (
            <tr key={ridx}>
              {table.headers.map((_, cidx) => {
                const key = `${ridx}:${cidx}`;
                const error = result.errors.get(key);
                const computed = result.cells.get(key);
                return (
                  <td key={cidx} align={align(cidx)}>
                    {error ? (
                      <span className="ws-md-formula-error" role="status" title={error}>{`错误：${error}`}</span>
                    ) : computed !== undefined ? (
                      <span className="ws-md-formula-value" title={row[cidx] ?? ""}>{computed}</span>
                    ) : (
                      rowNodes[ridx][cidx]
                    )}
                  </td>
                );
              })}
            </tr>
          ))}
          {stats ? (
            <tr className="ws-md-stat-row">
              {stats.values.map((value, idx) => (
                <td key={idx} align={align(idx)}>{value}</td>
              ))}
            </tr>
          ) : null}
        </tbody>
      </table>
      <div className="ws-md-table-controls" role="group" aria-label="表格统计">
        <button type="button" className="ws-md-note-link" aria-pressed={statsOpen} onClick={() => setStatsOpen(!statsOpen)}>
          {statsOpen ? "收起统计行" : "显示统计行"}
        </button>
        {statsOpen && stats ? table.headers.map((header, idx) => (
          <label key={`${header}-${idx}`} className="ws-md-stat-choice">
            <span>{`${header}：`}</span>
            <select
              aria-label={`${header}的统计方式`}
              value={stats.used[idx]}
              onChange={(e) => setChoices((prev) => ({ ...prev, [header]: e.target.value as StatFunction }))}
            >
              {availableStats(stats.kinds[idx]).map((fn) => (
                <option key={fn} value={fn}>{STAT_LABELS[fn]}</option>
              ))}
            </select>
          </label>
        )) : null}
      </div>
    </>
  );
}

/**
 * 表格公式（P1-5）：渲染时求值，正文只存公式原文。
 *
 * 为什么不用 eval：正文来自用户与剪藏，eval 会把笔记变成任意代码执行入口。
 * 这里用 tokenizer + 递归下降解析，只认数字、四则运算、括号、聚合函数与中文列名。
 * 不落计算结果：改数据后即时反映，导出 Markdown 也保留公式原文。
 */

export interface ParsedTable {
  startLine: number;
  headers: string[];
  /** 数据行（不含表头与分隔行），按正文顺序。 */
  rows: string[][];
}

/** 与 tableOps 的表格判定同口径：以 `|` 开头结尾，第二行是分隔行。 */
export function isTableLine(line: string): boolean {
  const t = line.trim();
  return t.length >= 2 && t.startsWith("|") && t.endsWith("|");
}

function isDividerLine(line: string): boolean {
  const t = line.trim();
  return isTableLine(t) && /^\|[\s:|-]+\|$/.test(t) && t.includes("-");
}

export function splitTableRow(line: string): string[] {
  const t = line.trim();
  return t.replace(/^\|/, "").replace(/\|$/, "").split("|").map((c) => c.trim());
}

/** 从渲染器已定位的表头行开始解析整张表；不是表返回 null。 */
export function parseTableAt(lines: readonly string[], startLine: number): ParsedTable | null {
  if (!isTableLine(lines[startLine] ?? "") || !isDividerLine(lines[startLine + 1] ?? "")) return null;
  const headers = splitTableRow(lines[startLine]);
  const rows: string[][] = [];
  for (let i = startLine + 2; i < lines.length && isTableLine(lines[i]); i++) {
    rows.push(splitTableRow(lines[i]).slice(0, headers.length));
  }
  return { startLine, headers, rows };
}

const AGGREGATES = new Set(["sum", "avg", "count", "min", "max", "earliest", "latest"]);

type Token = { kind: "number" | "ident" | "op" | "lparen" | "rparen" | "comma"; text: string };

function tokenize(input: string): Token[] {
  const out: Token[] = [];
  let i = 0;
  while (i < input.length) {
    const ch = input[i];
    if (/\s/.test(ch)) { i++; continue; }
    if (/[0-9.]/.test(ch)) {
      let raw = "";
      while (i < input.length && /[0-9.]/.test(input[i])) raw += input[i++];
      if (!/^\d+(\.\d+)?$/.test(raw)) throw new Error(`数字格式不对：${raw}`);
      out.push({ kind: "number", text: raw });
      continue;
    }
    // 中文列名与英文标识符都算 ident；中文标点不算列名。
    if (/[\p{L}\p{N}_]/u.test(ch)) {
      let raw = "";
      while (i < input.length && /[\p{L}\p{N}_]/u.test(input[i])) raw += input[i++];
      out.push({ kind: "ident", text: raw });
      continue;
    }
    if (ch === "(") { out.push({ kind: "lparen", text: ch }); i++; continue; }
    if (ch === ")") { out.push({ kind: "rparen", text: ch }); i++; continue; }
    if (ch === ",") { out.push({ kind: "comma", text: ch }); i++; continue; }
    if ("+-*/".includes(ch)) { out.push({ kind: "op", text: ch }); i++; continue; }
    throw new Error(`公式里有不认识的符号：${ch}`);
  }
  return out;
}

/** 从一列里取数值：空值与非数字跳过（与统计行的口径一致）。 */
function numbersOf(values: readonly string[]): number[] {
  const out: number[] = [];
  for (const raw of values) {
    const text = raw.trim();
    if (!text) continue;
    const value = Number(text.replace(/,/g, ""));
    if (Number.isFinite(value)) out.push(value);
  }
  return out;
}

function dateOrder(text: string): number {
  const match = /^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})/.exec(text.trim());
  if (!match) return NaN;
  return Number(match[1]) * 10000 + Number(match[2]) * 100 + Number(match[3]);
}

/** 日期列的 min/max：按日期先后，不是按字符串字典序。 */
function dateExtreme(values: readonly string[], which: "earliest" | "latest"): string {
  let best: string | null = null;
  let bestOrder = which === "earliest" ? Infinity : -Infinity;
  for (const raw of values) {
    const order = dateOrder(raw);
    if (!Number.isFinite(order)) continue;
    if (which === "earliest" ? order < bestOrder : order > bestOrder) {
      bestOrder = order;
      best = raw.trim();
    }
  }
  if (best === null) throw new Error("日期列里没有可比较的日期");
  return best;
}

export interface FormulaContext {
  headers: readonly string[];
  /** 每一列的原始文本（不含公式列的计算结果）。 */
  columns: Map<string, string[]>;
  /** 正在求值的单元格 → 列名，用来检测循环引用。 */
  stack: Set<string>;
}

function columnValues(ctx: FormulaContext, name: string): string[] {
  const values = ctx.columns.get(name);
  if (!values) throw new Error(`未知列：${name}`);
  return values;
}

function aggregate(fn: string, name: string, ctx: FormulaContext): number | string {
  if (ctx.stack.has(name)) throw new Error(`循环引用：${name}`);
  const values = columnValues(ctx, name);
  if (fn === "count") return values.filter((v) => v.trim() !== "").length;
  if (fn === "earliest" || fn === "latest") return dateExtreme(values, fn);
  const nums = numbersOf(values);
  if (nums.length === 0) throw new Error(`列「${name}」没有可计算的数字`);
  switch (fn) {
    case "sum": return nums.reduce((a, b) => a + b, 0);
    case "avg": return nums.reduce((a, b) => a + b, 0) / nums.length;
    case "min": return Math.min(...nums);
    case "max": return Math.max(...nums);
    default: throw new Error(`不支持的聚合函数：${fn}`);
  }
}

/** 递归下降：expr → term → factor → 聚合 / 数字 / 括号。 */
function evalTokens(tokens: readonly Token[], ctx: FormulaContext): number | string {
  let pos = 0;
  const peek = (offset = 0) => tokens[pos + offset];
  const take = () => tokens[pos++];
  const factor = (): number | string => {
    const token = peek();
    if (!token) throw new Error("公式不完整");
    if (token.kind === "number") { take(); return Number(token.text); }
    if (token.kind === "op" && (token.text === "-" || token.text === "+")) {
      take();
      const inner = factor();
      if (typeof inner !== "number") throw new Error("这里只能是数字");
      return token.text === "-" ? -inner : inner;
    }
    if (token.kind === "lparen") {
      take();
      const value = expr();
      if (peek()?.kind !== "rparen") throw new Error("括号没有闭合");
      take();
      return value;
    }
    if (token.kind === "ident") {
      take();
      const name = token.text.toLowerCase();
      if (!AGGREGATES.has(name)) throw new Error(`未知列：${token.text}`);
      if (peek()?.kind !== "lparen") throw new Error(`聚合函数 ${token.text} 后面要跟括号`);
      take();
      const arg = peek();
      if (arg?.kind !== "ident" || peek(1)?.kind !== "rparen") throw new Error("聚合函数只接受一个列名");
      take(); take();
      return aggregate(name, arg.text, ctx);
    }
    throw new Error("公式里有写错的地方");
  };
  const term = (): number | string => {
    let left = factor();
    while (peek()?.kind === "op" && (peek().text === "*" || peek().text === "/")) {
      const op = take().text;
      const right = factor();
      if (typeof left !== "number" || typeof right !== "number") throw new Error("乘除只能用于数字");
      if (op === "/" && right === 0) throw new Error("除数为零");
      left = op === "*" ? left * right : left / right;
    }
    return left;
  };
  const expr = (): number | string => {
    let left = term();
    while (peek()?.kind === "op" && (peek().text === "+" || peek().text === "-")) {
      const op = take().text;
      const right = term();
      if (typeof left !== "number" || typeof right !== "number") throw new Error("加减只能用于数字");
      left = op === "+" ? left + right : left - right;
    }
    return left;
  };
  const value = expr();
  if (pos < tokens.length) throw new Error("公式结尾有多余内容");
  return value;
}

/** 数字保留两位、去掉浮点尾噪；日期等字符串原样返回。 */
export function formatFormulaValue(value: number | string): string {
  if (typeof value === "string") return value;
  if (!Number.isFinite(value)) return "计算错误";
  return String(Math.round(value * 100) / 100);
}

/** 从公式里抽出它引用的列名（依赖图与循环检测用）。 */
export function formulaColumnNames(formula: string): string[] {
  try {
    const tokens = tokenize(formula.replace(/^=/, ""));
    const names: string[] = [];
    for (let i = 0; i < tokens.length; i++) {
      if (
        tokens[i].kind === "ident" &&
        AGGREGATES.has(tokens[i].text.toLowerCase()) &&
        tokens[i + 1]?.kind === "lparen" &&
        tokens[i + 2]?.kind === "ident"
      ) names.push(tokens[i + 2].text);
    }
    return names;
  } catch { return []; }
}

export interface FormulaTableResult {
  /** key 为 `行:列`（数据行号，不含表头），值是显示文本。 */
  cells: Map<string, string>;
  /** 出错的单元格 key → 中文原因，界面据此显示红字。 */
  errors: Map<string, string>;
}

/** 化简展示的列名大小写（中文不受影响）与空白。 */
function normalizeHeader(name: string): string {
  return name.trim();
}

/**
 * 求值整张表。公式原文不回写正文，这里只产出「渲染时该显示什么」。
 *
 * 循环引用按列检测：`=sum(合计)` 而「合计」列的公式又引用本列 → 两列都标「循环引用」。
 * 检测不到依赖的公式按拓扑顺序求值，保证引用另一公式列的聚合拿得到已算出的值。
 */
export function evaluateTableFormulas(table: ParsedTable): FormulaTableResult {
  const cells = new Map<string, string>();
  const errors = new Map<string, string>();
  const headerIndex = new Map<string, number>();
  table.headers.forEach((name, idx) => headerIndex.set(normalizeHeader(name), idx));
  const isFormula = (text: string) => text.trim().startsWith("=");
  const deps = new Map<number, Set<number>>();
  const dependents = new Map<number, Set<number>>();
  const formulas: { row: number; col: number; formula: string }[] = [];
  for (let r = 0; r < table.rows.length; r++) {
    for (let c = 0; c < table.rows[r].length; c++) {
      const raw = table.rows[r][c] ?? "";
      if (!isFormula(raw)) continue;
      formulas.push({ row: r, col: c, formula: raw.trim().slice(1) });
      const set = deps.get(c) ?? new Set<number>();
      for (const name of formulaColumnNames(raw)) {
        const target = headerIndex.get(normalizeHeader(name));
        if (target === undefined || target === c) continue;
        set.add(target);
        const back = dependents.get(target) ?? new Set<number>();
        back.add(c);
        dependents.set(target, back);
      }
      deps.set(c, set);
    }
  }
  if (formulas.length === 0) return { cells, errors };

  // 依赖图：所有列都参与拓扑——被依赖的**普通数据列**没有公式，但必须作为就绪节点，
  // 否则「=sum(价格)」的入度永远归不了零，会被误判成循环引用。
  const formulaCols = new Set(formulas.map((f) => f.col));
  const allCols = table.headers.map((_, idx) => idx);
  const indegree = new Map<number, number>();
  for (const col of allCols) indegree.set(col, deps.get(col)?.size ?? 0);
  const queue = allCols.filter((col) => (indegree.get(col) ?? 0) === 0);
  const ordered: number[] = [];
  while (queue.length > 0) {
    const col = queue.shift()!;
    ordered.push(col);
    for (const next of dependents.get(col) ?? []) {
      const left = (indegree.get(next) ?? 0) - 1;
      indegree.set(next, left);
      if (left === 0) queue.push(next);
    }
  }
  const cyclic = new Set<number>([...formulaCols].filter((col) => (indegree.get(col) ?? 0) > 0));
  for (const item of formulas) {
    const key = `${item.row}:${item.col}`;
    if (cyclic.has(item.col)) {
      errors.set(key, `循环引用：${table.headers[item.col] ?? `第 ${item.col + 1} 列`}`);
      continue;
    }
    if (!ordered.includes(item.col)) ordered.push(item.col);
  }
  const computed = new Map<string, string>();
  const columnValues = (col: number): string[] =>
    table.rows.map((row, r) => computed.get(`${r}:${col}`) ?? row[col] ?? "");
  const columns = new Map<string, string[]>();
  table.headers.forEach((name, idx) => columns.set(normalizeHeader(name), columnValues(idx)));

  for (const col of ordered) {
    for (const item of formulas.filter((f) => f.col === col)) {
      const key = `${item.row}:${item.col}`;
      if (errors.has(key)) continue;
      try {
        const ctx: FormulaContext = { headers: table.headers, columns, stack: new Set() };
        const value = evalFormula(item.formula, ctx);
        const text = formatFormulaValue(value);
        cells.set(key, text);
        computed.set(key, text);
        columns.set(normalizeHeader(table.headers[col] ?? ""), columnValues(col));
      } catch (err) {
        errors.set(key, err instanceof Error ? err.message : "公式计算失败");
      }
    }
  }
  return { cells, errors };
}

/** 对外提供的单公式求值（测试与统计行共用同一套解析）。 */
export function evalFormula(formula: string, ctx: FormulaContext): number | string {
  const raw = formula.trim().replace(/^=/, "");
  if (!raw) throw new Error("公式不能为空");
  return evalTokens(tokenize(raw), ctx);
}

export type StatFunction = "sum" | "avg" | "count" | "min" | "max" | "earliest" | "latest";

export const NUMBER_STATS: StatFunction[] = ["sum", "avg", "count", "min", "max"];
export const DATE_STATS: StatFunction[] = ["earliest", "latest", "count"];
export const TEXT_STATS: StatFunction[] = ["count"];

export const STAT_LABELS: Record<StatFunction, string> = {
  sum: "求和", avg: "平均", count: "计数", min: "最小", max: "最大",
  earliest: "最早", latest: "最晚",
};

/** 列的类型决定它能选哪些统计：数值列与日期列行为不同，文本列只给计数。 */
export function columnStatKind(values: readonly string[]): "number" | "date" | "text" {
  const filled = values.filter((v) => v.trim() !== "");
  if (filled.length === 0) return "text";
  if (filled.every((v) => Number.isFinite(Number(v.replace(/,/g, ""))))) return "number";
  if (filled.every((v) => Number.isFinite(dateOrder(v)))) return "date";
  return "text";
}

export function availableStats(kind: "number" | "date" | "text"): StatFunction[] {
  if (kind === "number") return NUMBER_STATS;
  if (kind === "date") return DATE_STATS;
  return TEXT_STATS;
}

export interface StatRow {
  /** 与表头一一对应；不可统计的列给空串。 */
  values: string[];
  /** 每列实际采用的统计函数。 */
  used: StatFunction[];
  kinds: ("number" | "date" | "text")[];
}

/** 统计行只作用于**展示**，不写回正文；公式原文与数据都保持原样。 */
export function computeStatsRow(
  table: ParsedTable,
  choices: Record<string, StatFunction> = {},
): StatRow {
  const values: string[] = [];
  const used: StatFunction[] = [];
  const kinds: ("number" | "date" | "text")[] = [];
  table.headers.forEach((name, col) => {
    const column = table.rows.map((row) => row[col] ?? "");
    const kind = columnStatKind(column);
    const allowed = availableStats(kind);
    const fn = allowed.includes(choices[name]) ? choices[name] : allowed[0];
    kinds.push(kind);
    used.push(fn);
    if (fn === "count") {
      values.push(String(column.filter((v) => v.trim() !== "").length));
      return;
    }
    if (fn === "earliest" || fn === "latest") {
      try { values.push(dateExtreme(column, fn)); } catch { values.push("—"); }
      return;
    }
    const nums = numbersOf(column);
    if (nums.length === 0) { values.push("—"); return; }
    const sum = nums.reduce((a, b) => a + b, 0);
    const result = fn === "sum" ? sum : fn === "avg" ? sum / nums.length : fn === "min" ? Math.min(...nums) : Math.max(...nums);
    values.push(formatFormulaValue(result));
  });
  return { values, used, kinds };
}




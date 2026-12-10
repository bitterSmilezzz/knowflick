/**
 * 笔记属性的取值规则（P2-1.2）。
 *
 * 为什么放领域层：「哪些字段要显示在检查器里」「空值怎么表示」「读数怎么回填成输入框里的字」
 * 都是规则，不是渲染细节。埋进组件就只能靠点界面验证——而这条路径在浏览器体验里
 * 不触发（没有桌面壳就没有属性存储），等于没有回归。
 *
 * 与服务端同口径：空值**不写行**，所以界面判定空就调用清空，而不是存一个空字符串。
 */

export type PropertyKind = "text" | "number" | "date" | "select" | "multiselect" | "relation" | "formula";

export interface PropertyDef {
  id: string;
  name: string;
  kind: PropertyKind;
  optionsJson: unknown;
}

export interface PropertyValueRow {
  noteId: string;
  propertyId: string;
  valueJson: unknown;
  /** Go 侧读取时标注：关系字段里指向已不存在目标的 id。缺省表示全部存在。 */
  missingRelationIds?: string[];
}

/**
 * 缺失目标 → 界面提示文案；没有缺失时返回空串（界面据此不渲染）。
 *
 * 为什么放在这里而不是组件里：组件在浏览器体验下不渲染、且在静态渲染里
 * `useEffect` 不跑，规则埋在组件里等于没有回归。这里是纯函数，可单测。
 *
 * 措辞要同时说明两件事：**哪些目标没了**，以及**值没有被改写**
 * （后者是规格的承诺：改写会让「目标恢复」永远复原不了）。
 */
export function missingTargetsHint(ids: readonly string[] | undefined): string {
  const list = (ids ?? []).map((id) => id.trim()).filter(Boolean);
  if (list.length === 0) return "";
  return `关联目标已不存在：${list.join("、")}（值没有被改写，目标恢复后会消失）`;
}

/** 公式字段是只读的：不在检查器里给输入框，避免用户以为能改。 */
export function editableProperties(all: readonly PropertyDef[]): PropertyDef[] {
  return all.filter((item) => item.kind !== "formula");
}

/**
 * 读数 → 输入框文案。空值返回空串（不是 "null" 或 "[]"）。
 *
 * 与服务端判空同一语义：文本 trim 后为空、数字为 null、数组为空。
 */
export function valueToInput(kind: PropertyKind, raw: unknown): string {
  if (raw === null || raw === undefined) return "";
  switch (kind) {
    case "text":
    case "select":
    case "date":
      return typeof raw === "string" ? raw : "";
    case "number":
      return typeof raw === "number" && Number.isFinite(raw) ? String(raw) : "";
    case "multiselect":
    case "relation": {
      if (!Array.isArray(raw)) return "";
      // 多选取 id，用逗号分隔：输入框里手打即可，不需要复杂的多选控件。
      return raw.map((item) => (typeof item === "string" ? item : "")).filter(Boolean).join(", ");
    }
    default:
      return "";
  }
}

export interface ParsedValue {
  /** 提交给服务端的 JSON 值；null 表示清空。 */
  value: unknown;
  /** 是否是「清空」——界面据此决定调清空还是设值。 */
  empty: boolean;
  /** 输入不合法时的中文原因；有值时不提交。 */
  error: string;
}

/**
 * 输入框文案 → 服务端值。
 *
 * 空文案一律判空（与服务端「空值不占行」一致）；数字与日期格式错要**当场报错**，
 * 不能悄悄存成 0 或丢弃——用户以为存了、其实没存，比报错更糟。
 */
export function inputToValue(kind: PropertyKind, text: string): ParsedValue {
  const trimmed = text.trim();
  if (trimmed === "") return { value: null, empty: true, error: "" };
  switch (kind) {
    case "text":
      return { value: trimmed, empty: false, error: "" };
    case "select":
      return { value: trimmed, empty: false, error: "" };
    case "number": {
      const parsed = Number(trimmed);
      if (!Number.isFinite(parsed)) {
        return { value: null, empty: false, error: "`" + trimmed + "` 不是有效数字" };
      }
      return { value: parsed, empty: false, error: "" };
    }
    case "date": {
      // 只接受 YYYY-MM-DD：与服务端 normalizePropertyValue 同一口径。
      if (!/^\d{4}-\d{2}-\d{2}$/.test(trimmed)) {
        return { value: null, empty: false, error: "日期格式应为 YYYY-MM-DD（例如 2026-11-30）" };
      }
      return { value: trimmed, empty: false, error: "" };
    }
    case "multiselect":
    case "relation": {
      const items = trimmed.split(/[,，]/).map((item) => item.trim()).filter(Boolean);
      return { value: items, empty: items.length === 0, error: "" };
    }
    case "formula":
      return { value: null, empty: false, error: "公式字段是只读的" };
    default:
      return { value: null, empty: false, error: "字段类型无效" };
  }
}

/** 一条笔记当前已填的字段（界面据此显示「已有 n 个字段」）。 */
export function filledPropertyCount(defs: readonly PropertyDef[], rows: readonly PropertyValueRow[]): number {
  const ids = new Set(defs.map((item) => item.id));
  return rows.filter((row) => ids.has(row.propertyId)).length;
}

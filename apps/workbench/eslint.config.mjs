// eslint 配置（批 2-C1，2026-12-03）。
//
// 设计口径：**只开能明确判定的规则，不引入格式化规则**。
// 理由：prettier / 缩进 / 引号这类规则会在存量代码上产生上万行 diff，
// 把真实改动埋掉——而这次要解决的是「hook 依赖漏写」这类**会静默出错**的问题。
//
// 存量告警先容忍（记录数量），拆分组件时再逐项收敛；否则拆分过程中
// 新引入的问题会混进几百条旧告警里，看不见。
import js from "@eslint/js";
import tseslint from "typescript-eslint";
import reactHooks from "eslint-plugin-react-hooks";

export default tseslint.config(
  {
    // 构建产物与生成物不参与检查。
    ignores: ["dist/**", "node_modules/**", "go-preview/bindings/**"],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    // LaTeX 原文（如 \includegraphics）与正则字符类里的 \[ 是本意，不是多余转义：
    // 这条规则对「字符串里的反斜杠」没有语义判断能力，只在这两处例外。
    files: ["src/domain/mathRender.test.ts", "src/domain/systemBackup.ts"],
    rules: { "no-useless-escape": "off" },
  },
  {
    // 测试里用 `instance = this` 抓住构造出来的实例是**唯一可行手段**
    // （要断言 onclick/close 被调用），不是可重构的坏习惯。
    files: ["**/*.test.ts", "**/*.test.tsx"],
    rules: { "@typescript-eslint/no-this-alias": "off" },
  },
  {
    files: ["**/*.{ts,tsx}"],
    plugins: { "react-hooks": reactHooks },
    rules: {
      // —— 真正会出错的两条 ——
      // rules-of-hooks：条件调用 hook 会让组件在某些渲染路径上崩，且没有任何运行时提示。
      "react-hooks/rules-of-hooks": "error",
      // exhaustive-deps：依赖漏写导致「改别处时偶发」的经典缺陷。
      // 本仓 Workspace.tsx 有 47 个 useState + 28 个 useEffect，没有任何机制拦第 48 个漏写。
      "react-hooks/exhaustive-deps": "warn",

      // —— 与 tsconfig 对齐的部分 ——
      // tsconfig 已开 noUnusedLocals/noUnusedParameters，这里关掉避免同一问题报两遍。
      "@typescript-eslint/no-unused-vars": "off",
      // 测试里用 any 构造畸形输入是合理手段（如伪造坏 JSON、坏备份包），
      // 强行改成 unknown 会逼出一堆无意义的类型体操。降为警告，保留可见性。
      "@typescript-eslint/no-explicit-any": "warn",
      // 空 catch 在本仓有明确口径（上报失败就吞），不当作缺陷。
      "no-empty": ["error", { "allowEmptyCatch": true }],
      // 中文文案里大量使用全角标点与模板字符串，转义规则不适用。
      "no-control-regex": "off",
    },
  },
);

import path from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

const root = path.dirname(fileURLToPath(import.meta.url));

export default defineConfig({
  plugins: [react()],
  publicDir: path.resolve(root, "../../shared/assets"),
  clearScreen: false,
  server: {
    port: 1420,
    strictPort: true,
    watch: {
      ignored: ["**/src-tauri/**"],
    },
  },
  test: {
    environment: "node",
    // 覆盖率此前**完全没有配置**（P2 复盘 §2.5 记的就是「vite 无 coverage 配置」）。
    // 没有数字时，「测试够不够」只能靠感觉——1337 条用例跑得再快，也不知道覆盖了哪些行。
    coverage: {
      provider: "v8",
      reporter: ["text-summary", "json-summary"],
      // 只统计产品代码，不统计测试自身与类型声明：
      // 把 *.test.ts(x) 算进去会让覆盖率随着「多写测试」而虚高，那是个假指标。
      include: ["src/**/*.{ts,tsx}"],
      exclude: [
        "src/**/*.test.ts",
        "src/**/*.test.tsx",
        "src/**/*.d.ts",
        "src/go-preview/**",
      ],
      // 本轮**不设阈值**：先有可复跑的基线数字，再谈门槛。
      // 一上手就写 thresholds 会让存量不足的部分永远红，最后被关掉——那等于没有。
    },
  },
});

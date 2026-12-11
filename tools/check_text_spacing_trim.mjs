#!/usr/bin/env node
/**
 * 复跑「text-spacing-trim 在本机零效果」这条结论（纯测量，不判断美丑）。
 *
 * 背景：`docs/product/MAC_POLISH_PLAN.md` 记着 2026-12-03 的一次实测——
 * `CSS.supports("text-spacing-trim","space-first")` 为 true，但同一段全角标点文本
 * 设与不设都是 208 px。那条结论导致「不新增该属性」（设了只会制造「已做标点挤压」的错觉），
 * 但它当时**没有脚本**，以后没人能重新验证。这个工具补上这一环。
 *
 * 它只量宽度：同一段文本设该属性前后是否变化。
 * **不判断「好不好看」**——字距是否悦目只能人眼，那正是验收单第 5 项的边界。
 *
 * 用法：node tools/check_text_spacing_trim.mjs [--tolerance 0.5]
 * 退出码：0 = 已量出结论（无论有无效果都算成功测量，结论写在输出里）；
 *         1 = 测量失败（拿不到浏览器或宽度）；2 = 用法错误。
 */
import { execFile } from "node:child_process";
import { promisify } from "node:util";

const exec = promisify(execFile);
const SESSION = process.env.KF_TRIM_SESSION || "kf-text-spacing-trim";
const PROPERTY = "text-spacing-trim";
const VALUE = "space-first";
// 覆盖验收单第 5 项点名的那几种相邻组合（连续引号、引号套引号、标点连排）。
const SAMPLE = "连续引号：「测试」，（标点）——结尾。他说「这样」就行。引号套引号：「他说「再来一次」的时候……」。标点连排：真的吗？！（不可能。）……好。";
const FONT = "16px PingFang SC";

let tolerance = 0.5;
const argv = process.argv.slice(2);
for (let i = 0; i < argv.length; i += 1) {
  if (argv[i] === "--tolerance" && argv[i + 1]) {
    tolerance = Number(argv[++i]);
    if (!Number.isFinite(tolerance) || tolerance < 0) {
      process.stderr.write("--tolerance 须为非负数\n");
      process.exit(2);
    }
  } else {
    process.stderr.write("用法：node tools/check_text_spacing_trim.mjs [--tolerance 0.5]\n");
    process.exit(2);
  }
}

function emit(line) { process.stdout.write(line + "\n"); }

async function browser(...args) {
  const { stdout } = await exec("agent-browser", ["--session", SESSION, ...args], { timeout: 30_000 });
  return stdout.trim();
}

async function measure() {
  // 在页面里建两个绝对定位的 span（一个带属性、一个不带），量排印宽度。
  // 量的是**排印结果**，不是「属性有没有被支持」——两者在 2026-12-03 那次实测里就不一致。
  const code = `(() => {
    const sample = ${JSON.stringify(SAMPLE)};
    const h = document.createElement("div");
    h.style.position = "absolute"; h.style.left = "-9999px"; h.style.top = "0";
    h.style.font = "${FONT}"; h.style.whiteSpace = "nowrap";
    document.body.appendChild(h);
    const make = (withTrim) => {
      const s = document.createElement("span");
      s.textContent = sample;
      s.style.display = "inline-block";
      s.style.whiteSpace = "nowrap";
      if (withTrim) s.style.setProperty("${PROPERTY}", "${VALUE}");
      h.appendChild(s);
      const w = s.getBoundingClientRect().width;
      return w;
    };
    const without = make(false);
    const withTrim = make(true);
    const supported = CSS.supports("${PROPERTY}", "${VALUE}");
    h.remove();
    return JSON.stringify({ supported, without, withTrim });
  })()`;
  const out = await browser("eval", code);
  const parsed = JSON.parse(out);
  return typeof parsed === "string" ? JSON.parse(parsed) : parsed;
}

async function main() {
  let data;
  try {
    data = await measure();
  } catch (err) {
    emit("测量失败：拿不到浏览器或宽度（" + (err instanceof Error ? err.message : String(err)).slice(0, 200) + "）");
    emit("提示：需要 agent-browser（与 tools/ 下其他冒烟工具同一依赖）。");
    return 1;
  }
  const { supported, without, withTrim } = data;
  if (!Number.isFinite(without) || !Number.isFinite(withTrim) || without <= 0) {
    emit(`测量失败：宽度无效（without=${without} with=${withTrim}）`);
    return 1;
  }
  const delta = withTrim - without;
  emit(`CSS.supports("${PROPERTY}","${VALUE}") = ${supported}`);
  emit(`  font = ${FONT}`);
  emit(`  不设 = ${without.toFixed(2)} px`);
  emit(`  设了 = ${withTrim.toFixed(2)} px`);
  emit(`  差 = ${delta.toFixed(2)} px（阈值 ±${tolerance}）`);
  if (Math.abs(delta) <= tolerance) {
    emit("结论：**该属性在这次运行时没有改变排印宽度**——所以不新增它是对的；");
    emit("      设了只会制造「已做标点挤压」的错觉。");
  } else {
    emit("结论：**该属性确实改变了宽度**——与 2026-12-03 的记录不一致，应重新评估是否启用。");
  }
  emit("  注意：这只说明「有没有变化」，不说明「好不好看」——字距是否悦目仍需人眼判。");
  return 0;
}

main().then((code) => process.exit(code));
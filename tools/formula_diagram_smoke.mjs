#!/usr/bin/env node
/**
 * P1-6 LaTeX 与 Mermaid 的浏览器回归。
 * 覆盖：三种定界渲染 → 改源码即更新 → mermaid 真实渲染 SVG → 写坏语法显示源码与原因 → 保存成功。
 * 不再另起一套笔记状态：沿用笔记编辑器的 localStorage 契约，从空库开始，重复跑幂等。
 */
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import assert from "node:assert/strict";
const exec = promisify(execFile);
const session = "knowflick-formula-diagram-smoke";
const url = process.env.KNOWFLICK_UI_URL || "http://localhost:1420";
const b = async (...args) => (await exec("agent-browser", ["--session", session, ...args], { timeout: 30000 })).stdout.trim();
const ev = async (code) => { const raw = await b("eval", `JSON.stringify(${code})`); if (!raw || raw === "undefined") return undefined; const r = JSON.parse(raw); return typeof r === "string" ? JSON.parse(r) : r; };
let count = 0;
async function check(expression, label) {
  for (let n = 0; n < 80; n++) {
    if (await ev(expression)) { count++; console.log(`PASS ${label}`); return true; }
    await new Promise((r) => setTimeout(r, 150));
  }
  const scene = await ev(`JSON.stringify({body:document.querySelector(".nv-body")?.value,preview:document.querySelector(".nv-preview")?.innerText?.slice(0,300),katex:document.querySelectorAll(".katex").length,mermaid:document.querySelectorAll(".ws-mermaid-block svg").length})`);
  console.error(`FAIL ${label}；现场：${scene}`);
  assert.fail(label);
}
const setNative = (selector, value) => b("eval", `(() => {
  const el = document.querySelector(${JSON.stringify(selector)});
  const proto = el.tagName === "TEXTAREA" ? window.HTMLTextAreaElement.prototype : window.HTMLInputElement.prototype;
  Object.getOwnPropertyDescriptor(proto, "value").set.call(el, ${JSON.stringify(value)});
  el.dispatchEvent(new Event("input", { bubbles: true }));
  return true;
})()`);

try {
  await b("set", "viewport", "1040", "760");
  await b("open", url);
  await b("eval", "(()=>{localStorage.removeItem('knowflick.notes.v1');localStorage.removeItem('knowflick.workspace.v1');return true})()");
  await b("open", url);
  const notesNav = '.ws-nav-row';
  await b("wait", notesNav);
  await ev("(() => { [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('笔记'))?.click(); return true; })()");
  await check("document.querySelector('[data-page=notes]') !== null", "笔记工作面打开");
  await ev("(() => { const b = [...document.querySelectorAll('button')].find(e => e.textContent.includes('新建笔记')); if (b) b.click(); return true; })()");
  await check("!!document.querySelector('.nv-body')", "新建可写笔记");

  const mathBody = "行内 $E=mc^2$，块级 $$x^2$$，另一块 \\[y_1\\]";
  await setNative(".nv-body", mathBody);
  await b("eval", "document.querySelector('.nv-preview').open = true");
  await check("document.querySelectorAll('.katex').length >= 3", "三种定界都渲染成 KaTeX");
  await check("document.querySelector('.nv-preview').innerText.includes('E=mc')", "公式内容可见");

  await setNative(".nv-body", mathBody.replace("E=mc^2", "a^2+b^2"));
  await check("document.querySelector('.nv-preview .katex annotation')?.textContent === 'a^2+b^2'", "改源码后公式随之更新");

  await setNative(".nv-body", "坏的公式 $\\frac{$ 之后正文仍在");
  await check("document.querySelector('.ws-math-error') !== null", "坏公式显示错误而不是消失");
  await check("document.querySelector('.nv-preview').innerText.includes('之后正文仍在')", "错误旁边正文保留");
  await check("document.querySelector('[data-save-status]')?.getAttribute('data-save-status') === 'saved'", "公式写坏不影响保存");

  const diagram = "```mermaid\ngraph TD; A[开始]-->B[结束];\n```";
  await setNative(".nv-body", diagram);
  await check("document.querySelector('.ws-mermaid-block svg') !== null", "流程图真实渲染成 SVG");
  await setNative(".nv-body", diagram.replace("B[结束]", "C[完成]"));
  await check("document.querySelector('.ws-mermaid-block svg')?.textContent.includes('完成')", "改流程图源码后重新渲染");
  await setNative(".nv-body", "```mermaid\nflowchart TD\nA@{ img: \"https://example.invalid/kf-diagram.png\" }\n```");
  await check("document.querySelector('.ws-mermaid-error')?.textContent.includes('外部资源') && !document.querySelector('.ws-mermaid-block svg')", "远程资源作为源码显示");
  await setNative(".nv-body", "```mermaid\ngraph TD; A---;\n```");
  await check("document.querySelector('.ws-mermaid-error') !== null", "坏流程图显示中文错误原因");
  await check("document.querySelector('[data-save-status]')?.getAttribute('data-save-status') === 'saved'", "坏流程图不影响保存");

  await check(`performance.getEntriesByType("resource").every(({ name }) => {
    const uri = new URL(name);
    return uri.protocol !== "https:" && uri.protocol !== "http:" || uri.origin === location.origin;
  })`, "公式与流程图预览只使用本地资源");

  console.log(`Formula & diagram smoke: ${count} checks passed.`);
} finally {
  await b("close").catch(() => {});
}

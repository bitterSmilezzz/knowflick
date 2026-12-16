#!/usr/bin/env node
/**
 * 核心用户旅程易用性走查（Usability Journey Smoke）。
 *
 * 走查 18 个关键交互节点，覆盖从初次使用到录入、搜索、设置、键盘可达、对比度与通知跳转的完整链路：
 *  1. 空库首屏有明确引导
 *  2. Cmd/Ctrl+N 快捷呼出录入
 *  3. 焦点自动落在正文
 *  4. 中文输入法组合期不误提交
 *  5. 空正文提交给出可读错误（非静默无反应）
 *  6. 保存后进入阅读区且草稿清空
 *  7. 刷新后内容保持
 *  8. 搜索命中并高亮
 *  9. 搜不到时给出恢复路径（不留死路）
 * 10. 真实键盘退格清空后列表恢复
 * 11. 设置修改给出明确成功反馈
 * 12. 离开设置后顺利返回主界面
 * 13. Tab 能到达导入/导出/搜索与侧栏分组开关（P2-4 键盘可达）
 * 14. 每个可见按钮都有可访问名（VoiceOver 读得出）
 * 15. 键盘能完整走到知识测验（展开分组 → Tab → Enter）
 * 16. 深色主题正文对比度达 WCAG AA（走真实主题切换，不能人工改 DOM 属性）
 * 17. 空库时每个页面都说明自己是什么（空白页是最差的空态）
 * 18. 通知点击跳复盘页、关闭不导航（P1-4 前端链路）
 *
 * 需要运行中的 Vite（KNOWFLICK_UI_URL，默认 http://localhost:1420）与 agent-browser。
 * 自带独立会话，只清该会话的存储。
 */
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import assert from "node:assert/strict";

const exec = promisify(execFile);
const session = "knowflick-usability-journey";
const url = process.env.KNOWFLICK_UI_URL || "http://localhost:1420";

async function browser(...args) {
  const { stdout } = await exec("agent-browser", ["--session", session, ...args], { timeout: 30000 });
  return stdout.trim();
}
async function evaluate(code) {
  const out = await browser("eval", `JSON.stringify(${code})`);
  const parsed = JSON.parse(out);
  return typeof parsed === "string" ? JSON.parse(parsed) : parsed;
}
/**
 * 在页面里装一个 focusin 记录器。**可重复调用**（重载把监听器冲掉后重建同一份）。
 *
 * 为什么单独成函数：整页重载会让 window 上的监听器消失，此时 Tab 序列已无意义，
 * 唯一正确的做法是重建一次再测——而不是把偶发失败当成代码回归去查半天。
 */
async function installFocusProbe() {
  await browser(
    "eval",
    "(()=>{if(document.activeElement&&document.activeElement!==document.body)document.activeElement.blur();" +
      "window.__kfFocus=[];" +
      "document.addEventListener('focusin',(e)=>{const t=e.target;" +
      "window.__kfFocus.push({tag:t.tagName,label:t.getAttribute('aria-label')||''," +
      "text:(t.textContent||'').trim().slice(0,24),cls:String(t.className||'').slice(0,48)})},true);return 1})()",
  );
}
/** 监听器是否真的在（undefined 与「空数组」必须分开——前者说明被重载冲掉了）。 */
async function focusProbeReady() {
  return evaluate("typeof window.__kfFocus === \"object\" && window.__kfFocus !== null");
}
function pass(n, label, detail) {
  console.log(`PASS ${n}. ${label}${detail ? ` (${detail})` : ""}`);
}

try {
  await browser("set", "viewport", "1040", "760");
  await browser("open", url);
  await browser("eval", "localStorage.clear(); sessionStorage.clear(); true");
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 900));

  // 1. 空库首屏引导
  const t1 = await evaluate("document.body.innerText.replace(/\\s+/g,' ')");
  // 引导看的是**可执行的下一步**（记一条 / 连邮箱 / 加订阅 / 导入文件），
  // 而不是某个具体按钮：按钮位置会随界面收敛调整，引导不能跟着消失。
  assert.ok(t1.includes("从一个想法开始"), "首屏要有上手引导的标题");
  assert.ok(
    t1.includes("按 ⌘N 记一条闪念") ||
      t1.includes("连接邮箱") ||
      t1.includes("添加订阅"),
    "首屏引导要说清下一步能做什么",
  );
  pass(1, "首屏能看出下一步该做什么");

  // 2. Cmd/Ctrl+N
  await browser("press", "Control+n");
  await new Promise((r) => setTimeout(r, 400));
  assert.ok(await evaluate("!!document.querySelector('dialog[open]')"), "Cmd/Ctrl+N 打开录入");
  pass(2, "Cmd/Ctrl+N 打开录入对话框");

  // 3. 焦点落正文
  const tag3 = await evaluate("document.activeElement.tagName");
  assert.equal(tag3, "TEXTAREA", "焦点应当落在正文输入框");
  pass(3, "焦点自动落在正文");

  // 4. 输入法组合期
  const composing = await evaluate(`(() => {
    const ta = document.querySelector('.ws-dialog textarea');
    const e = new KeyboardEvent('keydown', { key: 'Enter', isComposing: true, bubbles: true });
    ta.dispatchEvent(e);
    return !!document.querySelector('dialog[open]');
  })()`);
  assert.equal(composing, true, "输入法组合回车不应关掉对话框");
  pass(4, "中文输入法组合期不误提交");

  // 5. 空正文给出错误，不是静默无反应
  await browser(
    "eval",
    `(() => {
      const ta = document.querySelector('.ws-dialog textarea');
      const d = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, 'value');
      d.set.call(ta, '   ');
      ta.dispatchEvent(new Event('input', { bubbles: true }));
      return ta.value;
    })()`
  );
  await browser("click", '.ws-dialog button[type="submit"]');
  await new Promise((r) => setTimeout(r, 400));
  const alert5 = await evaluate("document.querySelector('dialog[open] [role=alert]')?.textContent ?? ''");
  assert.ok(alert5.includes("正文不能为空"), `期望提示正文不能为空，实际：${alert5}`);
  pass(5, "正文为空时提交给出可读错误", alert5);

  // 6. 保存进入阅读区
  await browser("fill", ".ws-dialog textarea", "今天想到：把周报做成可复习的卡片");
  await browser("click", '.ws-dialog button[type="submit"]');
  await new Promise((r) => setTimeout(r, 600));
  const h1 = await evaluate("document.querySelector('.ws-reader h1')?.textContent ?? ''");
  assert.ok(h1.includes("周报"), `保存后正文应进入阅读区，实际 h1: ${h1}`);
  pass(6, "成功保存后进入阅读区", h1);

  // 7. 刷新后内容保持
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 900));
  const t7 = await evaluate("document.body.innerText");
  assert.ok(t7.includes("周报"), "刷新后内容仍应存在");
  pass(7, "刷新后内容仍在");

  // 8. 搜索命中并高亮
  await browser("fill", '[aria-label="搜索知识库"]', "周报");
  await new Promise((r) => setTimeout(r, 500));
  const n8 = await evaluate("document.querySelectorAll('.ws-entry').length");
  const marks = await evaluate("document.querySelectorAll('.ws-entry mark').length");
  assert.equal(n8, 1, "应命中 1 条内容");
  assert.ok(marks > 0, "应有高亮匹配");
  pass(8, "搜索命中并高亮", `${n8} 条，${marks} 处高亮`);

  // 9. 搜不到时有恢复提示
  await browser("fill", '[aria-label="搜索知识库"]', "zzz不存在");
  await new Promise((r) => setTimeout(r, 500));
  const t9 = await evaluate("document.body.innerText.replace(/\\s+/g,' ')");
  assert.ok(t9.includes("没有找到") || t9.includes("清除筛选"), "应提示搜不到并给出恢复按钮");
  pass(9, "搜不到时给出恢复路径");

  // 10. 真实键盘退格清空后恢复
  await browser("focus", '[aria-label="搜索知识库"]');
  for (let i = 0; i < 6; i++) await browser("press", "Backspace");
  await new Promise((r) => setTimeout(r, 500));
  const n10 = await evaluate("document.querySelectorAll('.ws-entry').length");
  assert.equal(n10, 1, "退格清空后列表应恢复");
  pass(10, "清空搜索后列表恢复");

  // 11. 设置保存反馈
  await browser(
    "eval",
    "(()=>{const b=[...document.querySelectorAll('.ws-nav-row')].find(x=>x.textContent.includes('设置'));b.click();return 1})()"
  );
  await new Promise((r) => setTimeout(r, 600));
  await browser("click", ".ws-settings-foot button[type=submit]");
  await new Promise((r) => setTimeout(r, 600));
  const t11 = await evaluate("document.body.innerText");
  assert.ok(t11.includes("设置已成功保存"), "设置保存后需有明确文字回显");
  pass(11, "设置页保存给出明确结果");

  // 12. 顺利返回主界面
  await browser("click", ".ws-settings-foot button:not([type=submit])");
  await new Promise((r) => setTimeout(r, 600));
  const inSettings = await evaluate("!!document.querySelector('[data-page=\"settings\"]')");
  assert.equal(inSettings, false, "返回按钮应回到知识库主页");
  pass(12, "离开设置页顺利返回");

  // 13. 键盘可达：导入 → 测验 → 导出三个入口都能用 Tab 走到。
  //     这是 P2-4 的验收点之一（「键盘可完成导入→测验→导出」）。
  //     用 focusin 事件一次性记录焦点序列，而不是每按一次 Tab 就问一次浏览器：
  //     后者要多几十次进程启动，慢到不像是冒烟该有的开销（实测 30 次 Tab 约 5 秒）。
  await browser(
    "eval",
    "(()=>{if(document.activeElement&&document.activeElement!==document.body)document.activeElement.blur();" +
      "window.__kfFocus=[];" +
      "document.addEventListener('focusin',(e)=>{const t=e.target;" +
      "window.__kfFocus.push({tag:t.tagName,label:t.getAttribute('aria-label')||''," +
      "text:(t.textContent||'').trim().slice(0,24),cls:String(t.className||'').slice(0,48)})},true);return 1})()",
  );
  // 建立监听器后必须**确认它真的在**：整页重载会把 window 上的监听器冲掉，
  // 那时 window.__kfFocus 是 undefined，agent-browser 的 JSON.stringify(undefined)
  // 会回字符串 "null"，于是下面 `.some` 报 TypeError——报错信息完全指向不了真因。
  // 本轮门禁里偶发过一次（单跑 3 次全绿），就是这个形态。
  // 有界重试：重载把监听器冲掉时，**Tab 序列已经无意义**（焦点从头开始），
  // 所以重建一次再测不是掩盖，而是让这条断言测它本来要测的东西（键盘可达性）。
  // 只在「监听器不存在」时重建，最多一次；仍失败则打印重载事实。
  await installFocusProbe();
  let focusReady = await focusProbeReady();
  let reloadedOnce = false;
  if (!focusReady) {
    reloadedOnce = true;
    console.log("NOTE 焦点监听器被整页重载冲掉，重建一次后重测（原 Tab 序列已无意义）");
    await installFocusProbe();
    focusReady = await focusProbeReady();
  }
  assert.ok(
    focusReady,
    `焦点监听器未建立（${reloadedOnce ? "重建后仍失败，页面可能反复重载" : "页面可能发生了整页重载"}）`,
  );
  for (let i = 0; i < 30; i++) await browser("press", "Tab");
  const focusSeq = await evaluate("window.__kfFocus");
  assert.ok(Array.isArray(focusSeq), `焦点序列应为数组，实际：${JSON.stringify(focusSeq)}`);
  assert.ok(
    focusSeq.some((x) => x.cls.includes("ws-nav-action") && x.text.includes("导入")),
    "Tab 应能到达「导入文件」入口",
  );
  // 「知识测验」默认收在折叠的「应用」分组里（侧栏空间不够时不展开），
  // 键盘路径是「Tab 到分组标题 → Enter 展开 → Tab 到知识测验」，
  // 完整路径在第 15 项断言；这里只保证**分组开关本身**能走到。
  assert.ok(
    focusSeq.some((x) => x.tag === "SUMMARY"),
    "Tab 应能到达侧栏分组开关（展开后才能到组内的入口）",
  );
  assert.ok(focusSeq.some((x) => x.label === "导出备份"), "Tab 应能到达「导出备份」");
  assert.ok(focusSeq.some((x) => x.label === "搜索知识库"), "Tab 应能到达搜索框");
  pass(13, "Tab 能到达导入/测验/导出主链路", `${focusSeq.length} 个焦点`);

  // 14. 每个可见按钮都要有可访问名：只有图标没有名字的按钮，VoiceOver 只会念「按钮」。
  const unnamed = await evaluate(`(()=>{
    const nameOf=(el)=>((el.getAttribute('aria-label')||el.getAttribute('title')||(el.textContent||'').trim()));
    return [...document.querySelectorAll('button')]
      .filter((b)=>b.getClientRects().length>0 && !nameOf(b))
      .map((b)=>String(b.className||'').slice(0,60));
  })()`);
  assert.deepEqual(unnamed, [], `这些可见按钮没有可访问名：${JSON.stringify(unnamed)}`);
  pass(14, "可见按钮都有可访问名");

  // 15. 键盘完整走到「知识测验」：先展开「应用」分组，再 Tab 到那一行按 Enter。
  //     断言的是**真实路径**（分组是折叠的），不是假装那一行一直可见。
  await browser(
    "eval",
    "(()=>{const s=[...document.querySelectorAll('.ws-nav-summary')].find(x=>x.textContent.includes('应用'));if(s)s.focus();return !!s})()",
  );
  await browser("press", "Enter");
  await new Promise((r) => setTimeout(r, 400));
  // 键盘必须真的把分组展开——否则下面 Tab 到的就不是「组内的入口」。
  const groupOpen = await evaluate(
    "(()=>{const s=[...document.querySelectorAll('.ws-nav-summary')].find(x=>x.textContent.includes('应用'));return !!(s&&s.closest('details').open)})()",
  );
  assert.equal(groupOpen, true, "在分组标题上按 Enter 应能展开「应用」分组");
  // 应用段现在分四组（学习 / 洞察 / 记忆 / 产出）。第一层看到的是组；要靠键盘进
  // 「知识测验」，还得先展开它所在的「学习」子组。断言真实路径，不跳过这一步。
  await browser(
    "eval",
    "(()=>{const s=[...document.querySelectorAll('.ws-subgroup-summary')].find(x=>x.textContent.trim()==='学习');if(s)s.focus();return !!s})()",
  );
  await browser("press", "Enter");
  await new Promise((r) => setTimeout(r, 400));
  const studyOpen = await evaluate(
    "(()=>{const s=[...document.querySelectorAll('.ws-subgroup-summary')].find(x=>x.textContent.trim()==='学习');return !!(s&&s.closest('details').open)})()",
  );
  assert.equal(studyOpen, true, "在子组标题上按 Enter 应能展开「学习」子组");
  // 记录器装上后**不要清焦点**：焦点此刻还在分组标题上，顺序焦点导航会从它继续，
  // 正好走完组内那一串；一旦 blur 掉，浏览器把起点重置到文档开头，就走不到组内了。
  // 展开之后「知识测验」就是文档里可聚焦的元素，于是按第 13 项的办法从文档开头
  // 整体遍历一遍即可（30 次 Tab 足够走完一圈）。不依赖「焦点恰好停在分组标题上」
  // 这种脆弱前提——浏览器的顺序焦点起点会随上一次交互漂移。
  await browser(
    "eval",
    "(()=>{window.__kfFocus2=[];" +
      "if(document.activeElement&&document.activeElement!==document.body)document.activeElement.blur();" +
      "document.addEventListener('focusin',(e)=>{const t=e.target;" +
      "window.__kfFocus2.push({text:(t.textContent||'').trim().slice(0,24),cls:String(t.className||'').slice(0,40)})},true);return 1})()",
  );
  for (let i = 0; i < 30; i++) await browser("press", "Tab");
  const focusSeq2 = await evaluate("window.__kfFocus2");
  const quizReached = focusSeq2.some(
    (x) => x.cls.includes("ws-nav-row") && x.text.includes("知识测验"),
  );
  assert.equal(
    quizReached,
    true,
    `展开分组后 Tab 应能到达「知识测验」，实际焦点序列：${JSON.stringify(focusSeq2)}`,
  );
  await browser(
    "eval",
    "(()=>{const el=[...document.querySelectorAll('.ws-nav-row')].find(x=>x.textContent.includes('知识测验'));if(el)el.focus();return !!el})()",
  );
  await browser("press", "Enter");
  await new Promise((r) => setTimeout(r, 700));
  const inQuiz = await evaluate(`!!document.querySelector('[data-page="quiz"]')`);
  assert.equal(inQuiz, true, "按 Enter 应能进入知识测验页");
  pass(15, "键盘可完整走到知识测验");

  // 16. 文字对比度要达 WCAG AA（正文 4.5:1，大字 3:1）。
  //     必须走**真实主题切换**：先通过设置页选 DARK 并保存，重载后让 React 自己重渲染，
  //     再量计算样式。不要只在 DOM 上临时改 data-appearance——那样 CSS 变量不会跟着切，
  //     量出来的「白底浅字」是假象（实测过：真路径 0 处违规，人工注入却有 5 处）。
  await browser(
    "eval",
    "(()=>{const b=[...document.querySelectorAll('.ws-nav-row')].find(x=>x.textContent.includes('设置'));if(b)b.click();return !!b})()",
  );
  await new Promise((r) => setTimeout(r, 600));
  await browser(
    "eval",
    "(()=>{const s=[...document.querySelectorAll('select')].find(x=>[...x.options].some(o=>o.value==='DARK'));" +
      "if(s){s.value='DARK';s.dispatchEvent(new Event('change',{bubbles:true}))}return !!s})()",
  );
  await browser("click", ".ws-settings-foot button[type=submit]");
  await new Promise((r) => setTimeout(r, 600));
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 1200));
  const theme = await evaluate(
    "document.querySelector('[data-appearance]')?.getAttribute('data-appearance')||null",
  );
  assert.equal(theme, "dark", "主题应已切到深色");
  const lowContrast = await evaluate(`(()=>{
    const lum=(c)=>{const s=c.map(v=>{v/=255;return v<=0.03928?v/12.92:Math.pow((v+0.055)/1.055,2.4)});
      return 0.2126*s[0]+0.7152*s[1]+0.0722*s[2]};
    const parse=(s)=>{const m=s.match(/rgba?\\(([^)]+)\\)/);if(!m)return null;
      const p=m[1].split(",").map(x=>parseFloat(x.trim()));return (p.length>3&&p[3]===0)?null:p.slice(0,3)};
    const bgOf=(el)=>{let n=el;while(n&&n!==document.documentElement){
      const c=parse(getComputedStyle(n).backgroundColor);if(c)return c;n=n.parentElement}return [255,255,255]};
    const ratio=(a,b)=>{const l1=lum(a),l2=lum(b);
      return (Math.max(l1,l2)+0.05)/(Math.min(l1,l2)+0.05)};
    const bad=[];
    for(const el of document.querySelectorAll("body *")){
      const st=getComputedStyle(el);
      if(st.display==="none"||st.visibility==="hidden"||!el.getClientRects().length)continue;
      const txt=[...el.childNodes].filter(n=>n.nodeType===3).map(n=>n.textContent.trim()).join("");
      if(!txt)continue;
      const fg=parse(st.color);if(!fg)continue;
      const size=parseFloat(st.fontSize),bold=parseInt(st.fontWeight,10)>=700;
      const need=(size>=24||(size>=18.66&&bold))?3:4.5;
      const r=ratio(fg,bgOf(el));
      if(r<need)bad.push({txt:txt.slice(0,12),r:Math.round(r*100)/100,need});
    }
    return bad.slice(0,8);
  })()`);
  assert.deepEqual(lowContrast, [], `深色主题下有对比度不足的文字：${lowContrast}`);
  pass(16, "深色主题正文对比度达 WCAG AA");

  // 17. 空库时每个页面都要说清「这是什么、接下来做什么」——空白页是最差的空态
  await browser("eval", "(()=>{localStorage.clear();sessionStorage.clear();return 1})()");
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 1200));
  for (const [nav, keyword] of [["认知简报", "简报"], ["产物库", "产物"], ["统计", "统计"]]) {
    await browser("eval", `(()=>{const el=[...document.querySelectorAll('.ws-nav-row')].find(x=>x.textContent.includes(${JSON.stringify(nav)}));if(el)el.click();return 1})()`);
    await new Promise((r) => setTimeout(r, 700));
    const text = await evaluate("document.body.innerText");
    assert.ok(text.includes(keyword), `${nav} 空库时应说明自己是什么（期望出现「${keyword}」）`);
  }
  pass(17, "空库时各页面都有说明而不是空白");

  // 18. 通知点击跳转（P1-4 的前端链路）：只有明确的复盘动作才导航，关闭/未知动作不导航。
  //     判据用**页面正文首行**而不是 data-page 或 aria-current——空库下复盘页依赖 reviewEnabled
  //     不渲染，属性一直是 null；侧栏入口叫「温故复习」且在折叠组里，也不可靠。
  await browser("eval", "(()=>{localStorage.clear();sessionStorage.clear();return 1})()");
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 1200));
  const headBefore = await evaluate("document.body.innerText.replace(/\\s+/g,'|').slice(0,40)");
  await browser(
    "eval",
    "(()=>{window.dispatchEvent(new CustomEvent('knowflick:notification-action',{detail:'review'}));return 1})()",
  );
  await new Promise((r) => setTimeout(r, 1000));
  const headAfter = await evaluate("document.body.innerText.replace(/\\s+/g,'|').slice(0,40)");
  assert.ok(headAfter.includes("温故复习"), `点通知后应进入复盘页，实际首行：${headAfter}`);
  assert.ok(!headBefore.includes("温故复习"), `点通知前后应有变化，实际前：${headBefore}`);
  await browser(
    "eval",
    "(()=>{window.dispatchEvent(new CustomEvent('knowflick:notification-action',{detail:'dismiss'}));return 1})()",
  );
  await new Promise((r) => setTimeout(r, 1000));
  const headDismiss = await evaluate("document.body.innerText.replace(/\\s+/g,'|').slice(0,40)");
  assert.ok(headDismiss.includes("温故复习"), "关闭通知不应把页面切走");
  pass(18, "通知点击跳复盘页、关闭不导航");

  console.log("\nUsability journey smoke: 18 checks passed.");
} finally {
  await browser("close").catch(() => {});
}

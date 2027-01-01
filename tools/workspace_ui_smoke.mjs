#!/usr/bin/env node
/**
 * Browser UI regression for the KnowFlick workspace against the same React entry
 * the desktop client renders. Requires an already-running Vite dev server
 * (KNOWFLICK_UI_URL, default http://localhost:1420) and agent-browser.
 *
 * Uses a dedicated browser session; it only clears that session's own storage and
 * never touches the desktop library under Application Support.
 */
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import assert from "node:assert/strict";

const exec = promisify(execFile);
const session = "knowflick-workspace-regression";
const url = process.env.KNOWFLICK_UI_URL || "http://localhost:1420";

async function browser(...args) {
  const { stdout } = await exec("agent-browser", ["--session", session, ...args], { timeout: 20000 });
  return stdout.trim();
}
async function evaluate(code) {
  const out = await browser("eval", `JSON.stringify(${code})`);
  const parsed = JSON.parse(out);
  return typeof parsed === "string" ? JSON.parse(parsed) : parsed;
}
// 等待预算按「慢机器也能画完」定，不按本机速度定。
//
// 原先 30×100ms＝3 秒：本机够用，CI 的共享 runner 上首屏 React 还没挂载完就
// 报 "three desktop panes render" 失败。断言本身没变——只是别把「机器慢」
// 判成「功能坏了」。真的坏了仍然会在这 10 秒后报红。
async function check(expression, label) {
  for (let n = 0; n < 100; n++) {
    if (await evaluate(expression)) {
      console.log(`PASS ${label}`);
      return;
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  assert.fail(label);
}
async function setViewport(width, height) {
  await browser("set", "viewport", String(width), String(height));
  // 无头浏览器在页面被判为 hidden 时只改 innerWidth、不发 resize；React 的订阅
  // 就收不到。补一次事件（真机上系统自己会发），否则断言测的是上一帧。
  await browser("eval", 'window.dispatchEvent(new Event("resize")); true');
}

async function clickButton(text) {
  await browser(
    "eval",
    `(()=>{const b=[...document.querySelectorAll('button')].find(x=>x.textContent.trim().includes(${JSON.stringify(
      text
    )}));if(!b)throw new Error('missing button');b.click();return true})()`
  );
}
async function goApp(text) {
  await clickButton("应用");
  await new Promise((r) => setTimeout(r, 250));
  await browser(
    "eval",
    `(()=>{const c=[...document.querySelectorAll('.ws-app-card')].find(x=>x.textContent.trim().includes(${JSON.stringify(
      text
    )}));if(!c)throw new Error('missing app card: ' + ${JSON.stringify(text)});c.click();return true})()`
  );
  await new Promise((r) => setTimeout(r, 250));
}

// 真实点击「列表第一行」这件事在 CI 上被判成「被 <ul> 遮住」，而本机怎么跑都点得到。
// 断言不该靠猜：失败时先把现场（矩形、视口、该点最上层元素、下拉是否展开）打出来，
// 让下一次红自己说明原因，而不是再猜一轮。
async function clickFirstEntry() {
  const probe = () =>
    evaluate(
      `(()=>{const el=document.querySelector(".ws-entry");if(!el)return {found:false};
        const r=el.getBoundingClientRect();
        const at=document.elementFromPoint(r.left+r.width/2, r.top+r.height/2);
        const list=document.querySelector(".ws-entries");
        return {found:true, rect:[Math.round(r.x),Math.round(r.y),Math.round(r.width),Math.round(r.height)],
          vw:innerWidth, vh:innerHeight, at: at ? at.tagName + "." + (at.className || "(no-class)") : null,
          history: !!document.querySelector(".ws-search-history"),
          historyItems: document.querySelectorAll(".ws-search-history li").length,
          entries: document.querySelectorAll(".ws-entry").length,
          scrollTop: list ? list.scrollTop : null};})()`
    );
  const before = await probe();
  try {
    await browser("scrollintoview", ".ws-entry");
    await browser("click", ".ws-entry");
  } catch (error) {
    console.error(`ENTRY_CLICK_FAILED before=${JSON.stringify(before)} after=${JSON.stringify(await probe())}`);
    console.error(String(error).split("\n")[0]);
    throw error;
  }
}
// 清空搜索框不能靠 `fill` + 空字符串。
//
// 某些 agent-browser 版本对「设为空」不派发 input 事件：DOM 的 value 变成空了，
// React 的受控状态却还留着上一个关键词。接下来那一下失焦就把**旧词**记进「最近搜索」，
// 下次聚焦时下拉冒出来盖住列表——真实点击列表行会命中下拉的 <ul>，用户看到的是
// 「点了没反应」。中间「点全部知识后列表又有内容」会掩盖这一切（切视图会清查询）。
// 这里用原生 setter 明确清一次，并断言筛选**真的**解除了。
async function clearSearch() {
  await browser(
    "eval",
    "(()=>{const el=document.querySelector('.ws-search input');if(!el)throw new Error('missing search box');const setter=Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype,'value').set;el.focus();setter.call(el,'');el.dispatchEvent(new Event('input',{bubbles:true}));return true})()"
  );
  await check(
    'document.querySelector(".ws-search input").value === "" && !document.body.innerText.includes("没有找到匹配内容")',
    "clearing the search box really releases the filter"
  );
}
try {
  // 固定视口（规格的桌面基准尺寸）。默认视口跟窗口一致，CI 的共享 runner 上高度
  // 只有 ~577px：列表与阅读区被折叠线切开，真实点击按坐标命中的就落到父容器上
  // （报的是「.ws-entry 被 <ul> 盖住」——不是元素没了，是它有一部分在视口外）。
  // 后面的窄窗用例自己会把视口调到 900 再调回来，不受影响。
  await setViewport(1040, 760);
  await browser("open", url);
  await browser("eval", "localStorage.clear();sessionStorage.clear()");
  await browser("open", url);

  await check('document.querySelectorAll("[data-workspace-pane]").length === 3', "three desktop panes render");
  await check(
    'getComputedStyle(document.querySelector(".ws")).gridTemplateColumns.split(" ").length === 3',
    "grid resolves to three columns"
  );
  await check(
    'parseFloat(getComputedStyle(document.querySelector(".ws")).fontSize) >= 12 && parseFloat(getComputedStyle(document.querySelector(".ws-prose")||document.body).fontSize) >= 14',
    "base type is at least 12px"
  );
  await check('document.documentElement.scrollWidth <= innerWidth', "no horizontal page overflow");

  // Capture
  await browser("click", ".ws-capture");
  await check('!!document.querySelector("dialog[open]")', "capture opens as an in-window dialog");
  await browser("fill", '.ws-dialog input[type="text"]', "界面回归记录");
  await browser("fill", '.ws-dialog textarea', "原始素材包含中文检索关键词：记忆。用于验证正文编辑与刷新后的持久化。");
  await browser("click", '.ws-dialog button[type="submit"]');
  await check('document.querySelector(".ws-reader h1")?.textContent === "界面回归记录"', "capture lands in the reader");

  // Edit + reload persistence
  await browser("click", '[aria-label="编辑"]');
  await browser("fill", '.ws-editor textarea[aria-label="正文"]', "修改后的正文：记忆与知识管理，刷新后仍然存在。");
  await browser("click", '.ws-editor button[type="submit"]');
  await check('document.body.innerText.includes("修改已保存")', "editor save is reachable and reports success");
  await browser("open", url);
  await check('document.querySelector(".ws-prose")?.textContent.includes("修改后的正文")', "edited body survives reload");

  // 语音转写入口存在；插件默认关闭时**不可用，但必须可被发现**。
  //
  // 钉的是侧栏「记录方式」里的那个入口——顶栏曾有一个调同一函数的重复入口，
  // 已删（见 UI_CONSOLIDATION「顶栏」一节）；这里锁的是**行为**不是位置：
  // 以前断言 `.disabled === true`——那是「禁用」这个具体写法。禁用按钮不接收
  // 焦点、不派发鼠标事件，键盘用户 Tab 不到、鼠标点了没反应，连 title 都看不到：
  // 界面上多出一个没人知道为什么灰掉的入口。现在是 aria-disabled：仍可聚焦，
  // 点了会说明原因与下一步。
  await check('!document.querySelector(".ws-record-menu")', "secondary record modes start collapsed");
  await browser("click", ".ws-capture-more");
  await check('!!document.querySelector(\'[aria-label="导入音频转写"]\')', "capture modes expose the speech entry");
  await check(
    'document.querySelector(\'[aria-label="导入音频转写"]\').getAttribute("aria-disabled") === "true" && document.querySelector(\'[aria-label="导入音频转写"]\').title.includes("插件未启用")',
    "speech entry is unavailable while its plugin is off"
  );

  // 不可用也要能被键盘发现：Tab 能走到它（禁用按钮就做不到）
  await check(
    '(()=>{const el=document.querySelector(\'[aria-label="导入音频转写"]\');el.focus();return document.activeElement===el})()',
    "unavailable speech entry is still reachable by keyboard"
  );
  // 激活它要说清楚原因和下一步，而不是静默无反应
  await browser("eval", "(()=>{document.querySelector('[aria-label=\"导入音频转写\"]').click();return true})()");
  await new Promise((r) => setTimeout(r, 400));
  await check(
    'document.body.innerText.includes("插件未启用") && document.body.innerText.includes("功能模块与官方插件")',
    "activating the unavailable entry explains why and what to do"
  );

  // Material -> card
  await clickButton("保存为知识卡");
  await check(
    'JSON.parse(localStorage.getItem("knowflick.workspace.v1")).cards.some(c=>c.materialId && c.headline.includes("界面回归记录"))',
    "material converts into a linked card"
  );
  await browser("click", '[aria-label="收藏此卡片"]');
  await check(
    'JSON.parse(localStorage.getItem("knowflick.workspace.v1")).cards[0].isFavorite === true',
    "favorite persists"
  );

  // Search
  await browser("fill", '[aria-label="搜索知识库"]', "记忆");
  await check('document.querySelectorAll(".ws-entry").length === 1', "two-character Chinese search matches");
  await browser("eval", '(()=>{const input=document.querySelector("[aria-label=\\"搜索知识库\\"]");input.dispatchEvent(new KeyboardEvent("keydown",{key:"Enter",bubbles:true}));return true})()');
  await check('JSON.parse(localStorage.getItem("knowflick.searchHistory.v1")||"[]")[0] === "记忆"', "submitted search is saved locally");
  await check('document.querySelector(".ws-search-history")?.innerText.includes("记忆")', "recent searches appear below the search box");
  await browser("open", url);
  await check('JSON.parse(localStorage.getItem("knowflick.searchHistory.v1")||"[]")[0] === "记忆"', "search history survives reload");
  await browser("click", '[aria-label="搜索知识库"]');
  await check('document.querySelector(".ws-search-history")?.innerText.includes("记忆")', "saved search history reopens from the search box");
  // 「清空最近搜索」现在走应用内确认框（不可撤销）。
  await browser(
    "eval",
    "(()=>{const b=document.querySelector('.ws-search-history-head button');if(!b)return 'NO_BUTTON';b.click();return 'clicked'})()"
  );
  await new Promise((r) => setTimeout(r, 250));
  await check("!!document.querySelector('dialog[data-dialog=\"confirm\"]')", "清空最近搜索前弹了应用内确认（不可逆动作不静默执行）");
  await check("(()=>{const t=document.querySelector('dialog[data-dialog=\"confirm\"]')?.textContent||'';return t.includes('无法恢复')})()", "确认文案说明清空后无法恢复");
  await browser("eval", "document.querySelector('dialog[data-dialog=\"confirm\"] [data-dialog-action=\"confirm\"]')?.click()");
  await new Promise((r) => setTimeout(r, 250));
  await check('JSON.parse(localStorage.getItem("knowflick.searchHistory.v1")||"[]").length === 0', "recent searches can be cleared");
  // 清空之后重新聚焦搜索框，最近搜索不该又冒出来。
  //
  // 为什么这条要单独钉：首屏读取是异步的，迟到的加载曾经把已经清空的历史写回去，
  // 界面上的下拉又盖住下面的列表——点列表行会命中下拉的 <ul>，用户看到的是
  // 「点了没反应」。CI（慢机器）上稳定复现，本机（快）从来没有。
  await browser("click", '[aria-label="搜索知识库"]');
  await check('!document.querySelector(".ws-search-history")', "cleared recent searches stay cleared after refocus");
  await browser("fill", '[aria-label="搜索知识库"]', "不匹配的词语");
  await check('document.body.innerText.includes("没有找到匹配内容")', "honest no-results state");
  await clearSearch();

  // Archive round trip
  await browser("click", '.ws-nav-row[aria-current="page"]');
  await clickButton("知识库");
  await check('document.querySelectorAll(".ws-entry").length >= 1', "library lists the new card");
  await browser("fill", '[aria-label="搜索知识库"]', "界面回归");
  // 最近搜索已经清空，这里不该有下拉盖住列表。它一旦出现，真实点击会命中下拉的 <ul>，
  // 报的是「元素被 <ul> 遮住」——离真正的原因（旧关键词被失焦记进历史）很远。
  await check('!document.querySelector(".ws-search-history")', "no recent-search dropdown covers the list while searching");
  await clickFirstEntry();
  const archiveLabel = await evaluate(
    '(document.querySelector(\'[aria-label="归档素材"]\')||document.querySelector(\'[aria-label="移回收件箱"]\'))?.getAttribute("aria-label") ?? ""'
  );
  if (archiveLabel.includes("归档")) {
    await browser("click", '[aria-label="归档素材"]');
    await check('document.body.innerText.includes("已归档")', "archiving reports where the material went");
  }
  await clearSearch();

  // Settings: three appearance options and module toggle
  await clickButton("设置");
  await check('!!document.querySelector(\'[data-page="settings"]\')', "settings page renders");
  const options = await evaluate(
    '[...document.querySelectorAll(\'[data-group="appearance"] select option\')].map(o=>o.textContent.trim())'
  );
  assert.deepEqual(options, ["跟随系统", "浅色", "深色"], "appearance has exactly three options");
  console.log("PASS appearance offers exactly three options");
  // 操作音效开关：跨端共享设置，工作台此前只存不用、也没有入口
  await check('!!document.querySelector(\'[aria-label="操作音效"]\')', "设置页有操作音效开关");
  await browser("eval", "(() => { const el = document.querySelector('[aria-label=\"操作音效\"]'); if (el) el.click(); return !!el; })()");
  await new Promise((r) => setTimeout(r, 250));
  await check(
    "document.querySelector('[aria-label=\"操作音效\"]').checked === false",
    "音效开关可以关掉"
  );
  await browser("select", '[data-group="appearance"] select', "DARK");
  // 温故复习现在是 official-review-fsrs 插件，用它的稳定选择器点名，别落到插件矩阵第一行
  await browser("check", '[data-plugin-toggle="official-review-fsrs"]');
  await browser("click", ".ws-settings-foot button[type=submit]");
  await check('document.body.innerText.includes("设置已成功保存")', "settings save is reachable and reports success");
  // 开关必须真的落盘，只改界面不改设置等于没接
  await check(
    "JSON.parse(JSON.parse(localStorage.getItem('knowflick.workspace.v1')).settings).soundEffectsEnabled === false",
    "音效开关写入设置"
  );
  await check('document.querySelector(".ws").dataset.appearance === "dark"', "dark theme applies immediately");
  await browser("open", url);
  await check(
    'document.querySelector(".ws").dataset.appearance === "dark" && document.body.innerText.includes("温故复习")',
    "dark theme and review module survive reload"
  );

  // Failure path keeps the draft
  await browser("click", ".ws-capture");
  await browser("fill", ".ws-dialog textarea", "失败时应保留这段草稿");
  await browser(
    "eval",
    'window.__smokeSetItem=Storage.prototype.setItem;Storage.prototype.setItem=function(){throw new Error("验收模拟：磁盘空间不足")};'
  );
  await browser("click", '.ws-dialog button[type="submit"]');
  await check(
    'document.querySelector("dialog[open] [role=alert]")?.textContent.includes("磁盘空间不足") && document.querySelector(".ws-dialog textarea").value.includes("保留这段草稿")',
    "save failure keeps the draft and shows the reason"
  );
  await browser("eval", "Storage.prototype.setItem=window.__smokeSetItem");
  await browser("press", "Escape");
  await check('!document.querySelector("dialog[open]")', "Escape closes capture");

  await browser("click", '[aria-label="收起导航栏"]');
  await browser("click", '[aria-label="收起内容列表"]');
  await check('getComputedStyle(document.querySelector(".ws-list")).display === "none" && getComputedStyle(document.querySelector(".ws-nav")).visibility === "hidden"', "both panes can collapse independently");
  await browser("open", url);
  await check('document.querySelector(".ws")?.dataset.nav === "collapsed" && document.querySelector(".ws").dataset.list === "collapsed"', "both collapse preferences survive reload");
  await browser("focus", '[aria-label="展开内容列表"]');
  await browser("press", "Control+k");
  await check('document.querySelector(".ws").dataset.list === "expanded" && document.activeElement?.getAttribute("aria-label") === "搜索知识库"', "search reveals the collapsed list and focuses the input");
  await browser("click", '[aria-label="展开导航栏"]');
  await setViewport(560, 760);
  // 视口切换与 React 的 resize 订阅是异步的：先等紧凑布局真的生效再断言，
  // 否则拿到的是上一帧的三栏状态（这一条曾经因此假红过）。
  await check('document.querySelector(".ws").dataset.compact === ""', "narrow window switches to the single-pane layout");
  await check(
    `(() => { const list = getComputedStyle(document.querySelector(".ws-list")).display !== "none"; const reader = getComputedStyle(document.querySelector(".ws-reader")).display !== "none"; return list !== reader; })()`,
    "compact windows show exactly one of list or reader"
  );
  await browser("eval", `(() => {
    window.__compactPrev = getComputedStyle(document.querySelector(".ws-list")).display !== "none" ? "list" : "reader";
    document.querySelector('.ws-pane-controls button[aria-controls="workspace-list"]').click();
    return true;
  })()`);
  await check(
    `(() => { const now = getComputedStyle(document.querySelector(".ws-list")).display !== "none" ? "list" : "reader"; return now !== window.__compactPrev; })()`,
    "compact windows can switch between list and reader"
  );
  // Narrow window collapses the nav instead of squeezing three panes
  await setViewport(900, 760);
  // `check` 会轮询等待，`evaluate` 只读一次——这里要读**已渲染**的状态，
  // 所以先用 check 等到「导航已落定为收起或浮层」，再按实际状态决定要不要点。
  await check(
    '["collapsed", "overlay"].includes(document.querySelector(".ws")?.dataset.nav)',
    "narrow window settles the navigation state"
  );
  if (await evaluate('document.querySelector(".ws").dataset.nav === "overlay"')) {
    await browser("click", '[aria-label="收起导航栏"]');
  }
  await check('document.querySelector(".ws").dataset.nav === "collapsed"', "navigation returns to collapsed before the narrow-window check");

  await browser("screenshot");
  await check(
    'getComputedStyle(document.querySelector(".ws-nav")).visibility === "hidden"',
    "narrow window collapses the navigation"
  );
  await browser("click", '[aria-label="展开导航栏"]');
  await check('document.querySelector(".ws").dataset.nav === "overlay"', "navigation can be reopened on narrow windows");
  await browser("press", "Escape");
  await check('document.querySelector(".ws").dataset.nav === "collapsed" && document.activeElement?.getAttribute("aria-label") === "展开导航栏"', "Escape closes the overlay and returns focus to its toggle");
  await setViewport(1040, 760);
  await check('document.querySelector(".ws").dataset.nav === "expanded" && document.querySelector(".ws").dataset.list === "expanded"', "compact controls leave the wide-window preferences intact");

  // 归档的语义：处理完了 ≠ 讨厌这个来源。
  // 归档曾被写成 dismissed，而来源洞察把 dismissed 当负面信号降权——
  // 于是用户只是归档了一份邮件，这个发件人就被降权了。
  await check(
    `(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1'));
      const m = (raw.materials || []).find(x => x.inboxStatus !== 'inbox');
      return !!m && m.inboxStatus === 'processed'; })()`,
    "归档用 processed 而不是 dismissed（处理完 ≠ 讨厌来源）"
  );
  await check(
    "!document.body.innerText.includes('素材已归档')",
    "归档后不谎称状态名（归档≠忽略）"
  );

  // 订阅来源在收件箱里要认得出来（否则「来源」只是入口，不是可用的维度）
  await browser("eval", `(() => {
    const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}');
    const now = Date.now();
    raw.materials = (raw.materials || []).concat([1, 2].map(i => ({
      id: 'sub-src-' + i, sourceType: 'web', title: '订阅文章 ' + i,
      sourceUrl: 'https://feed.example.com/p' + i, rawText: '订阅正文 ' + i,
      contentHash: '', metadataJson: JSON.stringify({ subscriptionId: 'sub-1' }),
      inboxStatus: 'inbox', createdAt: now - i * 1000, updatedAt: now - i * 1000,
    })));
    localStorage.setItem('knowflick.workspace.v1', JSON.stringify(raw));
    return true;
  })()`);
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 800));
  await clickButton("收件箱");
  await new Promise((r) => setTimeout(r, 500));
  await check(
    "[...document.querySelectorAll('.ws-entry-source')].some(e => e.textContent.includes('订阅'))",
    "收件箱能认出订阅来源"
  );
  await check(
    "[...document.querySelectorAll('button')].some(b => b.textContent.trim() === '订阅')",
    "能按订阅来源筛选"
  );
  // 筛出来还要能处理：订阅会持续进货，不能只筛不整理
  await browser("click", '[aria-label="筛选"]');
  await check('document.querySelector(\'[aria-label="筛选"]\')?.getAttribute("aria-expanded") === "true"', "filter popover opens");
  await browser("eval", `(() => {
    const tab = [...document.querySelectorAll('.ws-filter-tabs button')].find(b => b.textContent.trim() === '订阅');
    if (tab) tab.click();
    return !!tab;
  })()`);
  await browser("press", "Escape");
  await new Promise((r) => setTimeout(r, 400));
  await browser("eval", "(() => { const r = [...document.querySelectorAll('.ws-entry')][0]; if (r) r.dispatchEvent(new MouseEvent('click', { bubbles: true, ctrlKey: true })); return true; })()");
  await new Promise((r) => setTimeout(r, 350));
  await browser("eval", "(() => { const r = [...document.querySelectorAll('.ws-entry')][1]; if (r) r.dispatchEvent(new MouseEvent('click', { bubbles: true, metaKey: true })); return true; })()");
  await new Promise((r) => setTimeout(r, 400));
  await check("!!document.querySelector('[aria-label=\"批量操作\"]')", "多选订阅素材也出现批量栏");
  await check(
    "[...document.querySelectorAll('button')].some(b => b.textContent.includes('归档'))",
    "订阅素材可批量归档"
  );
  await check('!!document.querySelector(\'[aria-label="导出选中内容"]\')', "多选后可导出选中内容");
  // 导出走浏览器下载，这里只验证点击不抛错并有回执
  await browser("eval", "window.__kfExportError = null; window.addEventListener('error', e => { window.__kfExportError = String(e.message); }); true");
  await browser("eval", "(document.querySelector('[aria-label=\"导出选中内容\"]')||{}).click?.(); true");
  await new Promise((r) => setTimeout(r, 700));
  await check("window.__kfExportError === null", "导出选中不抛错");
  await check("document.body.innerText.includes('已导出')", "导出选中给出回执");
  const inboxBefore = await evaluate(
    "((JSON.parse(localStorage.getItem('knowflick.workspace.v1')||'{}').materials)||[]).filter(m=>m.inboxStatus==='inbox').length"
  );
  await browser("eval", "(document.querySelector('[aria-label=\"批量归档素材\"]')||{}).click?.(); true");
  await new Promise((r) => setTimeout(r, 700));
  await check(
    `((JSON.parse(localStorage.getItem('knowflick.workspace.v1')||'{}').materials)||[]).filter(m=>m.inboxStatus==='inbox').length < ${inboxBefore}`,
    "批量归档真的改了状态"
  );
  await check("document.body.innerText.includes('已归档')", "批量归档有回执");
  await check(
    "!document.querySelector('[aria-label=\"批量操作\"]')",
    "归档后批量栏收起"
  );

  // 批量操作：⌘/Ctrl 多选后可一次打标
  // 先补第二张卡——只靠前面流程产出一张，带条件的分支会永远不执行，
  // 断言就成了摆设。
  await browser("eval", `(() => {
    const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}');
    const cards = raw.cards || [];
    if (cards.length < 2) {
      const base = cards[0] || {};
      cards.push(JSON.parse(JSON.stringify({
        ...base, id: 'batch-seed-2', headline: '批量回归用卡片',
        summary: 's', details: '用于验证批量操作', isFavorite: false,
        favoritedAt: null, seenAt: null, lastReviewedAt: null, reviewCount: 0,
      })));
    }
    raw.cards = cards;
    localStorage.setItem('knowflick.workspace.v1', JSON.stringify(raw));
    return cards.length;
  })()`);
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 800));
  await clickButton("知识库");
  await browser("click", '[aria-label="筛选"]');
  await browser("eval", `(() => {
    const tab = [...document.querySelectorAll('.ws-filter-tabs button')].find(b => b.textContent.trim() === '知识卡');
    if (tab) tab.click();
    return !!tab;
  })()`);
  await browser("press", "Escape");
  await new Promise((r) => setTimeout(r, 400));
  await check('document.querySelectorAll(".ws-entry").length >= 2', "至少有两张卡片可选");
  // 两次点击分开发：选中态变化会让列表重渲染，连着 dispatch 会打到同一批旧节点。
  await browser("eval", `(() => {
    const rows = [...document.querySelectorAll('.ws-entry')];
    rows[0].dispatchEvent(new MouseEvent('click', { bubbles: true, ctrlKey: true }));
    return true;
  })()`);
  await new Promise((r) => setTimeout(r, 350));
  await browser("eval", `(() => {
    const rows = [...document.querySelectorAll('.ws-entry')];
    rows[1].dispatchEvent(new MouseEvent('click', { bubbles: true, metaKey: true }));
    return true;
  })()`);
  await new Promise((r) => setTimeout(r, 400));
  await check('!!document.querySelector(\'[aria-label="批量操作"]\')', "多选后出现批量操作栏");
  await check('!!document.querySelector(\'[aria-label="导出选中内容"]\')', "选卡片时也能导出选中");
  await check(
    "document.querySelectorAll('.ws-entry[data-picked=\"true\"]').length === 2",
    "被勾选的行有可见标记"
  );
  await check(
    'document.querySelector(\'[data-batch-count]\')?.textContent.includes("2")',
    "批量栏显示已选数量"
  );
  // 多选不能妨碍单选阅读：读区应仍然显示最后点的那张
  await check(
    '!!document.querySelector(".ws-reader h1")',
    "多选时阅读区仍显示内容"
  );
  // 设分类用界面内输入，不用原生 prompt（样式割裂且挡列表）
  await check(
    '!document.querySelector(\'input[aria-label="统一分类名称"]\')',
    "批量栏默认不显示分类输入"
  );
  await browser("eval", "(document.querySelector('[aria-label=\"设置统一分类\"]')||{}).click?.(); true");
  await new Promise((r) => setTimeout(r, 300));
  await check(
    '!!document.querySelector(\'input[aria-label="统一分类名称"]\')',
    "点设分类后出现输入框"
  );
  await browser("fill", 'input[aria-label="统一分类名称"]', "批量归类");
  await browser("press", "Enter");
  await new Promise((r) => setTimeout(r, 700));
  await check(
    `((JSON.parse(localStorage.getItem('knowflick.workspace.v1')||'{}').cards)||[]).filter(c => c.category === "批量归类").length >= 2`,
    "回车即应用分类到所有选中卡片"
  );

  // 再多选一张，验证「标记已复习」作用于全部选中项
  await browser("eval", `(() => {
    const rows = [...document.querySelectorAll('.ws-entry')];
    rows[0].dispatchEvent(new MouseEvent('click', { bubbles: true, ctrlKey: true }));
    return true;
  })()`);
  await new Promise((r) => setTimeout(r, 350));
  await browser("eval", `(() => {
    const rows = [...document.querySelectorAll('.ws-entry')];
    rows[1].dispatchEvent(new MouseEvent('click', { bubbles: true, metaKey: true }));
    return true;
  })()`);
  await new Promise((r) => setTimeout(r, 350));
  await check(
    'document.querySelector(\'[data-batch-count]\')?.textContent.includes("2")',
    "重新多选两张以验证批量打标"
  );
  await browser("eval", "(document.querySelector('[aria-label=\"标记为已复习\"]')||{}).click?.(); true");
  await new Promise((r) => setTimeout(r, 700));
  await check(
    `((JSON.parse(localStorage.getItem('knowflick.workspace.v1')||'{}').cards)||[]).filter(c => (c.seenAt||null) !== null).length >= 2`,
    "批量打标写回所有选中卡片"
  );

  // 键盘用户也能多选：Shift+方向键做范围选择（多选不能只靠鼠标）。
  // 直接派发带 shiftKey 的 KeyboardEvent：agent-browser 对组合键的实现不稳定，
  // 这里要验证的是应用自己的处理器。
  // 先清状态：焦点若落在输入框，处理器会因「正在输入」提前返回；对话框开着也会整段忽略。
  await browser("eval", `(() => {
    const dialog = document.querySelector('dialog[open]');
    if (dialog && typeof dialog.close === 'function') dialog.close();
    const el = document.activeElement;
    if (el && el !== document.body) el.blur();
    document.querySelector('.ws-entry')?.focus();
    return !document.querySelector('dialog[open]');
  })()`);
  await new Promise((r) => setTimeout(r, 250));
  await browser("eval", `(() => {
    const target = document.querySelector('.ws-entry');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', shiftKey: true, bubbles: true }));
    target.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', shiftKey: true, bubbles: true }));
    return true;
  })()`);
  // 已经在最后一行时 ArrowDown 无法再下移，范围起止会重合成一项（这是正确行为：
  // 不能越过末尾扩展）。所以先回退到第一行，再用 Shift+方向键拉一个范围。
  await browser("eval", `(() => {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }));
    return true;
  })()`);
  await new Promise((r) => setTimeout(r, 300));
  await browser("eval", `(() => {
    const target = document.querySelector('.ws-entry');
    target.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', shiftKey: true, bubbles: true }));
    return true;
  })()`);
  await new Promise((r) => setTimeout(r, 400));
  await check(
    'document.querySelectorAll(\'.ws-entry[data-picked="true"]\').length >= 2',
    "Shift+方向键可选多行"
  );
  // 顺带锁住：在最后一行时 Shift+方向键不会扩展出范围（不能越过末尾）
  await check(
    'document.querySelectorAll(\'.ws-entry[data-picked="true"]\').length < 3',
    "范围选择不会越过列表末尾"
  );

  // 普通点击应退出多选，不留看不见的待处理选择
  await browser("eval", `(() => {
    const row = document.querySelector('.ws-entry');
    if (row) row.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    return true;
  })()`);
  await new Promise((r) => setTimeout(r, 350));
  await check('!document.querySelector(\'[aria-label="批量操作"]\')', "普通点击退出批量选择");

  // 知识卡删除：两步确认（第一下只提示，第二下才删），且素材不受影响
  await clickButton("知识库");
  // 按卡片标题定位，避免选到素材（素材只有归档，没有删除）
  // 用「知识卡」筛选把素材排除掉，确保选中的是卡片
  await browser("click", '[aria-label="筛选"]');
  await browser("eval", `(() => {
    const tab = [...document.querySelectorAll('.ws-filter-tabs button')].find(b => b.textContent.trim() === '知识卡');
    if (tab) tab.click();
    return !!tab;
  })()`);
  await browser("press", "Escape");
  await new Promise((r) => setTimeout(r, 400));
  await browser("eval", "(document.querySelector('.ws-entry')||{}).click?.(); true");
  await new Promise((r) => setTimeout(r, 400));
  await check('!!document.querySelector(\'[aria-label="删除这张卡片"]\')', "card reader offers a delete action");
  // 基线用持久化的卡片条数：DOM 行数受筛选与提示重渲染影响，两者口径不同。
  const storedCardsBefore = await evaluate(
    "((JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}').cards) || []).length"
  );
  assert.ok(storedCardsBefore > 0, "库里应当有卡片可删");
  await browser("eval", "(() => { const b = document.querySelector('[aria-label=\"删除这张卡片\"]'); if (b) b.click(); return !!b; })()");
  await check('!!document.querySelector(\'[aria-label="确认删除这张卡片"]\')', "deleting a card asks for confirmation");
  await check(
    `((JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}').cards) || []).length === ${storedCardsBefore}`,
    "first click does not delete anything"
  );
  await new Promise((r) => setTimeout(r, 250));
  // 用 DOM 直接触发：按钮会因 label 变化重渲染，自动化点击容易落到旧节点上。
  await browser("eval", "(() => { const b = document.querySelector('[aria-label=\"确认删除这张卡片\"]'); if (b) b.click(); return !!b; })()");
  await new Promise((r) => setTimeout(r, 600));
  await check(
    `(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}');
      return (raw.cards || []).length === ${storedCardsBefore - 1}; })()`,
    "confirmed delete removes exactly one card"
  );
  await check('document.body.innerText.includes("已删除知识卡")', "delete reports what happened");
  await clearSearch();

  // 笔记转知识卡：通过顶栏「记录 ▾」菜单打开
  await browser("click", ".ws-capture-more");
  await check('!!document.querySelector(\'[aria-label="笔记转知识卡"]\')', "有「笔记转知识卡」入口");
  await browser("press", "Escape");
  await browser("eval", `(() => {
    const input = document.querySelector('input[data-role=notes-to-cards]');
    if (!input) return 'NO_INPUT';
    const dt = new DataTransfer();
    dt.items.add(new File(['## 复购率比拉新重要\\n\\n获取成本远高于维护成本。\\n\\n## 小团队更要自动化\\n\\n人手少时浪费被放大。'], '笔记.md', { type: 'text/markdown' }));
    input.files = dt.files;
    input.dispatchEvent(new Event('change', { bubbles: true }));
    return true;
  })()`);
  await new Promise((r) => setTimeout(r, 900));
  await check(
    "((JSON.parse(localStorage.getItem('knowflick.workspace.v1')||'{}').cards)||[]).length >= 2",
    "笔记被拆成多张知识卡"
  );
  await check(
    "((JSON.parse(localStorage.getItem('knowflick.workspace.v1')||'{}').cards)||[]).some(c => c.headline.includes('复购率'))",
    "卡片标题来自笔记小节"
  );
  await check(
    "((JSON.parse(localStorage.getItem('knowflick.workspace.v1')||'{}').cards)||[]).every(c => c.source === 'imported')",
    "转出的卡片是可复习的导入卡"
  );

  // 搜索无结果时：文案说「清空筛选」，就必须有能点的入口
  await browser("eval", `(() => {
    const el = document.querySelector('.ws-search input');
    const set = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
    set.call(el, '绝对搜不到的词xyz');
    el.dispatchEvent(new Event('input', { bubbles: true }));
    return true;
  })()`);
  await new Promise((r) => setTimeout(r, 600));
  await check('document.querySelectorAll(".ws-entry").length === 0', "搜不到时列表为空");
  await check('!!document.querySelector(\'[data-action="clear-search"]\')', "无结果时有「清空搜索」入口");
  // 这个按钮同时清掉**关键词和标签**，文案必须两样都说到——
  // 只写「清空搜索」而实际把标签也清了，用户会以为标签还在。
  await check(
    '/搜索/.test(document.querySelector(\'[data-action="clear-search"]\').textContent) && /标签/.test(document.querySelector(\'[data-action="clear-search"]\').textContent)',
    "清空按钮的文案说清了它清掉搜索与标签两样",
  );
  await browser("eval", "(document.querySelector('[data-action=\"clear-search\"]')||{}).click?.(); true");
  await new Promise((r) => setTimeout(r, 600));
  await check('document.querySelectorAll(".ws-entry").length > 0', "点「清空搜索」后列表恢复");

  // 剪藏 → 知识卡：这是「来源」到「知识库」的转换，也是回溯链的起点。
  await browser("eval", `(() => {
    const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}');
    const now = Date.now();
    raw.materials = [...(raw.materials || []), {
      id: 'clip-mat-1', sourceType: 'web', title: '剪藏来的文章',
      sourceUrl: 'https://example.com/post', rawText: '这是从网页剪藏来的正文内容，用来验证转成知识卡。',
      contentHash: '', mediaPath: null, mediaSizeBytes: 0, metadataJson: '{}',
      inboxStatus: 'inbox', createdAt: now, updatedAt: now,
    }];
    localStorage.setItem('knowflick.workspace.v1', JSON.stringify(raw));
    return true;
  })()`);
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 900));
  await browser("eval", "(() => { const el = [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('收件箱')); if (el) el.click(); return !!el; })()");
  await new Promise((r) => setTimeout(r, 700));
  await browser("eval", "(() => { const e = [...document.querySelectorAll('.ws-entry')].find(x => x.textContent.includes('剪藏来的文章')); if (e) e.click(); return !!e; })()");
  await new Promise((r) => setTimeout(r, 700));
  await browser("eval", "(() => { const d = document.querySelector('[data-material-actions]'); if (d) d.open = true; const b = [...document.querySelectorAll('button')].find(x => x.textContent.includes('保存为知识卡')); if (b) { b.click(); return true; } return false; })()");
  await new Promise((r) => setTimeout(r, 1200));
  await check(
    "(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1')); const c = (raw.cards || []).find(x => x.materialId === 'clip-mat-1'); return !!c; })()",
    "剪藏素材转成了知识卡"
  );
  await check(
    "(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1')); const c = (raw.cards || []).find(x => x.materialId === 'clip-mat-1'); return !!c && c.links.some(l => l.url === 'https://example.com/post'); })()",
    "卡片带回原始来源链接"
  );
  await check(
    "(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1')); const m = (raw.materials || []).find(x => x.id === 'clip-mat-1'); return !!m && m.inboxStatus === 'processed'; })()",
    "素材标记为已处理（离开收件箱）"
  );
  await check(
    "(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1')); return (raw.materials || []).some(x => x.id === 'clip-mat-1'); })()",
    "原始素材仍可回溯（没被转走就删掉）"
  );
  // 连点两次「保存为知识卡」：去重靠 cards state，state 还没更新时会生成两张。
  await browser("eval", "(() => { const el = [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('收件箱')); if (el) el.click(); return !!el; })()");
  await new Promise((r) => setTimeout(r, 700));
  await browser("eval", "(() => { const e = [...document.querySelectorAll('.ws-entry')].find(x => x.textContent.includes('剪藏来的文章')); if (e) e.click(); return !!e; })()");
  await new Promise((r) => setTimeout(r, 700));
  await browser("eval", "(() => { const d = document.querySelector('[data-material-actions]'); if (d) d.open = true; const b = [...document.querySelectorAll('button')].find(x => x.textContent.includes('保存为知识卡')); if (b) { b.click(); b.click(); return true; } return false; })()");
  await new Promise((r) => setTimeout(r, 1500));
  await check(
    "(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1')); return (raw.cards || []).filter(x => x.materialId === 'clip-mat-1').length === 1; })()",
    "连点两次也不会多出一张卡"
  );

  // 同一素材再转一次：不该多出一张卡（去重靠 cards state，state 滞后时会失效）
  await browser("eval", "(() => { const el = [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('收件箱')); if (el) el.click(); return !!el; })()");
  await new Promise((r) => setTimeout(r, 700));
  await browser("eval", "(() => { const e = [...document.querySelectorAll('.ws-entry')].find(x => x.textContent.includes('剪藏来的文章')); if (e) e.click(); return !!e; })()");
  await new Promise((r) => setTimeout(r, 700));
  await browser("eval", "(() => { const d = document.querySelector('[data-material-actions]'); if (d) d.open = true; const b = [...document.querySelectorAll('button')].find(x => x.textContent.includes('保存为知识卡')); if (b) { b.click(); return true; } return false; })()");
  await new Promise((r) => setTimeout(r, 1200));
  await check(
    "(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1')); return (raw.cards || []).filter(x => x.materialId === 'clip-mat-1').length === 1; })()",
    "同一素材重复转不会多出一张卡"
  );

  // 知识测验：通过侧栏「应用」进入应用中心卡片墙即可到达。
  await clickButton("应用");
  await check(
    "[...document.querySelectorAll('.ws-app-card-title')].some(e => e.textContent.includes('知识测验'))",
    "应用中心有「知识测验」入口"
  );
  await goApp("知识测验");
  await check('!!document.querySelector(\'[data-page="quiz"]\')', "知识测验页渲染");
  await check(
    "document.body.innerText.includes('测验') || document.body.innerText.includes('共')",
    "测验页说明自己在做什么"
  );
  await check(
    "document.body.innerText.includes('不影响温故复习') || document.body.innerText.includes('随机')",
    "测验页说清它与复习的区别"
  );
  await setViewport(1040, 640);
  await new Promise((r) => setTimeout(r, 700));
  await browser("eval", "(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}'); raw.cards = []; localStorage.setItem('knowflick.workspace.v1', JSON.stringify(raw)); return true; })()");
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 900));
  await goApp("知识测验");
  // 等页面真正渲染完（重载后会先显示「正在加载…」）
  for (let i = 0; i < 20; i++) {
    await new Promise((r) => setTimeout(r, 300));
    const t = await evaluate("document.body.innerText");
    if (!t.includes("正在加载")) break;
  }
  const quizText = await evaluate("document.body.innerText");
  check(
    quizText.includes("还没有可以测验的知识卡"),
    "测验页空态说「没有可以测验的卡」，不混用复习的措辞",
  );
  check(
    !quizText.includes("今天没有到期的卡片"),
    "测验页空态不显示复习的措辞",
  );
  await setViewport(1040, 640);
  await new Promise((r) => setTimeout(r, 700));
  await check(
    "(() => { const q = [...document.querySelectorAll('.ws-nav-row')].find(r => r.textContent.includes('应用')); if (!q) return false; const b = q.getBoundingClientRect(); return b.bottom <= innerHeight && b.top >= 0; })()",
    "小窗口下「应用」仍然可见（主线入口不被滚动藏起来）"
  );
  await setViewport(1040, 760);
  await new Promise((r) => setTimeout(r, 500));
  // 测验的空态不能说「今天没有到期的卡片」——那是复习的语义。
  // 库里明明有卡，测验页这么写，用户会以为卡库是空的。
  await setViewport(1040, 760);
  await new Promise((r) => setTimeout(r, 500));

  // AI 出卡：ADR 第一版交付物里的「AI 出卡」此前只有「代码在那儿」的证据
  // （需要真实 API key）。这里**拦截 fetch 注入假模型响应**，验证整条链路：
  // 素材 → askModel → completeChat → cardsFromModelText → 落库 → 可回溯。
  await browser("eval", `(() => {
    const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}');
    const now = Date.now();
    raw.materials = [{ id: 'ai-mat-1', sourceType: 'manual', title: '待提炼的素材',
      sourceUrl: null, rawText: '复购率比拉新更重要，因为获取成本远高于维护成本。',
      contentHash: '', mediaPath: null, mediaSizeBytes: 0, metadataJson: '{}',
      inboxStatus: 'inbox', createdAt: now, updatedAt: now }];
    raw.cards = [];
    localStorage.setItem('knowflick.workspace.v1', JSON.stringify(raw));
    // 浏览器体验把 API key 放在 sessionStorage（桌面端走本机凭据文件）。
    // 不设的话「AI 提炼卡片」按钮会显示成「配置 AI」。
    sessionStorage.setItem('knowflick.workspace.key', 'sk-fake-for-test');
    return true;
  })()`);
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 900));
  // 假模型要在**页面加载之后**装：重载会清掉 window 上的覆盖。
  await browser("eval", `(() => {
    window.__kfAiCalls = [];
    const realFetch = window.fetch.bind(window);
    window.fetch = (input, init) => {
      const url = typeof input === 'string' ? input : (input && input.url) || '';
      const isChat = (url.indexOf('chat') >= 0 && url.indexOf('completions') >= 0)
        || (url.indexOf('v1') >= 0 && url.indexOf('messages') >= 0);
      if (isChat) {
        window.__kfAiCalls.push(url);
        const cards = [{ headline: '复购率优先', summary: '获取成本高于维护成本',
          details: '复购率比拉新更重要。获取一个新用户的成本远高于维护一个老用户，所以小团队应先把留存做扎实，再考虑扩大获客。'.repeat(2),
          searchKeywords: ['复购', '留存'] }];
        // 真实模型常带引用编号与 markdown 围栏——用这种响应验证解析层的健壮性。
        const NL = String.fromCharCode(10);
        const FENCE = String.fromCharCode(96, 96, 96);
        const content = '根据 [1] 的研究，提炼如下：' + NL + FENCE + 'json' + NL + JSON.stringify(cards) + NL + FENCE;
        return Promise.resolve(new Response(JSON.stringify({
          choices: [{ message: { content } }],
        }), { status: 200, headers: { 'Content-Type': 'application/json' } }));
      }
      return realFetch(input, init);
    };
    return true;
  })()`);
  await browser("eval", "(() => { const el = [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('收件箱')); if (el) el.click(); return !!el; })()");
  await new Promise((r) => setTimeout(r, 700));
  await browser("eval", "(() => { const e = [...document.querySelectorAll('.ws-entry')].find(x => x.textContent.includes('待提炼的素材')); if (e) e.click(); return !!e; })()");
  await new Promise((r) => setTimeout(r, 700));
  const aiClicked = await browser("eval", `(() => {
    const d = document.querySelector('[data-material-actions]');
    if (d) d.open = true;
    const b = [...document.querySelectorAll('button')].find(x => /AI 提炼卡片/.test(x.textContent));
    if (b) { b.click(); return 'clicked'; }
    return 'not-found';
  })()`);
  await new Promise((r) => setTimeout(r, 1500));
  await check(
    String(aiClicked).includes("clicked"),
    "素材页有「AI 提炼卡片」入口（配好 key 时）"
  );
  // AI 出卡是**两步**：先出预览让用户过目，确认后才落库（有意设计）。
  await check(
    "!!document.querySelector('[data-ai-preview]') || document.body.innerText.includes('确认保存')",
    "AI 出的卡先进预览，不直接落库"
  );
  await browser("eval", "(() => { const b = [...document.querySelectorAll('button')].find(x => x.textContent.includes('确认保存')); if (b) { b.click(); return true; } return false; })()");
  await new Promise((r) => setTimeout(r, 1200));

  // 假模型确实被调用过（否则上面几条可能是「本来就有卡」造成的假绿）
  await check(
    "(() => Array.isArray(window.__kfAiCalls) && window.__kfAiCalls.length > 0)()",
    "确实发出了模型请求（假端点被调用）"
  );
  await check(
    "(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1')); return (raw.cards || []).length > 0; })()",
    "AI 返回的卡片落进了库"
  );
  await check(
    "(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1')); const c = (raw.cards || [])[0]; return !!c && c.materialId === 'ai-mat-1'; })()",
    "AI 出的卡能回溯到原始素材"
  );
  await check(
    "(() => { const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1')); const c = (raw.cards || [])[0]; return !!c && c.headline === '复购率优先'; })()",
    "AI 返回的标题被采用"
  );

  // 统计：通过应用中心卡片墙进入
  await clickButton("应用");
  await check(
    "[...document.querySelectorAll('.ws-app-card-title')].some(e => e.textContent.includes('统计'))",
    "应用中心有统计入口"
  );
  await goApp("统计");
  await check('!!document.querySelector(\'[data-page="stats"]\')', "统计页渲染");
  await check(
    "document.body.innerText.includes('知识卡') && document.body.innerText.includes('素材')",
    "统计页展示卡片与素材的数量"
  );
  await check(
    "document.body.innerText.includes('待复习') || document.body.innerText.includes('到期')",
    "统计页展示待复习情况"
  );
  await check(
    "document.querySelectorAll('[data-stat]').length >= 4",
    "统计页至少四个指标块"
  );

  // 响应式：380×760（宿主最小窗宽）下，曾溢出的三页不能再有元素越界。
  // 2026-12-15 修：briefing header 的 3 个按钮 nowrap、创作台两列 240+184、设置表单 auto 列/两列字段。
  const noHorizontalOverflow = `(() => { const vw = innerWidth; if (document.documentElement.scrollWidth > vw) return false; for (const el of document.querySelectorAll("body *")) { const r = el.getBoundingClientRect(); if (r.width > 0 && r.height > 1 && r.right > vw + 1) return false; } return true; })()`;
  await setViewport(380, 760);
  await clickButton("设置");
  await check(noHorizontalOverflow, "settings fits a 380px window without horizontal overflow");
  await goApp("认知简报");
  await check(noHorizontalOverflow, "briefing fits a 380px window without horizontal overflow");
  await goApp("创作台");
  await check(noHorizontalOverflow, "creative fits a 380px window without horizontal overflow");
  await clickButton("收件箱");
  await check(noHorizontalOverflow, "收件箱 fits a 380px window without horizontal overflow");
  await clickButton("知识库");
  await check(noHorizontalOverflow, "知识库 fits a 380px window without horizontal overflow");
  await clickButton("应用");
  await check(noHorizontalOverflow, "应用 fits a 380px window without horizontal overflow");
  for (const label of ["知识问答", "产物库", "统计", "知识测验", "复盘", "我的记忆", "目标", "项目记忆"]) {
    await goApp(label);
    await check(noHorizontalOverflow, `${label} fits a 380px window without horizontal overflow`);
  }

  // 这句原来说「cargo tests」——Rust 壳已随 ADR-0042 删除，Go 才是唯一建库方，别再指向不存在的测试。
  console.log("UI smoke complete. 桌面侧 SQLite 行为由 Go 单测（internal/library）与原生窗口检查覆盖。");
} finally {
  await browser("close").catch(() => {});
}

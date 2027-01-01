#!/usr/bin/env node
/**
 * 品味与可用性门禁（taste & usability gate）。
 *
 * 与 workspace_ui_smoke.mjs 的分工：那个脚本验「功能能不能用」，这个验
 * 「看起来对不对、用起来顺不顺」——对比度、点击目标、焦点可见性、空状态、
 * 版式裁切、重复 CTA。都是可以用 DOM 计算判定的客观项，不靠肉眼。
 *
 * 需要运行中的 Vite（KNOWFLICK_UI_URL，默认 http://localhost:1420）与 agent-browser。
 * 自带独立浏览器会话，只清该会话 storage。
 */
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { readFile } from "node:fs/promises";
import assert from "node:assert/strict";

const exec = promisify(execFile);
const session = "knowflick-taste-gate";
const url = process.env.KNOWFLICK_UI_URL || "http://localhost:1420";
const sleep = ms => new Promise(r => setTimeout(r, ms));

/**
 * agent-browser 是否可用。
 *
 * 用包装后的 exec（promisify 过的），不是原始 execFile——原始的回调版
 * **不抛错**，await 只会等一个立即返回的 ChildProcess，于是这里永远返回 true，
 * 守卫形同虚设（CI 报 spawn agent-browser ENOENT 才发现）。
 */
async function hasAgentBrowser() {
  try {
    await exec("which", ["agent-browser"], { timeout: 10_000 });
    return true;
  } catch {
    return false;
  }
}

async function browser(...args) {
  const { stdout } = await exec("agent-browser", ["--session", session, ...args], { timeout: 30000 });
  return stdout.trim();
}
async function evaluate(code) {
  const out = await browser("eval", `JSON.stringify(${code})`);
  const parsed = JSON.parse(out);
  return typeof parsed === "string" ? JSON.parse(parsed) : parsed;
}
function pass(label) {
  console.log(`PASS ${label}`);
}

// 原生控件底色与滚动条底色的审计单独成文件：那段代码里有正则和引号，
// 留在守门脚本里只会把「模板字符串里再嵌模板字符串」的坑越踩越深。
// 运行时读进来当字符串在页面里求值。
const NATIVE_CTRL_AUDIT_JS = (await readFile(new URL("./native_control_audit.js", import.meta.url), "utf8")).trim();
const SCROLLBAR_AUDIT_JS = (await readFile(new URL("./scrollbar_audit.js", import.meta.url), "utf8")).trim();
const A11Y_AUDIT_JS = (await readFile(new URL("./a11y_audit.js", import.meta.url), "utf8")).trim();

/**
 * 跑一遍原生控件审计：当前页 + 笔记页都过一遍。
 *
 * 笔记页要单独跑：那页有「选择模板 / 排序方式 / 笔记本」三个原生 select，
 * 正是白底白字事故的发生地；只看默认落地页会漏掉它。
 */
async function auditNativeControls() {
  const undeclared = [];
  const seen = new Set();
  const appearances = [];
  const collect = async (page) => {
    const r = await evaluate(NATIVE_CTRL_AUDIT_JS);
    appearances.push({ page, appearance: r.appearance, colorScheme: r.colorScheme });
    for (const u of r.undeclared) {
      const key = u.tag + "|" + u.type + "|" + u.label;
      if (seen.has(key)) continue;
      seen.add(key);
      undeclared.push(u);
    }
  };
  await collect("当前页");
  await browser("eval", "(() => { const row = [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('笔记')); if (row) row.click(); return true; })()");
  await sleep(600);
  await collect("笔记页");
  return { appearances, undeclared };
}

/** 在页面里跑一次对比度 / 点击目标审计，返回不合规项。 */
const AUDIT_JS = `(() => {
  const toRGB = (c) => {
    if (!c) return null;
    if (c.startsWith('color(srgb')) {
      return c.replace('color(srgb','').replace(')','').trim().split(/\\s+/).map(Number).map(v => Math.round(v*255));
    }
    const m = c.match(/rgba?\\(([^)]+)\\)/);
    if (!m) return null;
    const parts = m[1].split(',').map(v => parseFloat(v));
    if (parts.length > 3 && parts[3] === 0) return null; // 透明背景交给上层判定
    return parts.slice(0,3).map(v => Math.round(v));
  };
  const lum = (rgb) => {
    const [r,g,b] = rgb.map(v => { v/=255; return v<=0.03928 ? v/12.92 : Math.pow((v+0.055)/1.055, 2.4); });
    return 0.2126*r + 0.7152*g + 0.0722*b;
  };
  const ratio = (a,b) => { const L1=lum(a), L2=lum(b); return (Math.max(L1,L2)+0.05)/(Math.min(L1,L2)+0.05); };
  const bgOf = (el) => {
    let n = el;
    while (n && n !== document.documentElement) {
      const c = toRGB(getComputedStyle(n).backgroundColor);
      if (c) return c;
      n = n.parentElement;
    }
    return [255,255,255];
  };

  const contrast = [], targets = [];
  const seen = new Set();

  for (const el of document.querySelectorAll('.ws button, .ws a[href], .ws input, .ws select, .ws textarea, .ws [role="option"]')) {
    const r = el.getBoundingClientRect();
    if (!r.width || !r.height) continue;
    const cs = getComputedStyle(el);
    if (cs.visibility === 'hidden' || cs.display === 'none' || cs.opacity === '0') continue;

    // 点击目标：桌面端 24px 是可接受的紧凑下限（技能给的 28-34 是视觉建议，不是硬门禁）
    if (el.tagName === 'BUTTON' || el.tagName === 'A' || el.getAttribute('role') === 'option') {
      if (r.height < 24 || r.width < 24) {
        const key = (el.getAttribute('aria-label') || el.textContent.trim().slice(0,16)) + '@' + Math.round(r.width) + 'x' + Math.round(r.height);
        if (!seen.has(key)) { seen.add(key); targets.push({ label: key, w: Math.round(r.width), h: Math.round(r.height) }); }
      }
    }

    // 文字对比度：只查有可见文字的控件
    const text = (el.getAttribute('aria-label') || el.textContent || '').trim();
    if (!text) continue;
    const fg = toRGB(cs.color);
    if (!fg) continue;
    const px = parseFloat(cs.fontSize);
    const bold = parseInt(cs.fontWeight, 10) >= 700;
    const minRatio = (px >= 18.66 || (px >= 14 && bold)) ? 3 : 4.5;
    const rt = ratio(fg, bgOf(el));
    if (rt + 0.01 < minRatio) {
      const key = text.slice(0,28) + '|' + rt.toFixed(2);
      if (!seen.has(key)) {
        seen.add(key);
        contrast.push({ text: text.slice(0,36), ratio: +rt.toFixed(2), min: minRatio, cls: String(el.className).slice(0,36) });
      }
    }
  }
  return { contrast, targets };
})()`;

/** 三个种子数据场景，避免只测「有数据且刚好选中一条」的理想态。 */
const SEED = `(() => {
  const now = Date.now();
  const cards = Array.from({ length: 30 }, (_, i) => ({
    id: 'taste-c' + i,
    category: ['计算机','心理学','物理','经济学'][i % 4],
    headline: '知识卡 ' + i,
    summary: '一句话结论',
    details: '正文段落，用于检查行长与行高。',
    tags: [], links: [{ title: '来源一', url: 'https://a.example.com' }, { title: '来源二', url: 'https://b.example.com' }], source: 'imported',
    createdAt: now - i * 3600000, editedAt: null, seenAt: null, swiped: null,
    isFavorite: i % 5 === 0, favoritedAt: null, reviewCount: 0, masteryLevel: 0,
    lastReviewedAt: null, repetition: 0, intervalDays: 0, easeFactor: 2.5,
    stability: 0, difficulty: 0, subject: null, branch: null, level: null,
    track: null, orderKey: null, prereq: []
  }));
  const settings = { providerId:'deepseek', baseURL:'https://api.deepseek.com', model:'deepseek-chat',
    autoGenerate:true, enableAI:true, showAIMark:true, preferredCategories:[],
    paperTheme:'RICE_PAPER', soundEffectsEnabled:true, reviewPluginEnabled:true };
  // One material so the reader (and its collapsed 提炼 entry) renders too.
  const materials = [{ id: 'taste-m0', sourceType: 'manual', title: '一条待整理的素材',
    sourceUrl: null, rawText: '素材正文，用于检查阅读区的行宽与提炼入口。', contentHash: '',
    metadataJson: '{}', inboxStatus: 'inbox', createdAt: now, updatedAt: now }];
  localStorage.setItem('knowflick.workspace.v1', JSON.stringify({ materials, cards, settings: JSON.stringify(settings) }));
  return 1;
})()`;

// 需要 agent-browser 与运行中的 Vite。CI 环境两者都没有——
// 缺工具时要明确 SKIP，而不是让整个门禁红掉。
if (!(await hasAgentBrowser())) {
  console.log("SKIP 品味与可用性门禁需要 agent-browser（CI 环境没有）");
  process.exit(0);
}

try {
  await browser("set", "viewport", "1040", "760");
  await browser("open", url);
  await browser("eval", "localStorage.clear(); sessionStorage.clear(); true");
  await browser("eval", SEED);
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 1200));

  // ---- 阅读区默认只占一行，提炼入口可展开 ----
  // 先选一条素材，阅读区才会渲染。
  await browser("eval", "(() => { const row = document.querySelector('.ws-entry'); if (row) row.click(); return true; })()");
  await new Promise((r) => setTimeout(r, 400));
  const reader = await evaluate(`(() => {
    const box = document.querySelector('[data-material-actions]');
    if (!box) return { present: false };
    const summary = box.querySelector('summary');
    const actions = box.querySelector('.ws-material-box-actions');
    return {
      present: true,
      collapsed: !box.open,
      summaryVisible: !!summary && summary.getBoundingClientRect().height > 0,
      summaryFocusable: summary?.tabIndex >= 0,
      actionsHiddenWhenCollapsed: !!actions && actions.getBoundingClientRect().height === 0,
    };
  })()`);
  assert.ok(reader.present, "选中素材后阅读区应有提炼入口");
  assert.ok(reader.collapsed, "提炼入口默认收起，阅读时只占一行");
  assert.ok(reader.summaryVisible, "收起的提炼入口仍然可见");
  assert.ok(reader.summaryFocusable, "提炼入口可用键盘聚焦");
  pass("提炼入口默认收成一行且键盘可达");


  // ---- 有数据：对比度与点击目标 ----
  const light = await evaluate(AUDIT_JS);
  assert.deepEqual(light.contrast, [], `浅色主题对比度不达标：${JSON.stringify(light.contrast)}`);
  pass("浅色主题下所有控件文字达到 WCAG AA");
  assert.deepEqual(light.targets, [], `存在小于 24px 的点击目标：${JSON.stringify(light.targets)}`);
  pass("所有点击目标不小于 24px");

  // ---- 浅色档：审计必须真的跑在浅色上，且原生控件自带底色 ----
  // 第一条是防「假通过」：外观没切过去时，后面的对比度断言测的是另一档，
  // 绿灯就不代表深色可用。第二条把 color-scheme 锁死——原生控件跟着
  // 应用走而不是跟着操作系统走，是白底白字事故的根因。
  const lightNative = await auditNativeControls();
  for (const a of lightNative.appearances) {
    assert.equal(a.appearance, "light", `浅色档审计时外观不是 light（实际 ${a.appearance}，页面 ${a.page}）——审计跑在了别的档位上`);
    assert.equal(a.colorScheme, "light", `浅色档的 color-scheme 应为 light（实际 ${a.colorScheme}，页面 ${a.page}）`);
  }
  assert.deepEqual(lightNative.undeclared, [], `原生控件没有声明底色，浏览器会画自己的默认色：${JSON.stringify(lightNative.undeclared)}`);
  pass("浅色档确为浅色，原生控件自带底色（color-scheme 与外观一致）");

  // ---- 深色主题同样过一遍 ----
  await browser("eval", `(() => {
    const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1'));
    const s = JSON.parse(raw.settings); s.paperTheme = 'WARM_OBSIDIAN'; raw.settings = JSON.stringify(s);
    localStorage.setItem('knowflick.workspace.v1', JSON.stringify(raw));
    return 1;
  })()`);
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 1200));
  const dark = await evaluate(AUDIT_JS);
  assert.deepEqual(dark.contrast, [], `深色主题对比度不达标：${JSON.stringify(dark.contrast)}`);
  pass("深色主题下所有控件文字达到 WCAG AA");

  // 深色档同样要验两件事：审计确实在深色上跑，以及原生控件自己带底色。
  // 事故当天就是深色下三个原生 select 白底白字——「选择模板」那一项
  // 白底白字，完全不可读。
  const darkNative = await auditNativeControls();
  for (const a of darkNative.appearances) {
    assert.equal(a.appearance, "dark", `深色档审计时外观不是 dark（实际 ${a.appearance}，页面 ${a.page}）——审计跑在了别的档位上`);
    assert.equal(a.colorScheme, "dark", `深色档的 color-scheme 应为 dark（实际 ${a.colorScheme}，页面 ${a.page}）`);
  }
  assert.deepEqual(darkNative.undeclared, [], `深色档有原生控件没有声明底色：${JSON.stringify(darkNative.undeclared)}`);
  pass("深色档确为深色，原生控件自带底色（color-scheme 与外观一致）");

  // 深色滚动条不该是浏览器默认的亮白条。
  // 原来这里只量了滚动条宽度（断言 width >= 0，等于没判），却挂着「不该是
  // 亮白条」的说法——宽度正常和是不是白条毫无关系，属于假覆盖。
  // 改成查真实的底色来源：声明了没有、是不是跟主题走、深色档下够不够暗。
  const scrollbarDark = await evaluate(SCROLLBAR_AUDIT_JS);
  assert.ok(scrollbarDark.ok, `滚动条底色不合格：${scrollbarDark.reason || scrollbarDark.declared}`);
  if (scrollbarDark.unverifiable) {
    // 浏览器不认 scrollbar-color 就验不了颜色——如实说「无法验证」，不冒充通过。
    console.log(`SKIP 滚动条底色无法自动验证（${scrollbarDark.reason}）`);
  } else {
    pass(`滚动条用主题色绘制（拇指 ${scrollbarDark.thumb}，亮度 ${scrollbarDark.lum}）`);
  }

  // ---- 搜索覆盖：摘要与全部链接都要能搜到 ----
  const searchFor = async (term) => {
    await browser("eval", `(() => {
      const el = document.querySelector('.ws-search input');
      const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
      setter.call(el, ${JSON.stringify(term)});
      el.dispatchEvent(new Event('input', { bubbles: true }));
      return true;
    })()`);
    await new Promise((r) => setTimeout(r, 350));
    return await evaluate(`[...document.querySelectorAll('.ws-entry')].map(e => e.textContent)`);
  };
  await browser("eval", "(() => { [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('知识库')).click(); return true; })()");
  await new Promise((r) => setTimeout(r, 400));
  const bySummary = await searchFor("一句话结论");
  assert.ok(bySummary.length > 0, "知识卡的摘要应当可搜到");
  pass("搜索能命中卡片摘要");
  const byLink = await searchFor("b.example.com");
  assert.ok(byLink.length > 0, "卡片的第二条链接也应当可搜到");
  pass("搜索能命中卡片的全部链接");
  await searchFor("");

  // ---- 空状态：右栏必须有可执行入口，不是空白 ----
  await browser("eval", "localStorage.clear(); sessionStorage.clear(); true");
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 1000));
  const empty = await evaluate(`(() => {
    const pane = document.querySelector('[data-workspace-pane="inspector"]');
    const onboarding = document.querySelector('[data-empty-onboarding]');
    const buttons = onboarding ? [...onboarding.querySelectorAll('button')].map(b => b.textContent.trim()) : [];
    return {
      paneText: (pane ? pane.innerText : '').trim().length,
      hasOnboarding: !!onboarding,
      onClick: document.querySelectorAll('[data-empty-onboarding] button').length,
      labels: buttons
    };
  })()`);
  assert.ok(empty.hasOnboarding, "空库时右栏要给出上手引导，而不是一片空白");
  assert.ok(empty.onClick > 0, "上手引导里至少有一个可点入口");
  assert.ok(empty.paneText > 10, "上手引导要有可读文案");
  pass(`空库右栏有可执行引导（${empty.labels.join(" / ")}）`);

  // 同一屏内同一交互区不重复同一个动作（侧栏导航与列表筛选页签分属不同语义区，分开统计避免「笔记」目的地与「笔记」类型筛选误报）
  const dupCta = await evaluate(`(() => {
    const zones = [
      ["header", document.querySelector('.ws-header')],
      ["nav", document.querySelector('.ws-nav')],
      ["scope", document.querySelector('.ws-collection-tabs')],
      ["filters", document.querySelector('.ws-filter-tabs')],
      ["reader", document.querySelector('.ws-reader')],
    ];
    const dups = [];
    for (const [name, root] of zones) {
      if (!root) continue;
      const labels = [...root.querySelectorAll('button')]
        .map(b => b.textContent.trim())
        .filter(t => t && t.length <= 10);
      const counts = {};
      for (const l of labels) counts[l] = (counts[l] || 0) + 1;
      for (const [l, n] of Object.entries(counts)) {
        if (n > 1) dups.push(name + ':' + l + '×' + n);
      }
    }
    return dups;
  })()`);
  assert.deepEqual(dupCta, [], `同一屏出现重复动作：${JSON.stringify(dupCta)}`);
  pass("同一屏没有重复 CTA");

  // ---- 同一个动作出现两次（文字不同也算）----
  // 上面那条按**文字**计数，所以「记录⌘N」与「记录第一条」抓不到——
  // 它们做的是同一件事（都打开记录面板）。同一个动作在一屏里出现两次，
  // 用户会以为是两个不同的入口。
  const sameAction = await evaluate(`(() => {
    // 按语义分组：同组的按钮做的是同一件事。
    const groups = {
      "打开记录": '[data-action="capture"], [data-action="open-capture"]',
    };
    const found = [];
    for (const [name, selector] of Object.entries(groups)) {
      const count = document.querySelectorAll(selector).length;
      if (count > 1) found.push(name + '×' + count);
    }
    // 记录面板的入口：顶栏的「记录」与空态的「记录第一条」都调 setCapture(true)。
    const captureTriggers = [...document.querySelectorAll('.ws button')]
      .filter(b => /^(记录|记录第一条)/.test(b.textContent.trim()));
    if (captureTriggers.length > 1) {
      found.push('打开记录×' + captureTriggers.length + '（' +
        captureTriggers.map(b => b.textContent.trim()).join('、') + '）');
    }
    return found;
  })()`);
  assert.deepEqual(sameAction, [], `同一屏有多个入口做同一件事：${JSON.stringify(sameAction)}`);
  pass("同一屏没有重复的同义入口");

  // ---- 可用性：Tab 顺序可达且有焦点环 ----
  await browser("eval", "document.body.focus(); true");
  let noRing = 0;
  const visited = [];
  for (let i = 0; i < 12; i++) {
    await browser("press", "Tab");
    const probe = await evaluate(`(() => {
      const el = document.activeElement;
      const cs = getComputedStyle(el);
      const ring = (cs.outlineStyle !== 'none' && parseFloat(cs.outlineWidth) > 0) || cs.boxShadow !== 'none';
      return {
        tag: el.tagName,
        label: (el.getAttribute('aria-label') || el.textContent || '').trim().slice(0, 18),
        ring,
        visible: el.getBoundingClientRect().width > 0
      };
    })()`);
    if (probe.tag === "BODY") break;
    visited.push(probe);
    if (!probe.ring) noRing++;
  }
  assert.ok(visited.length >= 8, `Tab 能走到的控件太少：${visited.length}`);
  assert.equal(noRing, 0, `${noRing} 个可聚焦控件没有可见焦点环`);
  pass(`Tab 顺序可达 ${visited.length} 个控件，全部有可见焦点环`);

  // ---- 手写/语音面板：键盘必须进得去，且在里面循环 ----
  // 这两个面板是手写的 div（不是原生 <dialog>），没有浏览器自带的焦点陷阱。
  // 实测修之前：打开面板后连按 12 次 Tab，焦点始终在侧栏——面板里的
  // 「开始录音」「取消」「保存」全部键盘不可达，Escape 也关不掉。
  await browser("click", ".ws-capture-more");
  await browser("click", '[aria-label="语音笔记"]');
  await new Promise((r) => setTimeout(r, 400));
  const panelFocus = await evaluate(`(() => {
    const panel = document.querySelector('.ws-note-backdrop');
    if (!panel) return { open: false };
    const active = document.activeElement;
    return {
      open: true,
      inside: !!active && !!active.closest('.ws-note-backdrop'),
    };
  })()`);
  assert.ok(panelFocus.open, "语音面板应已打开");
  assert.ok(panelFocus.inside, "打开面板后焦点应落在面板内");
  const inPanelTabs = [];
  for (let i = 0; i < 6; i++) {
    await browser("press", "Tab");
    inPanelTabs.push(await evaluate(`!!document.activeElement?.closest('.ws-note-backdrop')`));
  }
  assert.ok(
    inPanelTabs.every(Boolean),
    `Tab 应始终在面板内循环，跑到了外面：${JSON.stringify(inPanelTabs)}`,
  );
  // 面板内的控件也要有**可见焦点环**——键盘用户能 Tab 到却看不见焦点在哪，
  // 等于没有焦点。注意不能用 el.focus() 测：编程式聚焦不触发 :focus-visible，
  // 必须用真实 Tab 按键。
  const panelRings = [];
  for (let i = 0; i < 4; i++) {
    await browser("press", "Tab");
    panelRings.push(await evaluate(`(() => {
      const el = document.activeElement;
      if (!el || !el.closest('.ws-note-backdrop')) return { outside: true };
      const cs = getComputedStyle(el);
      const ring = (cs.outlineStyle !== 'none' && parseFloat(cs.outlineWidth) > 0) || cs.boxShadow !== 'none';
      return {
        label: (el.textContent || el.getAttribute('aria-label') || el.tagName).trim().slice(0, 12),
        ring,
      };
    })()`));
  }
  const panelNoRing = panelRings.filter((r) => !r.outside && !r.ring);
  assert.equal(
    panelNoRing.length,
    0,
    `面板内 ${panelNoRing.length} 个控件没有可见焦点环：${panelNoRing.map((r) => r.label).join("、")}`,
  );
  await browser("press", "Escape");
  await new Promise((r) => setTimeout(r, 300));
  const panelClosed = await evaluate("!document.querySelector('.voice-recorder')");
  assert.ok(panelClosed, "Escape 应能关闭语音面板");
  pass("手写/语音面板键盘可达（焦点进入、Tab 循环、有焦点环、Escape 关闭）");

  // ---- 版式：侧栏最后一行不被裁切 ----
  const navClip = await evaluate(`(() => {
    const sc = document.querySelector('.ws-nav-scroll');
    if (!sc) return { ok: true, skipped: true };
    const rows = [...sc.querySelectorAll('.ws-nav-row')];
    if (!rows.length) return { ok: true, skipped: true };
    sc.scrollTop = sc.scrollHeight;
    const last = rows[rows.length - 1].getBoundingClientRect();
    const box = sc.getBoundingClientRect();
    return { ok: last.bottom <= box.bottom + 1, over: +(last.bottom - box.bottom).toFixed(1) };
  })()`);
  assert.ok(navClip.ok, `侧栏最后一行被裁切 ${navClip.over}px`);
  pass("侧栏滚到底时最后一行完整可见");

  // ---- 极简侧栏（2026-12-30）：只保留 4 个一级扁平入口（收件箱 / 笔记 / 知识库 / 应用）+ 底部设置，
  //      零折叠三角、零组标题；记录方式与导入收进顶栏「记录 ▾」菜单，收藏/已归档收进知识库筛选，
  //      邮箱/订阅源与 15 个工具收进「应用」中心卡片墙。----
  const nav = await evaluate(`(() => ({
    groups: [...document.querySelectorAll('.ws-group-label')].map(e => e.textContent.trim()),
    topLevel: [...document.querySelectorAll('.ws-nav-group > .ws-nav-row')].map(e => e.textContent.trim()),
    collapsible: [...document.querySelectorAll('.ws-nav-summary')].map(e => e.textContent.trim()),
    allRows: [...document.querySelectorAll('.ws-nav-row')].map(e => e.textContent.trim()),
  }))()`);
  assert.equal(nav.groups.length, 0, `极简侧栏不应再显示组标题：${nav.groups}`);
  assert.equal(nav.collapsible.length, 0, `极简侧栏不应再有折叠箭头：${nav.collapsible}`);
  assert.deepEqual(
    nav.topLevel.filter(r => !r.includes("温故复习")),
    ["收件箱", "笔记", "知识库", "应用"],
    `侧栏应只有四个扁平入口：${nav.topLevel}`
  );
  pass("侧栏收敛为 4 个扁平入口（零折叠三角、零组标题）");

  // 温故复习插件开关语义：开着时侧栏必须出现直达行
  let pluginOn = nav.allRows.some(row => row.includes("温故复习"));
  if (!pluginOn) {
    await browser("eval", `(() => {
      const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}');
      const settings = raw.settings ? JSON.parse(raw.settings) : {};
      settings.reviewPluginEnabled = true;
      raw.settings = JSON.stringify(settings);
      raw.materials = raw.materials || [];
      raw.cards = raw.cards || [];
      localStorage.setItem('knowflick.workspace.v1', JSON.stringify(raw));
      location.reload();
      return true;
    })()`);
    await sleep(1200);
    const again = await evaluate(`[...document.querySelectorAll('.ws-nav-row')].some(e => e.textContent.includes('温故复习'))`);
    assert.ok(again, "复习插件打开后「温故复习」入口没有出现——门控语义断了");
    pluginOn = true;
  }

  // ---- 路由对照：所有旧入口在新结构里必须仍可达 ----
  // 顶栏「记录 ▾」菜单 → 导入文件、导出备份与全部记录方式
  await browser("click", ".ws-capture-more");
  await sleep(200);
  const menuText = await evaluate(`document.querySelector('.ws-record-menu')?.innerText || ""`);
  for (const label of ["手写", "语音", "转写", "笔记转卡", "存碎片", "导入文件", "导出备份"]) {
    assert.ok(menuText.includes(label), `顶栏记录菜单缺少「${label}」`);
  }
  await browser("press", "Escape");
  // 知识库内筛选（收在「筛选 ▾」叠层里）→ 收藏 / 已归档
  await browser("eval", `(() => { [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('知识库'))?.click(); return true; })()`);
  await sleep(300);
  await browser("click", '[aria-label="筛选"]');
  await sleep(150);
  const scopeText = await evaluate(`document.querySelector('.ws-collection-tabs')?.innerText || ""`);
  assert.ok(scopeText.includes("收藏") && scopeText.includes("已归档"), `知识库缺少收藏/已归档筛选：${scopeText}`);
  await browser("press", "Escape");
  // 应用中心卡片墙 → 15 个工具 + 外部来源（邮箱 / 订阅源 / 碎片收件箱）
  await browser("eval", `(() => { [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('应用'))?.click(); return true; })()`);
  await sleep(400);
  const appCards = await evaluate(`[...document.querySelectorAll('.ws-app-card-title')].map(e => e.textContent.trim())`);
  for (const label of ["知识问答", "知识测验", "认知简报", "产物库", "统计", "邮箱", "订阅源", "碎片收件箱"]) {
    assert.ok(appCards.some(c => c.includes(label)), `应用中心缺少「${label}」：${appCards}`);
  }
  pass(`路由对照：侧栏/记录菜单/知识库筛选/应用中心全部可达（${appCards.length} 张应用卡）`);
  assert.ok(nav.topLevel.length <= 6, `一级入口应收敛在六个以内：${nav.topLevel}`);
  pass(`一级入口收敛为 ${nav.topLevel.length} 个`);
  pass("收藏/已归档收进知识库内筛选");

  // ---- 长列表不会一次渲染完，也不会静默截断 ----
  const list = await evaluate(`(() => {
    const rows = document.querySelectorAll('.ws-entry').length;
    const more = [...document.querySelectorAll('button')].find(e => e.textContent.includes('加载更多'));
    return { rows, hasMore: !!more, label: more?.textContent.trim() ?? "" };
  })()`);
  assert.ok(list.rows <= 120, `首屏不该一次渲染几百行：${list.rows}`);
  // 只有真的被截断时才需要「加载更多」；条数不够时没有按钮才是对的。
  assert.ok(list.rows < 60 || list.hasMore, "被截断时必须有「加载更多」入口，不能静默少显示");
  pass(list.hasMore
    ? `长列表分页可用（首屏 ${list.rows} 行，可继续加载）`
    : `条目未达单屏上限（${list.rows} 行），无需分页入口`);

  // ---- 无横向溢出 ----
  const overflow = await evaluate("document.documentElement.scrollWidth - window.innerWidth");
  assert.ok(overflow <= 0, `出现横向溢出 ${overflow}px`);
  pass("没有横向溢出");

  // ---- 无障碍自动审计（WP-11）：逐条侧栏一级路由 + 应用中心所有卡片路由检查 ----
  const topRoutes = await evaluate(`[...document.querySelectorAll('.ws-nav-row')].map(e => e.textContent.trim())`);
  await evaluate(`(() => { [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('应用'))?.click(); return true; })()`);
  await sleep(350);
  const appRoutes = await evaluate(`[...document.querySelectorAll('.ws-app-card-title')].map(e => e.textContent.trim().replace(/\\d+$/, '').trim())`);
  const a11yTargets = [
    ...topRoutes.map(label => ({ kind: "nav", label })),
    ...appRoutes.map(label => ({ kind: "app", label })),
  ];
  assert.ok(appRoutes.includes("知识问答") && topRoutes.includes("设置"), `无障碍审计找不到关键路由：${JSON.stringify({ topRoutes, appRoutes })}`);
  const a11yProblems = [];
  let a11yAudited = 0;
  for (const target of a11yTargets) {
    const label = target.label;
    const clicked = await evaluate(target.kind === "nav"
      ? `(() => {
          const el = [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.trim() === ${JSON.stringify(label)});
          if (!el) return false;
          el.click();
          return true;
        })()`
      : `(() => {
          const appBtn = [...document.querySelectorAll('.ws-nav-row')].find(e => e.textContent.includes('应用'));
          if (appBtn) appBtn.click();
          return true;
        })()`);
    if (target.kind === "app") {
      await sleep(250);
      const opened = await evaluate(`(() => {
        const card = [...document.querySelectorAll('.ws-app-card')].find(c => c.querySelector('.ws-app-card-title')?.textContent?.trim().startsWith(${JSON.stringify(label)}));
        if (!card) return false;
        card.click();
        return true;
      })()`);
      if (!opened) {
        a11yProblems.push(`${label}：应用卡找不到`);
        continue;
      }
    } else if (!clicked) {
      a11yProblems.push(`${label}：路由入口找不到`);
      continue;
    }
    await sleep(350);
    const res = await evaluate(A11Y_AUDIT_JS);
    a11yAudited++;
    const problems = [];
    if (res.unnamedCount > 0) problems.push(`无名称控件 ${res.unnamedCount}（${res.unnamed.join(" | ")}）`);
    if (res.placeholderCount > 0) problems.push(`输入仅有 placeholder ${res.placeholderCount}（${res.placeholderOnly.join(" | ")}）`);
    if (res.imageCount > 0) problems.push(`图片缺 alt ${res.imageCount}（${res.imagesWithoutAlt.join(" | ")}）`);
    if (res.duplicateIds.length > 0) problems.push(`重复 id（${res.duplicateIds.join("、")}）`);
    if (res.positiveTabindex.length > 0) problems.push(`正 tabindex（${res.positiveTabindex.join(" | ")}）`);
    if (res.hiddenFocusable.length > 0) problems.push(`aria-hidden 内可聚焦（${res.hiddenFocusable.join(" | ")}）`);
    if (res.roleButtonNotFocusable.length > 0) problems.push(`role=button 不可键盘聚焦（${res.roleButtonNotFocusable.join(" | ")}）`);
    if (problems.length > 0) {
      a11yProblems.push(`${label} — ${problems.join("；")}`);
    }
  }
  assert.ok(a11yAudited >= 20, `无障碍审计实际只覆盖 ${a11yAudited} 条路由，少于 20 条`);
  assert.equal(a11yProblems.length, 0, `无障碍审计未通过：\n${a11yProblems.join("\n")}`);
  pass(`无障碍审计：${a11yAudited} 条路由全部通过（可访问名称/表单标签/图片 alt/重复 id/tabindex/aria-hidden/role=button）`);

  // ---- 主题跟随系统外观（NFR-A11Y-06）与减动效（NFR-A11Y-05）----
  // 走浏览器的媒体模拟：paperTheme 设为 SYSTEM 后，外观要随 prefers-color-scheme 的浅/深切换；
  // 开 reduced-motion 后 `.ws` 内的交互控件不得再有过渡或动画。
  // 媒体改动后重载一次：CDP 的 Emulation.setEmulatedMedia 在本门禁的会话里不保证派发
  // matchMedia 的 change 事件（实测 window 监听器计数为 0），重载后按新值首帧渲染才是可靠判据。
  await browser("eval", `(() => {
    const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1'));
    const s = JSON.parse(raw.settings); s.paperTheme = 'SYSTEM'; raw.settings = JSON.stringify(s);
    localStorage.setItem('knowflick.workspace.v1', JSON.stringify(raw));
    return 1;
  })()`);
  for (const scheme of ["light", "dark"]) {
    await browser("set", "media", scheme);
    await browser("open", url);
    await sleep(1200);
    const appearance = await evaluate(`document.querySelector('[data-appearance]')?.getAttribute('data-appearance') || null`);
    assert.equal(appearance, scheme, `paperTheme=SYSTEM 时系统 ${scheme} 应渲染为 ${scheme}（实际 ${appearance}）`);
  }
  pass("主题跟随系统外观（浅色/深色随 prefers-color-scheme）");

  await browser("set", "media", "dark", "reduced-motion");
  await browser("open", url);
  await sleep(1200);
  const motion = await evaluate(`(() => {
    const restricted = matchMedia('(prefers-reduced-motion: reduce)').matches;
    const samples = [...document.querySelectorAll('.ws button, .ws a, .ws input, .ws-nav-row')];
    const moving = samples.filter(el => {
      const st = getComputedStyle(el);
      const durations = st.transitionDuration.split(',').map(v => parseFloat(v) || 0);
      return durations.some(d => d > 0) || (st.animationName && st.animationName !== 'none');
    });
    return { restricted, sampled: samples.length, moving: moving.length };
  })()`);
  assert.equal(motion.restricted, true, "媒体模拟未生效：matchMedia 没有认出 reduced-motion");
  assert.ok(motion.sampled > 0, "页面没有可采样的交互控件");
  assert.equal(motion.moving, 0, `减动效下仍有 ${motion.moving}/${motion.sampled} 个交互控件带过渡或动画`);
  pass(`减动效生效：${motion.sampled} 个交互控件均无过渡/动画`);
  await browser("set", "media", "light");

  console.log("\nTaste & usability gate complete.");
} finally {
  await browser("close").catch(() => {});
}

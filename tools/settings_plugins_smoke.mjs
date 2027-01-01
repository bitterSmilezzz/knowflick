#!/usr/bin/env node
/**
 * Browser regression for the plugin matrix, .kfbackup round trip and MCP panel
 * added to 工作台设置. Requires a running Vite dev server (KNOWFLICK_UI_URL,
 * default http://localhost:1420) and agent-browser.
 *
 * Uses its own browser session and only clears that session's storage.
 */
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import assert from "node:assert/strict";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const exec = promisify(execFile);
const session = "knowflick-plugins-settings";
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
async function check(expression, label) {
  for (let n = 0; n < 30; n++) {
    if (await evaluate(expression)) {
      console.log(`PASS ${label}`);
      return;
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  assert.fail(label);
}
async function clickButton(text) {
  await browser(
    "eval",
    `(()=>{const b=[...document.querySelectorAll('button')].find(x=>x.textContent.trim().includes(${JSON.stringify(
      text
    )}));if(!b)throw new Error('missing button: ' + ${JSON.stringify(text)});b.click();return true})()`
  );
}

try {
  await browser("set", "viewport", "1040", "760");
  await browser("open", url);
  await browser("eval", "localStorage.clear();sessionStorage.clear()");
  await browser("open", url);

  await clickButton("设置");
  await check('!!document.querySelector(\'[data-page="settings"]\')', "settings page renders");
  await clickButton("数据与同步");
  await browser(
    "eval",
    "(()=>{const d=[...document.querySelectorAll('details.ws-adv')].find(x=>x.querySelector('summary')?.textContent?.includes('查看备份与导出格式说明'));if(d)d.open=true;return !!d})()"
  );
  await check('document.body.innerText.includes("浏览器备份包含最近搜索历史") && document.body.innerText.includes("不含桌面项目、目标、画像")', "备份前说明浏览器格式与范围");

  // 浏览器体验里多处写着「需要桌面客户端」，但**没告诉用户怎么去**——
  // 被告知要去却没地方去，是断链。设置页是最显眼的落点，必须给可点的路。
  await check(
    '[...document.querySelectorAll(\'[data-hint="desktop-only"] button\')].some(b => b.textContent.includes("下载桌面客户端"))',
    "设置页给出可点的「下载桌面客户端」入口"
  );

  // 跨端契约：导出与安卓同格式的 cards.json
  await check(
    "document.body.innerText.includes('cards.json')",
    "设置页提到 cards.json 跨端导出"
  );
  await check(
    "document.body.innerText.includes('安卓')",
    "说明这个文件是给安卓端用的"
  );
  // Anki 词表：安卓端早就有，桌面端补上——同一份卡能带去别的复习工具
  await check(
    '!!document.querySelector(\'[data-action="export-anki-tsv"]\')',
    "设置页有导出 Anki 词表的入口"
  );
  await check(
    "document.body.innerText.includes('Anki')",
    "说明这是给 Anki 用的"
  );

  // 官方插件矩阵。数量跟着清单走：写死数字会在加模块时变成「冒烟红、功能对」的假警报，
  // 真正有意义的是下面逐个模块的默认值与权限断言。
  const pluginIds = [
    "official-inbox-sniff",
    "official-doc-extractor",
    "official-review-fsrs",
    "official-cognitive-brief",
    "official-speech-asr",
    "official-mcp-server",
    "official-image-ocr",
  ];
  // 表达式字符串必须是纯 ASCII 的普通拼接：这个冒烟把代码塞进 eval，
  // 嵌套模板字面量会在传输里被吃掉一层。
  await check(
    'document.querySelectorAll("[data-plugin-toggle]").length === ' + pluginIds.length +
      ' && ' + JSON.stringify(pluginIds) + '.every(id => document.querySelector("[data-plugin-toggle=" + JSON.stringify(id) + "]"))',
    pluginIds.length + " 个官方插件都渲染出开关（逐个 id 校验，不只数个数）"
  );
  // 识别模块默认开：规格要的是「装上就能用」，不该逼用户先去找开关。
  await check(
    'document.querySelector(\'[data-plugin-toggle="official-image-ocr"]\').checked === true',
    "本地图片文字识别默认开启"
  );
  await check(
    'document.querySelector(\'[data-plugin-toggle="official-review-fsrs"]\').checked === false',
    "温故复习插件默认关闭"
  );
  await check(
    'document.querySelector(\'[data-plugin-toggle="official-inbox-sniff"]\').checked === true',
    "链接嗅探插件默认开启"
  );
  await check(
    'document.querySelector(\'[data-plugin="official-inbox-sniff"] .ws-plugin-perms\').textContent.includes("network:fetch")',
    "插件行展示声明的权限"
  );
  // 语音插件：浏览器模式没有 Rust 侧，模型面板要如实说「只在桌面客户端可用」
  await check(
    '!!document.querySelector(\'[data-plugin="official-speech-asr"] [data-asr-panel]\')',
    "语音插件展开模型面板"
  );
  await check(
    'document.querySelector(\'[data-plugin="official-speech-asr"] [data-asr-status\]\').textContent.includes("桌面客户端")',
    "浏览器模式下模型面板说明限制"
  );

  // 切换插件并保存后持久化
  await clickButton("模块与插件");
  await browser("check", '[data-plugin-toggle="official-review-fsrs"]');
  await browser("uncheck", '[data-plugin-toggle="official-image-ocr"]');
  await browser("click", ".ws-settings-foot button[type=submit]");
  await check('document.body.innerText.includes("设置已成功保存")', "保存插件开关成功");
  await browser("open", url);
  await check('document.body.innerText.includes("工作台设置") === false', "重载后回到默认页而不是设置页");
  await clickButton("设置");
  await check('!!document.querySelector(\'[data-page="settings"]\')', "重载后重新进入设置页");
  await check(
    'document.querySelector(\'[data-plugin-toggle="official-review-fsrs"]\').checked === true',
    "插件开关在重载后保持"
  );
  await check(
    'document.querySelector(\'[data-plugin-toggle="official-image-ocr"]\').checked === false && ' +
    'JSON.parse(JSON.parse(localStorage.getItem("knowflick.workspace.v1")).settings).plugins["official-image-ocr"].enabled === false',
    "关闭 OCR 后保存设置，重载仍为关闭"
  );
  // 写盘形状：plugins 键落在 settings 里，且与温故入口一致
  // 注意：浏览器模式的 workspace 存储里 settings 是「字符串」，不是对象。
  await check(
    'JSON.parse(JSON.parse(localStorage.getItem("knowflick.workspace.v1")).settings).plugins["official-review-fsrs"].enabled === true',
    "plugins 键写进了 settings.json"
  );
  await check(
    'JSON.parse(localStorage.getItem("knowflick.workspace.v1")).settings.includes("reviewPluginEnabled")',
    "旧键 reviewPluginEnabled 仍然保留给安卓端"
  );
  await check('document.body.innerText.includes("温故复习")', "温故复习导航随插件开启出现");

  // 本地语义检索面板：浏览器模式要说明只在桌面端可用
  await check('!!document.querySelector(\'[data-group="embedding"] [data-embed-status]\')', "本地语义检索面板渲染");
  await check(
    'document.querySelector(\'[data-group="embedding"] [data-embed-status]\').textContent.includes("桌面客户端")',
    "浏览器模式下语义模型面板说明限制"
  );

  // 笔记语义索引面板：浏览器模式说明只在桌面可用，且不给重建按钮
  await check('!!document.querySelector(\'[data-panel="vector-index"]\')', "笔记语义索引面板渲染");
  await check(
    'document.querySelector(\'[data-panel="vector-index"]\').textContent.includes("只在桌面客户端可用")',
    "浏览器模式下语义索引面板说明限制"
  );
  await check(
    '!document.querySelector(\'[data-panel="vector-index"] [data-action="rebuild-vector-index"]\')',
    "浏览器模式不展示不可用的重建按钮"
  );

  // 后台任务面板：浏览器模式说明只在桌面运行，且不展示失败清单
  await check('!!document.querySelector(\'[data-panel="task-queue"]\')', "后台任务面板渲染");
  await check(
    'document.querySelector(\'[data-panel="task-queue"]\').textContent.includes("只在桌面客户端运行")',
    "浏览器模式下后台任务面板说明限制"
  );
  await check(
    '!document.querySelector(\'[data-panel="task-queue"] [data-task-counts]\')',
    "浏览器模式不展示后台任务计数"
  );
  await check(
    '!document.querySelector(\'[data-panel="task-queue"] [data-task-kind]\')',
    "浏览器模式不展示按类型暂停控件"
  );

  // MCP 面板
  await check('!!document.querySelector(\'[data-group="mcp"]\')', "MCP 授权面板渲染");
  await check('!document.querySelector("[data-mcp-snippet]")', "浏览器模式不展示不可用的连接配置");
  await check(
    '(()=>{const el=document.querySelector(\'[data-group="mcp"]\');' +
    'return !!el && /MCP|桌面|安装|源码/.test(el.textContent)})()',
    "MCP 区块说明接入前提（不是无条件可用）"
  );

  // .kfbackup 往返：造样本 → 点真实导出拿到字节 → 清库 → 走真实恢复输入框
  await clickButton("知识库");
  await browser("click", ".ws-capture");
  await browser("fill", '.ws-dialog input[type="text"]', "备份往返记录");
  await browser("fill", '.ws-dialog textarea', "用于验证 .kfbackup 无损恢复的正文内容。");
  await browser("click", '.ws-dialog button[type="submit"]');
  await check('document.querySelector(".ws-reader h1")?.textContent === "备份往返记录"', "样本素材已创建");
  await check(
    'JSON.parse(localStorage.getItem("knowflick.workspace.v1")).materials[0].title === "备份往返记录"',
    "样本素材确实落到存储里"
  );

  // 边界样本：标题为空、正文为空的卡片，以及标题为空的素材。
  // 恢复逻辑曾用 `if (!c.headline || !c.details) continue` 过滤，
  // 于是这些内容在恢复时被**静默丢弃**——备份明明写进去了。
  await browser("eval", `(() => {
    const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}');
    const now = Date.now();
    const base = {
      category: '', summary: '摘要', links: [], tags: [], source: 'seed', createdAt: now,
      editedAt: null, seenAt: null, swiped: null, isFavorite: false, favoritedAt: null,
      reviewCount: 0, masteryLevel: 0, lastReviewedAt: null, repetition: 0, intervalDays: 0,
      easeFactor: 2.5, stability: 0, difficulty: 0, subject: null, branch: null, level: null,
      track: null, orderKey: null, prereq: [],
    };
    raw.cards = [...(raw.cards || []),
      { ...base, id: 'restore-empty-title', headline: '', details: '正文不为空' },
      { ...base, id: 'restore-empty-body', headline: '标题不为空', details: '' }];
    raw.materials = [...(raw.materials || []), {
      id: 'restore-empty-title-mat', sourceType: 'web', title: '', sourceUrl: null,
      rawText: '正文', contentHash: '', mediaPath: null, mediaSizeBytes: 0,
      metadataJson: '{}', inboxStatus: 'inbox', createdAt: now, updatedAt: now,
    }];
    localStorage.setItem('knowflick.workspace.v1', JSON.stringify(raw));
    return true;
  })()`);
  await check(
    'JSON.parse(localStorage.getItem("knowflick.workspace.v1")).cards.length >= 2',
    "边界样本（空标题/空正文）已写入"
  );
  // 页面内存里的 cards state 也要看到它们，否则导出的包里根本没有边界样本。
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 900));
  await check(
    'JSON.parse(localStorage.getItem("knowflick.workspace.v1")).cards.some(c => c.id === "restore-empty-title")',
    "边界样本仍在存储里"
  );
  await browser(
    "eval",
    "localStorage.setItem('knowflick.searchHistory.v1', JSON.stringify(['备份搜索往返验证']));true"
  );
  await browser("open", url);
  await new Promise((r) => setTimeout(r, 900));
  await check(
    'JSON.parse(localStorage.getItem("knowflick.searchHistory.v1"))[0] === "备份搜索往返验证"',
    "浏览器最近搜索样本已装载"
  );

  // 拦下导出的 Blob，这样拿到的是「用户点导出按钮」真实产出的字节
  await browser(
    "eval",
    `(()=>{window.__kfBackup=null;const orig=URL.createObjectURL.bind(URL);
      URL.createObjectURL=(blob)=>{window.__kfBackup=blob;return "blob:intercepted";};return true})()`
  );
  await clickButton("设置");
  await clickButton("数据与同步");
  await clickButton("导出备份包");
  await check("window.__kfBackup instanceof Blob", "导出按钮产出了一个备份 Blob");
  await check('document.body.innerText.includes("部分备份包") && document.body.innerText.includes("邮箱账户")', "导出回执说明备份缺口");
  await check(
    '!!document.querySelector(\'[data-group="mcp"]\')',
    "导出后设置页仍在"
  );

  const base64 = JSON.parse(
    await browser(
      "eval",
      `(async()=>{
        const buf = new Uint8Array(await window.__kfBackup.arrayBuffer());
        let bin = "";
        for (const b of buf) bin += String.fromCharCode(b);
        return btoa(bin);
      })()`
    )
  );
  const bytes = Buffer.from(base64, "base64");
  assert.equal(bytes[0], 0x50);
  assert.equal(bytes[1], 0x4b);
  console.log(`PASS 导出的 .kfbackup 是合法 ZIP（${bytes.length} 字节）`);

  const backupPath = join(tmpdir(), `knowflick-e2e-${Date.now()}.kfbackup`);
  writeFileSync(backupPath, bytes);

  // 清掉浏览器库，验证是从文件里恢复回来的
  await browser("eval", "localStorage.clear();sessionStorage.clear();true");
  await browser(
    "eval",
    "localStorage.setItem('knowflick.searchHistory.v1', JSON.stringify(['本机保留搜索']));true"
  );
  await browser("open", url);
  await check(
    'JSON.parse(localStorage.getItem("knowflick.workspace.v1")||\'{"materials":[]}\').materials.length === 0',
    "清库后本地确实为空"
  );

  await clickButton("设置");
  // 恢复是不可逆动作，现在走应用内确认框（按钮一次、选完文件解析预览后再一次）。
  await browser(
    "eval",
    "(()=>{const b=document.querySelector('[data-action=\"restore-kfbackup\"]');if(!b)return 'NO_BUTTON';b.click();return 'clicked'})()"
  );
  await new Promise((r) => setTimeout(r, 250));
  await check(
    "!!document.querySelector('dialog[data-dialog=\"confirm\"]')",
    "设置页恢复前弹了应用内确认（不可逆动作不静默执行）"
  );
  await check(
    "(()=>{const t=document.querySelector('dialog[data-dialog=\"confirm\"]')?.textContent||'';return t.includes('不可撤销') && t.includes('合并恢复')})()",
    "按钮确认写清这是不可撤销的合并恢复"
  );
  await browser("eval", "document.querySelector('dialog[data-dialog=\"confirm\"] [data-dialog-action=\"confirm\"]')?.click()");
  await new Promise((r) => setTimeout(r, 200));
  await browser("upload", '[aria-label="选择备份包"]', backupPath);
  await new Promise((r) => setTimeout(r, 400));
  await check("!!document.querySelector('dialog[data-dialog=\"confirm\"]')", "选完备份包后展示恢复预览确认框");
  await browser("eval", "document.querySelector('dialog[data-dialog=\"confirm\"] [data-dialog-action=\"confirm\"]')?.click()");
  await new Promise((r) => setTimeout(r, 600));
  await check('document.body.innerText.includes("备份恢复完成")', "提示里报告备份恢复完成");
  await check('document.body.innerText.includes("这些内容无法从此包恢复")', "恢复回执说明包中缺失的数据");
  await browser("open", url);
  await check(
    'document.body.innerText.includes("备份往返记录")',
    "恢复后的素材出现在工作台里"
  );
  await check(
    'JSON.stringify(JSON.parse(localStorage.getItem("knowflick.searchHistory.v1"))) === JSON.stringify(["本机保留搜索", "备份搜索往返验证"])',
    "浏览器 v12 恢复保留本机顺序并合并备份搜索词"
  );
  // 备份的承诺是「无损」：边界内容也必须回来，不能被静默丢弃。
  const restoredIds = await browser(
    "eval",
    `JSON.stringify(JSON.parse(localStorage.getItem('knowflick.workspace.v1')).cards.map(c => c.id))`
  );
  await check(
    restoredIds.includes("restore-empty-title"),
    "空标题的卡片也恢复回来了"
  );
  await check(
    restoredIds.includes("restore-empty-body"),
    "空正文的卡片也恢复回来了"
  );
  await check(
    'JSON.parse(localStorage.getItem("knowflick.workspace.v1")).materials.some(m => m.id === "restore-empty-title-mat")',
    "空标题的素材也恢复回来了"
  );
  await check(
    'JSON.parse(localStorage.getItem("knowflick.workspace.v1")).materials.some(m=>m.title==="备份往返记录" && m.rawText.includes("kfbackup"))',
    "恢复后的正文逐字段一致"
  );
  await check(
    'JSON.parse(JSON.parse(localStorage.getItem("knowflick.workspace.v1")).settings).plugins["official-review-fsrs"].enabled === true',
    "备份里的插件设置也一并还原"
  );
  await clickButton("设置");
  await browser(
    "eval",
    "(()=>{const b=document.querySelector('[data-action=\"restore-kfbackup\"]');if(!b)return 'NO_BUTTON';b.click();return 'clicked'})()"
  );
  await new Promise((r) => setTimeout(r, 250));
  await check("!!document.querySelector('dialog[data-dialog=\"confirm\"]')", "第二次恢复同样弹确认（不因「重复操作」就静默执行）");
  await browser("eval", "document.querySelector('dialog[data-dialog=\"confirm\"] [data-dialog-action=\"confirm\"]')?.click()");
  await new Promise((r) => setTimeout(r, 200));
  await browser("upload", '[aria-label="选择备份包"]', backupPath);
  await new Promise((r) => setTimeout(r, 400));
  await browser("eval", "document.querySelector('dialog[data-dialog=\"confirm\"] [data-dialog-action=\"confirm\"]')?.click()");
  await new Promise((r) => setTimeout(r, 600));
  await check('document.body.innerText.includes("备份恢复完成") && document.body.innerText.includes("跳过")', "相同备份再次恢复时安全跳过已有记录");
  await browser("eval", `(()=>{const raw=JSON.parse(localStorage.getItem('knowflick.workspace.v1'));
    raw.materials.find(m=>m.id==='restore-empty-title-mat').title='本地新素材';
    raw.cards.find(c=>c.id==='restore-empty-title').reviewCount=9;
    localStorage.setItem('knowflick.workspace.v1',JSON.stringify(raw));return true})()`);
  await browser("open", url);
  await clickButton("设置");
  await browser(
    "eval",
    "(()=>{const b=document.querySelector('[data-action=\"restore-kfbackup\"]');if(!b)return 'NO_BUTTON';b.click();return 'clicked'})()"
  );
  await new Promise((r) => setTimeout(r, 250));
  await browser("eval", "document.querySelector('dialog[data-dialog=\"confirm\"] [data-dialog-action=\"confirm\"]')?.click()");
  await new Promise((r) => setTimeout(r, 200));
  await browser("upload", '[aria-label="选择备份包"]', backupPath);
  await new Promise((r) => setTimeout(r, 400));
  await browser("eval", "document.querySelector('dialog[data-dialog=\"confirm\"] [data-dialog-action=\"confirm\"]')?.click()");
  await new Promise((r) => setTimeout(r, 600));
  await check('document.body.innerText.includes("备份恢复是部分完成")', "旧版备份与本地内容冲突时报告部分恢复");
  await check(`(()=>{const data=JSON.parse(localStorage.getItem('knowflick.workspace.v1'));
    return data.materials.find(m=>m.id==='restore-empty-title-mat').title==='本地新素材' &&
      data.cards.find(c=>c.id==='restore-empty-title').reviewCount===9})()`, "冲突恢复不覆盖本地素材与学习进度");
  rmSync(backupPath, { force: true });
  console.log("PASS .kfbackup 从导出按钮到恢复输入框的整条链路可用");

  // 恢复：备份里的内容必须**全部**回来。
  // 恢复逻辑曾用 `if (!c.headline || !c.details) continue` 过滤卡片，
  // 于是「标题或正文为空」的卡在恢复时被静默丢弃——备份明明写进去了。
  const backupRoundTrip = await browser("eval", `(() => {
    const raw = JSON.parse(localStorage.getItem('knowflick.workspace.v1') || '{}');
    const now = Date.now();
    const emptyTitleCard = {
      id: 'restore-empty-title', category: '', headline: '', summary: '摘要',
      details: '正文内容不能为空', links: [], tags: [], source: 'seed', createdAt: now,
      editedAt: null, seenAt: null, swiped: null, isFavorite: false, favoritedAt: null,
      reviewCount: 0, masteryLevel: 0, lastReviewedAt: null, repetition: 0, intervalDays: 0,
      easeFactor: 2.5, stability: 0, difficulty: 0, subject: null, branch: null, level: null,
      track: null, orderKey: null, prereq: [],
    };
    const emptyBodyCard = {
      ...emptyTitleCard, id: 'restore-empty-body', headline: '有标题', details: '',
    };
    const emptyTitleMaterial = {
      id: 'restore-empty-title-mat', sourceType: 'web', title: '', sourceUrl: null,
      rawText: '正文', contentHash: '', mediaPath: null, mediaSizeBytes: 0,
      metadataJson: '{}', inboxStatus: 'inbox', createdAt: now, updatedAt: now,
    };
    raw.cards = [...(raw.cards || []), emptyTitleCard, emptyBodyCard];
    raw.materials = [...(raw.materials || []), emptyTitleMaterial];
    localStorage.setItem('knowflick.workspace.v1', JSON.stringify(raw));
    return true;
  })()`);
  await check(String(backupRoundTrip) === "true", "准备了一份含空标题/空正文/空标题素材的备份样本");

  // 模拟桌面命令，独立挂载实际授权面板；不接触用户数据库或真实令牌。
  await browser("eval", `(async()=>{
    const token='a'.repeat(64), grants=[];
    window.__TAURI_INTERNALS__={invoke:async(command,args)=>{
      if(command==='mcp_grant_list') return grants.map(g=>({...g}));
      if(command==='project_list') return [{id:'p1',name:'项目 A',description:'',createdAt:1,updatedAt:1,archivedAt:null}];
      if(command==='mcp_server_paths') return {scriptPath:'/test/tools/mcp-server.mjs',libraryDir:'/test/library',scriptExists:true};
      if(command==='mcp_grant_create'){const grant={id:'g1',...args.request,createdAt:1,revokedAt:null,policyVersion:1};grants.push(grant);return {grant,token};}
      // 新增审计读取：面板会与授权列表并发拉取，未模拟会让整页加载失败。
      if(command==='mcp_audit_list') return [];
      if(command==='sync_list_snapshots') return [];
      if(command==='mcp_grant_revoke'){const grant=grants.find(g=>g.id===args.id);if(grant)grant.revokedAt=2;return !!grant;}
      throw new Error('unexpected command');
    }};
    document.body.innerHTML='<div id="mcp-panel-test"></div>';
    const React=(await import('/node_modules/.vite/deps/react.js')).default;
    const dom=(await import('/node_modules/.vite/deps/react-dom_client.js')).default;
    const {McpGrantPanel}=await import('/src/ui/workspace/McpGrantPanel.tsx');
    const {AppDialogHost}=await import('/src/ui/workspace/AppDialog.tsx');
    dom.createRoot(document.getElementById('mcp-panel-test')).render(
      React.createElement(React.Fragment, null,
        React.createElement(McpGrantPanel,{dir:'/test/library',enabled:true}),
        React.createElement(AppDialogHost,null),
      )
    );
    return true;
  })()`);
  await check('!!document.querySelector(\'input[aria-label="连接名称"]\')', "桌面授权面板加载");
  await browser("fill", 'input[aria-label="连接名称"]', "测试客户端");
  await browser("select", 'select[aria-label="授权项目"]', "p1");
  await clickButton("创建连接授权");
  await check('!!document.querySelector(\'[aria-label="一次性连接配置"]\')', "创建授权后展示一次性配置");
  await clickButton("撤销");
  await new Promise((r) => setTimeout(r, 250));
  await check('!!document.querySelector(\'dialog[data-dialog="confirm"]\')', "撤销授权前弹应用内确认框");
  await browser("eval", "document.querySelector('dialog[data-dialog=\"confirm\"] [data-dialog-action=\"confirm\"]')?.click()");
  await new Promise((r) => setTimeout(r, 300));
  await check('document.body.innerText.includes("已撤销") && !document.querySelector(\'[aria-label="一次性连接配置"]\') && !document.body.innerText.includes("a".repeat(64))', "撤销时清除当前配置并更新状态");

  // 独立挂载设置页，以模拟上传回执验证缺口会展示给用户；不连接任何服务器。
  await browser("eval", `(async()=>{
    window.kfWebdavUploadOptions=[];
    window.kfWebdavCredentialWrites=0;
    window.kfDisplacedRequests=[];
    const revisions=Array.from({length:21}, (_,i)=>({id:21-i,noteId:'note-'+(21-i),revision:3,title:'保留稿 '+(21-i),bodyMd:'完整正文 '+(21-i),savedAt:1}));
    Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async (text)=>{window.kfCopiedRevision=text;}}});
    window.__TAURI_INTERNALS__={invoke:async(command,args)=>{
      if(command==='sync_list_displaced_revisions') {
        window.kfDisplacedRequests.push(args);
        return revisions.filter(item=>!args.before || item.id<args.before).slice(0,args.limit);
      }
      if(command==='read_webdav_credential') return '';
      if(command==='write_webdav_credential'){ window.kfWebdavCredentialWrites++; return null; }
      if(command==='webdav_upload_backup'){
        window.kfWebdavUploadOptions.push(args.remember);
        return {fileName:'test.kfbackup',bytes:10,sha256:'a'.repeat(64)};
      }
      throw new Error('unavailable in test');
    }};
    document.body.innerHTML='<div id="webdav-test"></div>';
    const React=(await import('/node_modules/.vite/deps/react.js')).default;
    const dom=(await import('/node_modules/.vite/deps/react-dom_client.js')).default;
    const {WorkspaceSettings}=await import('/src/ui/workspace/WorkspaceSettings.tsx');
    const {parseSettings}=await import('/src/domain/settings.ts');
    const {BACKUP_FORMAT_GAP}=await import('/src/domain/systemBackup.ts');
    const {webdavUploadBackup}=await import('/src/shell/store.ts');
    dom.createRoot(document.getElementById('webdav-test')).render(React.createElement(WorkspaceSettings,{
      dir:'/test/library',file:parseSettings('{}'),apiKey:'',reviewEnabled:false,materials:[],cards:[],
      onSave:async()=>{},onBack:()=>{},onWebdavUpload:async(target)=>({
        ...await webdavUploadBackup(target.url, target.username, target.password, target.passphrase, target.remember),
        gaps:[BACKUP_FORMAT_GAP]
      })
    }));return true;
  })()`);
  await check('!!document.querySelector(\'input[aria-label="WebDAV 地址"]\')', "桌面 WebDAV 设置已加载");
  await clickButton("数据与同步");
  await browser("fill", 'input[aria-label="WebDAV 地址"]', "https://example.test/backup");
  await browser("eval", `(()=>{document.querySelector('[data-action="webdav-upload"]').click();return true;})()`);
  await check('document.querySelector(\'[data-section="webdav"] [role="status"]\')?.innerText.includes("部分备份") && document.querySelector(\'[data-section="webdav"] [role="status"]\')?.innerText.includes("个人画像")', "WebDAV 回执明确显示缺口");

  await check('window.kfWebdavUploadOptions.length === 1 && window.kfWebdavUploadOptions[0] === false && window.kfWebdavCredentialWrites === 0', "默认上传只用本次密码，无独立凭据写入");
  await browser("eval", `(()=>{document.querySelector('[data-section="webdav"] input[type=checkbox]').click();return true;})()`);
  await browser("eval", `(()=>{document.querySelector('[data-action="webdav-upload"]').click();return true;})()`);
  await check('window.kfWebdavUploadOptions.length === 2 && window.kfWebdavUploadOptions[1] === true && window.kfWebdavCredentialWrites === 0', "勾选后由上传命令处理记住密码");

  // 同步区（P3）：浏览器里没有桌面壳，同步不可用——这时按钮必须**诚实地禁用**，
  // 而不是看起来能点、点了没反应。同时文案必须说明「这是明文同步」，
  // 不能让人以为有端到端加密。
  await check(
    '!!document.querySelector(\'[data-section="sync"]\') && document.querySelector(\'[data-section="sync"]\').innerText.includes("明文同步")',
    "同步区存在并说明当前是明文同步"
  );
  await browser(
    "eval",
    "(()=>{const d=document.querySelector('[data-section=\"sync\"] details.ws-adv');if(d)d.open=true;return !!d})()"
  );
  await check(
    'document.querySelector(\'[data-section="sync"]\').innerText.includes("双向") && document.querySelector(\'[data-section="sync"]\').innerText.includes("回退")',
    "同步区说明它是双向合并且留可回退快照"
  );
  // 前面 WebDAV 那段给 window 桩了 __TAURI_INTERNALS__，所以此刻 inShell() 返回真。
  // 要验「浏览器里同步不可用」必须先把这个桩清掉，否则测到的是壳内路径。
  // 这是测试环境污染，不是实现问题——但它恰好说明：桩过的全局会影响后面的断言。
  // 此刻 window 上有 WebDAV 那段留下的 __TAURI_INTERNALS__ 桩，等价于「在桌面壳里」。
  // 这一档验的是壳内行为：同步按钮可点（还有 webdavReady 会拦着，这里只确认它挂上了）。
  // 浏览器下的禁用另起一次全新渲染来验——React 不会因为 delete window.X 自动重渲染，
  // 我第一版既没有重渲染、又删了容器，结果同步区整个消失；这两条都别再犯。
  const inShellButton = await evaluate(
    '(()=>{const b=document.querySelector(\'[data-section="sync"] [data-action="sync-run"]\');return b?{found:true,html:b.outerHTML.slice(0,120)}:{found:false}})()'
  );
  if (!inShellButton.found) {
    assert.fail(`同步区里找不到「立即同步」按钮：${JSON.stringify(inShellButton)}`);
  }
  console.log("PASS 同步区在设置页里渲染出「立即同步」按钮");

  const displaced = '[aria-label="被覆盖的本地笔记版本"]';
  await check('window.kfDisplacedRequests.length === 0', "未点开时不读取被覆盖版本");
  await clickButton("查看被覆盖的本地版本");
  await check('document.querySelectorAll(' + JSON.stringify(displaced + ' details') + ').length === 20 && window.kfDisplacedRequests[0]?.limit === 21', "设置页只展示第一页");
  await clickButton("查看更多版本");
  await check('document.querySelectorAll(' + JSON.stringify(displaced + ' details') + ').length === 21 && window.kfDisplacedRequests[1]?.before === 2 && window.kfDisplacedRequests[1]?.dir === "/test/library"', "第二页使用最后一个可见版本作为游标");
  const earliest = '[data-displaced-id="1"]';
  await browser("click", earliest + " summary");
  await check('document.querySelector(' + JSON.stringify(earliest + ' pre') + ')?.textContent === "完整正文 1"', "可展开较早版本的完整正文");
  // 本节页与签一面重渲染会抹掉列表，所以复制必须在同一页里单独初始化一个实例，
  // 并且先点开某个具体条目，再从该条目内部的按钮复制——不靠位置猜。
  await browser("eval", '(async()=>{' +
    'window.kfCopiedRevision=null;' +
    'Object.defineProperty(navigator,"clipboard",{configurable:true,value:{writeText:async(t)=>{window.kfCopiedRevision=t;}}});' +
    'window.__TAURI_INTERNALS__={invoke:async(c,a)=>[{id:1,noteId:"n1",revision:3,title:"保留稿",bodyMd:"完整正文 1",savedAt:1}]};' +
    'document.body.innerHTML="<div id=\'copy-test\'></div>";' +
    'const React=(await import("/node_modules/.vite/deps/react.js")).default;' +
    'const dom=(await import("/node_modules/.vite/deps/react-dom_client.js")).default;' +
    'const {DisplacedRevisionsPanel}=await import("/src/ui/workspace/DisplacedRevisionsPanel.tsx");' +
    'dom.createRoot(document.getElementById("copy-test")).render(React.createElement(DisplacedRevisionsPanel,{dir:"/test"}));' +
    'await new Promise(r=>setTimeout(r,300));' +
    '[...document.querySelectorAll("#copy-test button")].find(b=>b.textContent.includes("查看")).click();' +
    'await new Promise(r=>setTimeout(r,300));' +
    'const d=document.querySelector("#copy-test details");d.open=true;' +
    '[...d.querySelectorAll("button")].find(b=>b.textContent.includes("复制")).click();' +
    'await new Promise(r=>setTimeout(r,300));return true;})()');
  await check('window.kfCopiedRevision === "完整正文 1"', "复制的是选中版本的完整正文");

  // 浏览器下的禁用态：必须**全新渲染一次**才测得准。
  // 不能沿用上面那个实例——它是在 window 有 __TAURI_INTERNALS__ 桩时渲染的，
  // 而 React 不会因为外部删掉全局属性而重渲染（disabled 会保持旧值）。
  // 用与 MCP 面板同一套做法：整块 body 换掉，挂一个干净实例。
  await browser("eval", `(async()=>{
    delete window.__TAURI_INTERNALS__;
    document.body.innerHTML='<div id="sync-browser-test"></div>';
    const React=(await import('/node_modules/.vite/deps/react.js')).default;
    const dom=(await import('/node_modules/.vite/deps/react-dom_client.js')).default;
    const {parseSettings}=await import('/src/domain/settings.ts');
    const {WorkspaceSettings}=await import('/src/ui/workspace/WorkspaceSettings.tsx');
    dom.createRoot(document.getElementById('sync-browser-test')).render(React.createElement(WorkspaceSettings,{
      dir:'/test/library',file:parseSettings('{}'),apiKey:'',reviewEnabled:false,materials:[],cards:[],
      onSave:async()=>{},onBack:()=>{},onWebdavUpload:async()=>({fileName:'x',sha256:'y',bytes:1,gaps:[]})
    }));
    await new Promise(r=>setTimeout(r,300));
    return true;
  })()`);
  const browserSync = await evaluate(
    '(()=>{const sec=document.querySelector(\'[data-section="sync"]\');const b=sec&&sec.querySelector(\'[data-action="sync-run"]\');return {section:!!sec,found:!!b,disabled:b?b.disabled:null}})()'
  );
  if (!browserSync.section) {
    assert.fail(`浏览器下重新渲染后找不到同步区：${JSON.stringify(browserSync)}`);
  }
  if (!browserSync.found) {
    assert.fail(`浏览器下重新渲染后找不到「立即同步」按钮：${JSON.stringify(browserSync)}`);
  }
  assert.equal(browserSync.disabled, true, "浏览器内「立即同步」必须禁用——不能让用户以为点了就能同步");
  console.log("PASS 浏览器内「立即同步」禁用（不假装可用）");
  // 口令行必须落在同步区内（右界不超出、且与保存按钮同排）：
  // 这一行是「输入框 flex 1 1 200px + 两个按钮」拼出来的，窄栏或改样式时最容易错位，
  // 而错位在功能测试里看不出来（元素仍在、点击也仍有效）。
  const passphraseRow = await evaluate(
    '(()=>{const sec=document.querySelector(\'[data-section="sync"]\');' +
    'const i=sec&&sec.querySelector(\'[data-field="sync-passphrase"]\');' +
    'const b=sec&&sec.querySelector(\'[data-action="sync-save-passphrase"]\');' +
    'if(!i||!b)return{found:false};' +
    'const si=sec.getBoundingClientRect(),bi=b.getBoundingClientRect(),ii=i.getBoundingClientRect();' +
    'return{found:true,sectionRight:si.right,inputRight:ii.right,saveRight:bi.right,' +
    'sameRow:Math.abs(ii.y-bi.y)<=2,inside:ii.right<=si.right+1&&bi.right<=si.right+1}})()'
  );
  if (!passphraseRow.found) {
    assert.fail(`找不到同步口令输入或保存按钮：${JSON.stringify(passphraseRow)}`);
  }
  assert.equal(passphraseRow.inside, true, "口令行不能溢出同步区（右界须不超过区块右界）");
  assert.equal(passphraseRow.sameRow, true, "口令输入与「保存口令」必须同排——换行会让它看起来像两件事");
  console.log("PASS 口令行落在同步区内且与保存按钮同排");
  await check(
    'document.querySelector(\'[data-section="sync"]\').innerText.includes("撤不掉")',
    "撤销设备的边界写进界面：撤不掉已下载内容"
  );

  console.log("Plugins / backup / MCP settings smoke complete.");
} finally {
  await browser("close").catch(() => {});
}

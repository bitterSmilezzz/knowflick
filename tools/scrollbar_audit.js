/**
 * 滚动条底色审计（在页面里求值的一段 JS）。
 *
 * 原来的守门只量了滚动条宽度（断言 width >= 0，等于没判），却挂着
 * 「深色滚动条不该是浏览器默认的亮白条」的说法——那是假覆盖：宽度正常
 * 和「是不是白条」毫无关系。
 *
 * 这里查真实的东西：滚动条拇指色是不是跟着主题走，深色档下够不够暗。
 *
 * 取值用**计算后的 scrollbar-color**（标准属性，浏览器真正认的那个），
 * 不去解析 ::-webkit-scrollbar-thumb 规则：规则里写的是
 * background: var(--line)，CSSOM 会把它展开成一堆空长属性
 * （自定义属性待替换时 longhand 不落地），从规则原文里读不到颜色。
 * scrollbar-color 不是简写，计算值能直接拿到解析好的 rgb。
 */
(() => {
  const ws = document.querySelector('.ws');
  if (!ws) return { ok: false, reason: '找不到 .ws 根节点' };
  const appearance = ws.getAttribute('data-appearance');

  const lum = (value) => {
    const raw = String(value || '').trim();
    if (raw.startsWith('#')) {
      let h = raw.slice(1);
      if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
      if (!/^[0-9a-fA-F]{6}$/.test(h)) return null;
      const n = parseInt(h, 16);
      return (((n >> 16) & 255) * 0.2126 + ((n >> 8) & 255) * 0.7152 + (n & 255) * 0.0722) / 255;
    }
    const rgb = /^rgba?\(([^)]+)\)$/.exec(raw);
    if (!rgb) return null;
    const parts = rgb[1].split(',').map(v => parseFloat(v));
    if (parts.length < 3 || parts.some(v => Number.isNaN(v))) return null;
    return (parts[0] * 0.2126 + parts[1] * 0.7152 + parts[2] * 0.0722) / 255;
  };

  const cs = getComputedStyle(ws);
  const declared = (cs.getPropertyValue('scrollbar-color') || '').trim();
  if (!declared) {
    // 浏览器不认 scrollbar-color：无法自动验证颜色，只确认应用有没有
    // 声明 ::-webkit 规则。不谎报通过——由调用方按「无法验证」呈现。
    let webkit = false;
    for (const sheet of Array.from(document.styleSheets)) {
      let rules = null;
      try { rules = sheet.cssRules; } catch { rules = null; }
      if (!rules) continue;
      for (const rule of Array.from(rules)) {
        const sel = rule.selectorText || '';
        if (sel.indexOf('::-webkit-scrollbar-thumb') >= 0 && sel.indexOf(':hover') < 0) webkit = true;
      }
    }
    return { ok: true, unverifiable: true, webkit, appearance, reason: '浏览器不支持 scrollbar-color，无法自动验证颜色' };
  }

  // scrollbar-color: <thumb> <track>。计算值里 rgb() 自带空格，不能按空格切，
  // 用正则把颜色一个个抠出来，第一个才是拇指色。
  const COLOR_RE = /rgba?\([^)]*\)|#[0-9a-fA-F]{3,8}|\b[a-zA-Z]+\b/g;
  const colors = declared.match(COLOR_RE) || [];
  const thumbRaw = colors[0] || '';
  const l = lum(thumbRaw);
  if (l === null) {
    return { ok: false, reason: '滚动条拇指色解析不出亮度：' + thumbRaw, declared, appearance };
  }
  const limit = appearance === 'dark' ? 0.5 : 1.1;
  return {
    ok: l < limit,
    reason: l >= limit
      ? '滚动条拇指色在' + appearance + '档仍然太亮（亮度 ' + l.toFixed(2) + '，色值 ' + thumbRaw + '）'
      : '',
    declared,
    thumb: thumbRaw,
    lum: +l.toFixed(3),
    appearance,
  };
})()

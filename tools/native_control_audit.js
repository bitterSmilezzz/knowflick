/**
 * 原生控件底色审计（在页面里求值的一段 JS）。
 *
 * 为什么不能只看 getComputedStyle：原生 <select> 的底色是浏览器默认样式画的，
 * computed style 只说「透明」，看不出它实际渲染成白底还是深底。白底白字那次
 * 事故就是这么漏过去的——computed 看着没问题，屏幕上完全看不见文字。
 *
 * 所以判据分两层：
 *  1. color-scheme 必须与应用外观一致（light / dark），原生控件才跟着应用走，
 *     而不是跟着操作系统走；
 *  2. 每个原生控件自己声明底色，不把渲染交给浏览器默认。
 *     显式写 background: transparent 也算「声明了」——那表示「透出父层底色」，
 *     和「压根没写」是两回事：后者会被浏览器画上自己的默认底色。
 *
 * 只查 select 与文本型 input / textarea：checkbox、radio、file 这些是 UA 自绘，
 * 不存在「底色被父层透出」这回事，混进来只会误报。
 *
 * 单独成文件是因为这段代码里没有反引号也没必要转义——留在守门脚本里只会
 * 让「模板字符串里再嵌模板字符串」那种坑复发。
 */
(() => {
  const TEXTUAL = new Set(['', 'text', 'search', 'email', 'url', 'number', 'password', 'tel']);

  /** 元素自己有没有声明过底色（任何匹配它的规则里出现 background* 即算）。 */
  function declaresBackground(el) {
    const inline = el.style;
    if (inline) {
      const v = inline.getPropertyValue('background-color')
        || inline.getPropertyValue('background-image')
        || inline.getPropertyValue('background');
      if (v && v !== 'initial') return true;
    }
    const scan = (rules) => {
      for (const rule of rules) {
        if (rule.selectorText) {
          let m = false;
          try { m = el.matches(rule.selectorText); } catch { m = false; }
          if (m) {
            const s = rule.style;
            const bg = s.getPropertyValue('background-color');
            const bgi = s.getPropertyValue('background-image');
            const bgs = s.getPropertyValue('background');
            if ((bg && bg !== 'initial') || (bgi && bgi !== 'initial') || (bgs && bgs !== 'initial')) return true;
          }
        }
        // Chrome 的 CSSStyleRule 也有 cssRules（嵌套 CSS），两处都要看。
        if (rule.cssRules && rule.cssRules.length) {
          if (scan(rule.cssRules)) return true;
        }
      }
      return false;
    };
    for (const sheet of Array.from(document.styleSheets)) {
      let rules = null;
      try { rules = sheet.cssRules; } catch { rules = null; }
      if (rules && scan(rules)) return true;
    }
    return false;
  }

  const undeclared = [];
  for (const el of document.querySelectorAll('.ws select, .ws input, .ws textarea')) {
    const tag = el.tagName.toLowerCase();
    const type = (el.getAttribute('type') || '').toLowerCase();
    if (tag === 'input' && !TEXTUAL.has(type)) continue;
    const r = el.getBoundingClientRect();
    const cs = getComputedStyle(el);
    if (!r.width || !r.height) continue;
    if (cs.visibility === 'hidden' || cs.opacity === '0') continue;
    if (declaresBackground(el)) continue;
    undeclared.push({
      tag,
      type,
      label: (el.getAttribute('aria-label') || el.textContent || el.placeholder || '').trim().slice(0, 24),
    });
  }

  const ws = document.querySelector('.ws');
  return {
    appearance: ws ? ws.getAttribute('data-appearance') : null,
    colorScheme: ws ? getComputedStyle(ws).colorScheme : null,
    undeclared,
  };
})()

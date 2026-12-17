// 无障碍自动审计片段（由 taste_usability_gate.mjs 逐路由 evaluate）。
// 只做可客观判定的项：可交互控件的可访问名称、表单标签、图片 alt、重复 id、
// 正 tabindex、aria-hidden 内可聚焦元素、role=button 是否可键盘聚焦。
(() => {
  const visible = (el) => {
    const rect = el.getBoundingClientRect();
    const style = getComputedStyle(el);
    return rect.width > 0 && rect.height > 0 && style.visibility !== "hidden" && style.display !== "none";
  };
  const ariaHidden = (el) => !!el.closest('[aria-hidden="true"]');
  const textOf = (el) => (el.innerText || el.textContent || "").trim().replace(/\s+/g, " ");
  const accessibleName = (el) => {
    const aria = (el.getAttribute("aria-label") || "").trim();
    if (aria) return { name: aria, source: "aria-label" };
    const labelledby = (el.getAttribute("aria-labelledby") || "").trim();
    if (labelledby) {
      const labelText = labelledby
        .split(/\s+/)
        .map((id) => document.getElementById(id))
        .filter(Boolean)
        .map(textOf)
        .join(" ")
        .trim();
      if (labelText) return { name: labelText, source: "aria-labelledby" };
    }
    if (el.tagName === "INPUT" || el.tagName === "SELECT" || el.tagName === "TEXTAREA") {
      const labels = el.labels ? [...el.labels].map(textOf).join(" ").trim() : "";
      if (labels) return { name: labels, source: "label" };
      const title = (el.getAttribute("title") || "").trim();
      if (title) return { name: title, source: "title" };
      const placeholder = (el.getAttribute("placeholder") || "").trim();
      if (placeholder) return { name: placeholder, source: "placeholder" };
      const alt = (el.getAttribute("alt") || "").trim();
      if (alt) return { name: alt, source: "alt" };
      return { name: "", source: "" };
    }
    const visibleText = textOf(el);
    if (visibleText) return { name: visibleText, source: "text" };
    const title = (el.getAttribute("title") || "").trim();
    if (title) return { name: title, source: "title" };
    return { name: "", source: "" };
  };
  const describe = (el) => {
    const cls = String(el.className || "").slice(0, 50);
    return `${el.tagName.toLowerCase()}${cls ? "." + cls.split(/\s+/)[0] : ""}`;
  };

  const selector =
    '.ws button, .ws a[href], .ws input, .ws select, .ws textarea, .ws [role="button"], .ws [role="option"], .ws [tabindex]:not([tabindex="-1"])';
  const unnamed = [];
  let controls = 0;
  for (const el of document.querySelectorAll(selector)) {
    if (!visible(el) || ariaHidden(el) || el.disabled) continue;
    if (el.tagName === "INPUT" && el.type === "hidden") continue;
    controls++;
    const named = accessibleName(el);
    if (!named.name) {
      unnamed.push(`${describe(el)}：${el.outerHTML.slice(0, 120)}`);
    }
  }

  const placeholderOnly = [];
  for (const el of document.querySelectorAll(".ws input, .ws select, .ws textarea")) {
    if (!visible(el) || ariaHidden(el)) continue;
    if (el.tagName === "INPUT" && el.type === "hidden") continue;
    const named = accessibleName(el);
    if (named.source === "placeholder") {
      placeholderOnly.push(`${describe(el)}：${named.name.slice(0, 40)}`);
    }
  }

  const imagesWithoutAlt = [...document.querySelectorAll(".ws img")]
    .filter((el) => visible(el) && !el.hasAttribute("alt"))
    .map((el) => el.outerHTML.slice(0, 120));

  const idCounts = new Map();
  for (const el of document.querySelectorAll("[id]")) {
    if (!visible(el)) continue;
    idCounts.set(el.id, (idCounts.get(el.id) || 0) + 1);
  }
  const duplicateIds = [...idCounts.entries()].filter(([, count]) => count > 1).map(([id, count]) => `${id}×${count}`);

  const positiveTabindex = [...document.querySelectorAll(".ws [tabindex]")]
    .filter((el) => parseInt(el.getAttribute("tabindex"), 10) > 0)
    .map((el) => el.outerHTML.slice(0, 100));

  const hiddenFocusable = [
    ...document.querySelectorAll(
      '.ws [aria-hidden="true"] button, .ws [aria-hidden="true"] a[href], .ws [aria-hidden="true"] input, .ws [aria-hidden="true"] select, .ws [aria-hidden="true"] textarea, .ws [aria-hidden="true"] [tabindex]'
    ),
  ]
    .filter((el) => visible(el) && !el.disabled && el.getAttribute("tabindex") !== "-1")
    .map((el) => el.outerHTML.slice(0, 100));

  const roleButtonNotFocusable = [...document.querySelectorAll('.ws [role="button"]')]
    .filter((el) => visible(el) && !ariaHidden(el) && el.tabIndex < 0)
    .map((el) => el.outerHTML.slice(0, 120));

  return {
    controls,
    unnamed: unnamed.slice(0, 8),
    unnamedCount: unnamed.length,
    placeholderOnly: placeholderOnly.slice(0, 8),
    placeholderCount: placeholderOnly.length,
    imagesWithoutAlt: imagesWithoutAlt.slice(0, 8),
    imageCount: imagesWithoutAlt.length,
    duplicateIds: duplicateIds.slice(0, 8),
    positiveTabindex: positiveTabindex.slice(0, 8),
    hiddenFocusable: hiddenFocusable.slice(0, 8),
    roleButtonNotFocusable: roleButtonNotFocusable.slice(0, 8),
  };
})()

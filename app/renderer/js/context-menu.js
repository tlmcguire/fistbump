// The right-click menu: one themed component and a list of resolvers that decide what a click on a given thing offers.
// Built in: https links, tracker rows, job cards and rows, and selected text. Plugins add items through
// Fistbump.contextMenu.add (js/extensions.js). Text fields keep the system's own menu (cut, copy, paste, spelling).
// Items run the page's existing controls, so a row's menu does exactly what its buttons do.
window.ContextMenu = (() => {
  let panel = null;
  let opener = null;
  let menuLayer = null;

  const el = (tag, attrs = {}, text) => {
    const e = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
    if (text != null) e.textContent = text;
    return e;
  };
  const clipboard = text => navigator.clipboard?.writeText?.(text).catch(() => {});
  const selectionText = () => String(window.getSelection?.()?.toString?.() || "").trim();

  function close(restore = true) {
    if (!panel) return;
    if (menuLayer) { window.Keyboard?.stack.pop(); menuLayer = null; }
    panel.remove();
    panel = null;
    if (restore && opener && document.contains(opener)) opener.focus?.();
    opener = null;
  }

  // items: {label, run, icon (a short glyph), disabled, danger, check, hint (shortcut)} | {heading} | "-"
  function open(x, y, items) {
    close(false);
    const list = items.filter(Boolean);
    if (!list.length) return null;
    opener = document.activeElement;
    panel = el("div", {class: "menustrip-panel ctx-menu", role: "menu", "aria-label": "Actions"});
    for (const it of list) {
      if (it === "-") { panel.appendChild(el("div", {class: "menustrip-sep", role: "separator"})); continue; }
      if (it.heading) { panel.appendChild(el("div", {class: "menustrip-heading", role: "presentation"}, it.heading)); continue; }
      const b = el("button", {type: "button", role: it.check != null ? "menuitemcheckbox" : "menuitem", tabindex: "-1"});
      if (it.check != null) b.setAttribute("aria-checked", String(Boolean(it.check)));
      if (it.disabled) b.disabled = true;
      if (it.danger) b.classList.add("danger");
      b.append(el("span", {class: "menustrip-tick", "aria-hidden": "true"}, it.check ? "✓" : (it.icon || "")), el("span", {class: "menustrip-label"}, it.label));
      if (it.hint) b.append(el("kbd", {}, it.hint));
      b.addEventListener("click", () => { const back = opener; close(false); back?.focus?.(); it.run?.(); });
      b.addEventListener("mousemove", () => { if (!b.disabled && document.activeElement !== b) b.focus(); });
      panel.appendChild(b);
    }
    //Measure before the first paint: hiding it for this single layout read avoids a visible jump
    //from the raw click point to the clamped edge on the next frame.
    panel.style.visibility = "hidden";
    document.body.appendChild(panel);
    const box = panel.getBoundingClientRect();
    const left = Math.max(4, Math.min(x, innerWidth - box.width - 6));
    const top = Math.max(4, Math.min(y, innerHeight - box.height - 6));
    panel.style.transformOrigin = `${x > innerWidth / 2 ? "right" : "left"} ${y > innerHeight / 2 ? "bottom" : "top"}`;
    panel.style.left = `${left}px`;
    panel.style.top = `${top}px`;
    panel.style.visibility = "";
    menuLayer = window.Keyboard?.stack.push(() => close());
    return panel;
  }

  const items = () => [...(panel?.querySelectorAll('[role^="menuitem"]:not(:disabled)') || [])];
  document.addEventListener("keydown", e => {
    if (!panel) return;
    const list = items();
    const at = list.indexOf(document.activeElement);
    const go = delta => { e.preventDefault(); e.stopPropagation(); list[window.Keyboard ? window.Keyboard.step(at, delta, list.length) : ((at + delta + list.length) % list.length)]?.focus(); };
    if (e.key === "ArrowDown" || e.key === "ArrowRight") go(1);
    else if (e.key === "ArrowUp" || e.key === "ArrowLeft") go(-1);
    else if (e.key === "Home") { e.preventDefault(); e.stopPropagation(); list[0]?.focus(); }
    else if (e.key === "End") { e.preventDefault(); e.stopPropagation(); list[list.length - 1]?.focus(); }
    else if (e.key === "Home") go(0);
    else if (e.key === "End") go(-1);
    else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); }
    else if (e.key === "Tab") close(false);
  }, true);
  document.addEventListener("mousedown", e => { if (panel && !panel.contains(e.target)) close(false); }, true);
  document.addEventListener("scroll", () => close(false), true);
  window.addEventListener("blur", () => close(false));
  window.addEventListener("resize", () => close(false));

  // ---- what each kind of target offers ----
  const click = (root, selector) => root.querySelector(selector)?.click();
  const STAGES = ["Saved", "Applied", "Interviewing", "Offered", "Rejected"];

  const forLink = a => {
    const href = a.href || "";
    if (!href.startsWith("https://")) return null;
    return [
      {label: "Open in Browser", run: () => (window.api?.openReleases ? window.api.openReleases(href) : window.open(href, "_blank", "noopener"))},
      {label: "Copy Link", run: () => clipboard(href)},
    ];
  };

  const forTrackerRow = tr => {
    const select = tr.querySelector(".tr3-stage-select");
    const title = tr.querySelector(".tr3-title")?.textContent?.trim() || "";
    const company = tr.querySelector(".tr3-company [translate]")?.textContent?.trim() || "";
    const archive = [...tr.querySelectorAll(".tr3-icon")].find(b => /^(un)?archive/i.test(b.getAttribute("aria-label") || ""));
    return [
      {label: "Open Job", run: () => click(tr, ".tr3-title")},
      {label: "Open Company Site", run: () => click(tr, ".tr3-site"), disabled: !tr.querySelector(".tr3-site")},
      "-",
      select ? {heading: "Move to"} : null,
      ...(select ? STAGES.map(s => ({label: s, check: select.value === s, run: () => { select.value = s; select.dispatchEvent(new Event("change", {bubbles: true})); }})) : []),
      "-",
      {label: "Copy Title and Company", run: () => clipboard([title, company].filter(Boolean).join(" at "))},
      {label: "Copy Company", run: () => clipboard(company), disabled: !company},
      archive ? {label: /^un/i.test(archive.getAttribute("aria-label")) ? "Unarchive" : "Archive", run: () => archive.click()} : null,
      {label: "Delete…", danger: true, run: () => click(tr, ".tr3-danger"), disabled: !tr.querySelector(".tr3-danger")},
    ];
  };

  const forJob = node => {
    const title = node.querySelector(".jl3-main b")?.textContent?.trim() || "";
    const company = node.querySelector(".jl3-main .ink-2")?.textContent?.trim() || "";
    const moves = [...node.querySelectorAll(".jl3-moves button")];
    const url = /^https?:\/\//i.test(node.dataset.url || "") ? node.dataset.url : "";
    return [
      {label: "Open Job", run: () => click(node, ".jl3-card-open, .jl3-open")},
      url ? {label: "Open Posting in Browser", run: () => (window.api?.openReleases ? window.api.openReleases(url) : window.open(url, "_blank", "noopener"))} : null,
      ...(moves.length ? ["-", ...moves.map(b => ({label: b.getAttribute("aria-label") || b.title || "Move", run: () => b.click()}))] : []),
      "-",
      {label: "Copy Title and Company", run: () => clipboard([title, company.split(" · ")[0]].filter(Boolean).join(" at "))},
      url ? {label: "Copy Link", run: () => clipboard(url)} : null,
    ];
  };

  const forSelection = text => {
    const short = text.length > 28 ? `${text.slice(0, 27)}…` : text;
    return [
      {label: "Copy", hint: "Ctrl+C", run: () => document.execCommand("copy")},
      {label: `Search jobs for “${short}”`, run: () => window.Omnibox?.route?.(text)},
    ];
  };

  function itemsFor(target) {
    if (!(target instanceof Element)) return [];
    let built = [];
    const link = target.closest("a[href]");
    const tr = target.closest("tr[data-id]");
    const job = target.closest("[data-job]");
    if (link && forLink(link)) built = forLink(link);
    else if (tr) built = forTrackerRow(tr);
    else if (job) built = forJob(job);
    else if (selectionText()) built = forSelection(selectionText());
    const extra = window.Fistbump?.contextMenu.forTarget(target) || [];
    if (extra.length) built = [...built, ...(built.length ? ["-"] : []), ...extra.map(x => ({label: x.label, run: () => x.run?.(target)}))];
    return built;
  }

  // Capture phase and stopImmediatePropagation: this owns the right-click, so the bridge's link-only menu never also opens.
  document.addEventListener("contextmenu", event => {
    const target = event.target;
    if (target instanceof Element && target.closest("input, textarea, select, [contenteditable='true'], .menustrip-panel")) return; //the system's own menu
    const built = itemsFor(target);
    event.preventDefault();
    event.stopImmediatePropagation();
    if (built.length) { open(event.clientX, event.clientY, built); items()[0]?.focus({preventScroll: true}); }
    else close(false);
  }, true);

  // keyboard: the Menu key and Shift+F10 open the menu for the focused row
  document.addEventListener("keydown", event => {
    if (event.key !== "ContextMenu" && !(event.shiftKey && event.key === "F10")) return;
    const target = document.activeElement;
    if (!(target instanceof Element)) return;
    const rect = target.getBoundingClientRect();
    const built = itemsFor(target);
    if (!built.length) return;
    event.preventDefault();
    open(rect.left + 12, rect.bottom - 4, built);
    items()[0]?.focus({preventScroll: true});
  });

  return {open, close, itemsFor};
})();

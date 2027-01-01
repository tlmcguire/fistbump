// The menu strip: File, Edit, View, Go, Window and Help in the titlebar on Windows and Linux, where the window has no
// system menu bar. The menus come from the host (src-tauri/src/menus.rs, `app:menuModel`), the same table the macOS
// menu bar is built from. Items run through Desktop.menu (the page's own actions) or the host (Settings, Quit, links).
// macOS keeps its system menu bar, so nothing is drawn there.
window.MenuStrip = (() => {
  const api = window.api;
  const desk = api?.desktop;
  const platform = api?.platform;
  if (!desk?.menuModel || (platform !== "win32" && platform !== "linux")) return {about() {}};

  const bar = document.querySelector(".titlebar");
  let model = [];
  let buttons = [];
  let panel = null;
  let openAt = -1;
  let returnFocus = null;
  let lastRun = {key: "", at: 0};

  const el = (tag, attrs = {}, text) => {
    const e = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
    if (text != null) e.textContent = text;
    return e;
  };
  const kbdText = accel => accel ? accel.replace("CmdOrCtrl", "Ctrl").replace(/\+/g, "+") : "";
  const win = () => window.__TAURI__?.window?.getCurrentWindow?.();

  // ---- running an item ----
  const edit = {
    undo: () => document.execCommand("undo"),
    redo: () => document.execCommand("redo"),
    cut: () => document.execCommand("cut"),
    copy: () => document.execCommand("copy"),
    selectAll: () => document.execCommand("selectAll"),
    paste: async () => {
      if (document.execCommand("paste")) return;
      const field = document.activeElement;
      const text = await navigator.clipboard?.readText?.().catch(() => "");
      if (text && field && (field.matches?.("input, textarea") || field.isContentEditable)) document.execCommand("insertText", false, text);
    },
  };
  const roles = {
    ...edit,
    minimize: () => win()?.minimize(),
    maximize: () => win()?.toggleMaximize(),
    close: () => win()?.close(),
    fullscreen: async () => { const w = win(); if (w) w.setFullscreen(!(await w.isFullscreen())); },
  };
  const run = entry => {
    //the menu's key and the host's own accelerator can both arrive; one press runs once
    const key = entry.id || entry.role;
    const now = performance.now();
    if (key === lastRun.key && now - lastRun.at < 200) return;
    lastRun = {key, at: now};
    if (entry.ext) entry.ext.run?.();
    else if (entry.role) roles[entry.role]?.();
    else if (entry.id?.startsWith("do:")) window.Desktop?.menu?.(entry.id.slice(3));
    else if (entry.id) desk.menuInvoke(entry.id).catch(() => {});
  };

  // ---- ticks follow Settings ----
  const checked = id => {
    const P = window.Prefs;
    if (!P) return false;
    if (id === "do:bar-top") return P.get("barPosition") === "top";
    if (id.startsWith("do:mode-")) return P.get("mode") === id.slice(8);
    return false;
  };

  // ---- the dropdown ----
  const flat = items => items.flatMap(i => i.submenu ? [{heading: i.label}, ...i.submenu] : [i]);
  const itemButtons = () => [...panel.querySelectorAll('[role^="menuitem"]')];
  const focusItem = (n, wrap = true) => {
    const list = itemButtons();
    if (!list.length) return;
    const at = wrap ? (n + list.length) % list.length : Math.max(0, Math.min(list.length - 1, n));
    list[at].focus();
  };

  function close(restore = true) {
    if (!panel) return;
    panel.remove();
    panel = null;
    buttons.forEach(b => b.setAttribute("aria-expanded", "false"));
    openAt = -1;
    if (restore) (returnFocus && document.contains(returnFocus) ? returnFocus : null)?.focus?.();
  }

  function open(i, focusFirst) {
    if (openAt === i) return;
    const r = buttons[i].getBoundingClientRect();
    const had = panel;
    if (had) { had.remove(); panel = null; } else returnFocus = document.activeElement?.closest?.(".menustrip") ? returnFocus : document.activeElement;
    buttons.forEach((b, n) => b.setAttribute("aria-expanded", String(n === i)));
    openAt = i;
    const menu = model[i];
    panel = el("div", {class: "menustrip-panel", role: "menu", "aria-label": menu.label});
    if (had) panel.classList.add("menustrip-swap");
    const added = window.Fistbump?.menu.items(menu.id) || [];
    const entries = added.length ? [...flat(menu.items), "-", ...added.map(a => ({id: `ext:${a.id}`, label: a.label, accel: a.accel, ext: a}))] : flat(menu.items);
    for (const entry of entries) {
      if (entry === "-") { panel.appendChild(el("div", {class: "menustrip-sep", role: "separator"})); continue; }
      if (entry.heading) { panel.appendChild(el("div", {class: "menustrip-heading", role: "presentation"}, entry.heading)); continue; }
      const isCheck = Boolean(entry.check);
      const label = entry.role === "maximize" && document.documentElement.classList.contains("win-maximized") ? "Restore"
        : entry.role === "fullscreen" && document.fullscreenElement ? "Exit Full Screen" : entry.label;
      const b = el("button", {type: "button", role: isCheck ? "menuitemcheckbox" : "menuitem", tabindex: "-1"});
      if (isCheck) b.setAttribute("aria-checked", String(checked(entry.id)));
      b.append(el("span", {class: "menustrip-tick", "aria-hidden": "true"}, isCheck && checked(entry.id) ? "✓" : ""), el("span", {class: "menustrip-label"}, label));
      if (entry.accel) b.append(el("kbd", {}, kbdText(entry.accel)));
      b.addEventListener("click", () => { const back = returnFocus; close(false); back?.focus?.(); run(entry); });
      b.addEventListener("mousemove", () => { if (document.activeElement !== b) b.focus(); });
      panel.appendChild(b);
    }
    //Append hidden, measure once, then place. A deferred rAF clamp would let the opening animation
    //start at the unclamped spot and hop sideways a frame later near the right edge.
    panel.style.visibility = "hidden";
    panel.style.left = `${Math.max(4, r.left)}px`;
    panel.style.top = `${r.bottom}px`;
    document.body.appendChild(panel);
    const w = panel.getBoundingClientRect().width;
    if (r.left + w > innerWidth - 4) panel.style.left = `${Math.max(4, innerWidth - w - 4)}px`;
    panel.style.visibility = "";
    if (focusFirst) focusItem(0);
  }

  function build() {
    const strip = el("div", {class: "menustrip", role: "menubar", "aria-label": "Application menu"});
    buttons = model.map((m, i) => {
      const b = el("button", {type: "button", role: "menuitem", "aria-haspopup": "menu", "aria-expanded": "false", tabindex: i ? "-1" : "0"}, m.label);
      b.addEventListener("click", () => (openAt === i ? close() : open(i, false)));
      b.addEventListener("mouseenter", () => { if (panel && openAt !== i) open(i, false); });
      b.addEventListener("keydown", e => {
        const to = n => { e.preventDefault(); const j = (n + buttons.length) % buttons.length; buttons.forEach((x, k) => x.tabIndex = k === j ? 0 : -1); buttons[j].focus(); if (panel) open(j, true); };
        if (e.key === "ArrowRight") to(i + 1);
        else if (e.key === "ArrowLeft") to(i - 1);
        else if (e.key === "ArrowDown" || e.key === "Enter" || e.key === " ") { e.preventDefault(); open(i, true); }
        else if (e.key === "ArrowUp") { e.preventDefault(); open(i, false); focusItem(-1); }
      });
      strip.appendChild(b);
      return b;
    });
    bar.appendChild(strip);
  }

  // keys inside an open dropdown
  document.addEventListener("keydown", e => {
    if (!panel) return;
    const items = itemButtons();
    const at = items.indexOf(document.activeElement);
    const step = by => { e.preventDefault(); e.stopPropagation(); focusItem(at < 0 ? (by > 0 ? 0 : -1) : at + by); };
    if (e.key === "ArrowDown") step(1);
    else if (e.key === "ArrowUp") step(-1);
    else if (e.key === "Home") { e.preventDefault(); focusItem(0); }
    else if (e.key === "End") { e.preventDefault(); focusItem(-1); }
    else if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
      e.preventDefault(); e.stopPropagation();
      const j = (openAt + (e.key === "ArrowRight" ? 1 : -1) + buttons.length) % buttons.length;
      buttons.forEach((x, k) => x.tabIndex = k === j ? 0 : -1);
      open(j, true);
    } else if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); const b = buttons[openAt]; close(false); (returnFocus && document.contains(returnFocus) ? returnFocus : b)?.focus?.(); }
    else if (e.key === "Tab") close(false);
  }, true);
  document.addEventListener("mousedown", e => { if (panel && !e.target.closest(".menustrip, .menustrip-panel")) close(false); });
  window.addEventListener("blur", () => close(false));

  // ---- Alt+letter opens a menu; the model's accelerators run their items ----
  const matches = (accel, e) => {
    const parts = accel.split("+");
    const key = parts.pop();
    const want = {ctrl: parts.includes("CmdOrCtrl") || parts.includes("Ctrl"), shift: parts.includes("Shift"), alt: parts.includes("Alt")};
    if (e.ctrlKey !== want.ctrl || e.altKey !== want.alt || e.metaKey) return false;
    if (key !== "=" && e.shiftKey !== want.shift) return false; //Ctrl+= is also typed with Shift (the + key)
    const k = e.key.length === 1 ? e.key.toLowerCase() : e.key;
    const alias = {"=": ["=", "+"], "-": ["-", "_"]};
    return (alias[key] || [key.toLowerCase()]).includes(k);
  };
  const SKIP_ROLES = new Set(["undo", "redo", "cut", "copy", "paste", "selectAll"]); //the page already handles these keys
  document.addEventListener("keydown", e => {
    //keys the page already handled (and stopped) are not run twice; the text-size keys are stopped by the bridge so the webview does not zoom, and still belong to the menu
    if (e.defaultPrevented && !e.altKey && !(e.ctrlKey && ["=", "+", "-", "_", "0"].includes(e.key))) return;
    if (e.altKey && !e.ctrlKey && !e.metaKey && model.length) {
      const i = model.findIndex(m => m.label[0].toLowerCase() === e.key.toLowerCase());
      if (i >= 0 && !e.target.closest?.("dialog[open]")) { e.preventDefault(); buttons[i].focus(); open(i, true); return; }
    }
    if (!e.ctrlKey && e.key.length === 1) return;
    for (const m of model) for (const entry of flat(m.items)) {
      if (!entry.accel || entry.heading || entry === "-" || SKIP_ROLES.has(entry.role) || !matches(entry.accel, e)) continue;
      e.preventDefault();
      run(entry);
      return;
    }
  });

  // ---- About ----
  async function about() {
    let version = "";
    try { version = await window.__TAURI__?.app?.getVersion?.(); } catch { /* shown without a number */ }
    const dlg = el("dialog", {class: "menustrip-about", "aria-labelledby": "about-title"});
    dlg.append(
      el("h2", {id: "about-title"}, "Fistbump"),
      el("p", {class: "muted"}, version ? `Version ${version}` : ""),
      el("p", {}, "A local-first job-search assistant. Your data stays on this computer."),
    );
    const done = el("button", {type: "button", class: "primary"}, "Close");
    done.addEventListener("click", () => dlg.close());
    dlg.append(done);
    dlg.addEventListener("close", () => dlg.remove());
    document.body.appendChild(dlg);
    dlg.showModal();
    done.focus();
  }

  desk.menuModel().then(m => {
    if (!Array.isArray(m) || !bar) return;
    model = m;
    build();
    document.documentElement.classList.add("has-menustrip");
  }).catch(() => {});

  return {about};
})();

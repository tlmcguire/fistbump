// Optional Home widgets. The catalog is deliberately separate from the cards Home builds by default:
// a person chooses a widget in Settings, then the usual layout controls can move, hide and resize it.
// Catalog plugins supply bounded data only. The in-app Fistbump.widgets SDK can supply a trusted build
// function, just as its command SDK can supply a trusted navigation function.
window.HomeWidgets = (() => {
  const {el, fill} = window.DomHelpers;
  const NOTE_KEY = "fistbump.homeWidgetNotes";
  const VIEW = new Set(["home", "find", "list", "tracker", "calendar", "library", "approvals"]);
  const builtIns = [
    {id: "quick-actions", label: "Quick actions", description: "The places you use most, one tap away.", type: "quick-actions", after: "hero"},
    {id: "job-pulse", label: "Job pulse", description: "A compact read on your search.", type: "pulse", after: "pipe"},
    {id: "next-up", label: "Next up", description: "The first thing that needs your attention.", type: "next-up", after: "agenda"},
    {id: "notes", label: "Notes", description: "A small note that stays on this computer.", type: "notes", after: "goal"},
  ];
  const definitions = new Map(builtIns.map(def => [def.id, {...def, source: "builtin"}]));
  let pluginDefinitions = new Map();
  const extensionDefinitions = new Map();

  const enabledIds = () => {
    try { return Array.isArray(window.Prefs?.get("homeWidgets")) ? window.Prefs.get("homeWidgets") : []; }
    catch { return []; }
  };
  const saveEnabled = ids => {
    const clean = [...new Set(ids)].filter(id => definitions.has(id)).slice(0, 60);
    window.Prefs?.set("homeWidgets", clean);
  };
  const headingId = id => `home-widget-${String(id).replace(/[^a-zA-Z0-9_-]/g, "-")}-h`;
  const pluginCardId = (plugin, widget) => {
    const full = `plugin-${plugin}-${widget}`;
    if (full.length <= 64) return full;
    //Both ids may legitimately be 64 characters. Keep the card id bounded without dropping a valid
    //manifest entry; the hash includes both parts so different plugins do not share a fallback id.
    let hash = 2166136261;
    for (const char of `${plugin}/${widget}`) {
      hash ^= char.charCodeAt(0);
      hash = Math.imul(hash, 16777619);
    }
    return `plugin-${(hash >>> 0).toString(36)}`;
  };
  const readNotes = () => {
    try {
      const value = JSON.parse(localStorage.getItem(NOTE_KEY) || "{}");
      return value && typeof value === "object" && !Array.isArray(value) ? value : {};
    } catch { return {}; }
  };
  const openView = view => {
    if (view === "find") return window.App?.openTab?.("tab-find");
    if (view === "approvals") return window.AgentApprovals?.open?.();
    return window.App?.go?.(view);
  };
  const button = (label, view, cls = "btn") => el("button", {type: "button", class: cls, onclick: () => openView(view)}, label);
  const statsList = items => el("dl", {class: "home3-widget-stats"},
    items.flatMap(({label, value}) => [el("dt", {text: String(label)}), el("dd", {text: String(value)})]));

  function body(def, state) {
    if (def.type === "quick-actions") {
      return el("div", {class: "home3-widget-actions"}, [
        button("Find jobs", "find"),
        el("button", {type: "button", class: "btn", onclick: () => window.App?.openTab?.("tab-paste")}, "Paste a posting"),
        button("Saved jobs", "list"), button("Calendar", "calendar"), button("Resume library", "library"),
      ]);
    }
    if (def.type === "pulse") {
      const apps = Array.isArray(state?.apps) ? state.apps : [];
      const jobs = Array.isArray(state?.jobs) ? state.jobs : [];
      const now = new Date();
      const month = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
      const sent = apps.filter(app => String(app.date_applied || "").startsWith(month)).length;
      const interviews = apps.filter(app => ["Interviewing", "Offered"].includes(app.status)).length;
      const due = Array.isArray(state?.needs) ? state.needs.length : 0;
      return el("div", {}, statsList([
        {label: "Saved jobs", value: jobs.length}, {label: "Sent this month", value: sent},
        {label: "Interviews / offers", value: interviews}, {label: "Needs attention", value: due},
      ]), el("div", {class: "home3-widget-footer"}, button("Open tracker", "tracker", "link-button")));
    }
    if (def.type === "next-up") {
      const item = Array.isArray(state?.needs) ? state.needs[0] : null;
      if (!item) return el("div", {class: "home3-widget-next"},
        el("p", {text: "Nothing needs you right now."}, el("br"), button("Find a role", "find", "link-button")));
      return el("div", {class: "home3-widget-next"},
        el("p", {class: "home3-widget-next-title", text: item.title || "Next step"}),
        el("p", {class: "ink-2", text: item.detail || ""}),
        typeof item.onclick === "function" ? el("button", {type: "button", class: "btn", onclick: item.onclick}, "Open next step") : button("Open tracker", "tracker", "link-button"));
    }
    if (def.type === "notes") {
      const notes = readNotes();
      const status = el("span", {class: "ink-2", role: "status"});
      const counter = el("span", {class: "ink-2 home3-note-count num", text: `${(typeof notes[def.id] === "string" ? notes[def.id] : "").length} / 2000`});
      let saveTimer = 0;
      const save = () => {
        clearTimeout(saveTimer);
        saveTimer = 0;
        const next = readNotes();
        const text = String(textarea.value || "").slice(0, 2000);
        next[def.id] = text;
        counter.textContent = `${text.length} / 2000`;
        try { localStorage.setItem(NOTE_KEY, JSON.stringify(next)); status.textContent = "Saved on this computer."; }
        catch { status.textContent = "Could not save this note."; }
      };
      const textarea = el("textarea", {class: "home3-widget-note-input", rows: "4", maxlength: "2000",
        "aria-label": `Note for ${def.label}`, value: typeof notes[def.id] === "string" ? notes[def.id] : ""});
      textarea.addEventListener("input", () => {
        counter.textContent = `${textarea.value.length} / 2000`;
        status.textContent = "Unsaved changes…";
        clearTimeout(saveTimer);
        saveTimer = setTimeout(save, 400);
      });
      textarea.addEventListener("blur", () => { if (saveTimer) save(); });
      return el("div", {class: "home3-widget-notes"}, textarea,
        el("div", {class: "home3-widget-note-actions"},
          el("button", {type: "button", class: "btn", onclick: save}, "Save note"), status, counter));
    }
    if (def.type === "links") {
      const items = Array.isArray(def.items) ? def.items.filter(item => item && typeof item.label === "string" && VIEW.has(item.view)) : [];
      return items.length ? el("div", {class: "home3-widget-actions"}, items.map(item => button(item.label, item.view)))
        : el("p", {class: "ink-2", text: "No links are available for this widget."});
    }
    if (def.type === "stats") {
      const items = Array.isArray(def.items) ? def.items.filter(item => item && typeof item.label === "string" && typeof item.value === "string") : [];
      return items.length ? statsList(items) : el("p", {class: "ink-2", text: "No statistics are available for this widget."});
    }
    return el("p", {class: "home3-widget-note-text", text: typeof def.text === "string" ? def.text : ""});
  }

  function build(def, context = {}) {
    const section = el("section", {class: `paper home3-widget home3-widget-${def.type}`,
      "data-card": def.id, "data-widget": def.id, "aria-labelledby": headingId(def.id)});
    fill(section,
      el("div", {class: "paper-head"}, el("h2", {id: headingId(def.id), text: def.label}),
        def.description ? el("span", {class: "aside", text: def.description}) : null),
      body(def, context.state));
    return section;
  }

  function register(def) {
    window.HomeLayout?.register({id: def.id, label: def.label, after: def.after || "hero", widget: true,
      build: context => {
        const node = typeof def.build === "function" ? def.build(context) : build(def, context);
        if (node?.dataset) {
          node.dataset.card = def.id;
          node.classList.add("home3-widget");
        }
        return node;
      }});
  }
  function forget(id) {
    saveEnabled(enabledIds().filter(value => value !== id));
    const L = window.HomeLayout;
    if (L && window.Prefs) {
      const saved = L.normalize(window.Prefs.get("homeLayout"));
      const next = {...saved, order: saved.order.filter(value => value !== id),
        hidden: saved.hidden.filter(value => value !== id), pinned: saved.pinned.filter(value => value !== id)};
      if (saved.scales) {
        const scales = {...saved.scales};
        delete scales[id];
        if (Object.keys(scales).length) next.scales = scales; else delete next.scales;
      }
      window.Prefs.set("homeLayout", next);
    }
    L?.unregister?.(id);
    window.Home?.invalidateCard?.(id);
  }
  function restore() {
    const enabled = new Set(enabledIds());
    for (const def of definitions.values()) {
      //Home registers its core cards before this runs. Only add missing widgets: an existing card
      //keeps its instance, layout position and any local state while a plugin list is refreshed.
      if (enabled.has(def.id) && !window.HomeLayout?.get(def.id)) register(def);
    }
  }
  function enable(id) {
    const def = definitions.get(id);
    if (!def) return false;
    register(def);
    saveEnabled([...enabledIds(), id]);
    window.Home?.redraw?.();
    return true;
  }
  function disable(id) {
    if (!definitions.has(id)) return false;
    forget(id);
    // Keep the definition in the catalog so Settings can show an Add button for it again;
    // plugin sync and extension disposal remove definitions when their source really goes away.
    if (builtIns.some(def => def.id === id)) definitions.set(id, {...builtIns.find(def => def.id === id), source: "builtin"});
    window.Home?.redraw?.();
    return true;
  }

  // Trusted, in-app SDK registration. Catalog manifests never reach this function.
  function add(widget) {
    if (!widget || typeof widget.id !== "string" || widget.id.length > 64 || !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(widget.id)
      || typeof widget.label !== "string" || !widget.label.trim() || widget.label.length > 80
      || typeof widget.build !== "function") throw new TypeError("a Home widget needs an id, a label and a build function");
    const def = {...widget, id: widget.id, label: widget.label.trim(), source: "extension"};
    if (def.after !== undefined && typeof def.after !== "string") throw new TypeError("widget after must be a card id");
    extensionDefinitions.set(def.id, def);
    definitions.set(def.id, def);
    enable(def.id);
    let active = true;
    return () => {
      if (!active || extensionDefinitions.get(def.id) !== def) return;
      active = false;
      extensionDefinitions.delete(def.id);
      definitions.delete(def.id);
      forget(def.id);
      window.Home?.redraw?.();
    };
  }

  // Called whenever the installed-plugin list changes. A disabled or removed plugin loses its cards,
  // but its saved layout ids are cleaned rather than allowed to accumulate forever.
  function syncPlugins(installed) {
    const next = new Map();
    for (const plugin of Array.isArray(installed) ? installed : []) {
      if (!plugin?.enabled || !plugin.manifest) continue;
      const manifest = plugin.manifest;
      for (const widget of Array.isArray(manifest.widgets) ? manifest.widgets : []) {
        if (!widget || typeof widget.id !== "string" || !["links", "note", "stats"].includes(widget.type)) continue;
        const id = pluginCardId(manifest.id, widget.id);
        if (next.has(id)) continue;
        next.set(id, {...widget, id, label: String(widget.label || widget.id).slice(0, 80),
          description: typeof widget.description === "string" ? widget.description.slice(0, 160) : "",
          after: typeof widget.after === "string" ? widget.after : "hero", source: "plugin", plugin: manifest.name});
      }
    }
    for (const id of pluginDefinitions.keys()) {
      if (next.has(id)) continue;
      definitions.delete(id);
      forget(id);
    }
    pluginDefinitions = next;
    for (const [id, def] of next) definitions.set(id, def);
    restore();
    window.Home?.redraw?.();
  }

  function list() {
    return [...definitions.values()].map(({build: _build, ...def}) => ({...def, enabled: enabledIds().includes(def.id)}));
  }

  for (const def of builtIns) definitions.set(def.id, {...def, source: "builtin"});
  return {add, enable, disable, restore, list, syncPlugins, build: (id, context) => {
    const def = definitions.get(id);
    if (!def) return null;
    return typeof def.build === "function" ? def.build(context) : build(def, context);
  }};
})();

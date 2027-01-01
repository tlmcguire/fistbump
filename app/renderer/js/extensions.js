// The extension surface: one small registry that plugins and user customization go through, so nothing has to edit
// a stylesheet or reach into another module's internals.
//   Fistbump.tokens.set({"--mark": "#7bd"})   override design tokens (see styles/tokens.css); kept across launches
//   Fistbump.tokens.reset()                   back to the theme's own values
//   Fistbump.commands.add({id, label, words, go})   a command in the palette and the search box
//   Fistbump.menu.add("help", {id, label, accel, run})   an item at the end of a menu in the Windows/Linux strip
//   Fistbump.contextMenu.add({id, label, when(target), run(target)})   an item in the right-click menu
//   Fistbump.widgets.add({id, label, build(context)})                 an optional Home widget (trusted in-app code)
// Each add returns a function that removes the item again. Every registry change fires `fistbump:extensions`.
window.Fistbump = (() => {
  const KEY = "fistbump.tokens";
  const TOKEN = /^--[a-z][a-z0-9-]{0,47}$/;
  const UNSAFE = /[;{}<>\\]|url\s*\(|@import|expression\s*\(/i; //a token value is a colour, a length or a curve, never a rule
  const changed = kind => window.dispatchEvent?.(new CustomEvent("fistbump:extensions", {detail: {kind}}));

  const registry = () => {
    const items = new Map();
    return {
      add(item) {
        if (!item || typeof item.id !== "string" || !item.id) throw new TypeError("an extension item needs an id");
        items.set(item.id, item);
        return () => { if (items.get(item.id) === item) { items.delete(item.id); } };
      },
      all: () => [...items.values()],
    };
  };
  const commandsReg = registry();
  const contextReg = registry();
  const menus = {};

  // ---- tokens ----
  let tokens = {};
  const root = () => document.documentElement;
  const clean = map => {
    const out = {};
    for (const [name, value] of Object.entries(map || {})) {
      if (TOKEN.test(name) && typeof value === "string" && value.length <= 120 && !UNSAFE.test(value)) out[name] = value.trim();
    }
    return out;
  };
  const paint = () => {
    for (const [name, value] of Object.entries(tokens)) root().style.setProperty(name, value);
  };
  try { tokens = clean(JSON.parse(localStorage.getItem(KEY) || "{}")); } catch { tokens = {}; }
  paint();

  return {
    tokens: {
      get: () => ({...tokens}),
      set(map) {
        const next = clean(map);
        tokens = {...tokens, ...next};
        paint();
        try { localStorage.setItem(KEY, JSON.stringify(tokens)); } catch { /* storage full or blocked: applies for this session */ }
        changed("tokens");
        return Object.keys(next);
      },
      reset() {
        for (const name of Object.keys(tokens)) root().style.removeProperty(name);
        tokens = {};
        try { localStorage.removeItem(KEY); } catch { /* nothing stored */ }
        changed("tokens");
      },
    },
    commands: {
      add(command) { const off = commandsReg.add(command); changed("commands"); return () => { off(); changed("commands"); }; },
      all: () => commandsReg.all(),
    },
    menu: {
      add(menuId, item) {
        const reg = menus[menuId] || (menus[menuId] = registry());
        const off = reg.add(item);
        changed("menu");
        return () => { off(); changed("menu"); };
      },
      items: menuId => (menus[menuId] ? menus[menuId].all() : []),
    },
    contextMenu: {
      add(item) { const off = contextReg.add(item); changed("contextMenu"); return () => { off(); changed("contextMenu"); }; },
      forTarget: target => contextReg.all().filter(i => { try { return !i.when || i.when(target); } catch { return false; } }),
    },
    widgets: {
      add(widget) {
        if (!window.HomeWidgets?.add) throw new Error("Home widgets are not available in this build");
        const off = window.HomeWidgets.add(widget);
        changed("widgets");
        return () => { off(); changed("widgets"); };
      },
      all: () => (window.HomeWidgets?.list?.() || []).filter(widget => widget.source === "extension"),
    },
  };
})();

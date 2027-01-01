// Rebindable keyboard shortcuts. A combination is "mod+shift+k", where mod is Cmd or Ctrl. Only the
// person's changes are saved (Prefs "shortcuts"); an action without one keeps its default. Keys that belong to the
// native menu or to text editing cannot be taken.
window.Keymap = (() => {
  const ACTIONS = [
    ["palette", "Command palette", "mod+p"], ["search", "Search from anywhere", "mod+k"],
    ["nav-home", "Home", "mod+1"], ["nav-jobs", "Jobs", "mod+2"], ["nav-resume", "Master resume", "mod+3"],
    ["nav-tracker", "Tracker", "mod+4"], ["nav-tailor", "Tailor", "mod+5"], ["nav-calendar", "Calendar", "mod+6"],
    ["nav-intelligence", "Intel", "mod+7"],
  ].map(([id, label, combo]) => ({id, label, combo}));
  const RESERVED = new Set([..."acvxzyqwrfnom0-=[],/".split("").map(k => `mod+${k}`), "mod+shift+n", "mod+shift+z", "mod+shift+e"]);

  const saved = () => window.Prefs?.get?.("shortcuts") || {};
  const combo = id => saved()[id] || ACTIONS.find(a => a.id === id)?.combo || "";
  //the combination an event stands for, or "" when it is not one (Cmd on macOS so Ctrl+A/E/K keep
  //working in text fields; Cmd/Ctrl elsewhere, never Alt)
  const read = event => {
    const mac = window.api?.platform === "darwin";
    const hasMod = mac ? (event.metaKey && !event.ctrlKey) : (event.metaKey || event.ctrlKey);
    if (!hasMod || event.altKey) return "";
    const digit = /^Digit([0-9])$/.exec(event.code || "");
    const key = digit ? digit[1] : String(event.key || "").toLowerCase();
    if (key.length !== 1 || key === " ") return "";
    return `mod+${event.shiftKey ? "shift+" : ""}${key}`;
  };
  const matches = (event, id) => {
    const got = read(event);
    return got !== "" && got === combo(id);
  };
  const actionFor = event => ACTIONS.find(a => matches(event, a.id))?.id || "";
  //why a combination cannot be used for an action, or "" when it can
  const problem = (id, next) => {
    if (RESERVED.has(next)) return "That combination is already used by the app.";
    if (ACTIONS.some(a => a.id !== id && combo(a.id) === next)) return "Another action already uses that combination.";
    return "";
  };
  const set = (id, next) => {
    const error = problem(id, next);
    if (error) return error;
    const all = {...saved()};
    if (ACTIONS.find(a => a.id === id)?.combo === next) delete all[id];
    else all[id] = next;
    window.Prefs.set("shortcuts", all);
    return "";
  };
  const reset = () => window.Prefs.set("shortcuts", {});
  const show = (value, mac) => value.split("+").map(part =>
    part === "mod" ? (mac ? "\u2318" : "Ctrl") : part === "shift" ? (mac ? "\u21e7" : "Shift") : part.toUpperCase()).join(mac ? "" : "+");

  //The rows in Settings: press a combination's button, then the new keys. Escape leaves it as it was.
  const mount = (list, status) => {
    const mac = window.api?.platform === "darwin";
    let listening = null;
    const draw = () => {
      list.replaceChildren(...ACTIONS.map(action => {
        const row = document.createElement("div");
        row.className = "setting";
        const name = document.createElement("span");
        name.className = "setting-label";
        name.textContent = action.label;
        const button = document.createElement("button");
        button.type = "button";
        button.dataset.action = action.id;
        button.textContent = listening === action.id ? "Press the new keys" : show(combo(action.id), mac);
        button.addEventListener("click", () => { listening = action.id; status.hidden = true; draw(); });
        row.append(name, button);
        return row;
      }));
    };
    //capture phase, so the keys being recorded do not also run what they are bound to now
    window.addEventListener("keydown", event => {
      if (!listening) return;
      if (!list.offsetParent) { listening = null; draw(); return; } //Settings was left
      event.preventDefault();
      event.stopImmediatePropagation();
      if (event.key === "Escape") { listening = null; draw(); return; }
      const next = read(event);
      if (!next) return; //wait for a combination with Cmd or Ctrl
      const error = set(listening, next);
      status.textContent = error;
      status.hidden = !error;
      listening = null;
      draw();
    }, true);
    window.Prefs.onChange(key => { if (key === "shortcuts") draw(); });
    draw();
  };
  return {ACTIONS, combo, read, matches, actionFor, problem, set, reset, show, mount};
})();

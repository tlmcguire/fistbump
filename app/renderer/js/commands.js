// Commands are shared by the job-search omnibox and the dedicated command palette.
window.Commands = (() => {
  const ALL = [
    {id: "home", label: "Go to Home", words: "home today start", icon: "home", go: a => a.go("home")},
    {id: "jobs", label: "Your jobs", words: "jobs list saved", icon: "list", go: a => { location.hash = "#/list"; }},
    {id: "library", label: "Tailored resumes", words: "library tailored resumes pdf preview", icon: "file", go: a => { location.hash = "#/library"; }},
    {id: "resume", label: "Master resume", words: "master resume cv", icon: "pencil", go: a => a.go("resume")},
    {id: "tracker", label: "Tracker", words: "tracker applications pipeline status", icon: "list", go: a => a.go("tracker")},
    {id: "intelligence", label: "Intel", words: "intel intelligence insights statistics stats charts learning taste skills preferences", icon: "settings", go: a => a.go("intelligence")},
    {id: "automations", label: "Automations", words: "automations scheduled searches rules queue notifications background", icon: "settings", go: a => a.go("automations")},
    {id: "calendar", label: "Calendar", words: "calendar interviews follow-ups week", icon: "clock", go: a => a.go("calendar")},
    {id: "find", label: "Find jobs", words: "find search browse boards", icon: "search", go: a => a.openTab("tab-find")},
    {id: "paste", label: "Paste a job posting", words: "paste posting add import", icon: "paste", go: a => a.openTab("tab-paste")},
    {id: "settings", label: "Settings", words: "settings preferences keys sources watchlist theme motion", icon: "settings", go: a => a.openTab("tab-settings")},
    {id: "approvals", label: "Agent approvals", words: "mcp agent review inbox requests", icon: "inbox", go: () => window.AgentApprovals.open?.()},
    {id: "agents", label: "Manage connected agents", words: "mcp opencode codex tokens permissions settings", icon: "settings", go: a => a.openSettings("agents", "agent-name")},
    {id: "achievements", label: "Achievements", words: "achievements milestones badges progress pico awards", icon: "check", go: a => a.openSettings("achievements")},
    {id: "plugins", label: "Manage plugins", words: "plugins extensions catalog install updates", icon: "settings", go: a => a.openSettings("plugins")},
    {id: "sources", label: "Manage job sources", words: "search source sources watchlist providers keys settings", icon: "search", go: a => a.openSettings("search", "job-sources")},
  ];
  const starts = (text, q) => text.toLowerCase().split(/[^a-z0-9]+/).some(w => w.startsWith(q));
  //Commands whose label or keywords start with every word typed. Nothing typed, nothing offered.
  const match = (query, limit = 4, extra = []) => {
    //split the typed words the same way the labels are split, so "full-time" finds "full-time"
    const words = String(query || "").toLowerCase().split(/[^a-z0-9]+/).filter(Boolean);
    if (!words.length) return [];
    return [...ALL, ...(window.Fistbump?.commands.all() || []), ...extra].filter(c => words.every(w => starts(`${c.label} ${c.words}`, w))).slice(0, limit);
  };
  const mount = () => {
    const {el} = window.DomHelpers;
    const input = el("input", {type: "search", "aria-label": "Find a command or saved search", autofocus: true,
      placeholder: "Find a command or saved search", autocomplete: "off"});
    const list = el("ul", {class: "command-options"});
    const empty = el("p", {role: "status", hidden: true});
    const close = el("button", {type: "button", class: "command-close", "aria-label": "Close command palette", onclick: () => dialog.close()}, "\u00d7");
    const dialog = el("dialog", {class: "ask command-dialog", "aria-label": "Command palette"},
      close, input, list, empty);
    //a click on the backdrop (the dialog element itself, outside its padding box) closes it
    dialog.addEventListener("mousedown", event => {
      if (event.target !== dialog) return;
      const r = dialog.getBoundingClientRect();
      if (event.clientX < r.left || event.clientX > r.right || event.clientY < r.top || event.clientY > r.bottom) dialog.close();
    });
    let searches = [];
    let plugins = [];
    let highlight = 0;
    let choices = [];
    const run = choice => {
      if (!choice) return;
      dialog.close();
      choice.go(window.App);
    };
    const mark = (index, scroll = true) => {
      const buttons = [...list.querySelectorAll("button")];
      highlight = buttons.length ? (index + buttons.length) % buttons.length : 0;
      buttons.forEach((button, i) => button.classList.toggle("highlight", i === highlight));
      if (scroll) buttons[highlight]?.scrollIntoView({block: "nearest"});
    };
    const draw = () => {
      const query = input.value.trim().toLowerCase();
      const commands = query ? match(query, 10, plugins) : ALL.filter(c => ["home", "find", "approvals", "sources", "plugins", "settings"].includes(c.id));
      const saved = searches.filter(search => search.name.toLowerCase().includes(query)).slice(0, 6);
      choices = [...commands, ...saved.map(search => ({
        label: search.name, detail: "Saved search",
        go: app => {
          app.openTab("tab-find");
          //The Jobs view loads on demand; run the saved search once it is ready.
          window.App.ensure("jobs").then(() => window.JobParser.runSavedSearch(search));
        },
      }))];
      list.replaceChildren(...choices.map(choice => el("li", {}, el("button", {type: "button", onclick: () => run(choice)},
        choice.icon ? window.UI?.icon?.(choice.icon) || null : window.UI?.icon?.("search") || null,
        el("span", {text: choice.label}), choice.detail ? el("small", {text: choice.detail}) : null))));
      empty.hidden = choices.length > 0;
      empty.textContent = choices.length ? "" : "No matching commands or saved searches.";
      mark(0, false);
    };
    input.addEventListener("input", draw);
    input.addEventListener("keydown", event => {
      if (event.isComposing || !["ArrowDown", "ArrowUp", "Enter"].includes(event.key)) return;
      event.preventDefault();
      if (event.key === "Enter") run(choices[highlight]);
      else mark(highlight + (event.key === "ArrowDown" ? 1 : -1));
    });
    document.body.append(dialog);
    const open = async () => {
      if (document.querySelector("dialog[open]")) return;
      input.value = "";
      draw();
      dialog.showModal();
      window.Sound?.cue("palette");
      const [saved, enabled] = await Promise.allSettled([
        window.FistBumpAPI.savedSearches.list(),
        window.PluginSettings.loadCommands(),
      ]);
      searches = saved.status === "fulfilled" ? saved.value : [];
      plugins = enabled.status === "fulfilled" ? enabled.value : [];
      if (dialog.open) draw();
    };
    document.getElementById("open-command-palette").addEventListener("click", open);
    document.addEventListener("keydown", event => {
      //Cmd/Ctrl+Shift+K stays as a second way in, unless the person gave it to something else
      const spare = window.Keymap.read(event) === "mod+shift+k" && !window.Keymap.actionFor(event);
      const shortcut = window.Keymap.matches(event, "palette") || spare;
      if (!shortcut) return;
      event.preventDefault();
      if (!event.repeat) {
        if (dialog.open) dialog.close();
        else open();
      }
    });
  };
  return {match, ALL, mount};
})();

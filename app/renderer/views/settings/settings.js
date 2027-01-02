// The Settings view: accessibility and search preferences, history, storage, saved data, updates and
// about. Preferences are kept by window.Prefs; storage comes from the backend; updates and app details
// come from the main process.
window.Settings = {
  mount() {
    const $ = id => document.getElementById(id);
    const api = window.api;
    const refreshAgents = window.AgentSettings.mount(api);
    const refreshPlugins = window.PluginSettings.mount(api?.plugins);
    $("settings-radius-filter").addEventListener("click", () => {
      window.App.openTab("tab-find");
      window.JobParser.openRadiusFilter();
    });

    const clipperCode = $("job-clipper-code");
    clipperCode.value = "javascript:(()=>{const u=new URL(location.href);if(!/^https?:$/.test(u.protocol))return;u.hash='';location.href='fistbump://open?url='+encodeURIComponent(u.href);})()";
    clipperCode.title = clipperCode.value; //the field is one narrow line; the hover says the whole address
    $("job-clipper-copy").addEventListener("click", async () => {
      const status = $("job-clipper-status");
      try {
        await navigator.clipboard.writeText(clipperCode.value);
        status.textContent = "Bookmark address copied.";
      } catch {
        clipperCode.focus();
        clipperCode.select();
        status.textContent = "Copy the selected address.";
      }
    });

    //"1.4 MB"; sizes are decimal, as the system's file manager shows them
    const formatBytes = bytes => {
      if (!Number.isFinite(bytes) || bytes <= 0) return "0 KB";
      const units = ["bytes", "KB", "MB", "GB"];
      let value = bytes;
      let unit = 0;
      while (value >= 1000 && unit < units.length - 1) {
        value /= 1000;
        unit++;
      }
      return unit === 0 ? `${value} bytes` : `${value < 10 ? value.toFixed(1) : Math.round(value)} ${units[unit]}`;
    };

    //A button for something that cannot be undone asks to be pressed again within a few seconds.
    const confirmFirst = (button, label, action, after) => {
      let original = button.textContent;
      let timer = null;
      const reset = () => {
        clearTimeout(timer);
        button.classList.remove("confirming");
        button.textContent = original;
      };
      button.addEventListener("click", async () => {
        if (!button.classList.contains("confirming")) {
          original = button.textContent;
          button.classList.add("confirming");
          button.textContent = label;
          timer = setTimeout(reset, 4000);
          return;
        }
        reset();
        button.disabled = true;
        try {
          await action();
        } finally {
          button.disabled = false;
          after?.();
        }
      });
      button.addEventListener("blur", reset);
    };

    //Each preference control is bound to its key: it shows the saved value and saves changes at once.
    const bind = (id, key, read = control => control.value, write = (control, value) => { control.value = String(value); }) => {
      const control = $(id);
      write(control, window.Prefs.get(key));
      control.addEventListener("change", () => window.Prefs.set(key, read(control)));
    };
    const checked = [control => control.checked, (control, value) => { control.checked = value === true; }];
    //the shortcut list names this computer's modifier key
    if (api?.platform !== "darwin") document.querySelectorAll(".mod-key").forEach(k => { k.textContent = "Ctrl"; });
    bind("pref-theme", "theme");
    {
      const categories = {
        appearance: ["appearance"],
        layout: ["layout"],
        search: ["search"],
        ai: ["ai"],
        agents: ["agents"],
        plugins: ["plugins"],
        achievements: ["achievements"],
        calendar: ["calendar"],
        data: ["privacy", "lock", "answers", "outbound", "storage", "digest", "cleanup", "integrity"],
        desktop: ["desktop", "keys"],
        about: ["updates", "about"],
      };
      const aliases = {
        "set-agents": "mcp opencode codex claude desktop agent token connection permissions",
        "set-achievements": "milestones badges progress pico awards collection",
        "set-plugins": "extensions catalog add-ons install enable update remove",
        "set-keys": "keyboard hotkeys shortcuts command",
        "set-appearance": "theme font contrast motion accessibility navigation",
        "set-layout": "home layout cards arrange drag reorder suggestions presets reset",
        "job-sources": "provider feed api key connector manage sources",
        "set-ai": "ollama llama local model remote openai provider inference",
        "set-calendar": "ics outlook google apple calendar",
        "set-storage": "backup restore data folder export database",
        "set-lock": "password protect privacy lock screen pin passcode security idle auto-lock",
        "set-integrity": "integrity check repair corrupt damaged database health sqlite",
        "set-digest": "weekly review digest summary report progress momentum csv html",
        "set-answers": "application questions visa sponsorship availability why this company reusable answers library notes",
        "set-outbound": "network outbound requests audit log privacy internet sent received hosts",
      };
      const pane = $("settings-pane");
      const groups = [...pane.querySelectorAll(".settings-group")];
      const links = [...pane.querySelectorAll(".st3-jump a")];
      const search = $("settings-search");
      const clear = $("settings-search-clear");
      const status = $("settings-search-status");
      const filterClass = "st3-search-hidden";
      const fold = value => value.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
      let category = "appearance";
      let catEnterTimer = 0;

      const filter = () => {
        const terms = fold(search.value).trim().split(/\s+/).filter(Boolean);
        const searching = terms.length > 0;
        const matches = text => terms.every(term => fold(text).includes(term));
        let results = 0;
        for (const group of groups) {
          const heading = group.querySelector("h2");
          const section = heading.id.replace(/^set-/, "");
          const categoryId = Object.keys(categories).find(key => categories[key].includes(section));
          const link = links.find(link => link.hash.endsWith(`/${categoryId}`));
          const label = `${heading.textContent} ${link?.textContent || ""} ${aliases[heading.id] || ""}`;
          const showGroup = searching ? matches(label) : categoryId === category;
          const keepTogether = group.hasAttribute("data-settings-search-group");
          const rows = [...group.querySelectorAll(".settings-card > .setting")];
          let visible = showGroup || (searching && (keepTogether || !rows.length) && matches(`${label} ${group.textContent}`));
          for (const row of rows) {
            const shown = showGroup || (searching && (keepTogether ? visible : matches(`${label} ${row.textContent} ${aliases[row.id] || ""}`)));
            row.classList.toggle(filterClass, !shown);
            if (shown && !row.hidden) visible = true;
          }
          group.classList.toggle(filterClass, !visible);
          if (visible && !group.hidden) results++;
        }
        for (const link of links) {
          if (!searching && link.hash.endsWith(`/${category}`)) link.setAttribute("aria-current", "page");
          else link.removeAttribute("aria-current");
        }
        clear.hidden = !search.value;
        status.textContent = searching ? (results ? `${results} matching ${results === 1 ? "section" : "sections"}` : "No matching settings.") : "";
      };
      const clearSearch = () => {
        search.value = "";
        filter();
        search.focus();
      };
      search.addEventListener("input", filter);
      clear.addEventListener("click", clearSearch);
      search.addEventListener("keydown", event => {
        if (event.key === "Escape" && search.value) {
          event.preventDefault();
          clearSearch();
        }
      });
      for (const link of links) {
        link.addEventListener("click", event => {
          if (!search.value || link.hash !== location.hash) return;
          event.preventDefault();
          window.Settings.openCategory(category);
        });
      }
      window.Settings.openCategory = (requested, control) => {
        category = Object.hasOwn(categories, requested) ? requested : "appearance";
        if (category === "plugins") refreshPlugins?.();
        if (category === "achievements") window.Achievements?.mount?.();
        search.value = "";
        filter();
        //Slide the pill to the newly selected category link.
        requestAnimationFrame(() => {
          const jump = pane.querySelector(".st3-jump");
          if (jump) window.UI?.segMarker?.(jump);
        });
        pane.scrollTop = 0;
        //The pane announces the switch: the new groups settle in as one arrival, the way a pane
        //changes on a phone. The class is a moment's thing, so the search filter never replays it.
        pane.classList.remove("cat-enter");
        void pane.offsetWidth;
        pane.classList.add("cat-enter");
        clearTimeout(catEnterTimer);
        catEnterTimer = setTimeout(() => pane.classList.remove("cat-enter"), 700);
        const target = control && $(control);
        if (target && pane.contains(target) && !target.closest(`.${filterClass}`)) {
          if (target.tabIndex < 0 && !target.hasAttribute("tabindex")) target.tabIndex = -1;
          target.focus({preventScroll: true});
          target.scrollIntoView({block: "nearest"});
        }
      };
      filter();
    }
    //v3: the themes as swatches. The select stays as the source of truth (and for the language files), hidden.
    {
      const SWATCH = {
        classic: "#111851", bubblegum: "#b8146b", cyber: "#040b06", techno: "#090d1f", retro: "#1b48a1", vaporwave: "#1c0c36",
        dracula: "#21222c", matcha: "#18261e", "midnight-gold": "#0e0f14", "ocean-abyss": "#051829", arcade: "#120d31",
        glass: "#8fb3ff",
        january: "#0c1f38", february: "#360d24", march: "#0a2b1e", april: "#261838", may: "#113026", june: "#083344",
        july: "#111c4e", august: "#3b1230", september: "#122b36", october: "#1c1030", november: "#38121f", december: "#0a291c",
      };
      //each theme's accent, so a swatch shows the mark colour that comes with it
      const SWATCH_MARK = {
        classic: "#f4b53f", bubblegum: "#ffd3e6", cyber: "#39ff88", techno: "#5fd8ff", retro: "#b8f28a", vaporwave: "#ff8ae0",
        dracula: "#c4a1ff", matcha: "#bfe39a", "midnight-gold": "#e2bd5c", "ocean-abyss": "#63e6d3", arcade: "#ff84e2",
        glass: "#f4b53f",
        january: "#a9d9ff", february: "#ffa8c6", march: "#93e6ab", april: "#ffbbd6", may: "#d0ec8f", june: "#84e6f2",
        july: "#ffa494", august: "#ffc283", september: "#ecc970", october: "#ffa95c", november: "#f4b53f", december: "#ff9b9b",
      };
      const select = $("pref-theme");
      const gallery = document.createElement("div");
      gallery.className = "st3-swatches";
      gallery.setAttribute("role", "radiogroup");
      gallery.setAttribute("aria-label", "Color theme");
      const buttons = [];
      for (const option of select.querySelectorAll("option")) {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "st3-swatch";
        button.dataset.theme = option.value;
        button.setAttribute("role", "radio");
        const chip = document.createElement("span");
        chip.className = option.value === "auto-season" ? "st3-chip auto" : "st3-chip";
        if (SWATCH[option.value]) chip.style.setProperty("--chip", SWATCH[option.value]); //CSSOM, allowed by the CSP
        if (SWATCH_MARK[option.value]) chip.style.setProperty("--chip-mark", SWATCH_MARK[option.value]);
        chip.append(Object.assign(document.createElement("i"), {}));
        const name = document.createElement("b");
        name.textContent = option.textContent.split(" \u2014 ")[0].replace(/^Auto$/, "This month");
        button.append(chip, name);
        button.title = option.textContent;
        button.addEventListener("click", () => {
          select.value = option.value;
          select.dispatchEvent(new Event("change"));
          mark();
        });
        buttons.push(button);
        gallery.append(button);
      }
      const mark = () => buttons.forEach(b => b.setAttribute("aria-checked", String(b.dataset.theme === select.value)));
      select.addEventListener("change", mark);
      //a theme changed from anywhere else (another window, the menu) moves the selection too
      window.Prefs.onChange((key, value) => {
        if (key !== "theme") return;
        select.value = value;
        mark();
      });
      mark();
      const row = select.closest(".setting");
      select.hidden = true;
      row.classList.add("st3-theme-row");
      row.after(gallery);

      //Accent: the theme's own colour for marks and highlights, or one picked here for any theme.
      const ACCENTS = [["theme", "Theme's own"], ["gold", "Gold"], ["coral", "Coral"], ["mint", "Mint"], ["sky", "Sky"], ["violet", "Violet"], ["rose", "Rose"]];
      const ACCENT_SWATCH = {gold: "#f4b53f", coral: "#ff9474", mint: "#6fdcac", sky: "#8cc2ff", violet: "#bea6ff", rose: "#ff9cc2"};
      const accentRow = document.createElement("div");
      accentRow.className = "setting st3-accent-row";
      const accentText = document.createElement("div");
      accentText.className = "setting-text";
      accentText.innerHTML = '<span class="setting-label" id="accent-label">Accent color</span><p>Underlines, circles, highlights and Pico\u2019s bubble. Each theme has its own; pick one here to use it on every theme.</p>';
      const accents = document.createElement("div");
      accents.className = "st3-accents";
      accents.setAttribute("role", "radiogroup");
      accents.setAttribute("aria-labelledby", "accent-label");
      const accentButtons = ACCENTS.map(([value, name]) => {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "st3-accent";
        b.dataset.accent = value;
        b.setAttribute("role", "radio");
        b.title = name;
        b.setAttribute("aria-label", name);
        const dot = document.createElement("span");
        dot.className = value === "theme" ? "st3-dot theme" : "st3-dot";
        if (ACCENT_SWATCH[value]) dot.style.setProperty("--dot", ACCENT_SWATCH[value]); //CSSOM, allowed by the CSP
        b.append(dot);
        b.addEventListener("click", () => { window.Prefs.set("accent", value); markAccent(); });
        accents.append(b);
        return b;
      });
      const markAccent = () => accentButtons.forEach(b => b.setAttribute("aria-checked", String(b.dataset.accent === window.Prefs.get("accent"))));
      window.Prefs.onChange(key => { if (key === "accent") markAccent(); });
      markAccent();
      accentRow.append(accentText, accents);
      gallery.after(accentRow);

      //A row of choices drawn as one segmented control, for the look settings that mix and match.
      const segRow = (key, label, text, options) => {
        const row = document.createElement("div");
        row.className = `setting st3-seg-row st3-${key}-row`;
        const words = document.createElement("div");
        words.className = "setting-text";
        const name = document.createElement("span");
        name.className = "setting-label";
        name.id = `${key}-label`;
        name.textContent = label;
        const p = document.createElement("p");
        p.textContent = text;
        words.append(name, p);
        const seg = document.createElement("div");
        seg.className = "st3-seg";
        seg.setAttribute("role", "radiogroup");
        seg.setAttribute("aria-labelledby", name.id);
        const buttons = options.map(([value, title]) => {
          const b = document.createElement("button");
          b.type = "button";
          b.setAttribute("role", "radio");
          b.dataset.value = String(value);
          b.textContent = title;
          b.addEventListener("click", () => window.Prefs.set(key, value));
          seg.append(b);
          return b;
        });
        const markSeg = () => buttons.forEach(b => b.setAttribute("aria-checked", String(b.dataset.value === String(window.Prefs.get(key)))));
        window.Prefs.onChange(k => { if (k === key) markSeg(); });
        markSeg();
        row.append(words, seg);
        return row;
      };
      const modeRow = segRow("mode", "Day or night", "Every theme comes in both, and in Darker: dark paper with light ink, for dark rooms. Match system switches with your computer\u2019s light and dark appearance.",
        [["night", "Night"], ["darker", "Darker"], ["day", "Day"], ["system", "Match system"]]);
      const paperRow = segRow("paper", "Paper", "What the panels are made of, on any theme.",
        [["cream", "Cream"], ["white", "White"], ["tinted", "Tinted"]]);
      const marksRow = segRow("inkMarks", "Ink marks", "The hand-drawn underlines, circles and stars. Checks that show progress always stay.",
        [[true, "Drawn"], [false, "Off"]]);
      const barRow = segRow("barPosition", "Navigation bar", "Home, Jobs, Resume, Search and the search box, at the top of the window or at the bottom.",
        [["top", "Top"], ["bottom", "Bottom"]]);
      gallery.after(modeRow);

      //Theme schedule: a day theme and a night theme, switched at set times or with the computer's
      //light and dark appearance. The switch itself happens in prefs.js; this is the choice and what it is doing now.
      const scheduleRow = segRow("themeSchedule", "Theme schedule", "Switch between a day theme and a night theme on its own. Picking a theme above turns the schedule off.",
        [["off", "Off"], ["times", "Set times"], ["system", "Match system"]]);
      const schedulePanel = document.createElement("div");
      schedulePanel.className = "setting st3-schedule";
      schedulePanel.id = "theme-schedule-panel";
      const field = (labelText, control) => {
        const wrap = document.createElement("label");
        wrap.className = "st3-schedule-field";
        const name = document.createElement("span");
        name.textContent = labelText;
        wrap.append(name, control);
        return wrap;
      };
      const themePicker = id => {
        const picker = document.createElement("select");
        picker.id = id;
        picker.innerHTML = select.innerHTML; //the same themes, in the same groups, as the Color theme list
        return picker;
      };
      const timeInput = id => Object.assign(document.createElement("input"), {id, type: "time", step: 60, required: true});
      const dayPicker = themePicker("pref-day-theme");
      const nightPicker = themePicker("pref-night-theme");
      const dayStart = timeInput("pref-day-start");
      const nightStart = timeInput("pref-night-start");
      const times = document.createElement("div");
      times.className = "st3-schedule-times";
      times.append(field("Day starts at", dayStart), field("Night starts at", nightStart));
      const themes = document.createElement("div");
      themes.className = "st3-schedule-themes";
      themes.append(field("Day theme", dayPicker), field("Night theme", nightPicker));
      const look = document.createElement("label");
      look.className = "st3-schedule-look";
      const lookBox = Object.assign(document.createElement("input"), {id: "pref-schedule-appearance", type: "checkbox", className: "switch"});
      lookBox.setAttribute("role", "switch");
      look.append(lookBox, Object.assign(document.createElement("span"), {textContent: "Also switch Day and Night"}));
      schedulePanel.append(themes, times, look);
      const scheduleStatus = document.createElement("p");
      scheduleStatus.className = "st3-schedule-status";
      scheduleStatus.id = "theme-schedule-status";
      scheduleStatus.setAttribute("role", "status");
      scheduleStatus.setAttribute("aria-live", "polite");
      scheduleRow.querySelector(".setting-text").append(scheduleStatus);
      modeRow.after(scheduleRow, schedulePanel);
      bind("pref-day-theme", "dayTheme");
      bind("pref-night-theme", "nightTheme");
      bind("pref-schedule-appearance", "scheduleAppearance", ...checked);
      for (const [input, key] of [[dayStart, "dayStart"], [nightStart, "nightStart"]]) {
        input.value = window.Prefs.get(key);
        //an empty or partial time is not saved; the field goes back to the time in use
        input.addEventListener("change", () => {
          window.Prefs.set(key, input.value);
          input.value = window.Prefs.get(key);
        });
      }
      let stoppedByPick = false;
      const showSchedule = () => {
        const mode = window.Prefs.get("themeSchedule");
        schedulePanel.hidden = mode === "off";
        times.hidden = mode !== "times";
        const period = window.Prefs.period();
        if (mode === "off") {
          scheduleStatus.textContent = stoppedByPick ? "The schedule is off because you picked a theme by hand. Choose Set times or Match system to turn it on again." : "";
        } else if (mode === "times") {
          scheduleStatus.textContent = period === "day"
            ? `Day theme now, until ${window.Prefs.get("nightStart")}.`
            : `Night theme now, until ${window.Prefs.get("dayStart")}.`;
        } else {
          scheduleStatus.textContent = period === "day"
            ? "Day theme now, while your computer is light."
            : "Night theme now, while your computer is dark.";
        }
      };
      window.Prefs.onChange((key, value, reason) => {
        if (key === "themeSchedule") stoppedByPick = reason === "manual-theme";
        if (key === "dayTheme") dayPicker.value = value;
        if (key === "nightTheme") nightPicker.value = value;
        if (key === "dayStart") dayStart.value = value;
        if (key === "nightStart") nightStart.value = value;
        if (key === "scheduleAppearance") lookBox.checked = value === true;
        if (["themeSchedule", "period", "dayStart", "nightStart"].includes(key)) showSchedule();
      });
      showSchedule();
      accentRow.after(paperRow, marksRow, barRow);
      //Calendar: where a plan goes, and which day a week starts on. The rest is in index.html.
      const calendarCard = $("calendar-settings");
      if (calendarCard) {
        calendarCard.prepend(
          segRow("calendarTarget", "Add plans to", "Where Add to calendar sends a plan. Calendar app is the one on this computer (Apple Calendar, Outlook).",
            [["ask", "Ask each time"], ["ics", "Calendar app"], ["google", "Google"], ["outlook", "Outlook.com"]]),
          segRow("weekStart", "Week starts on", "The first day of the week on the calendar.", [["monday", "Monday"], ["sunday", "Sunday"]]));
      }
    }
    $("report-issue")?.addEventListener("click", () => window.Report.open());
    bind("pref-language", "language");
    //the page changes language in place, crossfading from the old words to the new ones
    $("pref-language").addEventListener("change", () => {
      window.UI.transition(() => window.I18n.change($("pref-language").value), "language");
    });
    bind("pref-text-size", "textSize");
    {
      //the preview line shows the chosen scale as a percentage; the page itself resizes at once
      const pct = () => { $("text-size-pct").textContent = Math.round(window.Prefs.SCALES[window.Prefs.get("textSize")] * 100) + "%"; };
      pct();
      $("pref-text-size").addEventListener("change", pct);
    }
    bind("pref-reduce-motion", "reduceMotion");
    bind("pref-pico-chat", "picoChat");
    window.Keymap.mount($("key-bindings"), $("key-bindings-status"));
    $("key-bindings-reset").addEventListener("click", () => window.Keymap.reset());
    {
      //Home layout: named suggestions to start from, and the way back to the default. The buttons
      //mark the arrangement in use, so Settings and Home never disagree about what is on screen.
      const L = window.HomeLayout;
      const known = () => L.list().map(c => c.id);
      const presets = $("layout-presets");
      const reset = $("layout-reset");
      const same = (a, b) => a.order.length === b.order.length && a.order.every((id, i) => id === b.order[i])
        && a.hidden.join("|") === b.hidden.join("|") && a.pinned.join("|") === b.pinned.join("|")
        && known().every(id => L.scaleOf(a, id) === L.scaleOf(b, id));
      const drawLayout = () => {
        if (!presets || !L) return;
        const now = L.resolve(L.normalize(window.Prefs.get("homeLayout")), known());
        presets.replaceChildren(...L.PRESETS.map(p => {
          const want = L.presetLayout(p, known());
          const button = document.createElement("button");
          button.type = "button";
          button.className = "btn layout-preset";
          button.setAttribute("aria-pressed", String(same(want, now)));
          button.title = p.blurb;
          button.textContent = p.label;
          button.addEventListener("click", () => {
            window.Prefs.set("homeLayout", L.toPref(want, known()));
            window.Home?.redraw?.();
            drawLayout();
            window.UI?.announce?.(p.id === "default" ? "Home arranged the way it defaults to." : `Home arranged as ${p.label}.`);
          });
          return button;
        }));
        const widgetHost = $("layout-widgets");
        if (widgetHost && window.HomeWidgets) {
          widgetHost.replaceChildren(...window.HomeWidgets.list().map(widget => {
            const b = document.createElement("button");
            b.type = "button";
            b.className = "btn layout-preset";
            b.textContent = `${widget.enabled ? "Remove" : "Add"} ${widget.label}`;
            b.setAttribute("aria-pressed", String(widget.enabled));
            b.title = widget.description || (widget.plugin ? `Provided by ${widget.plugin}` : "Home widget");
            b.addEventListener("click", () => {
              const changed = widget.enabled ? window.HomeWidgets.disable(widget.id) : window.HomeWidgets.enable(widget.id);
              if (!changed) return;
              drawLayout();
              window.UI?.announce?.(`${widget.label} ${widget.enabled ? "removed from" : "added to"} Home.`);
            });
            return b;
          }));
        }
        if (reset) reset.disabled = L.isDefault(L.normalize(window.Prefs.get("homeLayout")), known());
        const hiddenHost = $("layout-hidden");
        if (hiddenHost) {
          const hidden = L.normalize(window.Prefs.get("homeLayout")).hidden.filter(id => known().includes(id));
          hiddenHost.closest(".setting").hidden = !hidden.length;
          hiddenHost.replaceChildren(...hidden.map(id => {
            const b = document.createElement("button");
            b.type = "button";
            b.className = "btn layout-preset";
            b.textContent = `Restore ${L.get(id)?.label || id}`;
            b.addEventListener("click", () => {
              window.Prefs.set("homeLayout", L.toPref(L.setHidden(L.resolve(window.Prefs.get("homeLayout"), known()), id, false), known()));
              window.Home?.redraw?.();
              drawLayout();
              window.UI?.announce?.(`${L.get(id)?.label || id} is back on Home.`);
            });
            return b;
          }));
        }
      };
      reset?.addEventListener("click", () => {
        window.Prefs.set("homeLayout", {order: [], hidden: [], pinned: []});
        window.Home?.redraw?.();
        drawLayout();
        window.UI?.announce?.("Home layout reset to the default.");
      });
      //The layout can change while Settings is not on screen (a drag on Home, a badge there), so
      //the group redraws every time the pane is opened, not only once when the script loads.
      const prevOpen = window.Settings.openCategory;
      window.Settings.openCategory = (requested, control) => { prevOpen?.(requested, control); drawLayout(); };
      drawLayout();
    }
    bind("pref-sound-cues", "soundCues", ...checked);
    $("pref-sound-cues")?.addEventListener("change", event => { if (event.target.checked) window.Sound?.cue("done"); }); //a sample, so the choice is heard
    bind("pref-sound-cues-fine", "soundCuesFine", ...checked);
    $("pref-sound-cues-fine")?.addEventListener("change", event => { if (event.target.checked) window.Sound?.cue("tick"); });
    bind("pref-high-contrast", "highContrast", ...checked);
    bind("pref-glass", "glass", ...checked);
    bind("pref-underline-links", "underlineLinks", ...checked);
    bind("pref-page-size", "pageSize", control => Number(control.value));
    bind("pref-default-sort", "defaultSort");
    bind("pref-show-logos", "showLogos", ...checked);
    bind("pref-check-updates", "notifyUpdates", ...checked);
    bind("pref-calendar-auto", "calendarAuto", ...checked);
    // ---------- Calendar: busy times from the person's own calendars ----------
    const feedStatus = text => { const p = $("calendar-feed-status"); if (p) p.textContent = text; };
    const showFeeds = async () => {
      try {
        const {count} = await window.FistBumpAPI.calendar.feeds();
        $("calendar-feed-clear").hidden = !count;
        feedStatus(count ? (count === 1 ? "1 calendar connected." : `${count} calendars connected.`) : "");
      } catch { /* no shell: nothing to show */ }
    };
    $("calendar-feed-add")?.addEventListener("click", async () => {
      const input = $("calendar-feed");
      const button = $("calendar-feed-add");
      button.disabled = true;
      button.textContent = "Checking…";
      try {
        const {count} = await window.FistBumpAPI.calendar.addFeed(input.value);
        input.value = "";
        $("calendar-feed-clear").hidden = false;
        feedStatus(count === 1 ? "Connected. Busy times now show on the calendar." : `${count} calendars connected.`);
        window.CalendarView?.refreshBusy();
      } catch (err) {
        feedStatus(err.message);
      } finally {
        button.disabled = false;
        button.textContent = "Connect";
      }
    });
    $("calendar-feed-clear")?.addEventListener("click", async () => {
      try {
        await window.FistBumpAPI.calendar.clearFeeds();
        $("calendar-feed-clear").hidden = true;
        feedStatus("Forgotten. Fistbump no longer reads your calendar.");
        window.CalendarView?.refreshBusy();
      } catch (err) {
        feedStatus(err.message);
      }
    });
    showFeeds();
    bind("pref-community-use", "communityUse", ...checked);
    bind("pref-community-share", "communityShare", ...checked);
    bind("pref-global-shortcut", "globalShortcut", ...checked);
    bind("pref-menu-bar", "menuBarItem", ...checked);
    bind("pref-keep-searches", "keepSearchesRunning", ...checked);
    bind("pref-notify-due", "notifyDue", ...checked);
    bind("pref-notify-stalled", "notifyStalled", ...checked);
    bind("pref-stalled-days", "stalledDays", control => window.Stalled.threshold(control.value));
    bind("pref-notify-agent-approvals", "notifyAgentApprovals", ...checked);
    bind("pref-notify-new-matches", "notifyNewMatches", ...checked);
    bind("pref-notify-download", "notifyDownloadFinished", ...checked);
    bind("pref-quiet-hours", "quietHours", ...checked);
    bind("pref-quiet-start", "quietStart");
    bind("pref-quiet-end", "quietEnd");
    {
      //one box per notification kind; ticked kinds ignore quiet hours
      const host = $("quiet-urgent");
      const draw = () => {
        const on = window.Quiet.urgentKinds(window.Prefs.get("quietUrgent"));
        host.replaceChildren(...Object.entries(window.Quiet.KINDS).map(([kind, label]) => {
          const box = document.createElement("input");
          box.type = "checkbox";
          box.checked = on.includes(kind);
          box.dataset.kind = kind;
          box.addEventListener("change", () => {
            const now = new Set(window.Quiet.urgentKinds(window.Prefs.get("quietUrgent")));
            if (box.checked) now.add(kind); else now.delete(kind);
            window.Prefs.set("quietUrgent", [...now].join(","));
          });
          const text = document.createElement("span");
          text.textContent = label;
          const row = document.createElement("label");
          row.className = "quiet-urgent-row";
          row.append(box, text);
          return row;
        }));
      };
      draw();
    }
    // permission is asked for when the user first turns any notification kind
    // on. Desktop resolves it at once; macOS shows its own prompt the first time.
    let permissionAsked = false;
    for (const id of ["pref-notify-due", "pref-notify-new-matches", "pref-notify-download"]) {
      document.getElementById(id)?.addEventListener("change", event => {
        if (!event.target.checked || permissionAsked) return;
        permissionAsked = true;
        window.FistBumpAPI.request(() => window.api.desktop.requestPermission()).catch(() => {});
      });
    }
    // one row per notification kind (window.NotifyRouting.KINDS), saved as one JSON setting.
    const routing = window.NotifyRouting;
    const routingRows = $("notify-routing-rows");
    if (routing && routingRows && api?.settings) {
      const routingStatus = $("notify-routing-status");
      const digestAt = $("notify-digest-at");
      let rules = routing.parseRules("");
      const showRouting = () => {
        routingRows.replaceChildren();
        for (const kind of routing.KINDS) {
          const rule = routing.ruleFor(rules, kind.id);
          const tr = document.createElement("tr");
          const name = document.createElement("th");
          name.scope = "row";
          name.id = `notify-row-${kind.id}`;
          name.textContent = kind.label;
          const modeCell = document.createElement("td");
          const select = document.createElement("select");
          select.id = `notify-mode-${kind.id}`;
          select.setAttribute("aria-labelledby", `notify-row-${kind.id} notify-col-mode`);
          for (const [value, text] of [["immediate", "Right away"], ["digest", "In the daily digest"], ["off", "Off"]]) {
            const option = document.createElement("option");
            option.value = value;
            option.textContent = text;
            select.append(option);
          }
          select.value = rule.mode;
          const soundCell = document.createElement("td");
          const sound = document.createElement("input");
          sound.type = "checkbox";
          sound.id = `notify-sound-${kind.id}`;
          sound.setAttribute("aria-labelledby", `notify-row-${kind.id} notify-col-sound`);
          sound.checked = rule.sound;
          sound.disabled = rule.mode === "off";
          const change = () => saveRouting({...rules, kinds: {...rules.kinds, [kind.id]: {mode: select.value, sound: sound.checked}}});
          select.addEventListener("change", change);
          sound.addEventListener("change", change);
          modeCell.append(select);
          soundCell.append(sound);
          tr.append(name, modeCell, soundCell);
          routingRows.append(tr);
        }
        digestAt.value = rules.digestAt;
      };
      const saveRouting = async next => {
        const text = routing.serializeRules(next);
        try {
          await window.FistBumpAPI.request(() => api.settings.put({"notifications.routing": text}));
          rules = routing.parseRules(text);
          routingStatus.hidden = true;
          window.Desktop?.reloadRouting?.();
        } catch (error) {
          routingStatus.textContent = error.message;
          routingStatus.hidden = false;
        }
        showRouting();
      };
      digestAt.addEventListener("change", () => { if (digestAt.validity.valid && digestAt.value) saveRouting({...rules, digestAt: digestAt.value}); else digestAt.value = rules.digestAt; });
      $("notify-routing-reset").addEventListener("click", () => saveRouting(routing.parseRules("")));
      window.FistBumpAPI.request(() => api.settings.get()).then(values => {
        rules = routing.parseRules(values["notifications.routing"] || "");
        showRouting();
      }).catch(() => showRouting());
    }
    // A test notification proves the whole path (permission, shell, OS) without waiting for a match.
    document.getElementById("pref-notify-test")?.addEventListener("click", async () => {
      const status = document.getElementById("notify-test-status");
      try {
        await window.FistBumpAPI.request(() => window.api.desktop.notify("Fistbump test", "Notifications are working."));
        status.textContent = "";
        status.hidden = true;
      } catch (error) {
        status.textContent = error.message;
        status.hidden = false;
      }
    });
    const pauseSearches = $("pref-pause-searches");
    const pauseStatus = $("desktop-schedules-status");
    const requestPause = window.FistBumpAPI.request;
    const pauseError = error => {
      pauseStatus.textContent = error?.message || "";
      pauseStatus.hidden = !error;
    };
    if (api?.settings) {
      requestPause(() => api.settings.get()).then(value => {
        pauseSearches.checked = value["search.schedules_paused"] === "on";
        pauseSearches.disabled = false;
      }).catch(pauseError);
      pauseSearches.addEventListener("change", async () => {
        pauseSearches.disabled = true;
        pauseError();
        const paused = pauseSearches.checked;
        try {
          await requestPause(() => api.settings.put({"search.schedules_paused": paused ? "on" : "off"}));
          window.dispatchEvent(new Event("fistbump:search-schedule"));
        } catch (error) {
          pauseSearches.checked = !paused;
          pauseError(error);
        } finally {
          pauseSearches.disabled = false;
        }
      });
    }
    // start at login. The registration lives in the OS (a Launch Agent on
    // macOS), so the toggle reads its state back from the host instead of storing a
    // setting. It ships off; only this toggle changes it.
    const autostart = $("pref-autostart");
    const autostartStatus = $("autostart-status");
    const autostartError = error => {
      autostartStatus.textContent = error?.message || "";
      autostartStatus.hidden = !error;
    };
    if (api?.desktop?.autostart) {
      requestPause(() => api.desktop.autostart()).then(state => {
        autostart.checked = Boolean(state?.enabled);
        autostart.disabled = false;
      }).catch(autostartError);
      autostart.addEventListener("change", async () => {
        autostart.disabled = true;
        autostartError();
        const on = autostart.checked;
        try {
          await requestPause(() => api.desktop.setAutostart(on));
        } catch (error) {
          autostart.checked = !on;
          autostartError(error);
        } finally {
          autostart.disabled = false;
        }
      });
    }
    //Semantic ranking boost: an opt-in local semantic signal on top of the deterministic ranking.
    const boost = $("pref-semantic-boost");
    const boostStatus = $("semantic-boost-status");
    const boostNeeds = $("semantic-boost-needs");
    let embedReady = false;
    //The toggle is only usable with an embedding model on this computer: without one it stays
    //greyed out and the note links to the download. The catalog may offer more than one model.
    const applySemanticAvailability = list => {
      embedReady = (list || []).some(m => m.role === "embedding" && m.installed);
      boost.disabled = !embedReady;
      boostNeeds.hidden = embedReady;
    };
    const boostError = error => {
      boostStatus.textContent = error?.message || "";
      boostStatus.hidden = !error;
    };
    if (api?.settings) {
      Promise.all([
        requestPause(() => api.settings.get()),
        api.models?.list ? api.models.list().catch(() => []) : Promise.resolve([]),
      ]).then(([value, models]) => {
        boost.checked = value["search.semantic_boost"] === "on";
        applySemanticAvailability(models);
      }).catch(boostError);
      boost.addEventListener("change", async () => {
        boost.disabled = true;
        boostError();
        const enabled = boost.checked;
        try {
          await requestPause(() => api.settings.put({"search.semantic_boost": enabled ? "on" : "off"}));
        } catch (error) {
          boost.checked = !enabled;
          boostError(error);
        } finally {
          boost.disabled = !embedReady;
        }
      });
    }
    //Weekly application goal: a number plus an off switch; 0 on the server means off.
    const goalOn = $("pref-weekly-goal-on");
    const goalInput = $("pref-weekly-goal");
    const goalStatus = $("weekly-goal-status");
    if (api?.settings && goalOn && goalInput) {
      const DEFAULT_GOAL = 5;
      const showGoal = value => {
        goalOn.checked = value > 0;
        goalInput.disabled = !(value > 0);
        goalInput.value = value > 0 ? String(value) : "";
      };
      const saveGoal = async value => {
        goalStatus.hidden = true;
        try {
          await requestPause(() => api.settings.put({"goal.weekly_applications": value}));
          showGoal(value);
        } catch (error) {
          goalStatus.textContent = error?.message || "Could not save the goal.";
          goalStatus.hidden = false;
        }
      };
      requestPause(() => api.settings.get()).then(v => showGoal(Number(v["goal.weekly_applications"]) || 0)).catch(() => {});
      goalOn.addEventListener("change", () => saveGoal(goalOn.checked ? (Number(goalInput.value) || DEFAULT_GOAL) : 0));
      goalInput.addEventListener("change", () => {
        const n = Math.round(Number(goalInput.value));
        if (n >= 1 && n <= 100) saveGoal(n);
        else { goalStatus.textContent = "Pick a number from 1 to 100."; goalStatus.hidden = false; }
      });
    }
    //the shortcut's keys as this computer names them, and what the shell said if the keys are taken
    if (api?.platform !== "darwin") document.querySelectorAll(".alt-key").forEach(k => { k.textContent = "Alt"; });
    const showDesktopProblem = () => {
      const line = $("desktop-shortcut-problem");
      const problem = window.Desktop?.problem || "";
      line.textContent = problem;
      line.hidden = !problem;
      const tray = $("desktop-tray-problem");
      tray.textContent = window.Desktop?.trayProblem || "";
      tray.hidden = !tray.textContent;
    };
    window.addEventListener("fistbump:desktop", showDesktopProblem);
    showDesktopProblem();

    //A status line under a card. After a cleanup it shows the mascot tidying up beside what was cleared.
    const setStatus = (id, text, {cleaned = false} = {}) => {
      const line = $(id);
      line.classList.toggle("cleaned", cleaned);
      if (!cleaned) {
        line.textContent = text;
        return;
      }
      const mascot = document.createElement("img");
      mascot.className = "mascot";
      mascot.src = "views/graphics/mascots/28-cleaning-up.png";
      mascot.alt = "";
      const message = document.createElement("span");
      message.textContent = text;
      line.replaceChildren(mascot, message);
    };

    // ---------- Company watchlist ----------

    const parseBoardEntry = raw => {
      const s = String(raw || "").trim();
      if (!s) return null;
      const gh = s.match(/(?:job-)?boards\.greenhouse\.io\/([a-z0-9_-]+)/i);
      if (gh) return `greenhouse:${gh[1].toLowerCase()}`;
      const lv = s.match(/jobs\.(?:eu\.)?lever\.co\/([a-z0-9_.-]+)/i);
      if (lv) return `lever:${lv[1].toLowerCase()}`;
      const ash = s.match(/jobs\.ashbyhq\.com\/([a-z0-9_.-]+)/i);
      if (ash) return `ashby:${ash[1].toLowerCase()}`;
      const more = [
        [/apply\.workable\.com\/([a-z0-9_-]+)/i, "workable"],
        [/(?:jobs|careers)\.smartrecruiters\.com\/([a-z0-9_-]+)/i, "smartrecruiters"],
        [/([a-z0-9_-]+)\.recruitee\.com/i, "recruitee"],
        [/([a-z0-9_-]+)\.jobs\.personio\.(?:de|com)/i, "personio"],
        [/([a-z0-9_-]+)\.bamboohr\.com/i, "bamboohr"],
        [/([a-z0-9_-]+)\.icims\.com/i, "icims"],
        [/([a-z0-9_-]+)\.teamtailor\.com/i, "teamtailor"],
        [/([a-z0-9_-]+)\.pinpointhq\.com/i, "pinpoint"],
      ];
      for (const [pattern, name] of more) {
        const found = s.match(pattern);
        if (found) return `${name}:${found[1].toLowerCase()}`;
      }
      const newer = s.match(/^(workable|smartrecruiters|recruitee|personio|bamboohr|icims|teamtailor|pinpoint):([a-z0-9_-]{1,63})$/i);
      if (newer) return `${newer[1].toLowerCase()}:${newer[2].toLowerCase()}`;
      const prefixed = s.match(/^(greenhouse|lever|ashby):([a-z0-9_.-]{1,64})$/i);
      if (prefixed) return `${prefixed[1].toLowerCase()}:${prefixed[2].toLowerCase()}`;
      if (/^[a-z0-9_-]{1,64}$/i.test(s)) return `greenhouse:${s.toLowerCase()}`;
      return null;
    };

    let customBoards = [];
    const renderWatchlist = async () => {
      const list = $("watchlist-list");
      if (!list) return;
      // flag watched boards that have been quiet for 30+ days.
      try {
        const quiet = await api?.watchlist?.quiet?.({});
        const line = document.createElement("p");
        line.id = "watchlist-quiet";
        line.className = "ink-2";
        const flagged = window.QuietWatchdog?.flagged(quiet) || (quiet || []).filter(e => e.quiet);
        line.textContent = flagged.length
          ? `Quiet for 30+ days: ${flagged.map(e => window.QuietWatchdog?.describe(e) || `${e.board}${e.quiet_days ? ` (${e.quiet_days} days)` : " (no posting seen)"}`).join(", ")}.`
          : "No watched board has been quiet for 30+ days.";
        const oldLine = $("watchlist-quiet");
        if (oldLine) oldLine.replaceWith(line); else list.after(line);
      } catch { /* quiet watchdog unavailable */ }
      list.replaceChildren(...customBoards.map(entry => {
        const li = document.createElement("li");
        li.className = "chip";
        li.append(entry + " ");
        const rm = document.createElement("button");
        rm.type = "button";
        rm.className = "filter-chip-x";
        rm.append(window.UI.icon("x"));
        rm.setAttribute("aria-label", `Remove ${entry}`);
        rm.addEventListener("click", async () => {
          const next = customBoards.filter(x => x !== entry);
          try {
            const res = await api?.settings?.put?.({"connectors.custom_boards": next});
            if (res?.error) throw new Error(res.error.message);
            customBoards = next;
            renderWatchlist();
            setStatus("watchlist-status", `Removed ${entry}.`);
          } catch (err) {
            setStatus("watchlist-status", err.message);
          }
        });
        li.append(rm);
        return li;
      }));
    };
    const showWatchlist = async () => {
      if (!api?.settings?.get) return;
      try {
        const vals = await api.settings.get();
        customBoards = Array.isArray(vals?.["connectors.custom_boards"]) ? vals["connectors.custom_boards"] : [];
        renderWatchlist();
      } catch {
        // settings unavailable
      }
    };
    window.addEventListener("fistbump:watchlist", showWatchlist);
    $("watchlist-find")?.addEventListener("click", () => {
      const text = ($("watchlist-input")?.value || "").trim();
      const address = window.BoardFinder?.looksLikeAddress(text);
      window.BoardFinder?.open({company: address ? "" : text, url: address ? text : ""});
    });
    $("watchlist-add")?.addEventListener("click", async () => {
      const input = $("watchlist-input");
      const parsed = parseBoardEntry(input?.value);
      if (!parsed) {
        setStatus("watchlist-status", "Enter a company's board name or careers page address, such as stripe, lever:netflix or recruitee:bunq.");
        return;
      }
      if (customBoards.includes(parsed)) {
        setStatus("watchlist-status", `${parsed} is already on your watchlist.`);
        return;
      }
      const next = [...customBoards, parsed];
      try {
        const res = await api?.settings?.put?.({"connectors.custom_boards": next});
        if (res?.error) throw new Error(res.error.message);
        customBoards = next;
        if (input) input.value = "";
        renderWatchlist();
        setStatus("watchlist-status", `Added ${parsed} to your watchlist.`);
        if (/^(greenhouse|lever|ashby):/.test(parsed)) window.Community?.share([parsed]); //only these are shared
      } catch (err) {
        setStatus("watchlist-status", err.message);
      }
    });

    // ---------- Skill aliases ----------

    // alias -> skill, exactly as the settings hold them. The backend merges these into the skill
    // dictionary (built-in spellings win a collision), so gap analysis and skill-first search know
    // them from the next search. Everything stays on this computer.
    let skillAliases = {};
    const renderAliases = () => {
      const list = $("alias-list");
      if (!list) return;
      list.replaceChildren(...Object.entries(skillAliases).map(([alias, skill]) => {
        const li = document.createElement("li");
        li.className = "chip";
        li.append(`${alias} → ${skill} `);
        const rm = document.createElement("button");
        rm.type = "button";
        rm.className = "filter-chip-x";
        rm.append(window.UI.icon("x"));
        rm.setAttribute("aria-label", `Remove the alias ${alias}`);
        rm.addEventListener("click", async () => {
          const next = window.SkillAliases.remove(skillAliases, alias);
          try {
            const res = await api?.settings?.put?.({"search.skill_aliases": next});
            if (res?.error) throw new Error(res.error.message);
            skillAliases = next;
            renderAliases();
            setStatus("alias-status", `Removed ${alias}.`);
          } catch (err) {
            setStatus("alias-status", err.message);
          }
        });
        li.append(rm);
        return li;
      }));
    };
    const showAliases = async () => {
      if (!api?.settings?.get) return;
      try {
        const vals = await api.settings.get();
        const m = vals?.["search.skill_aliases"];
        skillAliases = (m && typeof m === "object" && !Array.isArray(m)) ? m : {};
        renderAliases();
      } catch {
        // settings unavailable
      }
    };
    $("alias-add")?.addEventListener("click", async () => {
      const aliasInput = $("alias-input");
      const skillInput = $("alias-skill-input");
      const alias = String(aliasInput?.value || "").trim();
      const skill = String(skillInput?.value || "").trim();
      const result = window.SkillAliases.add(skillAliases, alias, skill);
      if (result.error) {
        setStatus("alias-status", result.error);
        return;
      }
      const next = result.map;
      try {
        const res = await api?.settings?.put?.({"search.skill_aliases": next});
        if (res?.error) throw new Error(res.error.message);
        skillAliases = next;
        if (aliasInput) aliasInput.value = "";
        if (skillInput) skillInput.value = "";
        renderAliases();
        setStatus("alias-status", `${alias} now counts as ${skill}.`);
      } catch (err) {
        setStatus("alias-status", err.message);
      }
    });

    // ---------- Job sources: the feeds, and the free keys some of them need ----------

    const KEY_FIELDS = {
      usajobs: [
        {name: "usajobs_email", label: "Email you registered with", type: "email", autocomplete: "off"},
        {name: "usajobs_key", label: "Authorization key", type: "password"},
      ],
      adzuna: [
        {name: "adzuna_id", label: "Application ID", type: "text"},
        {name: "adzuna_key", label: "Application key", type: "password"},
        {name: "adzuna_country", label: "Country (two letters, such as us or gb)", type: "text", maxlength: 2, keep: true},
      ],
    };
    const KEY_STEPS = {
      usajobs: ["Open the USAJOBS request page and fill in the short form (it is free).", "USAJOBS emails you an authorization key.", "Paste that key and the email you used here, then choose Save and test."],
      adzuna: ["Open the Adzuna sign-up page and create a free developer account.", "Create an application there to get an Application ID and key.", "Paste both here, then choose Save and test. Adzuna may ask for a licence if you use it heavily."],
    };
    const make = (tag, props = {}, ...kids) => {
      const node = document.createElement(tag);
      for (const [k, v] of Object.entries(props)) {
        if (v === false || v == null) continue;
        if (k === "text") node.textContent = v;
        else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
        else node.setAttribute(k, v === true ? "" : v);
      }
      node.append(...kids.flat().filter(Boolean));
      return node;
    };
    const showSources = async () => {
      const host = $("sources-list");
      if (!host || !window.FistBumpAPI?.sources) return;
      let info;
      try { info = await window.FistBumpAPI.sources.status(); } catch { return; }
      if (!host.children.length) queueMicrotask(() => window.UI.stagger(host, 25, 8)); //arrive once, not on every save
      host.replaceChildren(...info.sources.map(src => {
        const card = make("li", {class: "source-card", "data-source": src.id});
        const status = make("span", {class: "source-state", text: src.kind === "ats" ? "Add boards" : src.needs_key ? (src.has_key ? "Key saved" : "Needs a key") : "Ready"});
        card.append(make("div", {class: "source-head"}, make("b", {text: src.label}), status), make("p", {class: "hint", text: src.note}));
        if (src.needs_key) {
          const fields = KEY_FIELDS[src.id] || [];
          const inputs = {};
          const form = make("form", {class: "source-keys", autocomplete: "off"});
          const log = make("p", {class: "setting-status", role: "status"});
          for (const f of fields) {
            const input = make("input", {type: f.type, id: `src-${f.name}`, autocomplete: "off", spellcheck: "false", maxlength: f.maxlength,
              placeholder: src.has_key && f.type === "password" ? "Saved. Leave blank to keep it." : ""});
            if (f.name === "usajobs_email" && info.usajobs_email) input.value = info.usajobs_email;
            if (f.name === "adzuna_country") input.value = info.adzuna_country || "us";
            inputs[f.name] = input;
            form.append(make("label", {for: input.id}, f.label), input);
          }
          const steps = make("ol", {class: "source-steps"}, (KEY_STEPS[src.id] || []).map(t => make("li", {text: t})));
          const link = src.signup_url ? make("a", {class: "button", href: src.signup_url, target: "_blank", rel: "noopener noreferrer", text: `Get a ${src.label} key`}) : null;
          const save = make("button", {type: "submit", text: "Save and test"});
          const clear = src.has_key ? make("button", {type: "button", class: "quiet", text: "Remove key", onclick: async () => {
            const blank = Object.fromEntries(fields.filter(f => !f.keep).map(f => [f.name, ""]));
            try {
              const res = await window.FistBumpAPI.sources.setKeys(blank);
              if (res?.key_remembered === false) throw new Error("The key was cleared for this session, but the saved key could not be updated.");
              showSources();
            } catch (err) {
              log.textContent = err.message;
            }
          }}) : null;
          form.append(make("div", {class: "setting-actions"}, save, clear, link), log);
          form.addEventListener("submit", async event => {
            event.preventDefault();
            const body = {};
            for (const f of fields) {
              const v = inputs[f.name].value.trim();
              if (v || f.keep || f.type !== "password") body[f.name] = v; //a blank password box keeps the saved key
            }
            save.disabled = true;
            log.textContent = "Saving…";
            try {
              const res = await window.FistBumpAPI.sources.setKeys(body);
              const test = await window.FistBumpAPI.sources.test(src.id);
              log.textContent = `Works: ${src.label} answered with ${test.postings.toLocaleString()} postings. ` +
                (res?.key_remembered === false ? "Your keychain was not available, so the key is kept only until you quit." : "The key is kept in your computer's keychain.");
              for (const f of fields) if (f.type === "password") inputs[f.name].value = "";
              status.textContent = "Key saved";
              window.UI.play(status, "settle-in", 220);
            } catch (e) {
              log.textContent = e.message || "Could not check the key.";
            } finally {
              save.disabled = false;
            }
          });
          card.append(steps, form);
        } else if (src.kind === "ats") {
          card.append(make("p", {class: "hint", text: src.boards ? `${src.boards} boards are built in and searched when you pick ${src.label} as the source.` : `Nothing is built in. Add a company's board above, then pick ${src.label} as the source.`}));
        }
        return card;
      }));
    };

    // ---------- History ----------

    const readHistoryCount = () => {
      if (typeof window.JobParser?.historyCount === "function") return window.JobParser.historyCount();
      try {
        const list = JSON.parse(localStorage.getItem("fistbump.search-history") || "[]");
        return Array.isArray(list) ? list.length : 0;
      } catch {
        return 0;
      }
    };
    const hasLastListing = () => {
      try { return Boolean(localStorage.getItem("fistbump.last-listing")); } catch { return false; }
    };
    const showHistory = () => {
      const count = readHistoryCount();
      const hasListing = hasLastListing();
      $("history-summary").textContent = count
        ? `${count} recent ${count === 1 ? "search" : "searches"}, and the suggestions each search box remembers.`
        : hasListing
          ? "No recent searches, but your last opened listing is still remembered on Home."
          : window.Suggest?.hasRecent()
            ? "No recent searches. The search boxes still remember suggestions."
            : "No recent searches.";
      $("settings-clear-history").disabled = count === 0 && !hasListing && !window.Suggest?.hasRecent();
    };
    confirmFirst($("settings-clear-history"), "Clear all?", async () => {
      if (typeof window.JobParser?.clearHistory === "function") {
        window.JobParser.clearHistory();
      } else {
        try { localStorage.removeItem("fistbump.search-history"); } catch {}
        try { localStorage.removeItem("fistbump.last-listing"); } catch {}
        window.Suggest?.clearRecent?.();
        window.dispatchEvent(new Event("fistbump:history"));
      }
      setStatus("history-status", "Recent searches and suggestions cleared.", {cleaned: true});
    }, showHistory);
    confirmFirst($("settings-reset-form"), "Reset?", async () => {
      window.JobParser?.resetForm?.();
      setStatus("history-status", "Search form cleared. Fistbump will open with it blank.", {cleaned: true});
    });

    // ---------- What left my machine ----------

    // Each request that left this computer, grouped by where it went. Only the host, a coarse path,
    // the purpose, the method, the answer and the byte counts are kept (see backend/internal/outbound).
    const outboundStatus = text => setStatus("outbound-status", text);
    const outboundBytes = bytes => (Number.isFinite(bytes) && bytes >= 0 ? formatBytes(bytes) : "\u2014");
    const outboundTime = at => {
      const date = new Date(at);
      return Number.isNaN(date.getTime()) ? "" : date.toLocaleString([], {dateStyle: "medium", timeStyle: "short"});
    };
    const outboundEl = (tag, text, className) => {
      const el = document.createElement(tag);
      if (text !== undefined) el.textContent = text;
      if (className) el.className = className;
      return el;
    };

    const outboundEntryRow = entry => {
      const row = document.createElement("tr");
      const answer = entry.failed ? (entry.status ? `Failed (${entry.status})` : "Failed") : String(entry.status || "");
      const time = outboundEl("td");
      time.append(outboundEl("time", outboundTime(entry.at)));
      time.querySelector("time").dateTime = entry.at;
      const request = outboundEl("td");
      request.append(outboundEl("span", entry.method, "outbound-method"), " ", outboundEl("code", entry.path));
      request.setAttribute("translate", "no");
      row.append(time, outboundEl("td", entry.purpose), request, outboundEl("td", answer),
        outboundEl("td", outboundBytes(entry.sent)), outboundEl("td", outboundBytes(entry.received)));
      return row;
    };

    const outboundGroup = group => {
      const details = outboundEl("details", undefined, "outbound-group");
      const summary = document.createElement("summary");
      const host = outboundEl("span", group.host, "outbound-host");
      host.setAttribute("translate", "no");
      const purposes = outboundEl("span", group.purposes.join(" · "), "outbound-purposes");
      const count = group.count === 1 ? "1 request" : `${group.count} requests`;
      const totals = outboundEl("span", `${count} · ${outboundBytes(group.sent)} sent · ${outboundBytes(group.received)} received`, "outbound-totals");
      const last = outboundEl("span", `Last ${outboundTime(group.last_at)}`, "outbound-last");
      summary.append(host, purposes, totals, last);
      const table = document.createElement("table");
      table.className = "outbound-table";
      const head = document.createElement("tr");
      for (const label of ["Time", "Purpose", "Request", "Answer", "Sent", "Received"]) head.append(outboundEl("th", label));
      const thead = document.createElement("thead");
      thead.append(head);
      const tbody = document.createElement("tbody");
      tbody.append(...group.entries.map(outboundEntryRow));
      table.append(thead, tbody);
      details.append(summary, table);
      if (group.entries.length < group.count) {
        details.append(outboundEl("p", `Showing the latest ${group.entries.length} of ${group.count}.`, "hint"));
      }
      return details;
    };

    const showOutbound = async () => {
      const list = $("outbound-groups");
      const summary = $("outbound-summary");
      if (!api?.outbound) {
        summary.textContent = "Available in the app.";
        return;
      }
      let report;
      try {
        report = await api.outbound.list();
      } catch (err) {
        outboundStatus(err.message || "Could not read the log.");
        return;
      }
      if (report?.error) {
        outboundStatus(report.error.message);
        return;
      }
      const groups = report.groups || [];
      $("outbound-clear").disabled = groups.length === 0;
      if (!groups.length) {
        summary.textContent = "Nothing has left this computer since the log was last cleared.";
        list.replaceChildren();
        return;
      }
      summary.textContent = groups.length === 1
        ? `${report.total} requests to 1 destination. The log keeps the latest ${report.limit}.`
        : `${report.total} requests to ${groups.length} destinations. The log keeps the latest ${report.limit}.`;
      list.replaceChildren(...groups.map(outboundGroup));
    };

    $("outbound-refresh").addEventListener("click", async () => {
      outboundStatus("");
      await showOutbound();
    });
    confirmFirst($("outbound-clear"), "Clear the log?", async () => {
      const result = await api?.outbound?.clear();
      if (result?.error) {
        outboundStatus(result.error.message);
        return;
      }
      outboundStatus("Log cleared.");
    }, showOutbound);

    // ---------- Storage ----------

    const storageStatus = (text, options) => setStatus("storage-status", text, options);
    const cleanupStatus = (text, options) => setStatus("cleanup-status", text, options);

    // The cleanup targets, each with the checkbox that turns it on.
    const CLEANUP_TARGETS = [
      { box: "cleanup-cache", target: "cache" },
      { box: "cleanup-partial-downloads", target: "partial_downloads" },
      { box: "cleanup-old-jobs", target: "old_jobs" },
      { box: "cleanup-trash", target: "trash" },
      { box: "cleanup-unused-models", target: "unused_models" },
    ];

    const showStorage = async () => {
      if (!api?.storage) {
        $("cache-size").textContent = "";
        $("data-dir").textContent = "Available in the app.";
        return;
      }
      const report = await api.storage.report();
      if (report?.error) {
        storageStatus(report.error.message);
        return;
      }
      $("cache-size").textContent = `Using ${formatBytes(report.cache_bytes)}.`;
      $("db-size").textContent = `Using ${formatBytes(report.db_bytes)}.`;
      const modelsSize = report.models_bytes ? `Using ${formatBytes(report.models_bytes)}.` : "";
      $("models-size").textContent = modelsSize;
      $("models-size-2").textContent = modelsSize;
      $("partial-size").textContent = report.partial_downloads_bytes ? `Using ${formatBytes(report.partial_downloads_bytes)}.` : "";
      $("total-size").textContent = `Using ${formatBytes(report.total_bytes)}.`;
      $("data-dir").textContent = report.data_dir;
      renderBreakdown(report);
    };

    // one row per category with its size, a bar of its share, and a Clear button when it is safe to clear.
    const renderBreakdown = report => {
      const list = $("storage-breakdown");
      if (!list) return;
      const cats = report.categories || [];
      const max = Math.max(1, ...cats.map(c => c.bytes));
      list.replaceChildren(...cats.map(c => {
        const li = document.createElement("li");
        li.dataset.category = c.id;
        const head = document.createElement("div");
        head.className = "storage-cat-head";
        const name = document.createElement("b");
        name.textContent = c.label;
        const size = document.createElement("span");
        size.className = "size";
        size.textContent = formatBytes(c.bytes);
        head.append(name, size);
        const bar = document.createElement("div");
        bar.className = "storage-bar";
        const fill = document.createElement("span");
        fill.style.width = `${Math.max(c.bytes ? 2 : 0, Math.round(c.bytes / max * 100))}%`;
        bar.append(fill);
        const note = document.createElement("p");
        note.textContent = c.note;
        li.append(head, bar, note);
        if (c.cleanup) {
          const btn = document.createElement("button");
          btn.type = "button";
          btn.className = "storage-clear";
          btn.textContent = "Clear";
          btn.disabled = !c.bytes;
          li.append(btn);
          confirmFirst(btn, "Clear this?", async () => {
            const result = await api.storage.cleanup({targets: [c.cleanup]});
            if (result?.error) { storageStatus(result.error.message); return; }
            storageStatus(`Cleared ${c.label.toLowerCase()}. That freed ${formatBytes(result.freed_bytes || 0)}.`, {cleaned: true});
            await showStorage();
          });
        }
        return li;
      }));
    };

    // The payload the backend takes. The days a job must be older than are left out when the
    // field is empty, so the backend uses the app's own setting.
    const cleanupPayload = dryRun => {
      const payload = {
        targets: CLEANUP_TARGETS.filter(t => $(t.box)?.checked).map(t => t.target),
        dry_run: dryRun,
      };
      const days = Number($("cleanup-days")?.value);
      if (Number.isInteger(days) && days >= 1) payload.older_than_days = days;
      return payload;
    };

    // The answer says what would go, or what went. The job targets free no space on their own:
    // the database file only shrinks after the cleanup that follows.
    const describeCleanup = (result, dryRun) => {
      const removed = result.removed || {};
      const bits = [];
      if (removed.old_jobs) bits.push(`${removed.old_jobs} old ${removed.old_jobs === 1 ? "job" : "jobs"}`);
      if (removed.trash) bits.push(`${removed.trash} ${removed.trash === 1 ? "job" : "jobs"} in the Trash`);
      if (removed.files) bits.push(`${removed.files} ${removed.files === 1 ? "file" : "files"}`);
      const what = bits.length ? bits.join(", ") : (result.freed_bytes ? `${formatBytes(result.freed_bytes)} of cached files` : "nothing");
      const space = result.freed_bytes ? ` That ${dryRun ? "frees" : "freed"} ${formatBytes(result.freed_bytes)}.` : "";
      return `${dryRun ? "Would remove" : "Removed"} ${what}.${space}`;
    };

    // The preview says what would go without touching anything. The cleanup does it for real.
    const runCleanup = async dryRun => {
      if (!api?.storage) return;
      const payload = cleanupPayload(dryRun);
      if (!payload.targets.length) {
        cleanupStatus("Choose what to remove first.");
        return;
      }
      const result = await api.storage.cleanup(payload);
      if (result?.error) {
        cleanupStatus(result.error.message);
        return;
      }
      cleanupStatus(describeCleanup(result, dryRun), {cleaned: !dryRun});
      if (!dryRun) {
        await showStorage();
        const clearListing = payload.targets.includes("old_jobs") || payload.targets.includes("trash");
        window.dispatchEvent(new CustomEvent("fistbump:storage-cleaned", {
          detail: {targets: payload.targets, clearListing, invalidateMatches: true},
        }));
      }
    };

    $("cleanup-preview").addEventListener("click", () => runCleanup(true));
    // Removing cannot be undone, so the button asks to be pressed again.
    confirmFirst($("cleanup-run"), "Remove this?", () => runCleanup(false));

    $("show-data-folder").addEventListener("click", async () => {
      const result = await api?.app?.showDataFolder?.();
      if (result?.error) storageStatus(result.error.message);
    });
    if (api?.platform === "darwin") $("show-data-folder").textContent = "Show in Finder";
    if (api?.platform === "win32") $("show-data-folder").textContent = "Show in Explorer";

    // ---------- Database health ----------
    // The last check comes from the backend, which runs it at startup at most once a day. A repair
    // names one problem, asks first, and the backend saves a full copy of the database before it.

    const integrityStatus = (text, options) => setStatus("integrity-status", text, options);
    const SEVERITY = {error: "Needs attention", warning: "Worth fixing", info: "Minor"};

    const showIntegrityReport = report => {
      const last = $("integrity-last");
      const list = $("integrity-problems");
      list.replaceChildren();
      if (!report) {
        last.textContent = "Not checked yet.";
        list.hidden = true;
        return;
      }
      const when = new Date(report.checked_at).toLocaleString();
      const n = report.problems?.length || 0;
      last.textContent = n === 0 ? `Last checked ${when}. No problems found.`
        : n === 1 ? `Last checked ${when}. 1 problem found.`
        : `Last checked ${when}. ${n} problems found.`;
      list.hidden = n === 0;
      for (const problem of report.problems || []) {
        const item = document.createElement("li");
        item.className = "integrity-problem";
        item.dataset.severity = problem.severity;
        item.dataset.problem = problem.id;
        const text = document.createElement("div");
        text.className = "setting-text";
        const head = document.createElement("span");
        head.className = "setting-label";
        head.textContent = problem.title;
        const badge = document.createElement("span");
        badge.className = "integrity-badge";
        badge.textContent = SEVERITY[problem.severity] || problem.severity;
        const explanation = document.createElement("p");
        explanation.textContent = problem.explanation;
        const count = document.createElement("p");
        count.className = "integrity-count";
        count.textContent = problem.count === 1 ? "Affects 1 row." : `Affects ${problem.count} rows.`;
        text.append(head, " ", badge, explanation, count);
        item.append(text);
        if (problem.repair) {
          const button = document.createElement("button");
          button.type = "button";
          button.textContent = "Repair";
          button.setAttribute("aria-label", `Repair: ${problem.title}`);
          button.addEventListener("click", () => repairIntegrity(problem, button));
          item.append(button);
        }
        list.append(item);
      }
    };

    const showIntegrity = async () => {
      if (!api?.integrity) return;
      const state = await api.integrity.status();
      if (state?.error) {
        integrityStatus(state.error.message);
        return;
      }
      showIntegrityReport(state.report);
    };

    const repairIntegrity = async (problem, button) => {
      const ok = await window.UI.ask(
        "Fistbump saves a full copy of the database first, then makes this repair. Go ahead?",
        {confirm: "Repair", danger: true, title: problem.title});
      if (!ok) return;
      button.disabled = true;
      integrityStatus("Saving a safety copy and repairing\u2026");
      const result = await api.integrity.repair({problem_id: problem.id, confirm: true});
      if (result?.error) {
        button.disabled = false;
        integrityStatus(result.error.message);
        return;
      }
      showIntegrityReport(result.report);
      integrityStatus(`Repaired. A safety copy was saved to ${result.backup}`, {cleaned: true});
      await showStorage();
    };

    $("integrity-check").addEventListener("click", async () => {
      if (!api?.integrity) return;
      const button = $("integrity-check");
      button.disabled = true;
      integrityStatus("Checking\u2026");
      try {
        const report = await api.integrity.check({full: true});
        if (report?.error) {
          integrityStatus(report.error.message);
          return;
        }
        showIntegrityReport(report);
        integrityStatus(report.ok ? "The database is sound." : "Check finished. See the problems below.");
      } finally {
        button.disabled = false;
      }
    });

    // ---------- Local JSON backup & restore ----------
    //The backup file is sealed the way Intel's is: PBKDF2-SHA-256 over the chosen passphrase,
    //AES-256-GCM over the bundle, so the file holds no readable words at rest. A lost passphrase
    //is gone; an older unencrypted backup still restores, with a note saying so.
    const BACKUP_ROUNDS = 600_000;
    const toB64 = bytes => { const v = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes); let s = ""; for (const x of v) s += String.fromCharCode(x); return btoa(s); };
    const fromB64 = s => { const bin = atob(s); const v = new Uint8Array(bin.length); for (let i = 0; i < bin.length; i++) v[i] = bin.charCodeAt(i); return v; };
    const backupKey = (pass, salt) => crypto.subtle.importKey("raw", new TextEncoder().encode(pass), "PBKDF2", false, ["deriveKey"])
      .then(base => crypto.subtle.deriveKey({ name: "PBKDF2", salt, iterations: BACKUP_ROUNDS, hash: "SHA-256" }, base, { name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]));

    $("backup-export")?.addEventListener("click", async () => {
      const pass = $("backup-pass") ? $("backup-pass").value : "";
      if (pass.length < 8) {
        storageStatus("Choose a backup passphrase of at least 8 characters first.");
        $("backup-pass")?.focus();
        return;
      }
      storageStatus("Creating local backup\u2026");
      try {
        const fb = window.FistBumpAPI;
        const [master, resumes, jobs, apps, savedSearches, searchProfiles, settings] = await Promise.all([
          fb.resume.get(),
          fb.resumes.list(),
          fb.jobs.list("", {archived: "include"}),
          fb.applications.list({archived: "include"}),
          api?.savedSearches?.list ? fb.savedSearches.list() : [],
          api?.searchProfiles?.list ? fb.request(() => api.searchProfiles.list()) : [],
          api?.settings?.get ? fb.request(() => api.settings.get()) : {},
        ]);
        const bundle = {
          schema: "fistbump-backup-v1",
          exported_at: new Date().toISOString(),
          master,
          resumes,
          jobs,
          applications: apps,
          saved_searches: savedSearches,
          search_profiles: searchProfiles,
          settings,
        };
        const salt = crypto.getRandomValues(new Uint8Array(16));
        const iv = crypto.getRandomValues(new Uint8Array(12));
        const key = await backupKey(pass, salt);
        const sealed = await crypto.subtle.encrypt({name: "AES-GCM", iv}, key, new TextEncoder().encode(JSON.stringify(bundle)));
        const stamp = new Date().toISOString().slice(0, 10);
        const blob = new Blob([JSON.stringify({
          schema: "fistbump-backup-v2",
          kdf: {name: "PBKDF2", hash: "SHA-256", rounds: BACKUP_ROUNDS},
          salt: toB64(salt), iv: toB64(iv), data: toB64(sealed),
        }, null, 2)], {type: "application/json;charset=utf-8"});
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = `Fistbump-Backup-${stamp}.json`;
        a.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
        storageStatus(`Encrypted backup exported (${jobs.length} jobs, ${apps.length} applications).`);
      } catch (err) {
        storageStatus(err.message);
      }
    });

    $("backup-restore")?.addEventListener("click", () => $("backup-file")?.click());
    $("backup-file")?.addEventListener("change", async event => {
      const file = event.target.files?.[0];
      event.target.value = "";
      if (!file) return;
      storageStatus("Restoring backup\u2026");
      try {
        const text = await file.text();
        let data = JSON.parse(text);
        let legacy = false;
        if (data && data.schema === "fistbump-backup-v2") {
          const pass = $("backup-pass") ? $("backup-pass").value : "";
          if (!pass) throw new Error("Enter the backup passphrase first.");
          const key = await backupKey(pass, fromB64(data.salt));
          const plain = await crypto.subtle.decrypt({name: "AES-GCM", iv: fromB64(data.iv)}, key, fromB64(data.data))
            .catch(() => { throw new Error("That is not a backup, or the passphrase is wrong."); });
          data = JSON.parse(new TextDecoder().decode(plain));
        } else if (data && data.schema === "fistbump-backup-v1") {
          legacy = true;
        }
        if (!data || data.schema !== "fistbump-backup-v1") {
          throw new Error("That file is not a valid Fistbump backup.");
        }
        const msg = legacy
          ? "Restore this older, unencrypted backup? It merges your resume and settings into what is saved now."
          : "Restore this backup? It merges your resume and settings into what is saved now.";
        if (!await window.UI.ask(msg, {confirm: "Restore", title: "Restore backup"})) {
          storageStatus("");
          return;
        }
        const fb = window.FistBumpAPI;
        if (data.master?.profile) {
          await fb.resume.importApply({
            draft: {
              profile: data.master.profile,
              experiences: data.master.experiences || [],
              education: data.master.education || [],
              skills: data.master.skills || data.master.profile.skills || [],
            },
            replace: false,
          });
        }
        if (data.settings && typeof data.settings === "object" && api?.settings?.put) {
          const safe = {};
          for (const k of ["connectors.custom_boards", "resume.section_order", "resume.custom_sections", "jobs.retention_days", "jobs.trash_days"]) {
            if (k in data.settings) safe[k] = data.settings[k];
          }
          if (Object.keys(safe).length) await fb.request(() => api.settings.put(safe));
        }
        if (Array.isArray(data.saved_searches) && api?.savedSearches?.create) {
          for (const ss of data.saved_searches) {
            if (ss.name && ss.query_json) {
              await fb.savedSearches.create({name: ss.name, query_json: ss.query_json, seen_keys: ss.seen_keys || []});
            }
          }
        }
        if (Array.isArray(data.search_profiles) && api?.searchProfiles?.create) {
          const profiles = await fb.request(() => api.searchProfiles.list());
          const names = new Set(profiles.map(profile => profile.name.toLowerCase()));
          for (const profile of data.search_profiles) {
            if (typeof profile.name !== "string" || typeof profile.query_json !== "string") continue;
            const name = profile.name.trim();
            if (names.has(name.toLowerCase())) continue;
            const query = JSON.parse(profile.query_json);
            await fb.request(() => api.searchProfiles.create({name, query}));
            names.add(name.toLowerCase());
          }
        }
        showWatchlist();
        showAliases();
        window.dispatchEvent(new CustomEvent("fistbump:storage-cleaned", {detail: {clearListing: false, invalidateMatches: true}}));
        storageStatus(legacy
          ? "Backup restored (resume profile, custom sections, watchlist, saved searches, and search profiles). This file was not sealed — an older, unencrypted format."
          : "Backup restored (resume profile, custom sections, watchlist, saved searches, and search profiles).");
      } catch (err) {
        storageStatus(err.message || "Could not restore backup.");
      }
    });

    // ---------- Weekly review ----------
    {
      const select = $("digest-week");
      const card = $("digest-card");
      const enabledBox = $("digest-enabled");
      const openHtml = $("digest-open-html");
      const downloadCsv = $("digest-download-csv");
      const digestStatus = text => setStatus("digest-status", text);
      const MEASURES = [["applied", "Applications sent"], ["responses", "Responses"], ["interviews", "Interviews"], ["offers", "Offers"],
        ["new_matches", "New matches"], ["tailored_resumes", "Tailored resumes"], ["follow_ups", "Follow-up drafts"]];
      const MOMENTUM = {
        quiet: "A quiet week. Rest is part of a search; nothing is owed.",
        fresh: "A first look. Future reviews will compare against this one.",
        up: "A busier week than usual. Nice rhythm.",
        steady: "About your usual pace.",
        lighter: "A lighter week than usual. That is fine; pace yourself.",
      };
      const language = () => window.I18n?.locale?.() || "en";
      let shown = null;
      let ready = false;

      const cell = (tag, text, cls) => {
        const node = document.createElement(tag);
        node.textContent = text;
        if (cls) node.className = cls;
        return node;
      };
      const signed = n => (n > 0 ? `+${n}` : String(n));

      const draw = digest => {
        shown = digest;
        openHtml.disabled = downloadCsv.disabled = !digest;
        if (!digest) { card.replaceChildren(); return; }
        const note = cell("p", MOMENTUM[digest.momentum] || MOMENTUM.steady, "digest-note");
        const table = document.createElement("table");
        table.className = "digest-table";
        const head = document.createElement("tr");
        head.append(cell("th", "Measure"), cell("th", "This week", "n"), cell("th", "Last week", "n"), cell("th", "4-week average", "n"), cell("th", "Change", "n"));
        const thead = document.createElement("thead");
        thead.append(head);
        const body = document.createElement("tbody");
        MEASURES.forEach(([key, label]) => {
          const row = document.createElement("tr");
          row.append(cell("td", label), cell("td", String(digest.current[key]), "n"), cell("td", String(digest.previous[key]), "n"),
            cell("td", String(digest.average_4_weeks[key]), "n"), cell("td", signed(digest.change[key]), "n"));
          body.append(row);
        });
        table.append(thead, body);
        const title = cell("p", `Week of ${digest.start} – ${digest.end}`, "digest-span");
        const parts = [title, note, table];
        if (digest.applied_to?.length) {
          const list = document.createElement("ul");
          list.className = "digest-list";
          for (const a of digest.applied_to) list.append(cell("li", `${a.company} — ${a.title}`));
          parts.push(cell("p", "Applied to this week", "digest-sub"), list);
        }
        if (!digest.closed) parts.push(cell("p", "This week is still going, so these numbers may grow.", "hint"));
        card.replaceChildren(...parts);
      };

      const load = async week => {
        try {
          const digest = await api.digest.get(week, {files: true, lang: language()});
          if (digest?.error) throw new Error(digest.error.message);
          draw(digest);
          digestStatus("");
        } catch (err) {
          draw(null);
          digestStatus(err.message || "Could not read this week.");
        }
      };

      const refresh = async (keep) => {
        if (!api?.digest?.list) return;
        const list = await api.digest.list();
        if (list?.error) { digestStatus(list.error.message); return; }
        ready = false;
        enabledBox.checked = Boolean(list.enabled);
        const seen = new Set();
        const options = [];
        const add = (id, span, label) => {
          if (!id || seen.has(id)) return;
          seen.add(id);
          const option = document.createElement("option");
          option.value = id;
          option.textContent = label ? `${id} · ${label}` : span ? `${id} · ${span}` : id;
          options.push(option);
        };
        add(list.current, "", "This week so far");
        add(list.last_closed, "", "Last week");
        for (const w of list.weeks || []) add(w.week, `${w.start} – ${w.end}`);
        select.replaceChildren(...options);
        select.value = keep && seen.has(keep) ? keep : list.last_closed;
        ready = true;
        await load(select.value);
        //The files are written in the language the app shows now.
        if (list.enabled) api.settings?.put?.({"digest.language": language()});
      };

      select.addEventListener("change", () => { if (ready) load(select.value); });
      enabledBox.addEventListener("change", async () => {
        const result = await api.settings.put({"digest.enabled": enabledBox.checked ? "on" : "off", "digest.language": language()});
        if (result?.error) { enabledBox.checked = !enabledBox.checked; digestStatus(result.error.message); return; }
        digestStatus(enabledBox.checked ? "Fistbump will write your review once each week." : "Weekly reviews are off. The ones already saved stay where they are.");
      });
      const notifyBox = $("pref-notify-digest");
      notifyBox.checked = Boolean(window.Prefs?.get("notifyWeeklyDigest"));
      notifyBox.addEventListener("change", () => window.Prefs?.set("notifyWeeklyDigest", notifyBox.checked));

      $("digest-save").addEventListener("click", async () => {
        const result = await api.digest.generate({week: select.value, lang: language()});
        if (result?.error) { digestStatus(result.error.message); return; }
        await refresh(select.value);
        digestStatus("Saved in the digests folder of your data folder.");
      });
      const download = (name, text, type) => {
        const url = URL.createObjectURL(new Blob([text], {type}));
        const a = document.createElement("a");
        a.href = url;
        a.download = name;
        a.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
      };
      openHtml.addEventListener("click", () => {
        if (!shown?.files) return;
        const url = URL.createObjectURL(new Blob([shown.files.html], {type: "text/html;charset=utf-8"}));
        //Some shells cannot open a page of their own; the file is then saved instead.
        if (!window.open(url, "_blank", "noopener")) download(`Fistbump-Weekly-Review-${shown.week}.html`, shown.files.html, "text/html;charset=utf-8");
        setTimeout(() => URL.revokeObjectURL(url), 60000);
      });
      downloadCsv.addEventListener("click", () => {
        if (shown?.files) download(`Fistbump-Weekly-Review-${shown.week}.csv`, shown.files.csv, "text/csv;charset=utf-8");
      });
      refresh().catch(err => digestStatus(err.message));
      //Shown again each time Settings opens, so the numbers are current.
      window.Settings.digestRefresh = () => refresh(select.value).catch(err => digestStatus(err.message));
    }

    // ---------- Full JSON export & import ----------
    $("full-export")?.addEventListener("click", async () => {
      storageStatus("Exporting everything…");
      try {
        const doc = await api.storage.exportFull();
        if (doc?.error) throw new Error(doc.error.message);
        const stamp = new Date().toISOString().slice(0, 10);
        const blob = new Blob([JSON.stringify(doc, null, 2)], {type: "application/json;charset=utf-8"});
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = `Fistbump-Export-${stamp}.json`;
        a.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
        const data = doc.data || {};
        const rows = Object.keys(data).reduce((sum, key) => sum + (Array.isArray(data[key]) ? data[key].length : 0), 0);
        storageStatus(`Exported ${rows} rows across ${Object.keys(data).length} sections.`);
      } catch (err) {
        storageStatus(err.message || "Could not export.");
      }
    });
    // the restore drill. The answer says pass or fail, then one line per table with its counts.
    const showDrill = res => {
      const box = $("drill-result");
      if (!box) return;
      box.replaceChildren();
      box.dataset.ok = String(Boolean(res.ok));
      const head = document.createElement("p");
      head.className = "drill-head";
      head.textContent = res.ok
        ? `Passed: ${res.rows_checked} rows restored into a scratch database and matched. Your data was not changed.`
        : "Failed: this backup would not restore cleanly. Your data was not changed.";
      box.append(head);
      if (!res.ok) {
        const reasons = document.createElement("ul");
        for (const reason of res.problems || []) {
          const li = document.createElement("li");
          li.textContent = reason;
          reasons.append(li);
        }
        box.append(reasons);
      }
      const tables = Object.entries(res.tables || {}).filter(([, t]) => t.expected || t.restored);
      if (tables.length) {
        const list = document.createElement("ul");
        list.className = "drill-tables";
        for (const [name, t] of tables) {
          const li = document.createElement("li");
          li.dataset.table = name;
          li.dataset.ok = String(Boolean(t.ok));
          li.textContent = `${name}: ${t.expected} in the file, ${t.restored} restored${t.ok ? "" : " (differs)"}`;
          list.append(li);
        }
        box.append(list);
      }
    };
    const runDrill = async body => {
      storageStatus("Testing the backup…");
      const res = await api.storage.backupDrill(body);
      if (res?.error) { storageStatus(res.error.message); return; }
      storageStatus(res.ok ? "Backup test passed." : "Backup test failed.");
      showDrill(res);
    };
    $("drill-live-btn")?.addEventListener("click", () => runDrill({}));
    $("drill-file-btn")?.addEventListener("click", () => $("drill-file")?.click());
    $("drill-file")?.addEventListener("change", async event => {
      const file = event.target.files?.[0];
      event.target.value = "";
      if (!file) return;
      // the text goes as it is: a file that is cut short is reported by the drill, with the reason
      try { await runDrill({document_text: await file.text()}); } catch (err) { storageStatus(err.message || "Could not test the backup."); }
    });

    $("full-import")?.addEventListener("click", () => $("full-import-file")?.click());
    $("full-import-file")?.addEventListener("change", async event => {
      const file = event.target.files?.[0];
      event.target.value = "";
      if (!file) return;
      storageStatus("Reading export…");
      try {
        const doc = JSON.parse(await file.text());
        if (!doc || doc.schema_version !== 1 || !doc.data) {
          throw new Error("That file is not a Fistbump full export (schema version 1).");
        }
        // Dry run first: counts, conflicts and invalid rows, nothing written.
        const preview = await api.storage.importFull({dry_run: true, schema_version: doc.schema_version, data: doc.data});
        if (preview?.error) throw new Error(preview.error.message);
        const invalid = Object.values(preview.tables || {}).reduce((sum, t) => sum + (t.invalid?.length || 0), 0);
        const summary = `${preview.importable} rows ready, ${preview.conflicts} already exist and will be skipped, ${invalid} invalid rows will be left out.`;
        const ok = await window.UI.ask(`Import this export?\n\n${summary}\n\nNothing changes unless you confirm.`, {confirm: "Import", title: "Import full export"});
        if (!ok) {
          storageStatus("Import cancelled.");
          return;
        }
        const result = await api.storage.importFull({dry_run: false, schema_version: doc.schema_version, data: doc.data});
        if (result?.error) throw new Error(result.error.message);
        storageStatus(`Imported ${result.imported} rows; ${result.skipped_conflicts} skipped as already present.`);
      } catch (err) {
        storageStatus(err.message || "Could not import.");
      }
    });

    // ---------- AI suggestions ----------

    const ai = window.FistBumpAPI.ai;
    const aiStatus = (text, isError = false) => {
      const line = $("ai-status");
      line.textContent = text;
      line.classList.toggle("error", isError);
    };
    const aiLocalText = s => {
      if (!s.local.available) return "The local model is not included in this build, so suggestions use your remote provider or built-in rules.";
      if (!s.local.installed) return "Not downloaded yet. Pick a model below and download it.";
      return s.local.running ? "Ready and running on this computer." : "Installed on this computer. It starts when you generate suggestions.";
    };
    // the three providers the remote client speaks natively. Each hint names the
    // address and model shape; a hosted address needs a key, a loopback one does not.
    const aiProviders = {
      openai: {
        hint: "Any OpenAI-compatible API — OpenAI itself, or Ollama or llama.cpp on this computer. An address on this computer needs no key.",
        keyPlaceholder: "Optional. Leave empty for Ollama or another provider on this computer",
      },
      anthropic: {
        hint: "Anthropic's Claude API. Address https://api.anthropic.com/v1, model like claude-sonnet-4-5. A key is required unless the address is this computer.",
        address: "https://api.anthropic.com/v1",
        keyPlaceholder: "Required unless the address is this computer",
      },
      gemini: {
        hint: "Google's Gemini API. Address https://generativelanguage.googleapis.com/v1beta, model like gemini-2.5-pro. A key is required unless the address is this computer.",
        address: "https://generativelanguage.googleapis.com/v1beta",
        keyPlaceholder: "Required unless the address is this computer",
      },
    };
    const applyProviderHint = provider => {
      $("ai-provider-hint").textContent = (aiProviders[provider] || aiProviders.openai).hint;
    };
    let aiHasKey = false;
    const showAi = async () => {
      if (!api?.ai) return;
      try {
        const s = await ai.status();
        $("ai-mode").value = s.mode;
        $("ai-local-status").textContent = aiLocalText(s);
        $("ai-test-local").disabled = !s.local.available;
        $("ai-base-url").value = s.remote.base_url || "";
        $("ai-model").value = s.remote.model || "";
        $("ai-key").value = "";
        aiHasKey = s.remote.has_key;
        const provider = s.remote.provider || "openai";
        $("ai-provider").value = provider;
        $("ai-key").placeholder = aiHasKey ? "A key is saved. Type to replace it." : aiProviders[provider].keyPlaceholder;
        applyProviderHint(provider);
        $("ai-test-remote").disabled = !s.remote.configured;
        //"Remote provider only" cannot run until there is a provider to run on
        const remoteOnly = $("ai-mode").querySelector('option[value="remote"]');
        remoteOnly.disabled = !s.remote.configured && s.mode !== "remote";
        remoteOnly.title = remoteOnly.disabled ? "Add a remote provider first" : "";
        $("ai-clear-remote").disabled = !s.remote.configured;
        window.dispatchEvent(new CustomEvent("fistbump:ai", {detail: s}));
      } catch (error) {
        aiStatus(error.message, true);
      }
    };
    $("ai-mode").addEventListener("change", async () => {
      try {
        await ai.setMode($("ai-mode").value);
        aiStatus("Saved.");
        showAi();
      } catch (error) {
        aiStatus(error.message, true);
        showAi();
      }
    });
    // Switching provider only changes the hint and an empty address; a typed address is kept.
    $("ai-provider").addEventListener("change", () => {
      const provider = $("ai-provider").value;
      applyProviderHint(provider);
      const info = aiProviders[provider];
      if (info && info.address && !$("ai-base-url").value.trim()) {
        $("ai-base-url").value = info.address;
      }
      $("ai-key").placeholder = aiHasKey ? "A key is saved. Type to replace it." : info.keyPlaceholder;
    });
    $("ai-save-remote").addEventListener("click", async () => {
      try {
        const result = await ai.setRemote({base_url: $("ai-base-url").value, model: $("ai-model").value, api_key: $("ai-key").value, provider: $("ai-provider").value});
        aiStatus($("ai-key").value && !result.key_remembered
          ? "Saved for this session. This computer cannot store the key securely, so enter it again after restarting."
          : "Remote provider saved. Suggestions will use it when the mode allows.");
        showAi();
      } catch (error) {
        aiStatus(error.message, true);
      }
    });
    //While a test runs, its button says so and counts the seconds, so a slow model never looks like a frozen app.
    const runTest = async engine => {
      const button = $(engine === "local" ? "ai-test-local" : "ai-test-remote");
      const label = button.textContent;
      const busy = sec => {
        button.textContent = sec ? `Testing\u2026 ${sec} s` : "Testing\u2026";
        button.setAttribute("aria-busy", "true");
        button.disabled = true;
        button.classList.add("testing");
      };
      busy(0);
      const started = Date.now();
      aiStatus(`Testing ${engine} engine… 0 s`);
      const timer = setInterval(() => {
        const sec = Math.round((Date.now() - started) / 1000);
        busy(sec);
        aiStatus(sec >= 15
          ? `Testing ${engine} engine… ${sec} s (taking longer than usual. The model may still be loading)`
          : `Testing ${engine} engine… ${sec} s`);
      }, 1000);
      let timeoutId = null;
      try {
        const r = await Promise.race([
          ai.test(engine),
          new Promise((_, reject) => {
            timeoutId = setTimeout(() => reject(new Error(`The ${engine} engine stalled after 45 s without responding.`)), 45000);
          }),
        ]);
        const sec = r.latency_ms ? (r.latency_ms / 1000).toFixed(1) : ((Date.now() - started) / 1000).toFixed(1);
        aiStatus(r.ok ? `The ${engine} engine answered in ${sec} s.` : `The ${engine} engine did not answer (${sec} s): ${r.problem}`, !r.ok);
      } catch (error) {
        aiStatus(error.message, true);
      } finally {
        clearInterval(timer);
        clearTimeout(timeoutId);
        button.textContent = label;
        button.removeAttribute("aria-busy");
        button.classList.remove("testing");
        showAi(); //puts back whether the button can be used (an engine that is not set up stays disabled)
      }
    };
    $("ai-test-local").addEventListener("click", () => runTest("local"));
    $("ai-test-remote").addEventListener("click", () => runTest("remote"));
    confirmFirst($("ai-clear-remote"), "Remove provider?", async () => {
      try {
        await ai.clearRemote();
        aiStatus("Remote provider and its saved key removed.");
      } catch (error) {
        aiStatus(error.message, true);
      }
      showAi();
    });

    // ---------- Local models ----------

    const models = window.FistBumpAPI.models;
    const modelList = $("model-list");
    let downloadTimer = null;
    let currentDownload = null; // {modelId, downloadId, percent}

    //The catalog says what a model needs, so the choice is made before the download starts.
    const modelRow = model => {
      const row = document.createElement("div");
      row.className = "model-row";

      const info = document.createElement("div");
      info.className = "model-info";
      const name = document.createElement("div");
      name.className = "model-name";
      name.textContent = model.name;
      const meta = document.createElement("p");
      meta.className = "model-meta";
      //the parts are joined with a middle dot, which is how the language files split a line
      meta.textContent = [
        `${(model.size_bytes / 1e9).toFixed(1)} GB`,
        `Memory needed: ${model.min_ram_gb} GB`,
        model.license,
        model.fits_this_machine ? "" : "More memory than this computer has",
      ].filter(Boolean).join(" \u00b7 ");
      const state = document.createElement("p");
      state.className = "model-state";
      if (model.role === "embedding") {
        //Embedding models produce vectors for semantic search; they never write text.
        if (model.downloading) state.textContent = `Downloading… ${currentDownload?.modelId === model.id ? currentDownload.percent : 0}%`;
        else if (model.selected) state.textContent = "Downloaded. In use for semantic search.";
        else if (model.installed) state.textContent = "Downloaded. Semantic search uses another model — choose this one to switch.";
        else state.textContent = "Not downloaded yet. Used for semantic search.";
      }
      else if (model.selected) state.textContent = "This is the model in use.";
      else if (model.downloading) state.textContent = `Downloading… ${currentDownload?.modelId === model.id ? currentDownload.percent : 0}%`;
      else if (model.installed) state.textContent = "Downloaded on this computer.";
      else state.textContent = "Not downloaded yet.";
      info.append(name, meta, state);
      //The model that suits this computer's memory, with the reason. It informs; it never replaces a choice.
      if (model.recommended) {
        const badge = document.createElement("span");
        badge.className = "model-badge";
        badge.textContent = "Recommended for this computer";
        name.append(" ", badge);
        const why = document.createElement("p");
        why.className = "model-reason";
        //one sentence per element, so each is translated whole
        why.append(Object.assign(document.createElement("span"), {textContent: model.reason || ""}));
        if (model.reason_note) why.append(" ", Object.assign(document.createElement("span"), {textContent: model.reason_note}));
        info.append(why);
      }

      const actions = document.createElement("div");
      actions.className = "setting-actions";
      const add = (text, className, run) => {
        const button = document.createElement("button");
        button.type = "button";
        button.textContent = text;
        if (className) button.className = className;
        button.addEventListener("click", run);
        actions.append(button);
        return button;
      };

      if (!model.installed && !model.downloading) add("Download", "primary", () => startDownload(model));
      if (model.downloading) add("Cancel", "", () => cancelDownload());
      if (model.installed) {
        if (!model.selected) {
          if (model.role === "embedding") add("Use this model", "", () => useEmbedModel(model));
          else add("Use this model", "", () => useModel(model));
        }
        const remove = add("Delete", "", () => {});
        confirmFirst(remove, "Delete?", async () => {
          try {
            await models.delete(model.id);
            aiStatus("Model deleted from this computer.");
          } catch (error) {
            aiStatus(error.message, true);
          }
          await showModels();
          showAi();
        });
      }
      row.append(info, actions);

      //The bar of a download in flight, filled in as the bytes arrive.
      if (model.downloading && currentDownload?.modelId === model.id) {
        const bar = document.createElement("progress");
        bar.className = "model-progress";
        bar.max = 100;
        bar.value = currentDownload.percent;
        row.append(bar);
      }
      return row;
    };

    let autoPicked = false;
    const showModels = async () => {
      if (!models || !modelList) return;
      let list = [];
      try {
        list = await models.list();
      } catch (error) {
        aiStatus(error.message, true);
        return;
      }
      modelList.replaceChildren(...list.map(modelRow));
      renderModelRouting(list);
      renderDemoBackup();
      applySemanticAvailability(list);
      //Nothing chosen yet and the recommended model is already on this computer: use it, so local writing works at once.
      const writing = list.filter(m => m.role !== "embedding");
      const pick = writing.find(m => m.recommended && m.installed);
      if (pick && !writing.some(m => m.selected) && !autoPicked) {
        autoPicked = true;
        useModel(pick);
      }
    };

    // Items 125 and 128: demo data and backup-folder sync.
    const renderDemoBackup = () => {
      let host = document.getElementById("demo-backup");
      if (!host) {
        host = document.createElement("div");
        host.id = "demo-backup";
        modelList.after(host);
      }
      const status = document.createElement("span");
      status.setAttribute("role", "status");
      const folder = document.createElement("input");
      folder.type = "text";
      folder.setAttribute("aria-label", "Backup folder");
      folder.placeholder = "/Users/you/Backups";
      const mkBtn = (text, fn) => {
        const b = document.createElement("button");
        b.type = "button"; b.textContent = text;
        b.addEventListener("click", async () => {
          try { const r = await fn(); status.textContent = r?.file ? `Backed up to ${r.file}` : "Done."; }
          catch (error) { status.textContent = error.message; }
        });
        return b;
      };
      host.replaceChildren(
        Object.assign(document.createElement("h3"), {textContent: "Demo data and backup"}),
        status,
        mkBtn("Seed demo data", () => window.FistBumpAPI.demo.seed()),
        mkBtn("Clear demo data", () => window.FistBumpAPI.demo.clear()),
        folder,
        mkBtn("Sync backup to folder", () => window.FistBumpAPI.backup.sync({folder: folder.value})));
    };

    // per-task model routing. Empty falls back to the model in use.
    const renderModelRouting = async list => {
      let host = document.getElementById("model-routing");
      if (!host) {
        host = document.createElement("div");
        host.id = "model-routing";
        modelList.after(host);
      }
      const writing = list.filter(m => m.role !== "embedding");
      let routing = {};
      try { routing = await window.FistBumpAPI.modelRouting.get(); } catch {}
      const rows = [["triage", "Question suggestions"], ["tailor", "Tailoring"], ["draft", "Drafts"]].map(([task, label]) => {
        const sel = document.createElement("select");
        sel.setAttribute("aria-label", `${label} model`);
        const baseOpt = document.createElement("option");
        baseOpt.value = "";
        baseOpt.textContent = "Use the model in use";
        sel.append(baseOpt);
        for (const m of writing) {
          const opt = document.createElement("option");
          opt.value = m.id;
          opt.textContent = m.name;
          if (routing[task] === m.id) opt.selected = true;
          sel.append(opt);
        }
        sel.addEventListener("change", async () => {
          try { await api.settings.put({[`ai.model.${task}`]: sel.value}); aiStatus(`${label} now uses ${sel.value ? sel.selectedOptions[0].text : "the model in use"}.`); }
          catch (error) { aiStatus(error.message, true); }
        });
        const lbl = document.createElement("label"); lbl.textContent = label + " "; lbl.append(sel); return lbl;
      });
      host.replaceChildren(Object.assign(document.createElement("h3"), {textContent: "Model routing by task"}), ...rows);
    };

    //The download runs in the backend, so the page only asks how far it has come.
    const startDownload = async model => {
      try {
        const result = await models.download(model.id);
        currentDownload = {modelId: model.id, name: model.name, downloadId: result.download_id, percent: 0};
        aiStatus(`Downloading ${model.name}. It stays on this computer.`);
        pollDownload();
      } catch (error) {
        aiStatus(error.message, true);
      }
    };

    const pollDownload = async () => {
      if (!currentDownload) return;
      try {
        const status = await models.downloadStatus(currentDownload.downloadId);
        const total = status.total || 0;
        currentDownload.percent = total ? Math.min(100, Math.round((status.bytes || 0) / total * 100)) : 0;
        if (status.state === "running" || status.state === "verifying") {
          await showModels();
          downloadTimer = setTimeout(pollDownload, 1000);
          return;
        }
        clearTimeout(downloadTimer);
        downloadTimer = null;
        const finished = currentDownload;
        currentDownload = null;
        if (status.state === "done") {
          aiStatus("Model downloaded. It is ready to use.");
          // one notification per download, deduped by its id.
          window.Desktop?.notifyOnce?.("notifyDownloadFinished", "Model downloaded",
            `${finished?.name || "The model"} is ready to use.`,
            finished?.downloadId ? `download:${finished.downloadId}` : null, "model-download");
        } else if (status.state === "failed") aiStatus(status.error || "The download failed.", true);
        else aiStatus("Download cancelled.");
        await showModels();
        showAi();
      } catch (error) {
        clearTimeout(downloadTimer);
        downloadTimer = null;
        currentDownload = null;
        aiStatus(error.message, true);
        await showModels();
      }
    };

    const cancelDownload = async () => {
      if (!currentDownload) return;
      try {
        await models.cancelDownload(currentDownload.downloadId);
        aiStatus("Download cancelled. The part already downloaded is kept, so the next one continues from there.");
      } catch (error) {
        aiStatus(error.message, true);
      }
    };

    //The model in use is a setting, so it is saved the same way as the other ones.
    const useModel = async model => {
      try {
        const result = await api.settings.put({"ai.selected_model": model.id});
        if (result?.error) throw new Error(result.error.message);
        aiStatus(`${model.name} is the model in use now.`);
      } catch (error) {
        aiStatus(error.message, true);
      }
      await showModels();
      showAi();
    };

    //The embedding model in use is a setting too; semantic search reads it on every request,
    //so switching takes effect without a restart.
    const useEmbedModel = async model => {
      try {
        const result = await api.settings.put({"search.embedding_model": model.id});
        if (result?.error) throw new Error(result.error.message);
        aiStatus(`${model.name} is now used for semantic search.`);
      } catch (error) {
        aiStatus(error.message, true);
      }
      await showModels();
    };

    // ---------- Updates ----------

    let releaseUrl = "";
    let downloading = false;
    const megabytes = bytes => `${(bytes / 1048576).toFixed(bytes < 10485760 ? 1 : 0)} MB`;

    //one place decides which update buttons show: Download (a download is possible), Cancel (one is running),
    //Install (it is saved), or just the release page when no installer is published for this computer
    const updateButtons = ({available, downloadable, saved}) => {
      $("update-dot").hidden = !available;
      $("open-release").hidden = !available;
      $("download-update").hidden = !(available && downloadable && !downloading && !saved);
      $("cancel-update").hidden = !downloading;
      $("install-update").hidden = !saved;
    };

    const showUpdate = result => {
      downloading = false;
      const available = result.status === "available";
      releaseUrl = available ? result.url : "";
      $("update-status").textContent = available && result.downloadable && result.size
        ? `${result.message} The installer is ${megabytes(result.size)}.`
        : result.message || "";
      updateButtons({available, downloadable: available && result.downloadable});
    };

    //the status line in Settings, and the popup that started the update when there is one
    let mirror = null; //{text, bar, close}
    const setUpdateStatus = (text, fraction) => {
      $("update-status").textContent = text;
      if (!mirror) return;
      mirror.text.textContent = text;
      if (fraction === undefined) return;
      if (fraction === null) mirror.bar.removeAttribute("value");
      else mirror.bar.value = fraction;
    };

    window.api?.app?.onUpdateProgress?.((received, total) => {
      if (!downloading) return;
      setUpdateStatus(total
        ? `Downloading the update... ${Math.floor(received * 100 / total)}% (${megabytes(received)} of ${megabytes(total)})`
        : `Downloading the update... ${megabytes(received)}`, total ? received / total : null);
    });

    //Update and restart: download the installer, then install it over this app and start the new version.
    //Fistbump quits as the install begins. When it cannot install itself (say it runs from the disk image),
    //the status says why and Open installer opens the download instead.
    const downloadUpdate = async () => {
      downloading = true;
      updateButtons({available: true, downloadable: true});
      setUpdateStatus("Downloading the update...");
      const result = await api.app.downloadUpdate();
      downloading = false;
      if (result?.error) {
        setUpdateStatus(result.error.code === "canceled" ? "The download was canceled." : result.error.message);
        updateButtons({available: true, downloadable: true});
        return;
      }
      setUpdateStatus("Installing the update. Fistbump will close and open again in a moment.");
      updateButtons({available: true, downloadable: true, saved: true});
      $("install-update").hidden = true;
      const installed = await api.app.installUpdate();
      if (installed?.error) {
        setUpdateStatus(`${installed.error.message} The installer, ${result.name}, is in your Downloads folder.`);
        $("install-update").hidden = false;
      }
    };

    const checkForUpdates = async () => {
      if (downloading) return; //a check would forget the installer being downloaded
      if (!api?.app?.checkForUpdates) {
        showUpdate({message: "Updates can be checked in the app."});
        return;
      }
      $("check-updates").disabled = true;
      $("update-status").textContent = "Checking for updates...";
      try {
        const result = await api.app.checkForUpdates();
        showUpdate(result?.error ? {message: result.error.message} : result);
        return result;
      } finally {
        $("check-updates").disabled = false;
      }
    };

    //When Fistbump opens it looks for a new version and, if there is one the user has not skipped, says so in
    //a dialog: Update and restart, or Not now. "Don't remind me about this version" skips that version only;
    //a later one is announced again. The Settings switch turns the whole thing off.
    const notifyOnLaunch = async () => {
      const result = await checkForUpdates();
      if (result?.status !== "available" || !result.latest || result.latest === window.Prefs.get("skippedUpdate")) return;
      const {make} = window.UI;
      const skip = make("input", {type: "checkbox", id: "skip-update"});
      const dialog = make("dialog", {class: "ask update-notice", "aria-label": "Update available"});
      const close = () => {
        if (skip.checked) window.Prefs.set("skippedUpdate", result.latest);
        dialog.close();
        dialog.remove();
      };
      const later = make("button", {type: "button", text: "Not now", onclick: close});
      const update = make("button", {type: "button", class: "primary", text: result.downloadable ? "Update and restart" : "See what's new", onclick: async () => {
        if (!result.downloadable) { close(); api.app.openReleases(result.url); return; }
        //the popup turns into the progress view, so the user sees the download where they clicked
        const text = make("p", {role: "status"});
        const bar = make("progress", {max: "1", "aria-label": "Update download"});
        const cancel = make("button", {type: "button", text: "Cancel", onclick: () => api?.app?.cancelUpdate?.()});
        const done = make("button", {type: "button", text: "Close", hidden: true, onclick: () => { mirror = null; dialog.close(); dialog.remove(); }});
        dialog.replaceChildren(make("h2", {text: `Updating to Fistbump ${result.latest}`}), text, bar, make("div", {class: "ask-actions"}, cancel, done));
        dialog.addEventListener("cancel", event => event.preventDefault());
        mirror = {text, bar};
        await downloadUpdate();
        //reaching here means it was canceled or failed (a successful install quits the app)
        cancel.hidden = true;
        done.hidden = false;
        done.focus();
      }});
      dialog.append(
        window.UI.pico("06-open-link.png", "pico update-pico"),
        make("h2", {text: `Fistbump ${result.latest} is available`}),
        make("p", {text: result.downloadable
          ? `You have ${result.current}. Fistbump can download the new version, install it and open again.`
          : `You have ${result.current}. No installer is published for this computer, so the release page has it.`}),
        make("label", {class: "update-skip"}, skip, " Don't remind me about this version"),
        make("div", {class: "ask-actions"}, later, update));
      window.UI.wireDialogClose(dialog, close);
      dialog.addEventListener("cancel", event => { event.preventDefault(); close(); });
      document.body.append(dialog);
      dialog.showModal();
      update.focus();
    };
    $("check-updates").addEventListener("click", checkForUpdates);
    $("open-release").addEventListener("click", () => api?.app?.openReleases?.(releaseUrl));
    $("download-update").addEventListener("click", downloadUpdate);
    $("cancel-update").addEventListener("click", () => api?.app?.cancelUpdate?.());
    $("install-update").addEventListener("click", async () => {
      const result = await api.app.openUpdate();
      if (result?.error) $("update-status").textContent = result.error.message;
    });

    // ---------- About ----------

    const showAbout = async () => {
      const info = await api?.app?.info?.();
      if (!info || info.error) return;
      $("app-version").textContent = info.version;
      const platform = {darwin: "macOS", win32: "Windows", linux: "Linux"}[info.platform] || info.platform;
      $("about-details").textContent = `Version ${info.version} for ${platform} (${info.arch}). Tauri ${info.tauri}.`;
    };

    //Shown every time the view opens, so sizes and counts are current.
    window.Settings.refresh = () => {
      refreshAgents();
      showWatchlist();
      showAliases();
      showSources();
      showHistory();
      showStorage();
      showIntegrity();
      showOutbound();
      showAi();
      showModels();
      window.Settings.digestRefresh?.();
    };

    //The backend came back after a crash. It has a new port and token, so the page asks it again.
    window.api?.onBackendRestarted?.(() => window.Settings.refresh());

    showAbout();
    window.Settings.promptUpdate = notifyOnLaunch; //for tests and the menu: the same prompt as at launch
    if (window.Prefs.get("notifyUpdates")) setTimeout(notifyOnLaunch, 2500); //after the first view has settled
  },
  refresh() {},
};

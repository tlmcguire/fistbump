// The Automations page (item 40): one control room for everything that runs
// without the user — scheduled searches, auto-save rules, the auto-tailor
// queue, and notifications. The page hosts what already exists (the schedule
// API, notification prefs) and duplicates none of its logic; the rules and
// queue sections are placeholders until items 17 and 16 land, then their
// sections drop in here. Push updates ride the event bus (item 14) when it is
// present; without it the page still refreshes on mount and on user action.
window.Automations = (() => {
  const api = () => window.FistBumpAPI;
  const FREQUENCIES = [[0, "Off"], [6, "Every 6 hours"], [12, "Every 12 hours"], [24, "Daily"], [168, "Weekly"]];
  const FREQUENCY_LABEL = Object.fromEntries(FREQUENCIES);

  // A short summary of what a saved search searches for, from its stored query.
  const querySummary = queryJson => {
    try {
      const query = JSON.parse(queryJson || "{}");
      const parts = [];
      if (Array.isArray(query.keywords) && query.keywords.length) parts.push(query.keywords.join(", "));
      const source = query["search-source"] || query.source;
      if (source) parts.push(String(source));
      if (query.location) parts.push(String(query.location));
      return parts.join(" · ");
    } catch {
      return "";
    }
  };

  const when = value => {
    if (!value) return "";
    try {
      return new Date(value).toLocaleString(window.I18n?.locale?.() || undefined, {dateStyle: "medium", timeStyle: "short"});
    } catch {
      return "";
    }
  };

  function mount(container) {
    const {el, fill} = window.DomHelpers;
    container.classList.add("v3");
    let loadSeq = 0;

    // ---------- scheduled searches ----------
    const scheduleRows = el("div", {class: "auto-schedule-rows", id: "automations-schedules"});
    const scheduleNote = el("p", {class: "ink-2", role: "status", hidden: true});
    const pauseBox = el("input", {type: "checkbox", id: "automations-pause-all"});
    const launchBox = el("input", {type: "checkbox", id: "automations-run-on-launch"});
    let paused = false;

    const setSetting = async (key, value) => {
      try {
        await api().request(() => window.api.settings.put({[key]: value}));
      } catch (error) {
        scheduleNote.hidden = false;
        scheduleNote.textContent = error.message;
      }
      await loadSettings();
      load();
    };

    pauseBox.addEventListener("change", () => {
      setSetting("search.schedules_paused", pauseBox.checked ? "on" : "off");
    });
    launchBox.addEventListener("change", () => {
      setSetting("automation.run_on_launch", launchBox.checked ? "on" : "off");
    });

    const runRow = async (entry, button, status) => {
      button.disabled = true;
      status.textContent = "Check requested.";
      try {
        await api().request(() => window.api.savedSearches.runSchedule(entry.id));
      } catch (error) {
        status.textContent = error.message;
        button.disabled = false;
        return;
      }
      // The bus delivers the finished run as an event; poll only where it is absent.
      if (!window.api?.eventsBus?.available) setTimeout(load, 1500);
    };

    const row = (entry, schedule) => {
      const scheduled = Boolean(schedule && schedule.interval_hours);
      const status = el("p", {class: "ink-2", role: "status"});
      const summary = scheduled && window.SearchChecks
        ? window.SearchChecks.summary(schedule)
        : "Not scheduled. Choose a frequency to check it automatically.";
      const next = scheduled && !schedule?.paused && schedule.next_run_at ? `Next check ${when(schedule.next_run_at)}` : "";
      status.textContent = [summary, scheduled && schedule.last_run_at ? `Last check ${when(schedule.last_run_at)}` : "", next]
        .filter(Boolean).join(" · ");
      const frequency = el("select", {"aria-label": `Search frequency for ${entry.name}`},
        FREQUENCIES.map(([value, text]) => el("option", {value, text})));
      frequency.value = String(schedule?.interval_hours || 0);
      frequency.addEventListener("change", async () => {
        frequency.disabled = true;
        try {
          await api().request(() => window.api.savedSearches.setSchedule(entry.id, Number(frequency.value)));
        } catch (error) {
          status.textContent = error.message;
        }
        frequency.disabled = false;
        load();
      });
      const runNow = el("button", {type: "button", id: `automations-run-${entry.id}`,
        disabled: !scheduled || paused || Boolean(schedule?.running_at)}, "Run now");
      runNow.addEventListener("click", () => runRow(entry, runNow, status));
      return el("div", {class: "search-check-row auto-schedule-row"},
        el("div", {},
          el("strong", {text: entry.name}),
          el("p", {class: "ink-2", text: querySummary(entry.query_json)}),
          status),
        el("div", {class: "auto-schedule-controls"}, frequency, runNow));
    };

    // ---------- notifications ----------
    const dueBox = el("input", {type: "checkbox", id: "automations-notify-due"});
    dueBox.checked = Boolean(window.Prefs?.get("notifyDue"));
    dueBox.addEventListener("change", () => window.Prefs?.set("notifyDue", dueBox.checked));
    const newMatchBox = el("input", {type: "checkbox", id: "automations-notify-new-matches"});
    newMatchBox.checked = Boolean(window.Prefs?.get("notifyNewMatches"));
    newMatchBox.addEventListener("change", () => window.Prefs?.set("notifyNewMatches", newMatchBox.checked));
    const downloadBox = el("input", {type: "checkbox", id: "automations-notify-download"});
    downloadBox.checked = Boolean(window.Prefs?.get("notifyDownloadFinished"));
    downloadBox.addEventListener("change", () => window.Prefs?.set("notifyDownloadFinished", downloadBox.checked));
    const notifications = el("section", {class: "paper auto-section", "aria-labelledby": "automations-notify-h", id: "automations-notifications"},
      el("h2", {id: "automations-notify-h", text: "Notifications"}),
      el("label", {class: "auto-toggle"}, dueBox,
        el("span", {text: "Follow-ups due and interviews coming up"})),
      el("label", {class: "auto-toggle"}, newMatchBox,
        el("span", {text: "New roles found by scheduled searches"})),
      el("label", {class: "auto-toggle"}, downloadBox,
        el("span", {text: "Model downloads finishing"})),
      el("p", {class: "ink-2", text: "Each kind is off until you turn it on. Nothing leaves this computer."}));

    // ---------- placeholders until items 17 and 16 land ----------
    const rules = el("section", {class: "paper auto-section auto-placeholder", "aria-labelledby": "automations-rules-h", id: "automations-rules"},
      el("h2", {id: "automations-rules-h", text: "Auto-save rules"}),
      el("p", {text: "Rules turn recurring searches into silent intake: anything matching a saved search with fit at or above your threshold saves itself, badged for review."}),
      el("p", {class: "ink-2", text: "This section fills in when auto-save rules ship (Wave 2, item 17)."}));
    const tailor = el("section", {class: "paper auto-section auto-placeholder", "aria-labelledby": "automations-tailor-h", id: "automations-tailor"},
      el("h2", {id: "automations-tailor-h", text: "Auto-tailor queue"}),
      el("p", {text: "The queue pre-runs tailoring for new high-fit jobs in bulk, so drafts are waiting when you are. Every suggestion still needs your decision."}),
      el("p", {class: "ink-2", text: "This section fills in when the auto-tailor queue ships (Wave 2, item 16)."}));

    const schedulesSection = el("section", {class: "paper auto-section", "aria-labelledby": "automations-schedules-h", id: "automations-section-schedules"},
      el("h2", {id: "automations-schedules-h", text: "Scheduled searches"}),
      el("p", {class: "ink-2", text: "Checks run while Fistbump is open, and in the tray when it is kept running. Each pinned search can be scheduled here or from Find."}),
      el("div", {class: "auto-toggle-row"},
        el("label", {class: "auto-toggle"}, pauseBox, el("span", {text: "Pause all scheduled checks"})),
        el("label", {class: "auto-toggle"}, launchBox, el("span", {text: "Run due searches when Fistbump starts"}))),
      scheduleNote, scheduleRows);

    fill(container,
      el("header", {class: "auto-header"},
        el("h1", {id: "automations-heading", text: "Automations"}),
        el("p", {class: "ink-2", text: "Everything here runs on its own. Fistbump tells you when something needs attention; you decide what happens next."})),
      schedulesSection, rules, tailor, notifications);

    const loadSettings = async () => {
      try {
        const settings = await api().request(() => window.api.settings.get());
        paused = settings["search.schedules_paused"] === "on";
        pauseBox.checked = paused;
        launchBox.checked = settings["automation.run_on_launch"] === "on";
      } catch {
        // The toggles stay where they were; the rows still render.
      }
    };

    async function load() {
      const current = ++loadSeq;
      const searches = window.api?.savedSearches;
      if (!searches?.list) return;
      let entries = [];
      let schedules = [];
      try {
        [entries, schedules] = await Promise.all([
          api().request(() => searches.list()),
          searches.schedules ? api().request(() => searches.schedules()) : Promise.resolve([]),
        ]);
      } catch (error) {
        if (current !== loadSeq) return;
        scheduleNote.hidden = false;
        scheduleNote.textContent = error.message;
        return;
      }
      if (current !== loadSeq) return;
      scheduleNote.hidden = true;
      const byId = new Map(schedules.map(schedule => [schedule.search_id, schedule]));
      const rows = entries.map(entry => row(entry, byId.get(entry.id)));
      if (!rows.length) {
        fill(scheduleRows, el("p", {class: "ink-2", text: "No saved searches yet. Pin a search from Find and schedule it here to keep it warm."}));
        return;
      }
      fill(scheduleRows, rows);
    }

    // Push updates (item 14): a finished run or a resync refreshes the rows as
    // they happen. Without the bus the page refreshes on mount and on action.
    window.addEventListener("fistbump:events", event => {
      const name = event.detail?.name;
      if ((name === "saved-search-run" || name === "state") && !container.hidden) load();
    });

    loadSettings();
    load();
    return load;
  }

  return {mount, go: () => window.App.go("automations")};
})();
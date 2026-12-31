// The Automations page (item 40): one control room for everything that runs
// without the user — scheduled searches, auto-save rules, the auto-tailor
// queue, and notifications. The page hosts what already exists (the schedule
// API, the auto-save rules of item 17, the auto-tailor queue of item 16 and the
// notification prefs) and duplicates none of their logic. Push updates ride the
// event bus (item 14) when it is present; without it the page still refreshes on
// mount and on user action.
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

  // The auto-save rule a saved search carries (item 17), with safe defaults.
  const ruleOf = entry => {
    try {
      const rule = JSON.parse(entry?.rules_json || "{}");
      return {
        autoSave: Boolean(rule.auto_save),
        minFit: Number.isFinite(Number(rule.min_fit)) ? Number(rule.min_fit) : 0,
        maxMissing: Number.isFinite(Number(rule.max_missing)) ? Number(rule.max_missing) : 0,
      };
    } catch {
      return {autoSave: false, minFit: 0, maxMissing: 0};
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
    //Vacation: while paused, an optional day the checks start again, and what was missed once they do.
    const localDay = offset => { const d = new Date(Date.now() + offset * 864e5); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`; };
    const awayDate = el("input", {type: "date", id: "automations-resume-on", "aria-label": "Resume checks on", min: localDay(1)});
    const awayRow = el("div", {class: "auto-away", hidden: true},
      el("label", {class: "auto-toggle"}, el("span", {text: "Resume on"}), awayDate),
      el("span", {class: "ink-2", text: "Leave empty to stay paused until you turn checks back on."}));
    const awaySummary = el("div", {class: "auto-away-summary", role: "status", hidden: true});
    awayDate.addEventListener("change", () => setSetting("search.schedules_resume_on", awayDate.value));
    const drawAway = raw => {
      let sum = null;
      try { sum = raw ? JSON.parse(raw) : null; } catch {}
      awaySummary.hidden = !sum?.missed?.length;
      if (awaySummary.hidden) return;
      awaySummary.replaceChildren(
        el("strong", {text: "While you were away"}),
        el("p", {text: `${sum.total_runs} ${sum.total_runs === 1 ? "check" : "checks"} would have run. They start again now.`}),
        el("ul", {}, sum.missed.map(m => el("li", {text: `${m.name}: ${m.runs} ${m.runs === 1 ? "check" : "checks"}, first due ${new Date(m.due_since).toLocaleDateString(undefined, {dateStyle: "medium"})}`}))),
        el("button", {type: "button", class: "quiet", text: "Dismiss", onclick: () => setSetting("search.schedules_away_summary", "")}));
    };

    const setSetting = async (key, value, note = scheduleNote) => {
      try {
        await api().request(() => window.api.settings.put({[key]: value}));
      } catch (error) {
        note.hidden = false;
        note.textContent = error.message;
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

    // ---------- run history (item 26) ----------
    //The runs table already stores every scheduled check; this strip reads it.
    //Rows rebuild on each load, so each strip's body registers here and is
    //filled asynchronously after the rows land.
    const historyBodies = new Map();
    const historyStrip = entry => {
      const body = el("div", {id: `automations-history-body-${entry.id}`, class: "auto-history-body"});
      historyBodies.set(entry.id, body);
      return el("details", {class: "auto-rule", id: `automations-history-${entry.id}`},
        el("summary", {text: "Run history"}), body);
    };
    const runTitle = run => run.error ? `Failed · ${when(run.finished_at)}`
      : run.partial ? `Partial · ${when(run.finished_at)}` : `Complete · ${when(run.finished_at)}`;
    //A failed run names its error inline — rate-limit history is useful context,
    //not noise to hide.
    const runCounts = run => {
      const parts = [];
      if (run.new_count) parts.push(`${run.new_count} new`);
      if (run.changed_count) parts.push(`${run.changed_count} updated`);
      if (run.saved_count) parts.push(`${run.saved_count} saved automatically`);
      if (run.shortlisted_count) parts.push(`${run.shortlisted_count} shortlisted`);
      if (run.error) parts.push(run.error);
      return parts.join(" · ") || "No changes recorded";
    };
    const fillHistory = async (entries, current) => {
      for (const entry of entries) {
        const body = historyBodies.get(entry.id);
        if (!body) continue;
        let runs = [];
        try {
          runs = await api().request(() => window.api.savedSearches.history(entry.id));
        } catch {
          runs = [];
        }
        if (current !== loadSeq) return;
        fill(body, runs.length ? el("ul", {class: "approval-rows", "aria-label": `Run history for ${entry.name}`},
          runs.map(run => el("li", {class: "search-check-row"},
            el("div", {}, el("strong", {text: runTitle(run)}), el("p", {class: "ink-2", text: runCounts(run)})))))
          : el("p", {class: "ink-2", text: "No runs yet. Schedule this search to build a history."}));
      }
    };

    const row = (entry, schedule) => {
      const scheduled = Boolean(schedule && schedule.interval_hours);
      const status = el("p", {class: "ink-2", role: "status"});
      const summary = scheduled && window.SearchChecks
        ? window.SearchChecks.summary(schedule)
        : "Not scheduled. Choose a frequency to check it automatically.";
      const next = scheduled && !schedule?.paused && schedule.next_run_at ? `Next check ${when(schedule.next_run_at)}` : "";
      // Round 5: the last check found the app offline, so the search is queued and retries soon.
      const queued = schedule?.offline_queued_at ? "Queued — it will check again as soon as Fistbump can reach the boards" : "";
      status.textContent = [summary, scheduled && schedule.last_run_at ? `Last check ${when(schedule.last_run_at)}` : "", next, queued]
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
          status, criteriaEditor(entry), ruleEditor(entry), historyStrip(entry)),
        el("div", {class: "auto-schedule-controls"}, frequency, runNow));
    };

    // The criteria editor: retarget a search (its name, keywords and place) without pinning a new one, so its
    // schedule, rule, history and seen postings all carry on. Other parts of the query (source, filters) are kept.
    const criteriaEditor = entry => {
      let query = {};
      try { query = JSON.parse(entry.query_json || "{}") || {}; } catch { query = {}; }
      const note = el("p", {class: "ink-2", role: "status"});
      const name = el("input", {type: "text", id: `automations-name-${entry.id}`, maxlength: 120, value: entry.name, "aria-label": `Name of ${entry.name}`});
      const keywords = el("input", {type: "text", id: `automations-keywords-${entry.id}`, value: Array.isArray(query.keywords) ? query.keywords.join(", ") : "",
        placeholder: "data analyst, analytics engineer", "aria-label": `Keywords for ${entry.name}`});
      const place = el("input", {type: "text", id: `automations-location-${entry.id}`, value: query.location || "", placeholder: "Remote, or a city",
        "aria-label": `Location for ${entry.name}`});
      const save = el("button", {type: "button", id: `automations-criteria-save-${entry.id}`}, "Save criteria");
      save.addEventListener("click", async () => {
        const words = keywords.value.split(",").map(w => w.trim()).filter(Boolean);
        const next = {...query, keywords: words};
        if (place.value.trim()) next.location = place.value.trim(); else delete next.location;
        save.disabled = true;
        try {
          await api().request(() => window.api.savedSearches.update(entry.id, {name: name.value.trim(), query: next}));
          note.textContent = "Criteria saved. The next check uses them.";
          load();
        } catch (error) {
          note.textContent = error.message;
        }
        save.disabled = false;
      });
      return el("details", {class: "auto-rule"},
        el("summary", {text: "Criteria"}),
        el("p", {class: "auto-rule-field"}, el("span", {text: "Name"}), name),
        el("p", {class: "auto-rule-field"}, el("span", {text: "Keywords"}), keywords),
        el("p", {class: "auto-rule-field"}, el("span", {text: "Location"}), place),
        el("div", {class: "ask-actions"}, save), note);
    };

    // The rule editor (item 17): turn intake on, set the fit floor and the gap ceiling.
    // Saving writes the rule; the rows above reload so the rules section agrees.
    const ruleEditor = entry => {
      const rule = ruleOf(entry);
      const note = el("p", {class: "ink-2", role: "status"});
      const box = el("input", {type: "checkbox", id: `automations-rule-${entry.id}`, checked: rule.autoSave});
      const fit = el("input", {type: "range", id: `automations-fit-${entry.id}`, min: 0, max: 100, step: 5, value: rule.minFit,
        "aria-label": `Minimum fit for ${entry.name}`});
      const fitOut = el("output", {for: `automations-fit-${entry.id}`, text: `${rule.minFit}%`});
      fit.addEventListener("input", () => { fitOut.textContent = `${fit.value}%`; });
      const missing = el("input", {type: "number", id: `automations-missing-${entry.id}`, min: 0, max: 50, step: 1,
        value: rule.maxMissing, "aria-label": `Maximum missing skills for ${entry.name}`});
      const save = el("button", {type: "button", id: `automations-rule-save-${entry.id}`}, "Save rule");
      save.addEventListener("click", async () => {
        save.disabled = true;
        try {
          await api().request(() => window.api.savedSearches.rules(entry.id, {
            auto_save: box.checked, min_fit: Number(fit.value), max_missing: Number(missing.value),
          }));
          note.textContent = "Rule saved.";
          load();
        } catch (error) {
          note.textContent = error.message;
        }
        save.disabled = false;
      });
      return el("details", {class: "auto-rule"},
        el("summary", {text: rule.autoSave ? `Auto-save rule · on (fit ≥ ${rule.minFit}%)` : "Auto-save rule · off"}),
        el("label", {class: "auto-toggle"}, box, el("span", {text: "Save matching jobs automatically"})),
        el("p", {class: "auto-rule-field"}, el("span", {text: "Minimum fit"}), fit, fitOut),
        el("p", {class: "auto-rule-field"}, el("span", {text: "Max missing skills"}), missing),
        el("div", {class: "ask-actions"}, save), note);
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
    // follow-up cadence (item 51): when an applied job with no next step is nudged
    const cadenceDays = el("input", {type: "number", id: "automations-cadence-days", min: "1", max: "90", step: "1", value: "7", class: "auto-number", "aria-label": "Days after applying before a follow-up nudge"});
    cadenceDays.addEventListener("change", () => {
      const days = Math.max(1, Math.min(90, Math.floor(Number(cadenceDays.value)) || 7));
      cadenceDays.value = String(days);
      setSetting("followup.applied_days", days, cadenceNote);
    });
    const stageDays = (key, label) => {
      const box = el("input", {type: "number", id: `automations-${key}`, min: "0", max: "90", step: "1", value: "0", class: "auto-number", "aria-label": label});
      box.addEventListener("change", () => {
        const days = Math.max(0, Math.min(90, Math.floor(Number(box.value)) || 0));
        box.value = String(days);
        setSetting(`followup.${key}`, days, cadenceNote);
      });
      return box;
    };
    const screeningDays = stageDays("screening_days", "Days without an update in Screening before a nudge");
    const interviewingDays = stageDays("interviewing_days", "Days without an update while Interviewing before a nudge");
    const nudgeBox = el("input", {type: "checkbox", id: "automations-nudge-notify"});
    nudgeBox.addEventListener("change", () => setSetting("followup.nudge_notifications", nudgeBox.checked ? "on" : "off", cadenceNote));
    const cadenceNote = el("p", {class: "ink-2", hidden: true, role: "status"});
    const cadence = el("section", {class: "paper auto-section", "aria-labelledby": "automations-cadence-h", id: "automations-cadence"},
      el("h2", {id: "automations-cadence-h", text: "Follow-up cadence"}),
      // The three rows share one grid, so the day inputs line up in a single vertical column
      // whatever the text lengths (or translations); the labels stay clickable via display:contents.
      el("div", {class: "auto-cadence"},
        el("label", {class: "auto-toggle auto-cadence-row"}, el("span", {text: "Nudge me to follow up"}), cadenceDays, el("span", {text: "days after I apply"})),
        el("label", {class: "auto-toggle auto-cadence-row"}, el("span", {text: "In Screening, nudge after"}), screeningDays, el("span", {text: "quiet days (0 is off)"})),
        el("label", {class: "auto-toggle auto-cadence-row"}, el("span", {text: "While Interviewing, nudge after"}), interviewingDays, el("span", {text: "quiet days (0 is off)"}))),
      el("label", {class: "auto-toggle"}, nudgeBox,
        el("span", {text: "Also send a notification for these nudges"})),
      el("p", {class: "ink-2", text: "Applies to jobs with no next step. Applied defaults to 7 days; notifications also need the follow-up switch below."}),
      cadenceNote);
    const notifications = el("section", {class: "paper auto-section", "aria-labelledby": "automations-notify-h", id: "automations-notifications"},
      el("h2", {id: "automations-notify-h", text: "Notifications"}),
      el("label", {class: "auto-toggle"}, dueBox,
        el("span", {text: "Follow-ups due and interviews coming up"})),
      el("label", {class: "auto-toggle"}, newMatchBox,
        el("span", {text: "New roles found by scheduled searches"})),
      el("label", {class: "auto-toggle"}, downloadBox,
        el("span", {text: "Model downloads finishing"})),
      el("p", {class: "ink-2", text: "Each kind is off until you turn it on. Nothing leaves this computer."}));

    // ---------- auto-save rules (item 17) ----------
    //The rule editor lives on each scheduled-search row above; this section is the
    //summary: which searches intake on their own, their thresholds, and when they
    //last intake.
    const rulesList = el("div", {id: "automations-rules-list"});
    const rules = el("section", {class: "paper auto-section", "aria-labelledby": "automations-rules-h", id: "automations-rules"},
      el("h2", {id: "automations-rules-h", text: "Auto-save rules"}),
      el("p", {class: "ink-2", text: "A rule turns a scheduled check into silent intake: new postings with fit at or above the threshold save themselves, badged “Saved automatically” in your jobs. You still decide what to tailor or track."}),
      rulesList);
    // ---------- auto-tailor queue (item 16) ----------
    //The settings drive the scheduler hook: with the queue on, jobs a rule intake
    //above the fit threshold queue themselves for tailoring, labeled "auto". The
    //list below is the tray: recent auto rounds over the intake jobs, with the
    //engine that ran and a way into the review. Nothing is ever accepted here.
    const tailorBox = el("input", {type: "checkbox", id: "automations-auto-tailor"});
    const tailorFit = el("input", {type: "range", id: "automations-auto-tailor-fit", min: 0, max: 100, step: 5,
      "aria-label": "Minimum fit for the auto-tailor queue"});
    const tailorFitOut = el("output", {for: "automations-auto-tailor-fit", text: "70%"});
    const tailorEngine = el("select", {id: "automations-auto-tailor-engine", "aria-label": "Auto-tailor engine"},
      [["auto", "Auto (best ready)"], ["rules", "Rules (always available)"], ["local", "Local model"], ["remote", "Remote model"]]
        .map(([value, text]) => el("option", {value, text})));
    const tailorNote = el("p", {class: "ink-2", role: "status", hidden: true});
    const tailorList = el("div", {id: "automations-tailor-list"});
    const tailor = el("section", {class: "paper auto-section", "aria-labelledby": "automations-tailor-h", id: "automations-tailor"},
      el("h2", {id: "automations-tailor-h", text: "Auto-tailor queue"}),
      el("p", {text: "The queue pre-runs tailoring for new high-fit jobs in bulk, so drafts are waiting when you are. Every suggestion still needs your decision — nothing is ever accepted, tracked, or exported automatically."}),
      el("div", {class: "auto-toggle-row"},
        el("label", {class: "auto-toggle"}, tailorBox, el("span", {text: "Queue tailoring for new jobs automatically"}))),
      el("p", {class: "auto-rule-field"}, el("span", {text: "Minimum fit"}), tailorFit, tailorFitOut),
      el("p", {class: "auto-rule-field"}, el("span", {text: "Engine"}), tailorEngine),
      el("p", {class: "ink-2", text: "Engines fall back to rules when a model is not ready. At most 10 rounds queue per check."}),
      tailorNote, tailorList);
    tailorBox.addEventListener("change", () => {
      setSetting("automation.auto_tailor", tailorBox.checked ? "on" : "off", tailorNote);
    });
    tailorFit.addEventListener("input", () => { tailorFitOut.textContent = `${tailorFit.value}%`; });
    tailorFit.addEventListener("change", () => {
      setSetting("automation.auto_tailor_min_fit", Number(tailorFit.value), tailorNote);
    });

    // ---------- webhook / script hooks (item 39) ----------
    //A local webhook receives one small JSON object per whitelisted event:
    //{event, at, data} with ids only — never resume text or pay figures. Loopback
    //addresses need nothing; a remote address needs the explicit acknowledgement.
    const WEBHOOK_EVENTS = ["saved-search-run", "application-status", "follow-up-due", "revision-done", "model-download-done"];
    const webhookUrl = el("input", {type: "url", id: "automations-webhook-url",
      placeholder: "http://127.0.0.1:8787/hook", autocomplete: "off", "aria-label": "Webhook address"});
    const webhookBoxes = WEBHOOK_EVENTS.map(name => el("input", {type: "checkbox",
      id: `automations-webhook-${name}`, "data-event": name}));
    const webhookRemote = el("input", {type: "checkbox", id: "automations-webhook-allow-remote"});
    const webhookNote = el("p", {class: "ink-2", role: "status", hidden: true});
    const webhookError = el("p", {class: "ink-2 webhook-error", hidden: true});
    const webhookTestButton = el("button", {type: "button", id: "automations-webhook-test", text: "Send test hook"});
    const webhook = el("section", {class: "paper auto-section", "aria-labelledby": "automations-webhook-h", id: "automations-webhook"},
      el("h2", {id: "automations-webhook-h", text: "Webhook (script hooks)"}),
      el("p", {text: "When a whitelisted event happens, Fistbump POSTs one small JSON object — {event, at, data} — to the address below, so your own scripts can react. The payload carries event names and ids only: no resume text, no pay figures. Leave the address empty to keep hooks off."}),
      el("p", {class: "auto-rule-field"}, el("span", {text: "Address"}), webhookUrl),
      el("div", {class: "auto-toggle-row"},
        webhookBoxes.map((box, i) => el("label", {class: "auto-toggle"}, box, el("span", {text: WEBHOOK_EVENTS[i]})))),
      el("p", {class: "ink-2", text: "An empty selection means every event fires."}),
      el("label", {class: "auto-toggle"}, webhookRemote,
        el("span", {text: "I understand a remote address sends event data off this computer"})),
      el("div", {class: "setting-actions"}, webhookTestButton),
      webhookNote, webhookError);
    webhookUrl.addEventListener("change", () => {
      setSetting("automation.webhook_url", webhookUrl.value.trim(), webhookNote);
    });
    webhookRemote.addEventListener("change", () => {
      setSetting("automation.webhook_allow_remote", webhookRemote.checked ? "on" : "off", webhookNote);
    });
    const saveWebhookEvents = () => {
      const selected = webhookBoxes.filter(box => box.checked).map(box => box.getAttribute("data-event"));
      setSetting("automation.webhook_events", selected, webhookNote);
    };
    webhookBoxes.forEach(box => box.addEventListener("change", saveWebhookEvents));
    webhookTestButton.addEventListener("click", async () => {
      webhookNote.hidden = false;
      webhookNote.textContent = "Sending a test hook…";
      try {
        const result = await api().request(() => window.api.automation.testWebhook());
        webhookNote.textContent = result && result.ok ? "Test hook delivered." : (result && result.error) || "The webhook did not answer.";
      } catch (error) {
        webhookNote.textContent = error.message;
      }
    });
    tailorEngine.addEventListener("change", () => {
      setSetting("automation.auto_tailor_engine", tailorEngine.value, tailorNote);
    });

    const schedulesSection = el("section", {class: "paper auto-section", "aria-labelledby": "automations-schedules-h", id: "automations-section-schedules"},
      el("h2", {id: "automations-schedules-h", text: "Scheduled searches"}),
      el("p", {class: "ink-2", text: "Checks run while Fistbump is open, and in the tray when it is kept running. Each pinned search can be scheduled here or from Find."}),
      el("div", {class: "auto-toggle-row"},
        el("label", {class: "auto-toggle"}, pauseBox, el("span", {text: "Pause all scheduled checks"})),
        el("label", {class: "auto-toggle"}, launchBox, el("span", {text: "Run due searches when Fistbump starts"}))),
      awayRow, awaySummary, scheduleNote, scheduleRows);

    fill(container,
      el("header", {class: "auto-header"},
        el("h1", {id: "automations-heading", text: "Automations"}),
        el("p", {class: "ink-2", text: "Everything here runs on its own. Fistbump tells you when something needs attention; you decide what happens next."})),
      schedulesSection, rules, tailor, cadence, notifications, webhook);

    const loadSettings = async () => {
      try {
        const settings = await api().request(() => window.api.settings.get());
        paused = settings["search.schedules_paused"] === "on";
        pauseBox.checked = paused;
        awayRow.hidden = !paused;
        awayDate.value = settings["search.schedules_resume_on"] || "";
        drawAway(settings["search.schedules_away_summary"]);
        launchBox.checked = settings["automation.run_on_launch"] === "on";
        tailorBox.checked = settings["automation.auto_tailor"] === "on";
        cadenceDays.value = String(Number(settings["followup.applied_days"]) || 7);
        screeningDays.value = String(Number(settings["followup.screening_days"]) || 0);
        interviewingDays.value = String(Number(settings["followup.interviewing_days"]) || 0);
        nudgeBox.checked = settings["followup.nudge_notifications"] === "on";
        const fit = Number(settings["automation.auto_tailor_min_fit"]);
        tailorFit.value = String(Number.isFinite(fit) ? fit : 70);
        tailorFitOut.textContent = `${tailorFit.value}%`;
        tailorEngine.value = settings["automation.auto_tailor_engine"] || "auto";
        webhookUrl.value = settings["automation.webhook_url"] || "";
        webhookRemote.checked = settings["automation.webhook_allow_remote"] === "on";
        const selectedEvents = settings["automation.webhook_events"] || [];
        webhookBoxes.forEach(box => {
          box.checked = selectedEvents.length === 0 || selectedEvents.includes(box.getAttribute("data-event"));
        });
        const lastError = settings["automation.webhook_last_error"];
        webhookError.hidden = !lastError;
        webhookError.textContent = lastError ? `Last hook error: ${lastError}` : "";
      } catch {
        // The toggles stay where they were; the rows still render.
      }
    };

    async function load() {
      const current = ++loadSeq;
      historyBodies.clear();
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
      fill(scheduleRows, rows.length ? rows
        : [el("p", {class: "ink-2", text: "No saved searches yet. Pin a search from Find and schedule it here to keep it warm."})]);
      renderRules(entries, current);
      renderTailor(current);
      fillHistory(entries, current);
    }

    // The queue tray (item 16): recent auto rounds over the jobs a rule intake,
    // newest first, with the engine that ran and a way into the review.
    //Rounds seen so far, so a round that arrives while the page is open lands with a soft highlight. The first draw
    //highlights nothing: everything there was already waiting.
    const seenRounds = new Set();
    let tailorDrawn = false;
    const renderTailor = async current => {
      let jobs = [];
      try {
        jobs = await api().request(() => window.api.jobs.list("", {saved_by_rule: "true"}));
      } catch {
        jobs = [];
      }
      if (current !== loadSeq) return;
      const rounds = [];
      for (const job of (jobs || []).slice(0, 20)) {
        try {
          const revs = await api().request(() => window.api.revisions.list(job.id));
          for (const rev of revs || []) {
            if (rev.source === "auto") rounds.push({job, rev});
          }
        } catch {
          // A job whose rounds cannot be read simply shows none.
        }
      }
      if (current !== loadSeq) return;
      rounds.sort((a, b) => b.rev.id - a.rev.id);
      const top = rounds.slice(0, 10);
      if (!top.length) {
        fill(tailorList, el("p", {class: "ink-2", text: "No auto rounds yet. Turn the queue on and schedule a search with an auto-save rule; new high-fit jobs queue themselves."}));
        return;
      }
      fill(tailorList, el("ul", {class: "approval-rows", "aria-label": "Auto-tailor rounds"},
        top.map(({job, rev}) => el("li", {class: tailorDrawn && !seenRounds.has(rev.id) ? "search-check-row arrived" : "search-check-row"},
          el("div", {},
            el("strong", {text: job.position_title || "Untitled job"}),
            el("p", {text: [job.company_name, rev.engine, rev.status === "done" ? "ready to review" : rev.status].filter(Boolean).join(" · ")})),
          el("button", {type: "button", onclick: () => window.JobPage.open(job.id)}, "Review")))));
      top.forEach(({rev}) => seenRounds.add(rev.id));
      tailorDrawn = true;
    };

    // The rules summary: which searches intake on their own, their thresholds, and
    // when they last intake (the newest run that saved something, item 17).
    const renderRules = async (entries, current) => {
      const active = entries.filter(entry => ruleOf(entry).autoSave);
      if (!active.length) {
        fill(rulesList, el("p", {class: "ink-2", text: "No rules on yet. Open a scheduled search above and turn on “Save matching jobs automatically”."}));
        return;
      }
      const fired = await Promise.all(active.map(async entry => {
        try {
          const runs = await api().request(() => window.api.savedSearches.history(entry.id));
          const last = (runs || []).find(run => run.saved_count > 0);
          return last ? when(last.finished_at) : "";
        } catch {
          return "";
        }
      }));
      if (current !== loadSeq) return;
      fill(rulesList, el("ul", {class: "approval-rows", "aria-label": "Auto-save rules"},
        active.map((entry, i) => {
          const rule = ruleOf(entry);
          return el("li", {class: "search-check-row"},
            el("div", {},
              el("strong", {text: entry.name}),
              el("p", {text: `Fit at least ${rule.minFit}% · at most ${rule.maxMissing} missing skills · ` +
                (fired[i] ? `last intake ${fired[i]}` : "no intake yet")})));
        })));
    };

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
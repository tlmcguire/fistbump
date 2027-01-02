// Both Find and Home open the same saved-search schedule and latest result.
window.SearchChecks = {
  summary(schedule) {
    if (schedule.running_at) return "Checking for matches…";
    if (schedule.paused) return "Scheduled checks are paused.";
    if (schedule.last_error) return schedule.last_error;
    if (!schedule.last_run_at) return "Waiting for the first check.";
    if (schedule.latest_new == null) return "No results from the latest check.";
    return [`${schedule.latest_new} new`, `${schedule.latest_changed || 0} updated`,
      schedule.shortlisted_count ? `${schedule.shortlisted_count} shortlisted` : "",
      schedule.latest_partial ? "Partial coverage" : ""].filter(Boolean).join(" · ");
  },

  postingLink(posting) {
    const {el} = window.DomHelpers;
    const label = [posting.position_title, posting.company_name].filter(Boolean).join(" · ");
    let node = label;
    for (const address of [posting.apply_url, posting.listing_url]) {
      try {
        const url = new URL(address);
        if (url.protocol === "https:") {
          node = el("a", {href: url.href, target: "_blank", rel: "noopener noreferrer", text: label});
          break;
        }
      } catch {}
    }
    const chips = [];
    // this posting also turned up in other saved searches.
    if (posting.seen_in_searches) {
      const chip = el("span", {class: "check-seen", text: `seen in ${posting.seen_in_searches} search${posting.seen_in_searches === 1 ? "" : "es"}`});
      const bits = [];
      const names = (posting.seen_in_search_names || []).filter(Boolean);
      if (names.length) bits.push(`Also in: ${names.join(", ")}`);
      if (posting.first_seen_at) bits.push(`first spotted ${String(posting.first_seen_at).slice(0, 10)}`);
      if (bits.length) chip.title = bits.join(" · ");
      chips.push(chip);
    }
    // posting lifecycle signals.
    for (const signal of window.Hints?.lifecycle(posting.lifecycle) || []) {
      chips.push(el("span", {class: `check-lifecycle check-lifecycle-${signal.kind}`, text: signal.text, title: signal.detail}));
    }
    return chips.length ? el("span", {class: "check-seen-row"}, node, ...chips) : node;
  },

  open(entry, schedule, onChange) {
    const {el} = window.DomHelpers;
    const request = window.FistBumpAPI.request;
    const api = window.api.savedSearches;
    const dialog = el("dialog", {class: "ask search-digest-dialog", "aria-label": "Saved search schedule"});
    const frequency = el("select", {"aria-label": "Search frequency"},
      [[0, "Off"], [6, "Every 6 hours"], [12, "Every 12 hours"], [24, "Daily"], [168, "Weekly"]]
        .map(([value, text]) => el("option", {value, text})));
    frequency.value = String(schedule?.interval_hours || 0);
    const summary = el("p", {role: "status", text: schedule ? this.summary(schedule) : ""});
    const offlineBanner = el("div", {hidden: true});
    const resultList = el("div");
    const save = el("button", {type: "button", class: "primary"}, "Save schedule");
    const close = el("button", {type: "button", onclick: () => dialog.close()}, "Close");
    const history = el("details", {hidden: true}, el("summary", {text: "Check history"}));
    const historyList = el("ul");
    history.append(historyList);
    const runNow = el("button", {type: "button", hidden: !schedule || !api.runSchedule}, "Run now");
    const manage = el("button", {type: "button", onclick: () => { dialog.close(); window.App?.go("automations"); }}, "Manage in Automations");
    const shortlist = api.shortlist ? window.SearchShortlist.build(entry.id, Boolean(schedule)) : null;
    let poll;
    let savePending = false;
    // Push updates: with the bus present, a finished run for this
    // search reloads the dialog instead of polling every three seconds.
    const onRunEvent = event => {
      const detail = event.detail || {};
      if (detail.name === "saved-search-run" && detail.data?.id === entry.id && dialog.open) load();
    };
    if (window.api?.eventsBus?.available) window.addEventListener("fistbump:events", onRunEvent);
    dialog.append(el("h2", {text: entry.name}), el("p", {text: "Checks run while Fistbump is open."}),
      frequency, summary, offlineBanner, resultList, history, shortlist?.element, el("div", {class: "ask-actions"}, close, runNow, manage, save));
    dialog.addEventListener("close", () => {
      clearTimeout(poll);
      window.removeEventListener("fistbump:events", onRunEvent);
      dialog.remove();
    }, {once: true});
    document.body.append(dialog);
    dialog.showModal();

    save.addEventListener("click", async () => {
      savePending = save.disabled = true;
      try {
        await request(() => api.setSchedule(entry.id, Number(frequency.value)));
        if (dialog.open) dialog.close();
        window.dispatchEvent(new Event("fistbump:search-schedule"));
        onChange?.();
      } catch (error) {
        summary.textContent = error.message;
        savePending = save.disabled = false;
      }
    });

    if (!schedule) return;
    const loadHistory = async () => {
      if (!api.history) return;
      try {
        const runs = await request(() => api.history(entry.id));
        if (!dialog.open || savePending) return;
        history.hidden = !runs.length;
        historyList.replaceChildren(...runs.map(run => el("li", {text: [
          new Date(run.finished_at).toLocaleString(),
          run.error || `${run.new_count} new · ${run.changed_count} updated`,
          run.shortlisted_count ? `${run.shortlisted_count} shortlisted` : "",
          // what the search's auto-save rule intake on this check.
          run.saved_count ? `${run.saved_count} saved automatically` : "",
          run.partial ? "Partial coverage" : "",
        ].filter(Boolean).join(" · ")})));
      } catch (error) {
        if (!dialog.open || savePending) return;
        history.hidden = false;
        historyList.replaceChildren(el("li", {text: error.message}));
      }
    };

    let loadGen = 0;
    const load = async () => {
      const myGen = ++loadGen;
      clearTimeout(poll);
      poll = 0;
      try {
        const run = await request(() => api.schedule(entry.id));
        if (myGen !== loadGen || !dialog.open || savePending) return;
        if (run.running_at || (!run.paused && Date.parse(run.next_run_at) <= Date.now())) {
          runNow.disabled = true;
          if (run.running_at) summary.textContent = this.summary(run);
          // The bus delivers the finished run as an event; only poll where it is absent.
          if (!window.api?.eventsBus?.available) poll = setTimeout(load, 3000);
          return;
        }
        runNow.disabled = Boolean(run.paused);
        const result = run.latest_result;
        summary.textContent = this.summary({
          ...run, latest_new: result ? result.new_since_last_check || 0 : null,
          latest_changed: result?.changed_since_last_check, latest_partial: result?.partial,
        });
        resultList.replaceChildren();
        // the last check could not reach its sources, so what is listed below is the last completed check
        window.OfflineBanner.mount(offlineBanner, {offline: /appear to be offline/i.test(run.last_error || ""), postings: result?.postings}, {
          from: "the last completed check", onRetry: () => runNow.click(),
          emptyText: "You appear to be offline. There is no completed check to show yet. Try again when you are back online.",
        });
        loadHistory();
        shortlist?.refreshEntries();
        window.dispatchEvent(new Event("fistbump:search-schedule"));
        if (!result) return;
        if (run.last_error) resultList.append(el("p", {text: "Results from the previous completed check"}));
        const coverage = (result.coverage || []).filter(source => source.status !== "complete");
        if (coverage.length) {
          resultList.append(el("p", {text: coverage.map(source => `${source.source}: ${source.status}`).join(" · ")}));
        }
        resultList.append(el("ul", {}, (result.postings || []).map(posting => el("li", {}, this.postingLink(posting)))));
      } catch (error) {
        if (!dialog.open || savePending) return;
        summary.textContent = error.message;
        runNow.disabled = false;
      }
    };
    runNow.addEventListener("click", async () => {
      runNow.disabled = true;
      try {
        await request(() => api.runSchedule(entry.id));
        if (!dialog.open || savePending) return;
        summary.textContent = "Check requested.";
        load();
      } catch (error) {
        if (!dialog.open || savePending) return;
        summary.textContent = error.message;
        runNow.disabled = false;
      }
    });
    runNow.disabled = true;
    load();
  },
};

// why applications stop. The picker that offers (never forces) a reason when an application is
//moved to Rejected, the chip that reopens it later, and the "Why applications stop" analytics block.
//The tracker calls into this file through a few hooks; everything here is plain DOM with textContent.
(() => {
  //stable ids (stored, counted, exported) with the words the person sees; the order is the order shown
  const REASONS = [
    {id: "no_response", label: "No response (ghosted)"},
    {id: "position_filled", label: "Position filled"},
    {id: "not_enough_experience", label: "Not enough experience"},
    {id: "overqualified", label: "Overqualified"},
    {id: "skills_mismatch", label: "Skills mismatch"},
    {id: "location_or_work_mode", label: "Location or work mode"},
    {id: "compensation", label: "Compensation"},
    {id: "timing_or_headcount", label: "Timing or headcount"},
    {id: "culture_or_fit", label: "Culture or fit"},
    {id: "withdrew", label: "I withdrew"},
    {id: "other", label: "Other"},
    {id: "unknown", label: "I don't know"},
  ];
  const STAGES = {
    after_applying: "After applying", after_interview: "After an interview",
    after_offer: "After an offer", unknown: "Not recorded",
  };
  const MIN_FOR_INSIGHT = 10;   //fewer rejections than this is a handful of stories, not a pattern
  const LEAD_SHARE = 0.35;      //the leading reason must be at least this share of all rejections...
  const LEAD_MARGIN = 2;        //...and beat the runner-up by at least this many applications
  const NOTE_MAX = 1000;
  const DISMISSED_KEY = "fistbump.rejection.dismissed";

  const reasonLabel = id => (REASONS.find(r => r.id === id) || REASONS[REASONS.length - 1]).label;
  const pct = share => `${Math.round(share * 100)}%`;

  //the one sentence the block may say, or null. A reason the person did not record ("I don't know") and
  //the catch-all "Other" never lead: they say nothing about what blocks them.
  const leader = stats => {
    if (!stats || stats.total < MIN_FOR_INSIGHT) return null;
    const known = (stats.reasons || []).filter(r => r.reason !== "unknown" && r.reason !== "other");
    if (!known.length) return null;
    const [top] = known;
    const next = (stats.reasons || []).filter(r => r !== top && r.reason !== "unknown" && r.reason !== "other")[0];
    if (top.share < LEAD_SHARE) return null;
    if (next && top.count - next.count < LEAD_MARGIN) return null;
    return top;
  };

  const insight = stats => {
    const top = leader(stats);
    if (!top) return null;
    return `${reasonLabel(top.reason)} is the most common reason: ${top.count} of ${stats.total} rejections (${pct(top.share)}).`;
  };

  const readDismissed = () => {
    try { return new Set(JSON.parse(localStorage.getItem(DISMISSED_KEY) || "[]")); } catch { return new Set(); }
  };
  const writeDismissed = set => {
    try { localStorage.setItem(DISMISSED_KEY, JSON.stringify([...set])); } catch { /*private mode: the offer just comes back*/ }
  };

  const open = new Set(); //application ids whose picker is showing

  const hasReason = a => Boolean(a.rejection_reason || a.rejection_note);

  //the picker, as a table row under the application
  const pickerRow = (a, hooks) => {
    const {el} = window.DomHelpers;
    const name = a.company_name || "this application";
    const group = `why-${a.id}`;
    const radios = REASONS.map(r => el("label", {class: "tr3-why-option"},
      el("input", {type: "radio", name: group, value: r.id, checked: a.rejection_reason === r.id}),
      el("span", {text: r.label})));
    const note = el("textarea", {class: "tr3-why-note", rows: "2", maxlength: String(NOTE_MAX), placeholder: "Anything you want to remember (only you see this)", "aria-label": `Note about the rejection from ${name}`});
    note.value = a.rejection_note || "";
    const problem = el("span", {class: "tr3-why-problem", role: "alert"});
    const saveButton = el("button", {type: "submit", class: "tr3-mini tr3-why-save"}, "Save");
    const close = remember => {
      open.delete(a.id);
      if (remember) { const d = readDismissed(); d.add(a.id); writeDismissed(d); }
      hooks.draw();
    };
    const write = async patch => {
      try {
        const updated = await hooks.api.applications.update(a.id, patch);
        Object.assign(a, updated);
        hooks.changed(a);
        open.delete(a.id);
        hooks.draw();
        hooks.say(patch.rejection_reason ? "Saved why it stopped." : "Cleared.");
      } catch (err) {
        problem.textContent = err.message;
      }
    };
    const form = el("form", {class: "tr3-why-form", "data-testid": "why-form"},
      el("fieldset", {class: "tr3-why-fields"},
        el("legend", {class: "tr3-why-legend", text: "What happened?"}),
        el("div", {class: "tr3-why-options"}, radios)),
      el("label", {class: "tr3-why-notelabel"}, el("span", {class: "visually-hidden", text: "Note"}), note),
      el("div", {class: "tr3-why-actions"},
        saveButton,
        el("button", {type: "button", class: "tr3-mini", onclick: () => close(true)}, "Not now"),
        hasReason(a) ? el("button", {type: "button", class: "tr3-mini", onclick: () => write({rejection_reason: null, rejection_note: null})}, "Clear") : null,
        problem));
    form.addEventListener("submit", event => {
      event.preventDefault();
      const picked = form.querySelector(`input[name="${group}"]:checked`);
      write({rejection_reason: picked ? picked.value : null, rejection_note: note.value.trim() || null});
    });
    form.addEventListener("keydown", event => { if (event.key === "Escape") { event.stopPropagation(); close(true); } });
    return el("tr", {class: "tr3-why-row", "data-for": String(a.id)}, el("td", {colspan: String(hooks.colspan)}, form));
  };

  //a second row under the application while its picker is open
  const rows = (a, hooks) => (a.status === "Rejected" && open.has(a.id)) ? [pickerRow(a, hooks)] : [];

  //the small button beside the stage of a rejected application: says the reason, or offers to add one
  const chip = (a, hooks) => {
    if (a.status !== "Rejected") return null;
    const {el} = window.DomHelpers;
    const label = a.rejection_reason ? reasonLabel(a.rejection_reason) : "Add a reason";
    const button = el("button", {type: "button", class: a.rejection_reason ? "tr3-why-chip set" : "tr3-why-chip", "aria-expanded": String(open.has(a.id)),
      title: "Say why this one stopped. It stays on this computer.",
      "aria-label": `Why it stopped, ${a.company_name || "this application"}: ${label}`,
      onclick: () => {
        if (open.has(a.id)) open.delete(a.id); else open.add(a.id);
        hooks.draw();
        if (open.has(a.id)) hooks.focusPicker(a.id);
      }}, label);
    return button;
  };

  //called after a stage change was saved. Moving to Rejected offers the picker once; moving away forgets
  //that it was dismissed, so a later rejection is offered again.
  const afterStageChange = (a, previous, hooks) => {
    if (previous === "Rejected" && a.status !== "Rejected") {
      open.delete(a.id);
      const d = readDismissed();
      if (d.delete(a.id)) writeDismissed(d);
    }
    if (a.status === "Rejected" && previous !== "Rejected" && !hasReason(a) && !readDismissed().has(a.id)) {
      open.add(a.id);
      hooks.say("Moved to Rejected. You can say why below, or skip it.");
    }
    hooks.changed(a);
  };

  //--- the analytics block ---
  const bars = (items, total, labelOf) => {
    const {el} = window.DomHelpers;
    return el("div", {class: "tr3-roles"}, items.map(item => el("div", {class: "tr3-role-row"},
      el("span", {class: "tr3-role-name tr3-why-name", text: labelOf(item)}),
      el("span", {class: "tr3-role-bar", "aria-hidden": "true"},
        el("span", {class: "tr3-role-fill", style: `width: ${total ? Math.round((item.count / total) * 100) : 0}%`})),
      el("span", {class: "tr3-role-count", text: `${item.count} · ${pct(item.share)}`}))));
  };

  const block = stats => {
    if (!stats || !stats.total) return null;
    const {el} = window.DomHelpers;
    const line = insight(stats);
    const unknown = (stats.reasons || []).find(r => r.reason === "unknown");
    const note = line
      ? el("p", {class: "tr3-why-insight", "data-testid": "why-insight", text: line})
      : el("p", {class: "tr3-chart-note tr3-why-small", "data-testid": "why-small",
        text: stats.total < MIN_FOR_INSIGHT
          ? `Only ${stats.total} rejected so far, too few to call a pattern. The bars show counts, not a trend.`
          : "No single reason clearly leads."});
    const table = (headers, body) => el("table", {},
      el("thead", {}, el("tr", {}, headers.map(h => el("th", {scope: "col", text: h})))),
      el("tbody", {}, body));
    return el("section", {class: "tr3-why", "aria-labelledby": "tr3-why-title", "data-testid": "why-block"},
      el("h2", {class: "tr3-chart-title", id: "tr3-why-title", text: "Why applications stop"}),
      note,
      el("div", {class: "tr3-why-grid"},
        el("div", {class: "tr3-chart-block"},
          el("h3", {class: "tr3-why-sub", text: "Reason"}),
          bars(stats.reasons, stats.total, r => reasonLabel(r.reason))),
        el("div", {class: "tr3-chart-block"},
          el("h3", {class: "tr3-why-sub", text: "Stopped after"}),
          bars(stats.stopped_after.filter(s => s.count > 0), stats.total, s => STAGES[s.stage] || s.stage))),
      unknown ? el("p", {class: "tr3-chart-note", text: unknown.count === 1
        ? "1 rejection has no reason. Open its row's Add a reason button to fill it in."
        : `${unknown.count} rejections have no reason. Open a row's Add a reason button to fill it in.`}) : null,
      el("details", {class: "tr3-chart-table"},
        el("summary", {text: "View as table"}),
        table(["Reason", "Applications", "Share"], stats.reasons.map(r => el("tr", {},
          el("td", {text: reasonLabel(r.reason)}), el("td", {text: String(r.count)}), el("td", {text: pct(r.share)})))),
        table(["Stopped after", "Applications", "Share"], stats.stopped_after.map(s => el("tr", {},
          el("td", {text: STAGES[s.stage] || s.stage}), el("td", {text: String(s.count)}), el("td", {text: pct(s.share)}))))));
  };

  //an activity-log detail: the reason's id becomes its words; "(cleared)" and "note updated" stay as written
  const eventDetail = detail => REASONS.some(r => r.id === detail) ? reasonLabel(detail) : detail;

  window.TrackerRejection = {eventDetail, REASONS, STAGES, MIN_FOR_INSIGHT, reasonLabel, insight, leader, rows, chip, afterStageChange, block, isOpen: id => open.has(id)};
})();

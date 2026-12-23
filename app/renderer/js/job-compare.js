// Job-vs-job compare (item 83): two or three saved jobs in one table, a column per job. Facts come from
// POST /v1/jobs/compare (deterministic, no model). Per row the better value is marked, never a winner overall.
window.JobCompare = (() => {
  const make = (tag, attrs, ...kids) => window.UI.make(tag, attrs, ...kids);
  const api = () => window.FistBumpAPI;
  const MAX = 3;

  const VERDICT = {well_above: "Well above market", above: "Above market", in_line: "At market", below: "Below market",
    well_below: "Well below market", unknown: "Not compared"};
  const VERDICT_RANK = {well_above: 5, above: 4, in_line: 3, below: 2, well_below: 1};
  const TONE = {well_above: "good", above: "good", in_line: "ok", below: "warn", well_below: "bad", unknown: "ok"};
  const NONE = "\u2014";

  const dayOf = iso => (iso || "").slice(0, 10);

  //The index of the one column with the best value, or -1 when fewer than two have a value or the best is shared.
  //score(c) returns a number (higher is better) or null when the column has nothing to judge.
  const bestOf = (cols, score) => {
    const vals = cols.map(score);
    const known = vals.filter(v => v !== null && Number.isFinite(v));
    if (known.length < 2) return -1;
    const top = Math.max(...known);
    if (known.filter(v => v === top).length !== 1) return -1;
    return vals.indexOf(top);
  };

  const list = items => items.length
    ? make("ul", {class: "jc-list"}, items.map(text => make("li", {text})))
    : make("span", {class: "compare-muted", text: NONE});

  const skillText = c => c.skills.analyzed ? c.skills : null;

  //One row of the table: how to show a job, what counts as "the same" (key), and which column is better (best).
  const rowsFor = () => [
    {id: "company", label: "Company", key: c => c.company_name.toLowerCase(), show: c => c.company_name || NONE},
    {id: "title", label: "Title", key: c => c.position_title.toLowerCase(), show: c => c.position_title || NONE},
    {id: "place", label: "Location", key: c => (c.location || "").toLowerCase(),
      show: c => c.location ? (window.Places?.summary?.(c.location).short || c.location) : "Location not listed"},
    {id: "mode", label: "Work mode", key: c => `${c.work_mode}|${c.employment_type}`.toLowerCase(),
      show: c => [c.work_mode, c.employment_type].filter(Boolean).join(" \u00b7 ") || NONE},
    {id: "pay", label: "Pay", key: c => String(c.pay_mid), show: c => window.Listing.payLine({pay_min: c.pay_min, pay_max: c.pay_max}) || "Not listed",
      best: cols => bestOf(cols, c => c.pay_mid > 0 ? c.pay_mid : null)},
    {id: "market", label: "Pay against the market", key: c => c.pay?.verdict || "unknown",
      show: c => {
        const v = c.pay?.verdict || "unknown";
        return make("span", {class: `cost-pill ${TONE[v] || "ok"}`, text: VERDICT[v] || VERDICT.unknown});
      },
      best: cols => bestOf(cols, c => VERDICT_RANK[c.pay?.verdict] ?? null)},
    {id: "benefits", label: "Benefits in the posting", key: c => (c.benefits?.found || []).join("|"),
      show: c => list(c.benefits?.found || []),
      best: cols => bestOf(cols, c => c.benefits?.rating && c.benefits.rating !== "unlisted" ? c.benefits.score : null)},
    {id: "fit", label: "Resume fit", key: c => String(c.skills.fit_percent ?? ""),
      show: c => !c.skills.analyzed ? "Add your resume to compare" : c.skills.fit_percent === null ? "No required skills listed" : `${c.skills.fit_percent}%`,
      best: cols => bestOf(cols, c => c.skills.fit_percent)},
    {id: "have", label: "Required skills you have", key: c => [...c.skills.have, ...c.skills.likely].sort().join("|"),
      show: c => skillText(c) ? list([...c.skills.have.map(s => window.Fit?.display(s) ?? s),
        ...c.skills.likely.map(s => `${window.Fit?.display(s) ?? s} (probably covered)`)]) : NONE},
    {id: "missing", label: "Required skills you are missing", key: c => [...c.skills.missing].sort().join("|"),
      show: c => skillText(c) ? list(c.skills.missing.map(s => window.Fit?.display(s) ?? s)) : NONE,
      best: cols => cols.every(c => c.skills.analyzed && c.skills.required_total > 0) ? bestOf(cols, c => -c.skills.missing.length) : -1},
    {id: "fresh", label: "Posting freshness", key: c => dayOf(c.fresh_at),
      show: c => (c.fresh_at && window.Listing.ago(c.fresh_at)) || NONE,
      best: cols => bestOf(cols, c => c.fresh_at ? Date.parse(dayOf(c.fresh_at)) : null)},
    {id: "stage", label: "Tracker stage", key: c => c.stage, show: c => c.stage || "Not tracked"},
  ];

  const open = async (ids, {opener = document.activeElement} = {}) => {
    ids = [...new Set(ids)].slice(0, MAX);
    if (ids.length < 2) { window.UI.alert("Choose 2 or 3 jobs to compare."); return; }
    const dialog = make("dialog", {class: "ask job-compare-dialog jc-dialog", "aria-labelledby": "jc-title"});
    const body = make("div", {class: "jc-body"}, make("p", {class: "hint", role: "status", text: "Comparing\u2026"}));
    const close = make("button", {type: "button", text: "Close", onclick: () => dialog.close()});
    dialog.append(make("h2", {id: "jc-title", text: "Compare jobs"}), body, make("div", {class: "ask-actions"}, close));
    dialog.addEventListener("close", () => { dialog.remove(); opener?.isConnected && opener.focus?.(); }, {once: true});
    document.body.append(dialog);
    dialog.showModal();
    try {
      const res = await api().jobs.compare({job_ids: ids});
      draw(body, res.jobs || []);
    } catch (error) {
      body.replaceChildren(make("p", {class: "hint", role: "alert", text: error?.message || "Could not compare these jobs."}));
    }
  };

  const draw = (body, cols) => {
    const rows = rowsFor();
    let diffOnly = false;
    const host = make("div", {class: "job-compare-scroll", tabindex: "0", role: "region", "aria-label": "Job comparison table"});
    const note = make("p", {class: "hint", role: "status", hidden: true, text: "These jobs match on every row."});
    const toggle = make("input", {type: "checkbox", id: "jc-diff"});
    const paint = () => {
      const shown = rows.filter(r => !diffOnly || new Set(cols.map(r.key)).size > 1);
      note.hidden = !(diffOnly && !shown.length);
      const head = make("tr", {}, make("th", {scope: "col", text: "Job"}),
        cols.map(c => make("th", {scope: "col"}, make("span", {translate: "no", text: c.position_title || "Untitled job"}),
          make("small", {translate: "no", text: c.company_name}))));
      const table = make("table", {class: "job-compare-table jc-table"},
        make("caption", {class: "sr-only", text: "Saved jobs side by side. A job marked Better has the better value in that row."}),
        make("thead", {}, head),
        make("tbody", {}, shown.map(r => {
          const best = r.best ? r.best(cols) : -1;
          return make("tr", {"data-row": r.id},
            make("th", {scope: "row", text: r.label}),
            cols.map((c, i) => {
              const v = r.show(c);
              const mark = i === best ? make("span", {class: "jc-better", text: "Better"}) : null;
              return make("td", {class: i === best ? "jc-best" : null, translate: ["company", "title", "place"].includes(r.id) ? "no" : null},
                typeof v === "string" ? make("span", {text: v}) : v, mark);
            }));
        })));
      host.replaceChildren(table);
    };
    toggle.addEventListener("change", () => { diffOnly = toggle.checked; paint(); });
    body.replaceChildren(
      make("label", {class: "check jc-diff", for: "jc-diff"}, toggle, " Show differences only"),
      make("p", {class: "hint", text: "Estimates from the postings, not quotes. A row marks the better value; it does not pick a winner."}),
      note, host);
    paint();
  };

  //"Compare with…" on the job page: choose one or two other saved jobs, then open the comparison.
  const pick = async (job, {opener = document.activeElement} = {}) => {
    const dialog = make("dialog", {class: "ask jc-pick", "aria-labelledby": "jc-pick-title"});
    const listHost = make("div", {class: "jc-pick-list", role: "group", "aria-labelledby": "jc-pick-title"},
      make("p", {class: "hint", text: "Loading\u2026"}));
    const go = make("button", {type: "button", class: "primary", disabled: true, text: "Compare"});
    const cancel = make("button", {type: "button", text: "Cancel", onclick: () => dialog.close()});
    dialog.append(make("h2", {id: "jc-pick-title", text: "Compare with\u2026"}),
      make("p", {class: "hint", text: "Choose one or two other saved jobs."}), listHost,
      make("div", {class: "ask-actions"}, cancel, go));
    dialog.addEventListener("close", () => dialog.remove(), {once: true});
    document.body.append(dialog);
    dialog.showModal();
    let chosen = [];
    try {
      const jobs = (await api().jobs.list("", {limit: "200"})).filter(j => j.id !== job.id && !j.trashed_at);
      if (!jobs.length) { listHost.replaceChildren(make("p", {class: "hint", text: "There are no other saved jobs to compare with."})); return; }
      const boxes = jobs.map(j => {
        const box = make("input", {type: "checkbox", value: String(j.id)});
        box.addEventListener("change", () => {
          chosen = boxes.filter(b => b.checked).map(b => Number(b.value));
          for (const b of boxes) b.disabled = !b.checked && chosen.length >= MAX - 1;
          go.disabled = chosen.length === 0;
        });
        return box;
      });
      listHost.replaceChildren(...jobs.map((j, i) => make("label", {class: "check"}, boxes[i],
        make("span", {translate: "no", text: ` ${j.position_title || "Untitled job"}${j.company_name ? ` \u00b7 ${j.company_name}` : ""}`}))));
      boxes[0].focus();
    } catch (error) {
      listHost.replaceChildren(make("p", {class: "hint", role: "alert", text: error?.message || "Could not load your saved jobs."}));
    }
    go.addEventListener("click", () => { const ids = [job.id, ...chosen]; dialog.close(); open(ids, {opener}); });
  };

  return {open, pick, MAX};
})();

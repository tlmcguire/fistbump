// Item 85: the application journey. Draws GET /v1/applications/{id}/journey as an inline-SVG
// horizontal timeline (a vertical stack of the list on narrow windows), with an always-available
// list view and local text / Markdown / CSV export. Static by construction, so reduced motion holds;
// theme tokens only; every figure comes from the person's own application and activity log.
(() => {
  const {el} = window.DomHelpers;
  const NS = "http://www.w3.org/2000/svg";
  const t = (s, ...args) => (window.I18n ? window.I18n.t(s, ...args) : s.replace(/\{(\d)\}/g, (_, n) => args[n] ?? ""));
  const svg = (tag, attrs = {}, ...children) => {
    const node = document.createElementNS(NS, tag);
    for (const [key, value] of Object.entries(attrs)) {
      if (value === undefined || value === null || value === false) continue;
      node.setAttribute(key, value === true ? "" : value);
    }
    for (const child of children.flat(Infinity)) {
      if (child === null || child === undefined || child === false) continue;
      node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    }
    return node;
  };

  const days = n => n === 0 ? t("Same day") : n === 1 ? t("1 day") : t("{0} days", n);
  const waiting = n => n === 1 ? t("1 day waiting") : t("{0} days waiting", n);
  //stamps are UTC and the applied date is a bare date: show the UTC calendar day for both, so dates match the gaps
  const dateOf = (at, withYear = true) => {
    const d = new Date(at);
    if (Number.isNaN(d.getTime())) return String(at);
    const lang = window.I18n ? window.I18n.locale() : "en";
    return d.toLocaleDateString(lang, {month: "short", day: "numeric", year: withYear ? "numeric" : undefined, timeZone: "UTC"});
  };
  const isoDay = at => String(at).slice(0, 10);

  const stepLabel = step => {
    if (step.kind === "status") {
      const stage = step.stage || "";
      return step.label.startsWith("Moved back") ? t("Moved back to {0}", t(stage)) : t("Moved to {0}", t(stage));
    }
    return t(step.label);
  };
  const stepDetail = step => {
    const d = step.detail || "";
    if (!d) return "";
    if (step.kind === "next_step" && d.startsWith("Due ")) return t("Due {0}", d.slice(4));
    if (step.kind === "applied" && d.startsWith("Recorded ")) return t("Recorded {0}", d.slice(9));
    if (step.kind === "saved" && d.startsWith("Added as ")) return t("Added as {0}", t(d.slice(9)));
    return d; //the person's own words (a note, a resume label) stay as written
  };
  const warningText = w => {
    const m = w.match(/^Marked (\w+), but no applied date is recorded\.$/);
    return m ? t("Marked {0}, but no applied date is recorded.", t(m[1])) : t(w);
  };
  const STAGES = ["Saved", "Applied", "Interviewing", "Offered"];
  const isMilestone = step => ["saved", "applied", "interviewing", "offered", "rejected"].includes(step.kind);
  const openWait = j => j.status !== "Rejected" && j.totals.days_since_last_step > 0 ? j.totals.days_since_last_step : 0;

  const summaryParts = j => {
    const parts = [t("{0} days in all", j.totals.total_days)];
    if (j.totals.days_to_first_response !== null && j.totals.days_to_first_response !== undefined) parts.push(t("{0} days to first response", j.totals.days_to_first_response));
    else if (j.steps.some(s => s.kind === "applied")) parts.push(t("No response yet"));
    const wait = openWait(j);
    if (wait) parts.push(waiting(wait));
    return parts;
  };
  const stageTimes = j => STAGES.filter(s => j.totals.days_in_stage[s] !== undefined).map(s => [s, j.totals.days_in_stage[s]]);

  // --- exports: built here from the response, nothing is sent anywhere ---
  const heading = j => t("Journey: {0} at {1}", j.position_title || t("Unknown position"), j.company_name || t("Unknown company"));
  const asText = j => {
    const lines = [heading(j), `${t("Status")}: ${t(j.status)}`, ""];
    j.steps.forEach((s, i) => {
      const detail = stepDetail(s);
      lines.push(`${isoDay(s.at)}  ${stepLabel(s)}${detail ? ` (${detail})` : ""}${i > 0 ? `  [+${days(s.gap_days)}]` : ""}`);
    });
    const wait = openWait(j);
    if (wait) lines.push(`${isoDay(new Date().toISOString())}  ${waiting(wait)}`);
    lines.push("", summaryParts(j).join(" · "));
    const st = stageTimes(j);
    if (st.length) lines.push(`${t("Time in each stage")}: ${st.map(([s, n]) => `${t(s)} ${days(n)}`).join(", ")}`);
    j.warnings.forEach(w => lines.push(`* ${warningText(w)}`));
    return lines.join("\n") + "\n";
  };
  const mdCell = text => String(text).replace(/\|/g, "\\|").replace(/\r?\n/g, " ");
  const asMarkdown = j => {
    const lines = [`# ${heading(j)}`, "", `**${t("Status")}:** ${t(j.status)}`, "", summaryParts(j).map(p => `- ${p}`).join("\n"), ""];
    lines.push(`| ${t("Date")} | ${t("Step")} | ${t("Since previous step")} | ${t("Detail")} |`, "| --- | --- | --- | --- |");
    j.steps.forEach((s, i) => lines.push(`| ${isoDay(s.at)} | ${mdCell(stepLabel(s))} | ${i > 0 ? days(s.gap_days) : ""} | ${mdCell(stepDetail(s))} |`));
    const st = stageTimes(j);
    if (st.length) lines.push("", `## ${t("Time in each stage")}`, "", ...st.map(([s, n]) => `- ${t(s)}: ${days(n)}`));
    if (j.warnings.length) lines.push("", ...j.warnings.map(w => `> ${warningText(w)}`));
    return lines.join("\n") + "\n";
  };
  //a spreadsheet would run a cell that starts with = + - @ as a formula, so those get a leading apostrophe
  const csvCell = value => {
    let text = String(value ?? "");
    if (/^[\t\r\n]|^\s*[=+\-@＝＋－＠]/u.test(text)) text = "'" + text;
    return '"' + text.replace(/"/g, '""') + '"';
  };
  const asCSV = j => {
    const head = [t("Company"), t("Position"), t("Date"), t("Step"), t("Days since previous step"), t("Detail")].map(csvCell).join(",");
    const rows = j.steps.map((s, i) => [j.company_name, j.position_title, isoDay(s.at), stepLabel(s), i > 0 ? s.gap_days : "", stepDetail(s)].map(csvCell).join(","));
    return [head, ...rows].join("\r\n") + "\r\n";
  };
  const fileStem = j => `Fistbump-Journey-${(j.company_name || "Application").replace(/[^a-z0-9_-]+/gi, "-")}`;
  const download = (filename, content, type) => {
    const url = URL.createObjectURL(new Blob([content], {type}));
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  };

  // --- the timeline drawing ---
  const SPACING = 124, PAD = 56, LINE_Y = 74, HEIGHT = 132;
  const clip = (text, max) => text.length > max ? text.slice(0, max - 1) + "\u2026" : text;
  const tipFor = step => [`${dateOf(step.at)} · ${stepLabel(step)}`, stepDetail(step)].filter(Boolean).join(" — ");

  const timelineSvg = j => {
    const wait = openWait(j);
    const n = j.steps.length;
    const width = PAD * 2 + (n - 1) * SPACING + (wait ? SPACING : 0);
    const x = i => PAD + i * SPACING;
    const kids = [];
    kids.push(svg("line", {class: "jr-rail", x1: x(0), y1: LINE_Y, x2: x(n - 1), y2: LINE_Y}));
    if (wait) {
      kids.push(svg("line", {class: "jr-rail jr-open", x1: x(n - 1), y1: LINE_Y, x2: x(n - 1) + SPACING - 18, y2: LINE_Y}));
      kids.push(svg("text", {class: "jr-gap jr-wait", x: x(n - 1) + SPACING / 2 - 9, y: LINE_Y - 9, "text-anchor": "middle"}, waiting(wait)));
    }
    j.steps.forEach((s, i) => {
      if (i > 0) kids.push(svg("text", {class: "jr-gap", x: (x(i - 1) + x(i)) / 2, y: LINE_Y - 9, "text-anchor": "middle"}, days(s.gap_days)));
    });
    j.steps.forEach((s, i) => {
      const milestone = isMilestone(s);
      kids.push(svg("g", {class: `jr-node jr-${s.kind}${milestone ? " jr-stage" : ""}`, "data-tip": tipFor(s)},
        svg("circle", {cx: x(i), cy: LINE_Y, r: milestone ? 9 : 5}),
        svg("text", {class: "jr-label", x: x(i), y: LINE_Y - 26, "text-anchor": "middle"}, clip(stepLabel(s), 18)),
        svg("text", {class: "jr-date", x: x(i), y: LINE_Y + 28, "text-anchor": "middle"}, dateOf(s.at, false))));
    });
    return svg("svg", {class: "jr-svg", viewBox: `0 0 ${width} ${HEIGHT}`, width, height: HEIGHT, role: "img", "aria-label": t("Application journey timeline with {0} steps. The same steps are in the list view.", n)}, kids);
  };

  const listView = j => el("ol", {class: "jr-list", "aria-label": t("Application journey steps")}, j.steps.map((s, i) =>
    el("li", {class: `jr-item jr-${s.kind}${isMilestone(s) ? " jr-stage" : ""}`},
      i > 0 ? el("span", {class: "jr-item-gap", text: s.gap_days === 0 ? t("Same day") : t("{0} later", days(s.gap_days))}) : null,
      el("span", {class: "jr-item-date", text: dateOf(s.at)}),
      el("b", {class: "jr-item-label", text: stepLabel(s)}),
      stepDetail(s) ? el("span", {class: "jr-item-detail", translate: "no", text: stepDetail(s)}) : null)).concat(
    openWait(j) ? [el("li", {class: "jr-item jr-open"}, el("span", {class: "jr-item-gap", text: waiting(openWait(j))}))] : []));

  const cache = new Map(); //"id:updated_at" -> journey, so a redraw does not refetch
  const modes = new Map(); //application id -> "list" | "timeline"

  const draw = (box, j, key) => {
    const mode = modes.get(key) || "timeline";
    const status = el("span", {class: "jr-status", role: "status"});
    const say = message => { status.textContent = message; };
    const toggle = el("button", {type: "button", class: "tr3-tool jr-toggle", "aria-pressed": String(mode === "list"), onclick: () => { modes.set(key, mode === "list" ? "timeline" : "list"); draw(box, j, key); }},
      mode === "list" ? t("View as timeline") : t("View as list"));
    const copy = el("button", {type: "button", class: "tr3-tool", onclick: async () => {
      try { await navigator.clipboard.writeText(asText(j)); say(t("Copied.")); } catch { say(t("Could not copy.")); }
    }}, t("Copy as text"));
    const md = el("button", {type: "button", class: "tr3-tool", onclick: () => { download(`${fileStem(j)}.md`, asMarkdown(j), "text/markdown;charset=utf-8"); say(t("Downloaded.")); }}, t("Download Markdown"));
    const csv = el("button", {type: "button", class: "tr3-tool", onclick: () => { download(`${fileStem(j)}.csv`, asCSV(j), "text/csv;charset=utf-8"); say(t("Downloaded.")); }}, t("Download CSV"));
    const st = stageTimes(j);
    box.replaceChildren(
      el("div", {class: "jr-head"},
        el("h4", {class: "jr-title", text: t("Application journey")}),
        el("p", {class: "jr-summary", text: summaryParts(j).join(" · ")}),
        el("div", {class: "jr-actions"}, toggle, copy, md, csv, status)),
      el("div", {class: `jr-body ${mode === "list" ? "jr-as-list" : "jr-as-timeline"}`},
        el("div", {class: "jr-scroll", tabindex: "0", role: "group", "aria-label": t("Application journey timeline")}, timelineSvg(j)),
        listView(j)),
      st.length ? el("p", {class: "jr-stages", text: `${t("Time in each stage")}: ${st.map(([s, n]) => `${t(s)} ${days(n)}`).join(" · ")}`}) : null,
      ...j.warnings.map(w => el("p", {class: "jr-warning", text: warningText(w)})));
  };

  //card(application, api) -> an element that loads and draws one application's journey
  const card = (app, api) => {
    const key = String(app.id);
    const box = el("section", {class: "jr-card", "aria-label": t("Application journey")});
    const stamp = `${app.id}:${app.updated_at}`;
    if (cache.has(stamp)) { draw(box, cache.get(stamp), key); return box; }
    box.append(el("span", {class: "tr3-timeline-loading", text: t("Loading journey\u2026")}));
    api.applications.journey(app.id)
      .then(j => { cache.set(stamp, j); draw(box, j, key); })
      .catch(err => box.replaceChildren(el("span", {class: "tr3-timeline-error", text: err.message || t("Could not load the journey.")})));
    return box;
  };

  window.Journey = {card, asText, asMarkdown, asCSV, timelineSvg};
})();

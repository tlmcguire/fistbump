// The Intelligence page: what Fistbump has learned about the person, the numbers behind their search, and
// the automations that run it. Three tabs at #/intelligence/<tab>: Overview (numbers, charts, best matches),
// Taste & skills (what was learned, what the person says outright, skills they have and are learning), and
// Automations (the existing control room, embedded). Everything learned is sealed in the database by the
// backend; this view only shows it and sends the person's corrections back.
window.Intelligence = (() => {
  const api = () => window.FistBumpAPI;
  const TABS = [["overview", "Overview"], ["taste", "Taste & skills"], ["automations", "Automations"]];
  const KIND_LABEL = {skill: "Skill", company: "Company", mode: "Work mode", place: "Place", word: "Word in title"};
  const STATUS_LABEL = {learning: "Learning", want: "Want to learn", practiced: "Practiced"};
  const SVG = "http://www.w3.org/2000/svg";

  const svg = (tag, attrs = {}, ...kids) => {
    const node = document.createElementNS(SVG, tag);
    for (const [key, value] of Object.entries(attrs)) node.setAttribute(key, value);
    node.append(...kids.flat(Infinity).filter(k => k !== null && k !== undefined && k !== false));
    return node;
  };
  const tabFromHash = () => {
    const part = location.hash.replace(/^#\/?/, "").split(/[/?]/)[1];
    return TABS.some(([id]) => id === part) ? part : "overview";
  };
  //The page's CSP blocks style attributes, so sizes go through the CSSOM instead.
  const sized = (node, prop, value) => { node.style.setProperty(prop, value); return node; };
  const money = n => (n >= 1000 ? `$${Math.round(n / 1000)}k` : `$${n}`);
  const percent = n => `${Math.round(n * 100)}%`;
  const shortDay = iso => {
    try {
      return new Date(`${iso}T12:00:00`).toLocaleDateString(window.I18n?.locale?.() || undefined, {month: "short", day: "numeric"});
    } catch {
      return iso;
    }
  };

  function mount(container) {
    const {el, fill} = window.DomHelpers;
    container.classList.add("v3", "int3", "jl3");
    let tab = tabFromHash();
    let data = null;
    let loadSeq = 0;
    let automationsMounted = false;
    let automationsRedraw = null;

    const ink = name => {
      const svgEl = svg("svg", {class: `ink ink-${name}`, "aria-hidden": "true", preserveAspectRatio: "none"}, svg("use", {href: `#ink-${name}`}));
      return svgEl;
    };

    const summary = el("p", {class: "jl3-sum", role: "status"});
    const panes = {};
    const tabButtons = TABS.map(([id, label]) => el("button", {type: "button", role: "tab", id: `int3-tab-${id}`, "data-tab": id, "aria-selected": String(id === tab),
      onclick: () => { location.hash = `#/intelligence/${id}`; }}, label));
    for (const [id] of TABS) panes[id] = el("section", {class: "int3-pane", id: `int3-pane-${id}`, role: "tabpanel", "aria-labelledby": `int3-tab-${id}`, hidden: id !== tab});

    fill(container, el("div", {class: "jl3-scroll"},
      el("div", {class: "jl3-grid"},
        el("header", {class: "jl3-head drag", "data-tauri-drag-region": ""},
          el("h1", {class: "display-xl"}, "Your ", el("span", {class: "underlined"}, "intel", ink("underline"))),
          summary),
        el("div", {class: "jl3-tools"}, el("div", {class: "jl3-tools-row"},
          el("div", {class: "jl3-stages", role: "tablist", "aria-label": "Intel"}, tabButtons))),
        TABS.map(([id]) => panes[id]))));

    // ---------- shared pieces ----------
    const note = el("p", {class: "ink-2 int3-note", role: "status", hidden: true});
    const say = text => { note.hidden = !text; note.textContent = text || ""; };
    const run = async (call, after) => {
      try {
        await api().request(call);
        say("");
        if (after) await after();
        await load();
      } catch (error) {
        say(error.message);
      }
    };
    const card = (title, hint, ...body) => el("section", {class: "paper int3-card"},
      el("header", {class: "int3-card-head"}, el("h2", {text: title}), hint ? el("p", {class: "ink-2", text: hint}) : null), ...body);
    const empty = text => el("p", {class: "ink-2 int3-empty", text});

    // ---------- charts ----------
    const activityChart = weeks => {
      const W = 560, H = 190, left = 30, bottom = 24, top = 10, plotH = H - bottom - top;
      const max = Math.max(4, ...weeks.map(w => Math.max(w.found, w.applied)));
      const step = (W - left) / weeks.length;
      const barW = Math.min(14, step / 2 - 3);
      const y = v => top + plotH - (v / max) * plotH;
      const grid = [0, 0.5, 1].map(f => {
        const value = Math.round(max * f);
        return [svg("line", {class: "int3-grid", x1: left, x2: W, y1: y(value), y2: y(value)}),
          svg("text", {class: "int3-axis", x: left - 6, y: y(value) + 4, "text-anchor": "end"}, String(value))];
      });
      const bars = weeks.map((w, i) => {
        const x = left + i * step + step / 2;
        const tip = `${shortDay(w.start)}: ${w.found} found, ${w.applied} applied`;
        return svg("g", {},
          svg("title", {}, tip),
          w.found ? svg("rect", {class: "int3-bar found", x: x - barW - 1, y: y(w.found), width: barW, height: y(0) - y(w.found), rx: 3}) : null,
          w.applied ? svg("rect", {class: "int3-bar applied", x: x + 1, y: y(w.applied), width: barW, height: y(0) - y(w.applied), rx: 3}) : null,
          i % 2 === weeks.length % 2 ? svg("text", {class: "int3-axis", x, y: H - 6, "text-anchor": "middle"}, shortDay(w.start)) : null);
      });
      return svg("svg", {class: "int3-chart", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": "Jobs found and applications sent, by week"}, grid, bars);
    };
    const hasActivity = weeks => weeks.some(w => w.found || w.applied);

    const bars = (rows, {fill: fillClass = "", total = 0} = {}) => {
      const max = Math.max(1, ...rows.map(r => r.value));
      return el("ul", {class: "int3-bars"}, rows.map(row => el("li", {class: `int3-bar-row ${row.tone || ""}`.trim()},
        el("span", {class: "int3-bar-label", title: row.label}, row.label),
        el("span", {class: "int3-bar-track"}, sized(el("span", {class: `int3-bar-fill ${fillClass}`.trim()}), "width", `${Math.max(3, (row.value / max) * 100)}%`)),
        el("span", {class: "int3-bar-num num"}, row.display ?? String(row.value)),
        row.tag ? el("span", {class: `int3-tag ${row.tone || ""}`.trim(), text: row.tag}) : null)));
    };

    // ---------- Overview ----------
    const kpi = (label, value, sub) => el("div", {class: "paper int3-kpi"},
      el("span", {class: "int3-kpi-label", text: label}), el("b", {class: "int3-kpi-num num", text: value}), sub ? el("span", {class: "ink-2 int3-kpi-sub", text: sub}) : null);

    const matchRow = m => {
      const like = el("button", {type: "button", class: "btn int3-opinion", "aria-pressed": String(m.opinion === 1), title: "Teach Fistbump you want more like this",
        onclick: () => run(() => window.api.intelligence.feedback({job_id: m.job_id, polarity: 1}))}, "More like this");
      const dislike = el("button", {type: "button", class: "btn int3-opinion", "aria-pressed": String(m.opinion === -1), title: "Teach Fistbump to show fewer like this",
        onclick: () => run(() => window.api.intelligence.feedback({job_id: m.job_id, polarity: -1}))}, "Not for me");
      return el("li", {class: "int3-match"},
        el("div", {class: "int3-score", title: `${m.score} of 100 against what has been learned`},
          el("b", {class: "num", text: String(m.score)}),
          el("span", {class: "int3-score-track"}, sized(el("span", {class: m.score >= 50 ? "good" : "low"}), "width", `${m.score}%`))),
        el("button", {type: "button", class: "int3-match-main", onclick: () => window.JobPage?.open(m.job_id), "aria-label": `${m.title} at ${m.company}`},
          el("b", {translate: "no", text: m.title || "Untitled job"}),
          el("span", {class: "ink-2", translate: "no", text: m.company}),
          m.reasons.length ? el("span", {class: "int3-reasons"}, m.reasons.map(r => el("span", {class: r.startsWith("+") ? "int3-why pos" : "int3-why neg", text: r}))) : null),
        el("div", {class: "int3-opinions"}, like, dislike));
    };

    function drawOverview() {
      const s = data.stats;
      const funnelRows = s.funnel.map((f, i) => ({label: f.label, value: f.count,
        display: i && s.funnel[i - 1].count ? `${f.count} · ${percent(f.count / s.funnel[i - 1].count)}` : String(f.count)}));
      const skillRows = s.skills.map(k => ({label: k.name, value: k.jobs, display: `${k.jobs} ${k.jobs === 1 ? "job" : "jobs"}`,
        tone: k.have ? "have" : k.learning ? "learning" : "gap", tag: k.have ? "You have it" : k.learning ? STATUS_LABEL[k.learning] : "Gap"}));
      const modeTotal = s.work_modes.reduce((n, m) => n + m.count, 0);
      const checks = s.schedules
        ? `${s.schedules} scheduled ${s.schedules === 1 ? "search" : "searches"} · ${s.checks} ${s.checks === 1 ? "check" : "checks"} run · ${s.check_finds} new ${s.check_finds === 1 ? "posting" : "postings"} found`
        : "No scheduled searches yet.";
      fill(panes.overview,
        el("div", {class: "int3-kpis"},
          kpi("Saved jobs", String(s.jobs)),
          kpi("Applied", String(s.applied)),
          kpi("Heard back", s.applied ? percent(s.response_rate) : "–", s.applied ? `${s.interviews} interviewing or beyond · ${s.rejected} closed` : "Apply to see this"),
          kpi("Offers", String(s.offers)),
          kpi("Median pay", s.median_pay ? money(s.median_pay) : "–", s.median_pay ? "across saved jobs that list pay" : "No pay listed yet")),
        el("div", {class: "int3-grid2"},
          card("The last 12 weeks", "Jobs you found and applications you sent, by week.",
            hasActivity(s.weeks) ? [activityChart(s.weeks), el("p", {class: "int3-legend"}, el("span", {class: "key found"}), " Found ", el("span", {class: "key applied"}), " Applied")]
              : empty("Nothing yet. Save a job or log an application and it shows up here.")),
          card("Your funnel", "How far saved jobs get.", s.jobs ? bars(funnelRows) : empty("Save a job to start the funnel."))),
        el("div", {class: "int3-grid2"},
          card("What your saved jobs ask for", "Skills by how many saved jobs want them. Green you have, amber you are working on, red is a gap.",
            skillRows.length ? bars(skillRows) : empty("Skills appear once your saved jobs have been read.")),
          el("div", {class: "int3-stack"},
            card("Where the work is", "Work mode across saved jobs.",
              s.work_modes.length ? el("div", {},
                el("div", {class: "int3-stacked", role: "img", "aria-label": s.work_modes.map(m => `${m.label} ${m.count}`).join(", ")},
                  s.work_modes.map((m, i) => sized(el("span", {class: `seg s${i % 5}`, title: `${m.label}: ${m.count}`}), "flex", String(m.count)))),
                el("ul", {class: "int3-legend-list"}, s.work_modes.map((m, i) => el("li", {}, el("span", {class: `dot s${i % 5}`}), ` ${m.label}`, el("span", {class: "ink-2 num", text: ` ${m.count} · ${percent(m.count / modeTotal)}`})))))
                : empty("No work modes recorded yet.")),
            card("Your automations at work", checks,
              el("div", {class: "ask-actions"}, el("button", {type: "button", class: "btn", onclick: () => { location.hash = "#/intelligence/automations"; }}, "Manage automations"))))),
        card("Best matches waiting for you", data.signals
          ? "Saved jobs you have not applied to, ranked by what has been learned about your taste."
          : "Ranked by what has been learned about your taste. Nothing is learned yet, so everything starts level.",
          data.matches.length ? el("ul", {class: "int3-matches"}, data.matches.map(matchRow))
            : empty("No untouched saved jobs. Find some in Search and they will be ranked here.")));
    }

    // ---------- Taste & skills ----------
    const affinityList = (list, tone, emptyText) => list.length ? el("ul", {class: "int3-affinities"}, list.map(a => {
      const max = Math.max(...list.map(x => Math.abs(x.weight)));
      return el("li", {title: `Seen in ${a.count} ${a.count === 1 ? "place" : "places"}`},
        el("span", {class: "int3-kind", text: KIND_LABEL[a.kind] || a.kind}),
        el("b", {translate: "no", text: a.label}),
        el("span", {class: "int3-bar-track"}, sized(el("span", {class: `int3-bar-fill ${tone}`}), "width", `${Math.max(6, (Math.abs(a.weight) / max) * 100)}%`)));
    })) : empty(emptyText);

    const addPreference = () => {
      const kind = el("select", {id: "int3-pref-kind", "aria-label": "What it is about"}, Object.entries(KIND_LABEL).map(([value, text]) => el("option", {value, text})));
      const value = el("input", {type: "text", id: "int3-pref-value", maxlength: 80, placeholder: "Python, remote, a company…", "aria-label": "What you like or dislike", autocomplete: "off"});
      const reason = el("input", {type: "text", id: "int3-pref-note", maxlength: 200, placeholder: "Why (optional)", "aria-label": "Why", autocomplete: "off"});
      const submit = polarity => async () => {
        if (!value.value.trim()) { say("Say what it is first."); value.focus(); return; }
        await run(() => window.api.intelligence.putPreference({kind: kind.value, value: value.value, polarity, note: reason.value}),
          () => { value.value = ""; reason.value = ""; });
      };
      const form = el("form", {class: "int3-form pref", onsubmit: event => { event.preventDefault(); submit(1)(); }},
        kind, value, reason,
        el("button", {type: "button", class: "btn", id: "int3-pref-like", onclick: submit(1)}, "I like this"),
        el("button", {type: "button", class: "btn", id: "int3-pref-dislike", onclick: submit(-1)}, "I dislike this"));
      return form;
    };

    const skillForm = () => {
      const name = el("input", {type: "text", id: "int3-skill-name", maxlength: 80, placeholder: "A skill you are building", "aria-label": "Skill name", autocomplete: "off"});
      const status = el("select", {id: "int3-skill-status", "aria-label": "Status"}, Object.entries(STATUS_LABEL).map(([v, t]) => el("option", {value: v, text: t})));
      const add = async () => {
        if (!name.value.trim()) { say("Name the skill first."); name.focus(); return; }
        await run(() => window.api.intelligence.putSkill({name: name.value, status: status.value}), () => { name.value = ""; });
      };
      return el("form", {class: "int3-form", onsubmit: event => { event.preventDefault(); add(); }}, name, status, el("button", {type: "submit", class: "btn btn-mark", id: "int3-skill-add"}, "Add"));
    };

    const trackedRow = t => {
      const status = el("select", {"aria-label": `Status of ${t.name}`, onchange: () => run(() => window.api.intelligence.putSkill({name: t.name, status: status.value, note: t.note}))},
        Object.entries(STATUS_LABEL).map(([v, text]) => el("option", {value: v, text})));
      status.value = t.status;
      return el("li", {class: "int3-row"},
        el("div", {class: "int3-row-main"}, el("b", {translate: "no", text: t.name}), t.note ? el("span", {class: "ink-2", text: t.note}) : null),
        status,
        el("button", {type: "button", class: "btn btn-text", "aria-label": `Stop tracking ${t.name}`, onclick: () => run(() => window.api.intelligence.deleteSkill(t.id))}, "Remove"));
    };

    const preferenceRow = p => el("li", {class: "int3-row"},
      el("span", {class: `int3-pol ${p.polarity > 0 ? "pos" : "neg"}`, text: p.polarity > 0 ? "Like" : "Dislike"}),
      el("div", {class: "int3-row-main"}, el("b", {translate: "no", text: p.value}), el("span", {class: "ink-2", text: [KIND_LABEL[p.kind], p.note].filter(Boolean).join(" · ")})),
      el("button", {type: "button", class: "btn btn-text", "aria-label": `Forget that you ${p.polarity > 0 ? "like" : "dislike"} ${p.value}`, onclick: () => run(() => window.api.intelligence.deletePreference(p.id))}, "Remove"));

    function drawTaste() {
      const trackedNames = new Set(data.tracked.map(t => t.name.toLowerCase()));
      const gaps = data.gaps.filter(g => !trackedNames.has(g.name.toLowerCase()));
      const forget = el("button", {type: "button", class: "btn btn-danger", id: "int3-forget", onclick: async () => {
        if (!await window.UI.ask("Forget everything Fistbump has learned, plus the skills and preferences you added here? Your jobs, applications and resume are not touched.", {confirm: "Forget it all", danger: true, title: "Forget what was learned"})) return;
        await run(() => window.api.intelligence.forget());
      }}, "Forget everything");
      const learning = el("input", {type: "checkbox", id: "int3-learning", checked: data.learning,
        onchange: () => run(() => window.api.intelligence.setLearning(learning.checked))});
      fill(panes.taste,
        card("What Fistbump has noticed", "From the jobs you save, apply to and throw away. Longer bars pull harder.",
          el("div", {class: "int3-two"},
            el("div", {}, el("h3", {text: "Pulls you toward"}), affinityList(data.likes, "pos", "Nothing yet. Save and apply to a few jobs.")),
            el("div", {}, el("h3", {text: "Pushes you away"}), affinityList(data.dislikes, "neg", "Nothing yet. Trash a job you do not want and it shows here.")))),
        card("Tell it directly", "Say what you like or dislike. It counts for more than anything Fistbump works out alone.",
          addPreference(),
          data.preferences.length ? el("ul", {class: "int3-rows"}, data.preferences.map(preferenceRow)) : null),
        el("div", {class: "int3-grid2"},
          card("Skills you are building", "Beyond what your resume lists.",
            skillForm(),
            data.tracked.length ? el("ul", {class: "int3-rows"}, data.tracked.map(trackedRow)) : empty("Add a skill you are learning or want to learn."),
            data.have.length ? el("div", {class: "int3-have"}, el("h3", {text: "Already on your resume"}),
              el("p", {class: "int3-chips"}, data.have.map(s => el("span", {class: "chip", translate: "no", text: s})))) : null),
          card("Gaps worth closing", "Skills your saved jobs keep asking for that are not on your resume.",
            gaps.length ? el("ul", {class: "int3-rows"}, gaps.map(g => el("li", {class: "int3-row"},
              el("div", {class: "int3-row-main"}, el("b", {translate: "no", text: g.name}), el("span", {class: "ink-2", text: `Asked for by ${g.jobs} saved ${g.jobs === 1 ? "job" : "jobs"}`})),
              el("button", {type: "button", class: "btn", onclick: () => run(() => window.api.intelligence.putSkill({name: g.name, status: "learning"}))}, "Start learning"))))
              : empty(data.stats.skills.length ? "No gaps. Your resume covers what your saved jobs ask for." : "Gaps appear once your saved jobs have been read."))),
        card("Privacy and memory", null,
          el("p", {class: "int3-privacy"}, el("span", {class: "int3-lock", "aria-hidden": "true"}, "●"),
            el("b", {text: " Sealed on this computer. "}),
            data.key_source === "keychain" ? "What was learned is encrypted in the database with a key held in your system keychain."
              : data.key_source === "file" ? "What was learned is encrypted in the database. The system keychain was not available, so the key sits in a file in your data folder."
              : "What was learned is encrypted in the database, with a key that lasts only while Fistbump is open."),
          el("label", {class: "auto-toggle"}, learning, el("span", {text: "Keep learning from what I save, apply to and discard"})),
          el("h3", {text: "Context for your on-device model"}),
          el("p", {class: "ink-2", text: "A plain-text note built from this page. It is a preview: it is not sent to any model yet, and it never leaves this computer."}),
          data.brief ? el("pre", {class: "int3-brief", id: "int3-brief", text: data.brief}) : empty("Nothing to say yet."),
          el("div", {class: "ask-actions"}, forget)));
    }

    // ---------- Automations ----------
    function drawAutomations() {
      if (automationsMounted) return;
      automationsMounted = true;
      panes.automations.classList.add("int3-embedded");
      automationsRedraw = window.Automations.mount(panes.automations);
    }

    // ---------- locked / failed ----------
    function drawProblem(error) {
      const locked = error.code === "intelligence_locked";
      const body = [
        el("p", {text: locked ? "What was learned was sealed with a key this copy of Fistbump no longer has, so it cannot be read. This can happen after a reinstall or a keychain reset. Your jobs and resume are fine."
          : error.message}),
        locked ? el("div", {class: "ask-actions"}, el("button", {type: "button", class: "btn btn-danger", onclick: async () => {
          if (!await window.UI.ask("Erase the unreadable intel data and start fresh? Your jobs, applications and resume are not touched.", {confirm: "Erase and start fresh", danger: true, title: "Reset intel"})) return;
          await run(() => window.api.intelligence.forget());
        }}, "Erase and start fresh")) : null,
      ];
      for (const id of ["overview", "taste"]) fill(panes[id], card(locked ? "The intel data is locked" : "Something went wrong", null, ...body));
    }

    function drawSummary() {
      if (!data) { summary.textContent = ""; return; }
      const parts = [data.signals ? `Learned from ${data.signals} ${data.signals === 1 ? "signal" : "signals"}` : "Nothing learned yet",
        data.learning ? "learning is on" : "learning is paused"];
      summary.replaceChildren(el("b", {text: parts[0]}), ` · ${parts[1]} · sealed on this computer`);
    }

    function select(next) {
      tab = next;
      for (const button of tabButtons) button.setAttribute("aria-selected", String(button.dataset.tab === tab));
      for (const [id] of TABS) panes[id].hidden = id !== tab;
      if (tab === "automations") drawAutomations();
      note.remove();
      if (tab !== "automations") panes[tab].prepend(note);
    }

    function draw() {
      drawSummary();
      if (data) { drawOverview(); drawTaste(); }
      select(tab);
    }

    async function load() {
      const mine = ++loadSeq;
      try {
        const result = await api().request(() => window.api.intelligence.get());
        if (mine !== loadSeq) return;
        data = result;
        draw();
      } catch (error) {
        if (mine !== loadSeq) return;
        data = null;
        drawSummary();
        drawProblem({code: error.code, message: error.message});
        select(tab);
      }
    }

    window.addEventListener("hashchange", () => {
      if (container.hidden || !location.hash.startsWith("#/intelligence")) return;
      const next = tabFromHash();
      if (next !== tab) select(next);
    });
    //a finished scheduled check changes the numbers
    window.addEventListener("fistbump:events", event => {
      const name = event.detail?.name;
      if ((name === "saved-search-run" || name === "state") && !container.hidden) load();
    });
    window.addEventListener("fistbump:applications", () => { if (!container.hidden) load(); });

    select(tab);
    load();
    //shown again: the tab may have changed, and both the numbers and the embedded automations are read again
    return () => { select(tabFromHash()); if (tab === "automations") automationsRedraw?.(); return load(); };
  }

  return {mount};
})();

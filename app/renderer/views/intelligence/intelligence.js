// The Intel page: what Fistbump has learned about the person, the numbers behind their search, and the
// automations that run it. Four tabs at #/intelligence/<tab>: Overview (this week, numbers, charts, best matches),
// Taste & skills (what was learned and why, what the person says outright, skills, backup), Career (what keeps
// the app useful after the search: wins, pay check, review packet; see career.js) and Automations (the existing
// control room, embedded). Everything learned is sealed in the database by the
// backend; this view only shows it and sends the person's corrections back.
window.Intelligence = (() => {
  const api = () => window.FistBumpAPI;
  const TABS = [["overview", "Overview"], ["taste", "Taste & skills"], ["career", "Career"], ["automations", "Automations"]];
  const KIND_LABEL = {skill: "Skill", company: "Company", mode: "Work mode", place: "Place", word: "Word in title"};
  const STATUS_LABEL = {learning: "Learning", want: "Want to learn", practiced: "Practiced"};
  const EVIDENCE = {saved: "saved", applied: "applied", interviewing: "interviewed", offered: "offered", rejected: "rejected", trashed: "trashed", like: "liked", dislike: "disliked"};
  const evidenceText = a => {
    const parts = Object.entries(a.evidence || {}).map(([kind, n]) => `${EVIDENCE[kind] || kind} ${n}`);
    return parts.length ? parts.join(" · ") : "what you told it";
  };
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
    let drawn = false; //first paint arrives in order; later redraws do not replay it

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
          el("div", {class: "int3-head-row"},
            el("div", {class: "int3-head-text"},
              el("h1", {class: "display-xl"}, "Your ", el("span", {class: "underlined"}, "intel", ink("underline"))),
              summary),
            el("div", {class: "int3-pico-scene"},
              el("div", {class: "bubble tail-right int3-pico-bubble"},
                el("p", {},
                  el("b", {text: "Hi, I'm Pico"}), ", your personal intel companion! I learn what you like and what you pass on, so every job search gets a little sharper. Everything stays private, right here on your machine.")),
              el("img", {class: "mascot int3-pico", src: "views/graphics/mascots/14-writing.png", alt: "Pico, the Personal Intel Companion"})))),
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
    // "I have this" — the resume is what counts as "have" everywhere else, so the skill goes there.
    const claimSkill = async name => {
      const current = await api().request(() => window.api.resume.get());
      const profile = current?.profile || {};
      const skills = [...(profile.skills || [])];
      if (!skills.some(s => String(s).trim().toLowerCase() === name.toLowerCase())) skills.push(name);
      await api().request(() => window.api.resume.putProfile({...profile, skills}));
    };
    // Undo a claim: back to where it was — off the profile's skills, or untracked and red again.
    const unclaimSkill = async name => {
      const current = await api().request(() => window.api.resume.get());
      const profile = current?.profile || {};
      const skills = (profile.skills || []).filter(s => String(s).trim().toLowerCase() !== name.toLowerCase());
      await api().request(() => window.api.resume.putProfile({...profile, skills}));
    };
    const untrackSkill = async name => {
      const tracked = (data?.tracked || []).find(t => String(t.name).trim().toLowerCase() === name.toLowerCase());
      if (tracked) await api().request(() => window.api.intelligence.deleteSkill(tracked.id));
    };
    const card = (title, hint, ...body) => el("section", {class: "paper int3-card"},
      el("header", {class: "int3-card-head"}, el("h2", {text: title}), hint ? el("p", {class: "ink-2", text: hint}) : null), ...body);
    const empty = text => el("p", {class: "ink-2 int3-empty", text});
    //what the Career tab (career.js) needs from this page
    const ui = {el, card, empty, run, say, api, get data() { return data; }};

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

    //median pay of the postings that arrived each week; a week with none is left out of the line
    const payChart = points => {
      const W = 560, H = 170, left = 44, bottom = 24, top = 12, plotH = H - bottom - top;
      const have = points.map((p, i) => ({...p, i})).filter(p => p.median > 0);
      const lo = Math.min(...have.map(p => p.median)), hi = Math.max(...have.map(p => p.median));
      const pad = Math.max(1000, (hi - lo) * 0.2), min = Math.max(0, lo - pad), max = hi + pad;
      const step = (W - left - 8) / Math.max(1, points.length - 1);
      const x = i => left + i * step, y = v => top + plotH - ((v - min) / (max - min)) * plotH;
      const grid = [min, (min + max) / 2, max].map(v => [svg("line", {class: "int3-grid", x1: left, x2: W, y1: y(v), y2: y(v)}),
        svg("text", {class: "int3-axis", x: left - 6, y: y(v) + 4, "text-anchor": "end"}, money(Math.round(v / 1000) * 1000))]);
      const path = have.map((p, k) => `${k ? "L" : "M"}${x(p.i).toFixed(1)} ${y(p.median).toFixed(1)}`).join(" ");
      return svg("svg", {class: "int3-chart", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": "Median pay listed by postings, by week"}, grid,
        svg("path", {class: "int3-line", d: path}),
        have.map(p => svg("circle", {class: "int3-dot", cx: x(p.i), cy: y(p.median), r: 3.5}, svg("title", {}, `${shortDay(p.start)}: ${money(p.median)} median from ${p.n} ${p.n === 1 ? "posting" : "postings"}`))),
        points.map((p, i) => i % 3 === 0 ? svg("text", {class: "int3-axis", x: x(i), y: H - 6, "text-anchor": "middle"}, shortDay(p.start)) : null));
    };

    // red gap chips are clickable. The chip opens a two-choice menu — "I have this" puts
    // the skill on the resume (what counts as "have"), "I am working on this" tracks it as Learning.
    const tagMenu = row => {
      const menu = el("span", {class: "int3-tag-menu", role: "menu", hidden: true},
        row.menu.map(item => el("button", {type: "button", class: "btn int3-tag-choice", role: "menuitem", title: item.title || item.label,
          onclick: async () => { menu.hidden = true; await run(item.call); }}, item.label)));
      const chip = el("button", {type: "button", class: `int3-tag ${row.tone || ""}`.trim(), "aria-haspopup": "menu", "aria-expanded": "false",
        "aria-label": row.menuLabel || row.tag,
        onclick: () => { menu.hidden = !menu.hidden; chip.setAttribute("aria-expanded", String(!menu.hidden)); }}, row.tag);
      return el("span", {class: "int3-tag-cell"}, chip, menu);
    };
    const bars = (rows, {fill: fillClass = "", total = 0} = {}) => {
      const max = Math.max(1, ...rows.map(r => r.value));
      return el("ul", {class: "int3-bars"}, rows.map(row => el("li", {class: `int3-bar-row ${row.tone || ""}`.trim()},
        el("span", {class: "int3-bar-label", title: row.label}, row.label),
        el("span", {class: "int3-bar-track"}, sized(el("span", {class: `int3-bar-fill ${fillClass}`.trim()}), "width", `${Math.max(3, (row.value / max) * 100)}%`)),
        el("span", {class: "int3-bar-num num"}, row.display ?? String(row.value)),
        row.tag ? (row.menu ? tagMenu(row) : el("span", {class: `int3-tag ${row.tone || ""}`.trim(), text: row.tag})) : null)));
    };

    // ---------- Overview ----------
    const kpi = (label, value, sub, count) => { const num = el("b", {class: "int3-kpi-num num", text: value});
      if (count) window.UI?.stat?.(num, count[0], count[1], count[2] || "");
      return el("div", {class: "paper int3-kpi"},
      el("span", {class: "int3-kpi-label", text: label}), num,
      sub ? (typeof sub === "string" ? el("span", {class: "ink-2 int3-kpi-sub", text: sub}) : sub) : null); };

    const matchRow = m => {
      const like = el("button", {type: "button", class: "btn int3-opinion", "aria-pressed": String(m.opinion === 1), title: "Teach Fistbump you want more like this",
        onclick: () => run(() => window.api.intelligence.feedback({job_id: m.job_id, polarity: 1}))}, "More like this");
      const dislike = el("button", {type: "button", class: "btn int3-opinion", "aria-pressed": String(m.opinion === -1), title: "Teach Fistbump to show fewer like this",
        onclick: () => run(() => window.api.intelligence.feedback({job_id: m.job_id, polarity: -1}))}, "Not for me");
      const why = el("p", {class: "int3-why-text ink-2", role: "status", hidden: true});
      const explain = el("button", {type: "button", class: "btn btn-text int3-explain", onclick: async () => {
        if (!why.hidden) { why.hidden = true; return; }
        try {
          const result = await api().request(() => window.api.intelligence.explain(m.job_id));
          why.textContent = result.text;
          why.hidden = false;
        } catch (error) {
          say(error.message);
        }
      }}, "Why?");
      return el("li", {class: "int3-match"},
        el("div", {class: "int3-score", title: `${m.score} of 100 against what has been learned`},
          el("b", {class: "num", text: String(m.score)}),
          el("span", {class: "int3-score-track"}, sized(el("span", {class: m.score >= 50 ? "good" : "low"}), "width", `${m.score}%`))),
        el("button", {type: "button", class: "int3-match-main", onclick: () => window.JobPage?.open(m.job_id), "aria-label": `${m.title} at ${m.company}`},
          el("b", {translate: "no", text: m.title || "Untitled job"}),
          el("span", {class: "ink-2", translate: "no", text: m.company}),
          m.reasons.length ? el("span", {class: "int3-reasons"}, m.reasons.map(r => el("span", {class: r.startsWith("+") ? "int3-why pos" : "int3-why neg", text: r}))) : null),
        el("div", {class: "int3-opinions"}, explain, like, dislike),
        why);
    };

    // missing skills by the month each tracked job was saved; hidden until there is something to show
    function trendCard() {
      const host = el("div", {class: "int3-trend"});
      window.api.applications?.stats?.().then(stats => {
        const {months, skills} = window.SkillTrend.rows(stats?.skill_trend);
        if (!skills.length) return;
        fill(host, card("Skill gaps over time", "Tracked jobs asking for skills your resume does not show, by the month you saved them.",
          el("table", {class: "tr3-table"},
            el("thead", {}, el("tr", {}, el("th", {scope: "col", text: "Skill"}), months.map(m => el("th", {scope: "col", class: "num", text: m})))),
            el("tbody", {}, skills.map(s => el("tr", {}, el("th", {scope: "row", translate: "no", text: s.name}),
              s.counts.map(n => el("td", {class: "num", text: String(n)}))))))));
      }).catch(() => {});
      return host;
    }

    function drawOverview() {
      const s = data.stats;
      const funnelRows = s.funnel.map((f, i) => ({label: f.label, value: f.count,
        display: i && s.funnel[i - 1].count ? `${f.count} · ${percent(f.count / s.funnel[i - 1].count)}` : String(f.count)}));
      const skillRows = s.skills.map(k => {
        // Every chip opens a menu: resolve a red gap, or undo a claim back to where it was.
        const menu = k.have ? [{label: "Remove from resume", title: "Takes the skill off your resume, back to a gap", call: () => unclaimSkill(k.name)}]
          : k.learning ? [{label: "Undo", title: "Stops tracking it, back to a gap", call: () => untrackSkill(k.name)}]
          : [{label: "I have this", title: "Adds it to your resume, so matches count it", call: () => claimSkill(k.name)},
             {label: "I am working on this", title: "Tracks it as Learning under Skills", call: () => window.api.intelligence.putSkill({name: k.name, status: "learning"})}];
        return {label: k.name, value: k.jobs, display: `${k.jobs} ${k.jobs === 1 ? "job" : "jobs"}`,
          tone: k.have ? "have" : k.learning ? "learning" : "gap", tag: k.have ? "You have it" : k.learning ? STATUS_LABEL[k.learning] : "Gap",
          menuLabel: k.have || k.learning ? `Change the status of ${k.name}` : `Resolve the gap for ${k.name}`, menu};
      });
      const modeTotal = s.work_modes.reduce((n, m) => n + m.count, 0);
      const checks = s.schedules
        ? `${s.schedules} scheduled ${s.schedules === 1 ? "search" : "searches"} · ${s.checks} ${s.checks === 1 ? "check" : "checks"} run · ${s.check_finds} new ${s.check_finds === 1 ? "posting" : "postings"} found`
        : "No scheduled searches yet.";
      const d = data.digest, h = data.health;
      const digestStats = [];
      const digest = d.new_jobs || d.applied || d.wins ? card("This week", `Since ${shortDay(d.since)}`,
        el("div", {class: "int3-digest", id: "int3-digest"},
          [[d.new_jobs, "new job", "new jobs"], [d.new_likely, "looks like your type", "look like your type"], [d.applied, "applied", "applied"], [d.wins, "win logged", "wins logged"]].map(([n, one, many], i) => {
            const b = el("b", {class: "num", text: String(n)});
            digestStats.push([b, n, `int3-digest:${i}`]);
            return el("div", {}, b, el("span", {class: "ink-2", text: n === 1 ? one : many}));
          })),
        d.top_job_id ? el("button", {type: "button", class: "btn", onclick: () => window.JobPage?.open(d.top_job_id)}, `Best new one: ${d.top_title} at ${d.top_company} (${d.top_score})`) : null) : null;
      //the four counts rise to their value once; a later redraw stays still unless a count moved
      for (const [b, n, key] of digestStats) window.UI?.stat?.(b, n, key);
      const trend = s.pay_trend.filter(p => p.median > 0);
      const healthRows = rows => rows.filter(r => r.applied).map(r => ({label: r.name, value: Math.round(r.rate * 100), display: `${r.replied} of ${r.applied} · ${percent(r.rate)}`}));
      const sourceRows = healthRows(h.sources), familyRows = healthRows(h.families);
      const leverage = data.career.landed ? window.IntelCareer.leverageCard(ui, "int3-leverage-overview") : null;
      fill(panes.overview,
        leverage,
        digest,
        el("div", {class: "int3-kpis"},
          kpi("Saved jobs", String(s.jobs), null, [s.jobs, "intel:kpi-jobs"]),
          kpi("Applied", String(s.applied), null, [s.applied, "intel:kpi-applied"]),
          kpi("Heard back", s.applied ? percent(s.response_rate) : "–", s.applied ? `${s.interviews} interviewing or beyond · ${s.rejected} closed` : "Apply to see this", s.applied ? [Math.round(s.response_rate * 100), "intel:kpi-rate", "%"] : null),
          kpi("Offers", String(s.offers), null, [s.offers, "intel:kpi-offers"]),
          kpi("Median pay", s.median_pay ? money(s.median_pay) : "–", s.median_pay ? "across saved jobs that list pay"
            : el("button", {type: "button", class: "btn int3-kpi-cta", text: "Add pay to a job",
              onclick: async () => {
                const jobs = await window.FistBumpAPI.jobs.list("").catch(() => []);
                const first = (Array.isArray(jobs) ? jobs : jobs?.jobs || [])[0];
                if (first) window.JobPage?.open(first.id); else window.App.go("list");
              }}))),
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
        el("div", {class: "int3-grid2"},
          card("What jobs pay lately", "Median salary listed by the postings that arrived each week.",
            trend.length >= 2 ? [payChart(s.pay_trend), el("p", {class: "ink-2 int3-legend"}, "Weeks with no listed salary are skipped.")]
              : empty("Needs postings that list a salary across at least two weeks.")),
          card("What gets answered", h.replies ? `Replies take about ${Math.max(1, Math.round(h.reply_days))} ${Math.round(h.reply_days) <= 1 ? "day" : "days"} (from ${h.replies} ${h.replies === 1 ? "answer" : "answers"}). Share of applications that moved past Applied.`
            : "Share of applications that moved past Applied. Reply times show once an application has an answer.",
            sourceRows.length ? [el("h3", {text: "By source"}), bars(sourceRows, {fill: "pos"}), familyRows.length ? [el("h3", {text: "By kind of role"}), bars(familyRows, {fill: "pos"})] : null]
              : empty("Apply to a few jobs and see which searches get answers."))),
        card("Best matches waiting for you", data.signals
          ? "Saved jobs you have not applied to, ranked by what has been learned about your taste."
          : "Ranked by what has been learned about your taste. Nothing is learned yet, so everything starts level.",
          data.matches.length ? el("ul", {class: "int3-matches"}, data.matches.map(matchRow))
            : empty("No untouched saved jobs. Find some in Search and they will be ranked here.")));
    }

    // ---------- Taste & skills ----------
    const affinityList = (list, tone, emptyText) => list.length ? el("ul", {class: "int3-affinities"}, list.map(a => {
      const max = Math.max(...list.map(x => Math.abs(x.weight)));
      const stated = !a.evidence || !Object.keys(a.evidence).length;
      return el("li", {title: `Seen in ${a.count} ${a.count === 1 ? "place" : "places"}${a.last ? `, last ${shortDay(a.last)}` : ""}`},
        el("span", {class: "int3-kind", text: KIND_LABEL[a.kind] || a.kind}),
        el("b", {translate: "no", text: a.label}),
        el("span", {class: "int3-bar-track"}, sized(el("span", {class: `int3-bar-fill ${tone}`}), "width", `${Math.max(6, (Math.abs(a.weight) / max) * 100)}%`)),
        el("span", {class: "int3-evidence ink-2", text: `Based on: ${evidenceText(a)}`}),
        stated ? null : el("button", {type: "button", class: "btn btn-text int3-ignore", "data-trait": a.label, title: "Stop learning from this. What you say directly still counts.",
          "aria-label": `Ignore ${a.label}`, onclick: () => run(() => window.api.intelligence.putMute({kind: a.kind, label: a.label}))}, "Ignore"));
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
      const since = el("input", {type: "date", id: "int3-skill-since", "aria-label": "Started on", title: "When you started on it (optional)"});
      const atWork = el("input", {type: "checkbox", id: "int3-skill-work"});
      const add = async () => {
        if (!name.value.trim()) { say("Name the skill first."); name.focus(); return; }
        await run(() => window.api.intelligence.putSkill({name: name.value, status: status.value, since: since.value, at_work: atWork.checked}), () => { name.value = ""; since.value = ""; atWork.checked = false; });
      };
      return el("form", {class: "int3-form", onsubmit: event => { event.preventDefault(); add(); }}, name, status, since,
        el("label", {class: "int3-check"}, atWork, el("span", {text: "Use it at work"})),
        el("button", {type: "submit", class: "btn btn-mark", id: "int3-skill-add"}, "Add"));
    };

    const trackedRow = t => {
      const status = el("select", {"aria-label": `Status of ${t.name}`, onchange: () => run(() => window.api.intelligence.putSkill({name: t.name, status: status.value, note: t.note, since: t.since, at_work: t.at_work}))},
        Object.entries(STATUS_LABEL).map(([v, text]) => el("option", {value: v, text})));
      status.value = t.status;
      return el("li", {class: "int3-row"},
        el("div", {class: "int3-row-main"}, el("b", {translate: "no", text: t.name}),
          el("span", {class: "ink-2", text: [t.since ? `Since ${shortDay(t.since)}` : "", t.at_work ? "used at work" : "", t.note].filter(Boolean).join(" · ")})),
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
      const tailor = el("input", {type: "checkbox", id: "int3-tailor", checked: data.tailor,
        onchange: () => run(() => window.api.settings.put({"intelligence.tailor": tailor.checked ? "on" : "off"}))});
      const dr = data.drift;
      const drift = dr.rising.length || dr.fading.length ? card("Your taste may be shifting", "Compared with the months before, over the last 45 days.",
        el("p", {id: "int3-drift", text: [dr.rising.length ? `You are leaning toward ${dr.rising.join(", ")}.` : "", dr.fading.length ? `You are moving away from ${dr.fading.join(", ")}.` : ""].filter(Boolean).join(" ")}),
        el("p", {class: "ink-2", text: "Recent choices already count for more than old ones, so this updates by itself. Ignore a trait below if it is wrong."})) : null;
      const passPhrase = p => `${p.kind === "mode" ? `${p.label} roles` : p.kind === "place" ? `jobs in ${p.label}` : `jobs asking for ${p.label}`}`;
      const passes = data.passes.length ? card("You often pass on", "Traits you throw away far more than you keep. Say so outright if it is a rule.",
        el("ul", {class: "int3-rows", id: "int3-passes"}, data.passes.map(p => el("li", {class: "int3-row"},
          el("div", {class: "int3-row-main"}, el("b", {translate: "no", text: `${p.trashed} of ${p.total} ${passPhrase(p)}`}), el("span", {class: "ink-2", text: `You trashed ${percent(p.trashed / p.total)} of them`})),
          el("button", {type: "button", class: "btn", onclick: () => run(() => window.api.intelligence.putPreference({kind: p.kind, value: p.label, polarity: -1}))}, "Make it a dislike"),
          el("button", {type: "button", class: "btn btn-text", onclick: () => run(() => window.api.intelligence.putMute({kind: p.kind, label: p.label}))}, "Ignore"))))) : null;
      const muted = data.muted.length ? card("Ignored on purpose", "Fistbump no longer learns from these. What you say directly still counts.",
        el("ul", {class: "int3-rows", id: "int3-muted"}, data.muted.map(m => el("li", {class: "int3-row"},
          el("div", {class: "int3-row-main"}, el("b", {translate: "no", text: m.label}), el("span", {class: "ink-2", text: KIND_LABEL[m.kind] || m.kind})),
          el("button", {type: "button", class: "btn", onclick: () => run(() => window.api.intelligence.deleteMute(m.id))}, "Learn again"))))) : null;
      fill(panes.taste,
        drift,
        card("What Fistbump has noticed", "From the jobs you save, apply to and throw away. Longer bars pull harder.",
          el("div", {class: "int3-two"},
            el("div", {}, el("h3", {text: "Pulls you toward"}), affinityList(data.likes, "pos", "Nothing yet. Save and apply to a few jobs.")),
            el("div", {}, el("h3", {text: "Pushes you away"}), affinityList(data.dislikes, "neg", "Nothing yet. Trash a job you do not want and it shows here.")))),
        passes,
        muted,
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
        trendCard(),
        card("Privacy and memory", null,
          el("p", {class: "int3-privacy"}, el("span", {class: "int3-lock", "aria-hidden": "true"}, "●"),
            el("b", {text: " Sealed on this computer. "}),
            data.key_source === "keychain" ? "What was learned is encrypted in the database with a key held in your system keychain."
              : data.key_source === "file" ? "What was learned is encrypted in the database. The system keychain was not available, so the key sits in a file in your data folder."
              : "What was learned is encrypted in the database, with a key that lasts only while Fistbump is open."),
          el("label", {class: "auto-toggle"}, learning, el("span", {text: "Keep learning from what I save, apply to and discard"})),
          el("h3", {text: "Context for your on-device model"}),
          el("p", {class: "ink-2", text: "When your on-device model tailors your resume it reads a short version of this, so it knows what to emphasize. It never goes to a remote provider, even if you use one."}),
          el("label", {class: "auto-toggle"}, tailor, el("span", {text: "Let my on-device model read this when it tailors"})),
          data.brief ? el("pre", {class: "int3-brief", id: "int3-brief", text: data.brief}) : empty("Nothing to say yet."),
          el("div", {class: "ask-actions"}, forget)),
        backupCard());
    }

    // ---------- backup ----------
    //A backup is sealed under a passphrase the person picks, so it opens on a new computer or after a keychain reset.
    const toBase64 = bytes => { let text = ""; for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000)); return btoa(text); };
    const fromBase64 = text => Uint8Array.from(atob(text), c => c.charCodeAt(0));
    function backupCard() {
      const pass = el("input", {type: "password", id: "int3-backup-pass", autocomplete: "off", placeholder: "Passphrase (8 or more characters)", "aria-label": "Backup passphrase", minlength: 8});
      const file = el("input", {type: "file", id: "int3-backup-file", accept: ".backup,application/octet-stream", "aria-label": "Backup file", hidden: true});
      const need = () => { if (pass.value.length < 8) { say("Choose a passphrase of at least 8 characters first."); pass.focus(); return false; } return true; };
      const exportIt = async () => {
        if (!need()) return;
        try {
          const result = await api().request(() => window.api.intelligence.exportBackup({passphrase: pass.value}));
          const link = Object.assign(document.createElement("a"), {href: URL.createObjectURL(new Blob([fromBase64(result.data)], {type: "application/octet-stream"})), download: "fistbump-intel.backup"});
          link.click();
          setTimeout(() => URL.revokeObjectURL(link.href), 1000);
          say("");
        } catch (error) {
          say(error.message);
        }
      };
      file.addEventListener("change", async () => {
        const picked = file.files?.[0];
        file.value = "";
        if (!picked || !need()) return;
        if (!await window.UI.ask("Restore this backup? It replaces everything Intel holds now: what was learned, skills, preferences and wins. Your jobs and resume are not touched.", {confirm: "Restore", danger: true, title: "Restore a backup"})) return;
        await run(async () => window.api.intelligence.importBackup({passphrase: pass.value, data: toBase64(new Uint8Array(await picked.arrayBuffer()))}));
      });
      return card("Back up and restore", "Save everything Intel holds in one file, sealed with a passphrase only you know. Use it to move to a new computer or to recover after a reset.",
        el("div", {class: "int3-form"}, pass,
          el("button", {type: "button", class: "btn", id: "int3-backup-export", onclick: exportIt}, "Save a backup"),
          el("button", {type: "button", class: "btn", id: "int3-backup-import", onclick: () => { if (need()) file.click(); }}, "Restore from a backup"), file),
        el("p", {class: "ink-2", text: "There is no way to recover a lost passphrase."}));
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
      for (const id of ["overview", "taste", "career"]) fill(panes[id], card(locked ? "The intel data is locked" : "Something went wrong", null, ...body));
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
      //Slide the pill to the newly selected tab. The MutationObserver may batch this, so call it directly.
      requestAnimationFrame(() => {
        const tabs = container.querySelector(".jl3-stages");
        if (tabs) window.UI?.segMarker?.(tabs);
      });
    }

    function draw() {
      drawSummary();
      if (data) { drawOverview(); drawTaste(); fill(panes.career, ...window.IntelCareer.draw(ui)); }
      select(tab);
      //First paint: the cards and rows in the visible pane arrive in order.
      if (!drawn && data) {
        drawn = true;
        const pane = panes[tab];
        if (pane) window.UI?.stagger?.(pane, 40, 8);
      }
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

// The Jobs list (v3): every job in one list, grouped by what needs you, filtered by stage. It replaces the Saved
// jobs list and the Tracker's table as the place to see everything; a row opens the Job page. Route: #/list.
// See docs/mockups/phase5/jobs-v3.html and DESIGN.md.
(() => {
  const api = () => window.FistBumpAPI;

  const STAGES = [
    {key: "all", label: "All"}, {key: "saved", label: "Saved"}, {key: "tailored", label: "Tailored"},
    {key: "applied", label: "Applied"}, {key: "interview", label: "Interview"}, {key: "offer", label: "Offer"},
    {key: "closed", label: "Closed"},
  ];
  const VIEW_OPTIONS = [["list", "List"], ["board", "Board"]];
  const STAGE_LABEL = {saved: "Saved", tailored: "Tailored", applied: "Applied", interview: "Interview", offer: "Offer", closed: "Closed"};
  const APP_STAGE = {Applied: "applied", Interviewing: "interview", Offered: "offer"};
  const MOVE_TO = [["Saved", "Saved"], ["Applied", "Applied"], ["Interviewing", "Interview"], ["Offered", "Offer"], ["Rejected", "Not moving forward"]];
  const VIEW_KEY = "fistbump.jobs-list";
  const JOBS_PER_PAGE = 25;

  const locale = () => window.I18n?.locale() || undefined;
  const pad = n => String(n).padStart(2, "0");
  const isoDay = d => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  const dayName = iso => new Date(`${iso}T12:00`).toLocaleDateString(locale(), {weekday: "short"});
  const shortDate = iso => new Date(`${iso}T12:00`).toLocaleDateString(locale(), {month: "short", day: "numeric"});
  const money = n => `$${Math.round(n / 1000)}k`;
  const payLine = j => j.pay_min && j.pay_max ? (j.pay_min === j.pay_max ? money(j.pay_min) : `${money(j.pay_min)}–${money(j.pay_max)}`)
    : j.pay_min || j.pay_max ? money(j.pay_min || j.pay_max) : "";
  const remote = j => /remote/i.test(`${j.work_mode || ""} ${j.location || ""}`);

  const readPrefs = () => {
    try { return JSON.parse(localStorage.getItem(VIEW_KEY) || "null") || {}; } catch { return {}; }
  };
  const writePrefs = v => {
    try { localStorage.setItem(VIEW_KEY, JSON.stringify(v)); } catch {}
  };

  window.JobsList = {
    mount(container) {
      const {el, fill} = window.DomHelpers;
      container.classList.add("v3", "jl3");
      const scroll = el("div", {class: "jl3-scroll"});
      container.replaceChildren(scroll);

      const prefs = Object.assign({stage: "all", remote: false, pay: false, fit: false, rule: false, view: "list"}, readPrefs());
      let query = "";
      // full-text instant search over everything this computer holds (local FTS5,
      // GET /v1/search/local). While it has text, the list shows matches instead of the groups.
      let searchQ = "";
      let searchResults = null; // {jobs, applications} in search mode; null shows the normal list
      let searchTimer = 0;
      let searchSeq = 0;
      let page = 0;
      let drawn = false; //the first paint of the list arrives in order; later redraws do not replay it
      let entries = [];      //[{job, app, stage, pending, closed, fit}]
      const picked = new Set();
      let seq = 0;
      //These controls and their sliding markers survive redraws; rebuilding them would make the
      //selection pill appear at its destination instead of travelling there.
      let stageTabsNode = null;
      let viewSwitchNode = null;

      async function loadJobs(scope = {}) {
        const batchSize = 50;
        const jobs = new Map();
        for (let offset = 0; ; offset += batchSize) {
          const batch = await api().jobs.list("", {...scope, limit: String(batchSize), offset: String(offset)});
          const previousSize = jobs.size;
          for (const job of batch) jobs.set(job.id, job);
          if (batch.length < batchSize || jobs.size === previousSize) return [...jobs.values()];
        }
      }

      async function refresh() {
        const mine = ++seq;
        const [active, archived, trashed, apps] = await Promise.all([
          loadJobs().catch(() => []),
          loadJobs({archived: "only"}).catch(() => []),
          loadJobs({trashed: "only"}).catch(() => []),
          api().applications.list({archived: "include"}).catch(() => []),
        ]);
        const appOf = new Map((apps || []).map(a => [a.job_id, a]));
        const all = [...(active || []).map(j => ({job: j, gone: ""})), ...(archived || []).map(j => ({job: j, gone: "archived"})),
          ...(trashed || []).map(j => ({job: j, gone: "trash"}))];
        //Saved vs Tailored, and changes waiting, need the job's rounds; only jobs not yet applied to are asked
        const rounds = await Promise.all(all.map(({job, gone}) => {
          const a = appOf.get(job.id);
          return gone || (a && (APP_STAGE[a.status] || a.status === "Rejected")) ? null : api().revisions.list(job.id).catch(() => []);
        }));
        const pendingOf = await Promise.all(rounds.map(async list => {
          const latest = list?.[0];
          if (latest?.status !== "done") return 0;
          const full = await api().revisions.get(latest.id).catch(() => null);
          return full ? full.suggestions.filter(s => s.state === "pending").length : 0;
        }));
        if (mine !== seq) return;
        entries = all.map(({job, gone}, i) => {
          const app = appOf.get(job.id) || null;
          const closed = Boolean(gone) || app?.status === "Rejected" || Boolean(app?.archived_at);
          const stage = closed ? "closed" : app && APP_STAGE[app.status] ? APP_STAGE[app.status]
            : rounds[i]?.some(r => r.status === "done") ? "tailored" : "saved";
          return {job, app, stage, gone, closed, pending: pendingOf[i] || 0, fit: null};
        });
        for (const id of [...picked]) if (!entries.some(e => e.job.id === id)) picked.delete(id);
        draw();
        loadFits(mine);
      }

      const fitText = e => e.noSkills ? "n/a" : e.fit === null ? "" : `${e.fit}%`;

      //fit is the same analysis the Job page shows; it fills in after the list is drawn
      async function loadFits(mine) {
        const open = entries.filter(e => !e.closed).slice(0, 60);
        const results = await Promise.all(open.map(e => api().jobs.analyze(e.job.id).catch(() => null)));
        if (mine !== seq) return;
        //a posting with no required skills has nothing to score against: the Job page says n/a, so does the list
        open.forEach((e, i) => {
          if (!results[i]) return;
          const {total, percent} = window.Fit.adjust(results[i]);
          e.fit = total ? percent : null;
          e.noSkills = !total;
        });
        for (const e of open) {
          const cell = scroll.querySelector(`[data-fit="${e.job.id}"]`);
          if (cell) cell.textContent = fitText(e);
        }
        if (prefs.fit) draw();
      }

      // What comes next for a job, in words, with how urgent it is.
      function nextOf(e) {
        const {job, app, stage, pending} = e;
        const today = isoDay(new Date());
        if (e.gone === "trash") return {text: "In the Trash", tone: ""};
        if (e.gone === "archived" || app?.archived_at) return {text: "Archived", tone: ""};
        if (app?.status === "Rejected") return {text: "Not moving forward", tone: ""};
        if (pending) return {text: pending === 1 ? "Review 1 change" : `Review ${pending} changes`, tone: "need", needs: true};
        if (app?.next_step_date && app.next_step_date <= today) {
          return {text: app.next_step_date < today ? "Next step overdue" : stage === "interview" ? "Interview today" : "Follow up today", tone: "urgent", needs: true};
        }
        if (stage === "interview") return {text: app?.next_step_date ? `Interview ${dayName(app.next_step_date)}` : "Interviewing", tone: "good"};
        if (stage === "offer") return {text: "Reply to the offer", tone: "need", needs: true};
        if (stage === "applied") {
          if (app?.next_step_date) return {text: `Follow up ${shortDate(app.next_step_date)}`, tone: ""};
          const days = app?.date_applied ? Math.floor((Date.now() - new Date(`${app.date_applied}T12:00`).getTime()) / 86400000) : 0;
          return {text: days > 0 ? `Waiting · ${days} day${days === 1 ? "" : "s"}` : "Applied", tone: ""};
        }
        const closes = (job.close_date || "").slice(0, 10);
        const soon = closes && closes >= today ? ` · closes ${shortDate(closes)}` : "";
        if (stage === "tailored") return {text: `Mark as applied${soon}`, tone: ""};
        return {text: `Tailor resume${soon}`, tone: ""};
      }

      function visible() {
        const q = query.trim().toLowerCase();
        return entries.filter(e => {
          if (prefs.view === "board" ? e.closed : prefs.stage === "all" ? e.closed : e.stage !== prefs.stage) return false;
          if (prefs.remote && !remote(e.job)) return false;
          if (prefs.pay && !(e.job.pay_min || e.job.pay_max)) return false;
          if (prefs.fit && !(e.fit !== null && e.fit >= 70)) return false;
          if (prefs.rule && !e.job.saved_by_rule) return false;
          if (q && !`${e.job.position_title} ${e.job.company_name}`.toLowerCase().includes(q)) return false;
          return true;
        });
      }

      // ---------- Drawing ----------
      //The tab strip is chrome, not list content. Keep its buttons and marker alive so a selection
      //change can transition from the old pill geometry to the new one.
      const stageTabsFor = counts => {
        if (!stageTabsNode) {
          stageTabsNode = el("div", {class: "jl3-stages", role: "tablist", "aria-label": "Stage"},
            STAGES.map(s => el("button", {
              type: "button", role: "tab", "aria-selected": String(prefs.stage === s.key),
              onclick: () => {
                prefs.stage = s.key; page = 0; picked.clear(); writePrefs(prefs); draw();
                requestAnimationFrame(() => window.UI?.segMarker?.(stageTabsNode));
              },
            }, s.label, el("span", {class: "num"}))));
        }
        Array.from(stageTabsNode.querySelectorAll(":scope > button")).forEach((button, i) => {
          const s = STAGES[i];
          button.setAttribute("aria-selected", String(prefs.stage === s.key));
          window.UI.stat(button.querySelector(".num"), counts[s.key], `jobs:tab:${s.key}`, "", true);
        });
        return stageTabsNode;
      };
      const viewSwitchFor = () => {
        if (!viewSwitchNode) {
          viewSwitchNode = el("div", {class: "jl3-view", role: "radiogroup", "aria-label": "View"},
            VIEW_OPTIONS.map(([v, label]) => el("button", {
              type: "button", role: "radio", "aria-checked": String(prefs.view === v),
              onclick: () => {
                prefs.view = v; picked.clear(); writePrefs(prefs); draw();
                requestAnimationFrame(() => window.UI?.segMarker?.(viewSwitchNode));
              },
            }, label)));
        }
        Array.from(viewSwitchNode.querySelectorAll(":scope > button")).forEach((button, i) => {
          button.setAttribute("aria-checked", String(prefs.view === VIEW_OPTIONS[i][0]));
        });
        return viewSwitchNode;
      };

      function draw() {
        const open = entries.filter(e => !e.closed);
        const counts = Object.fromEntries(STAGES.map(s => [s.key, s.key === "all" ? open.length : entries.filter(e => e.stage === s.key).length]));
        const list = visible();
        const withNext = list.map(e => ({...e, next: nextOf(e)}));
        const ordered = [...withNext.filter(e => e.next.needs), ...withNext.filter(e => !e.next.needs)];
        const pages = Math.max(1, Math.ceil(ordered.length / JOBS_PER_PAGE));
        page = Math.min(page, pages - 1);
        const shown = ordered.slice(page * JOBS_PER_PAGE, (page + 1) * JOBS_PER_PAGE);
        const needs = shown.filter(e => e.next.needs);
        const rest = shown.filter(e => !e.next.needs);
        const month = isoDay(new Date()).slice(0, 7);
        const sent = entries.filter(e => (e.app?.date_applied || "").startsWith(month)).length;
        const interviews = open.filter(e => e.stage === "interview").length;
        const needCount = open.map(nextOf).filter(n => n.needs).length;

        const summary = el("p", {class: "jl3-sum"}, el("b", {text: open.length === 1 ? "1 active" : `${open.length} active`}),
          //each part is its own text, so each one matches its translation
          " · ", el("span", {text: needCount === 1 ? "1 thing needs you today" : `${needCount} need you today`}),
          " · ", el("span", {text: interviews === 1 ? "1 interview" : `${interviews} interviews`}),
          " · ", el("span", {text: sent === 1 ? "1 application this month" : `${sent} applications this month`}));

        const stageTabs = stageTabsFor(counts);
        const quick = (key, label) => el("button", {type: "button", class: "jl3-quick", "aria-pressed": String(prefs[key]),
          onclick: () => { prefs[key] = !prefs[key]; page = 0; picked.clear(); writePrefs(prefs); draw(); }}, label);
        // the two search bars merged into one. The text filters the list by company or
        // title right away and, debounced, drives the full-text search over every posting and
        // application saved on this computer. A stale full-text answer is dropped by its sequence.
        const filter = el("input", {type: "search", class: "jl3-filter", placeholder: "Filter by company, title, or full text", "aria-label": "Filter by company, title, or full text across your postings and applications", value: query});
        filter.addEventListener("input", () => {
          query = filter.value;
          searchQ = filter.value;
          page = 0;
          picked.clear();
          const at = filter.selectionStart;
          draw();
          const again = scroll.querySelector(".jl3-filter");
          again.focus();
          again.setSelectionRange(at, at);
          clearTimeout(searchTimer);
          searchTimer = setTimeout(async () => {
            const mine = ++searchSeq;
            const q = searchQ.trim();
            if (!q) {
              searchResults = null;
              draw();
              return;
            }
            const out = await api().localSearch(q).catch(() => null);
            if (mine !== searchSeq) return;
            searchResults = out ? {jobs: out.jobs || [], applications: out.applications || []} : {jobs: [], applications: []};
            draw();
            const kept = scroll.querySelector(".jl3-filter");
            if (kept) {
              kept.focus();
              kept.setSelectionRange(at, at);
            }
          }, 200);
        });

        const groups = [];
        if (searchResults) {
          const hit = (title, company, meta, open) => el("div", {class: "jl3-hit"},
            el("button", {type: "button", class: "jl3-hit-open", onclick: open, "aria-label": `${title} at ${company}`},
              el("b", {text: title || "(untitled)"}), " · ", el("span", {class: "ink-2", text: company || ""}),
              meta ? el("span", {class: "ink-2 jl3-hit-meta", text: meta}) : null));
          const jobRows = searchResults.jobs.map(h => hit(h.position_title, h.company_name,
            (h.created_at || "").slice(0, 10) ? shortDate(h.created_at.slice(0, 10)) : "", () => window.JobPage.open(h.job_id)));
          const appRows = searchResults.applications.map(h => hit(h.position_title, h.company_name,
            [h.status, (h.date_applied || "").slice(0, 10) ? shortDate(h.date_applied.slice(0, 10)) : ""].filter(Boolean).join(" · "),
            () => window.JobPage.open(h.job_id)));
          const total = jobRows.length + appRows.length;
          groups.push(el("p", {class: "jl3-sum"},
            el("b", {text: total ? `${total} match${total === 1 ? "" : "es"}` : "No matches"}),
            ` for “${searchQ.trim()}” across your postings and applications`));
          if (jobRows.length) groups.push(el("div", {class: "jl3-group"}, el("div", {class: "jl3-group-head"}, el("h2", {text: "Jobs"})), jobRows));
          if (appRows.length) groups.push(el("div", {class: "jl3-group"}, el("div", {class: "jl3-group-head"}, el("h2", {text: "Applications"})), appRows));
          if (!total) groups.push(el("p", {class: "jl3-none ink-2", text: "Nothing in your postings or applications matches. Try a shorter phrase."}));
        } else if (!entries.length) {
          groups.push(el("div", {class: "jl3-empty"},
            window.UI.pico("33-empty-tracker.png", "jl3-empty-pico"),
            el("b", {text: "No jobs yet"}),
            el("p", {class: "ink-2", text: "Search the job boards, paste a link, or paste a posting into the bar below. Every job you save shows up here."}),
            el("button", {type: "button", class: "btn btn-primary", text: "Find jobs", onclick: () => window.Omnibox?.focus()})));
        } else if (!list.length) {
          groups.push(el("p", {class: "jl3-none ink-2", text: prefs.stage === "closed" ? "Nothing closed. Archived jobs, the Trash and jobs that did not move forward show up here." : "No jobs match these filters."}));
        } else {
          if (needs.length && prefs.stage !== "closed") groups.push(group("Needs you", "Due first", needs));
          if (rest.length) groups.push(group(needs.length && prefs.stage !== "closed" ? "Everything else" : STAGES.find(s => s.key === prefs.stage).label, "", rest));
        }

        const viewSwitch = viewSwitchFor();
        const board = prefs.view === "board";
        const pageButton = (label, step, disabled) => el("button", {type: "button", class: "btn btn-text", "data-step": step, text: label, disabled,
          onclick: () => {
            page += step;
            draw();
            const buttons = scroll.querySelectorAll(".jl3-pages button:not(:disabled)");
            (Array.from(buttons).find(button => Number(button.dataset.step) === step) || buttons[0])?.focus();
          }});
        const pagination = pages > 1 ? el("nav", {class: "jl3-pages", "aria-label": "Job pages"},
          pageButton("Previous", -1, page === 0),
          el("span", {class: "ink-2", text: `Page ${page + 1} of ${pages}`}),
          pageButton("Next", 1, page === pages - 1)) : null;

        const chosen = list.filter(e => picked.has(e.job.id));
        fill(scroll, el("div", {class: "jl3-grid"},
          el("header", {class: "jl3-head"},
            el("h1", {class: "display-xl"}, "Your ", el("span", {class: "underlined"}, "jobs", ink("underline"))),
            summary),
          el("div", {class: "jl3-tools"},
            el("div", {class: "jl3-tools-row"}, board ? null : stageTabs, viewSwitch),
            el("div", {class: "jl3-tools-row"},
              el("label", {class: "jl3-search"}, icon("search"), filter),
              el("div", {class: "jl3-quicks"}, quick("remote", "Remote"), quick("pay", "Has pay"), quick("fit", "70%+ fit"), quick("rule", "Auto-saved")),
              el("div", {class: "jl3-actions"},
                el("button", {type: "button", class: "btn jl3-library", text: "Tailored resumes", onclick: () => { location.hash = "#/library"; }}),
                el("button", {type: "button", class: "btn btn-mark jl3-add", text: "Paste a job",
                  onclick: () => window.App.openTab("tab-paste")})))),
          chosen.length ? el("div", {class: "jl3-group-head"}, bulkBar(chosen)) : null,
          board ? boardView(withNext) : el("section", {class: "paper jl3-list", "aria-label": "Jobs"}, columnHeads(), groups,
            pagination,
            el("div", {class: "jl3-foot ruled-top"},
              el("span", {class: "ink-2", text: "Archived jobs, the Trash and jobs that did not move forward are under Closed."}),
              el("span", {}, el("a", {href: "#/tracker", class: "link-solo", text: "Tracker table, export and offer comparison"}))))));
        //First paint: the groups and their rows arrive in order, the way the other lists do.
        if (!drawn) {
          drawn = true;
          if (board) window.UI?.stagger?.(scroll.querySelector(".jl3-board"), 30, 8);
          else for (const g of scroll.querySelectorAll(".jl3-group")) window.UI?.stagger?.(g, 18, 10);
        }
      }

      // ---------- Board: one column per stage, moved with buttons, never by dragging ----------
      //Moving a card changes the tracker status. Tailored is not a status, so it moves on to Applied.
      const MOVES = {
        saved: {next: "Applied"}, tailored: {next: "Applied"},
        applied: {prev: "Saved", next: "Interviewing"}, interview: {prev: "Applied", next: "Offered"}, offer: {prev: "Interviewing"},
      };
      const STAGE_OF_STATUS = {Saved: "Saved", Applied: "Applied", Interviewing: "Interview", Offered: "Offer"};
      function boardView(list) {
        const cols = STAGES.filter(s => !["all", "closed"].includes(s.key));
        return el("section", {class: "jl3-board", "aria-label": "Jobs by stage"}, cols.map(s => {
          const cards = list.filter(e => e.stage === s.key);
          return el("div", {class: "jl3-col", "aria-labelledby": `jl3-col-${s.key}`},
            el("div", {class: "jl3-col-head"}, el("h2", {id: `jl3-col-${s.key}`, text: s.label}), window.UI.stat(el("span", {class: "num ink-2", text: String(cards.length)}), cards.length, `jobs:col:${s.key}`)),
            cards.length ? cards.map(card) : el("p", {class: "jl3-col-empty ink-2", text: s.key === "offer" ? "Your first offer goes here" : "Nothing here yet"}));
        }));
      }
      function card(e) {
        const {job, next} = e;
        const move = MOVES[e.stage] || {};
        const go = status => { if (status === "Applied") window.DupGuard.warn(e.job.id); return run([e], x => x.app ? api().applications.update(x.app.id, {status}) : api().applications.create({job_id: x.job.id, status})); };
        const check = el("input", {type: "checkbox", class: "jl3-check", checked: picked.has(job.id),
          "aria-label": `Select ${job.position_title} at ${job.company_name}`});
        check.addEventListener("change", () => { check.checked ? picked.add(job.id) : picked.delete(job.id); draw(); });
        return el("article", {class: "jl3-card", "data-job": job.id, "data-url": job.apply_url || job.listing_url || ""},
          el("button", {type: "button", class: "jl3-card-open", onclick: () => window.JobPage.open(job.id), "aria-label": `${job.position_title} at ${job.company_name}`},
            el("span", {class: e.stage === "interview" ? "tile tile-mark" : "tile", "aria-hidden": "true", text: (job.company_name || job.position_title || "?").trim().charAt(0).toUpperCase()}),
            el("span", {class: "jl3-main"}, el("b", {translate: "no", title: job.position_title || "Untitled job", text: job.position_title || "Untitled job"}),
              window.CompanyDrawer?.companyName(job.company_name, {class: "ink-2"}) || el("span", {class: "ink-2", translate: "no", text: job.company_name || ""}),
              job.saved_by_rule ? el("span", {class: "jl3-badge", text: "Saved automatically"}) : null),
            el("span", {class: "jl3-fit num", "data-fit": job.id, text: fitText(e)})),
          el("div", {class: "jl3-card-foot"},
            check,
            el("span", {class: `jl3-next ${next.tone}`.trim(), text: next.text}),
            el("span", {class: "jl3-moves"},
              move.prev ? el("button", {type: "button", class: "btn btn-text", "aria-label": `Move back to ${STAGE_OF_STATUS[move.prev]}`, title: `Move back to ${STAGE_OF_STATUS[move.prev]}`, onclick: () => go(move.prev)}, icon("chevron")) : null,
              move.next ? el("button", {type: "button", class: "btn btn-text", "aria-label": `Move on to ${STAGE_OF_STATUS[move.next]}`, title: `Move on to ${STAGE_OF_STATUS[move.next]}`, onclick: () => go(move.next)}, icon("chevron")) : null)));
      }

      //Column labels for the rows below. "Fit" says what the percentage is, since the number alone does not.
      function columnHeads() {
        return el("div", {class: "jl3-cols", "aria-hidden": "true"},
          el("div", {class: "jl3-cols-in"},
            el("span", {class: "jl3-col-job", text: "Job"}),
            el("span", {class: "jl3-col-stage", text: "Stage"}),
            el("span", {class: "jl3-col-fit", title: "Fit: how well this job matches your master resume, from your skills and experience. Higher is a closer match."}, "Fit"),
            el("span", {class: "jl3-col-pay", text: "Pay"}),
            el("span", {class: "jl3-col-next", text: "Next step"})));
      }

      function group(title, aside, list) {
        const ids = list.map(e => e.job.id);
        const some = ids.filter(id => picked.has(id)).length;
        const all = el("input", {type: "checkbox", class: "jl3-check", "aria-label": `Select all in ${title}`, checked: some === ids.length && ids.length > 0});
        all.indeterminate = some > 0 && some < ids.length;
        all.addEventListener("change", () => {
          for (const id of ids) all.checked ? picked.add(id) : picked.delete(id);
          draw();
        });
        return el("div", {class: "jl3-group"},
          el("div", {class: "jl3-group-head"}, all, el("h2", {text: title}),
            aside ? el("span", {class: "aside ink-2", text: aside}) : null),
          list.map(row));
      }

      function row(e) {
        const {job, next} = e;
        const check = el("input", {type: "checkbox", class: "jl3-check", "aria-label": `Select ${job.position_title}`, checked: picked.has(job.id)});
        check.addEventListener("click", event => event.stopPropagation());
        check.addEventListener("change", () => { check.checked ? picked.add(job.id) : picked.delete(job.id); draw(); });
        const open = () => window.JobPage.open(job.id);
        return el("div", {class: picked.has(job.id) ? "jl3-row picked" : "jl3-row", "data-job": job.id, "data-url": job.apply_url || job.listing_url || ""},
          check,
          el("button", {type: "button", class: "jl3-open", onclick: open, "aria-label": `${job.position_title} at ${job.company_name}`},
            el("span", {class: e.stage === "interview" ? "tile tile-mark" : "tile", "aria-hidden": "true", text: (job.company_name || job.position_title || "?").trim().charAt(0).toUpperCase()}),
            el("span", {class: "jl3-main"}, el("b", {translate: "no", title: job.position_title || "Untitled job", text: job.position_title || "Untitled job"}),
              el("span", {class: "ink-2", translate: "no"},
                window.CompanyDrawer?.companyName(job.company_name),
                (() => {
                  const rest = [window.Places?.summary(job.location).short || job.location, job.work_mode].filter(Boolean).join(" · ");
                  return job.company_name && rest ? ` · ${rest}` : rest;
                })()),
              job.saved_by_rule ? el("span", {class: "jl3-badge", text: "Saved automatically"}) : null),
            el("span", {class: "jl3-stage", text: STAGE_LABEL[e.stage]}),
            el("span", {class: "jl3-fit num", "data-fit": job.id, title: e.fit === null ? "" : `Fit: ${e.fit}% match with your master resume`, text: fitText(e)}),
            el("span", {class: "jl3-pay ink-2 num", text: payLine(job) || "—"}),
            el("span", {class: `jl3-next ${next.tone}`.trim(), text: next.text})));
      }

      // ---------- Bulk actions ----------
      function bulkBar(chosen) {
        const n = chosen.length;
        const closed = chosen.every(e => e.closed);
        const move = el("select", {class: "jl3-move", "aria-label": `Move ${n} selected to a stage`},
          el("option", {value: "", text: "Move to stage"}), MOVE_TO.map(([v, label]) => el("option", {value: v, text: label})));
        move.addEventListener("change", () => {
          if (move.value) runBatch(chosen, "stage", move.value);
        });
        const compare = el("button", {type: "button", class: "btn jl3-compare", text: "Compare",
          disabled: n < 2 || n > window.JobCompare.MAX, title: "Select 2 or 3 jobs to compare side by side",
          onclick: event => window.JobCompare.open(chosen.map(e => e.job.id), {opener: event.currentTarget})});
        return el("div", {class: "jl3-bulk"}, el("b", {text: `${n} selected`}), compare,
          closed ? [
            chosen.some(e => e.gone || e.app?.archived_at)
              ? el("button", {type: "button", class: "btn", text: "Restore", onclick: () => runBatch(chosen.filter(e => e.gone || e.app?.archived_at), "restore")})
              : null,
            el("button", {type: "button", class: "btn job3-danger", text: "Delete now", onclick: () => runBatch(chosen, "delete")}),
          ] : [
            move,
            el("button", {type: "button", class: "btn", text: "Queue tailoring", onclick: () => queueTailoring(chosen)}),
            el("button", {type: "button", class: "btn", text: "Queue fit checks", onclick: () => queueFitChecks(chosen)}),
            el("button", {type: "button", class: "btn", text: "Archive", onclick: () => runBatch(chosen, "archive")}),
            el("button", {type: "button", class: "btn job3-danger", text: "Remove from active", onclick: () => runBatch(chosen, "remove")}),
          ],
          el("button", {type: "button", class: "btn btn-text", text: "Clear", onclick: () => { picked.clear(); draw(); }}));
      }

      //Runs step on each chosen job. When undo(e) is given, a notice offers to take the change back for the ones that worked.
      async function run(chosen, step, {message = "", undo = null, leaves = false} = {}) {
        const failed = [], worked = [];
        for (const e of chosen) {
          try { await step(e); worked.push(e); } catch (error) { failed.push(`${e.job.position_title}: ${error.message}`); }
        }
        picked.clear();
        //rows that leave the list fade out before it is drawn again
        if (leaves && worked.length) await window.UI.leave(worked.flatMap(e => [...container.querySelectorAll(`[data-job="${e.job.id}"]`)]));
        const announce = () => {
          window.dispatchEvent(new CustomEvent("fistbump:jobs", {detail: {}}));
          window.dispatchEvent(new CustomEvent("fistbump:applications", {detail: {}}));
        };
        announce();
        await refresh();
        if (failed.length) window.UI.alert(failed.join("\n"));
        if (undo && message && worked.length) {
          window.UI.undoable(message(worked.length), {undo: async () => {
            const stuck = [];
            for (const e of worked) { try { await undo(e); } catch (error) { stuck.push(`${e.job.position_title}: ${error.message}`); } }
            announce();
            await refresh();
            if (stuck.length) window.UI.alert(stuck.join("\n"));
          }});
        }
      }

      const jobs = n => n === 1 ? "1 job" : `${n} jobs`;

      // queue the chosen jobs for tailoring in one go. The backend skips
      // jobs that already have a live round; every suggestion stays pending, so this
      // only pre-runs the generation step — nothing is accepted here.
      //Both go through the batch queue, so the results are reviewed together on the tracker.
      async function queueBatch(chosen, kind, message) {
        try {
          const out = await api().batchQueue.create({job_ids: chosen.map(e => e.job.id), kind});
          const items = out?.items || [];
          const failed = items.filter(i => {
            try { return Boolean(JSON.parse(i.result || "{}")?.error); } catch { return true; }
          }).length;
          window.UI.alert(message(items.length - failed) + (failed ? ` ${failed} could not run.` : ""));
        } catch (error) {
          window.UI.alert(error.message);
        }
        picked.clear();
        await refresh();
      }
      const queueTailoring = chosen => queueBatch(chosen, "draft", n => `Queued ${n} round${n === 1 ? "" : "s"} for tailoring.`);
      const queueFitChecks = chosen => queueBatch(chosen, "fit", n => `Checked ${n} job${n === 1 ? "" : "s"}. See the batch queue on the tracker.`);

      async function runBatch(chosen, action, status) {
        const ids = chosen.map(e => e.job.id);
        const refreshViews = async () => {
          window.dispatchEvent(new CustomEvent("fistbump:jobs", {detail: {}}));
          window.dispatchEvent(new CustomEvent("fistbump:applications", {detail: {}}));
          await refresh();
        };
        try {
          const result = action === "delete"
            ? await api().confirmJobDeletion(ids)
            : await api().jobs.batch({action, job_ids: ids, status});
          if (!result) return;
          const reversible = [...result.archived, ...result.trashed];
          const leaving = [...reversible, ...result.deleted];
          if (leaving.length) await window.UI.leave(leaving.flatMap(id => [...container.querySelectorAll(`[data-job="${id}"]`)]));
          picked.clear();
          await refreshViews();
          if (result.moved.length && chosen.every(e => e.app)) {
            const stage = MOVE_TO.find(([value]) => value === status)?.[1] || status;
            window.UI.undoable(`Moved ${jobs(result.moved.length)} to ${stage}`, {undo: async () => {
              await Promise.all(chosen.map(e => api().applications.update(e.app.id, {status: e.app.status})));
              await refreshViews();
            }});
          }
          if (!reversible.length) return;
          const message = [
            result.archived.length ? `Archived ${jobs(result.archived.length)}` : "",
            result.trashed.length ? `Moved ${jobs(result.trashed.length)} to the Trash` : "",
          ].filter(Boolean).join(" · ");
          window.UI.undoable(message, {undo: async () => {
            await api().jobs.batch({action: "restore", job_ids: reversible});
            await refreshViews();
          }});
        } catch (error) {
          window.UI.alert(error.message);
        }
      }

      const ink = id => {
        const ns = "http://www.w3.org/2000/svg";
        const svg = document.createElementNS(ns, "svg");
        svg.setAttribute("class", `ink ink-${id}`);
        svg.setAttribute("aria-hidden", "true");
        const use = document.createElementNS(ns, "use");
        use.setAttribute("href", `#ink-${id}`);
        svg.append(use);
        return svg;
      };
      const icon = id => window.UI?.icon ? window.UI.icon(id) : el("span");

      refresh();
      return refresh;
    },
  };
})();

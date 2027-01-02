// The Job page (v3): one saved job, everything about it in one place. Where it stands (a stage path), the one
// next step (a primary button that follows the stage), what the posting asks for against the resume (with the
// experience that shows each skill), pay and cost of living, notes, and the posting itself.
// Opened with window.JobPage.open(id); its route is #/job/<id>. See docs/mockups/job-v3.html and DESIGN.md.
(() => {
  const api = () => window.FistBumpAPI;

  const STAGES = [
    {key: "saved", label: "Saved"}, {key: "tailored", label: "Tailored"}, {key: "applied", label: "Applied"},
    {key: "interview", label: "Interview"}, {key: "offer", label: "Offer"},
  ];
  const STATUS_STAGE = {Applied: "applied", Interviewing: "interview", Offered: "offer"};
  const STATUSES = ["Saved", "Applied", "Interviewing", "Offered", "Rejected"];
  const STATUS_LABEL = {Saved: "Saved", Applied: "Applied", Interviewing: "Interviewing", Offered: "Offer", Rejected: "Not moving forward"};
  const ROUTE_BACK = {home: "Home", list: "Your jobs", jobs: "Search results", tracker: "Tracker", tailor: "Tailor"};

  const locale = () => window.I18n?.locale() || undefined;
  const shortDate = iso => {
    if (!iso) return "";
    const d = new Date(/^\d{4}-\d{2}-\d{2}$/.test(iso) ? `${iso}T12:00` : iso);
    return Number.isNaN(d.getTime()) ? "" : d.toLocaleDateString(locale(), {month: "short", day: "numeric"});
  };
  const ago = iso => {
    const then = new Date(iso);
    if (!iso || Number.isNaN(then.getTime())) return "";
    const days = Math.floor((Date.now() - then.getTime()) / 86400000);
    return days <= 0 ? "today" : days === 1 ? "yesterday" : days < 30 ? `${days} days ago` : `on ${shortDate(iso)}`;
  };
  const money = n => `$${Math.round(n / 1000)}k`;
  const payLine = j => j.pay_min && j.pay_max ? (j.pay_min === j.pay_max ? money(j.pay_min) : `${money(j.pay_min)}–${money(j.pay_max)}`)
    : j.pay_min || j.pay_max ? money(j.pay_min || j.pay_max) : "";
  const safeURL = url => {
    try {
      const u = new URL(url);
      return u.protocol === "https:" || u.protocol === "http:" ? u.href : "";
    } catch {
      return "";
    }
  };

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

  //The page's CSP blocks style attributes, so positions are set through the CSSOM instead.
  const styled = (node, props) => {
    for (const [k, v] of Object.entries(props)) node.style.setProperty(k, v);
    return node;
  };

  const notify = (kind, detail = {}) => window.dispatchEvent(new CustomEvent(`fistbump:${kind}`, {detail}));

  window.JobPage = {
    jobId: null,
    from: "jobs",

    open(id) {
      const route = document.querySelector(".app")?.dataset.route;
      if (route && route !== "job") this.from = route;
      this.jobId = Number(id);
      const hash = `#/job/${this.jobId}`;
      if (location.hash !== hash) location.hash = hash;
      else window.App.go("job");
    },

    mount(container) {
      const {el, fill} = window.DomHelpers;
      container.classList.add("v3", "job3");
      const scroll = el("div", {class: "job3-scroll"});
      container.replaceChildren(scroll);

      let seq = 0;
      let current = null; //{job, app, rounds, pending, analysis, master}

      const idFromHash = () => Number((location.hash.match(/^#\/job\/(\d+)/) || [])[1]) || window.JobPage.jobId;

      async function refresh() {
        const id = idFromHash();
        window.JobPage.jobId = id;
        const mine = ++seq;
        if (!id) return fill(scroll, el("p", {class: "job3-missing", text: "No job is open."}));
        try {
          const [job, apps, rounds, master] = await Promise.all([
            api().jobs.get(id),
            api().applications.list({archived: "include"}).catch(() => []),
            api().revisions.list(id).catch(() => []),
            api().resume.get().catch(() => null),
          ]);
          const app = (apps || []).find(a => a.job_id === id) || null;
          const latest = (rounds || [])[0];
          let pending = 0;
          if (latest?.status === "done") {
            const full = await api().revisions.get(latest.id).catch(() => null);
            pending = full ? full.suggestions.filter(s => s.state === "pending").length : 0;
          }
          if (mine !== seq) return;
          current = {job, app, rounds: rounds || [], latest, pending, master};
          render();
          loadAnalysis(mine);
          loadCost(mine).then(cost => loadMarket(mine, cost));
          loadSimilar(mine);
          loadSemanticRelated(mine);
          loadDuplicate(mine);
        } catch (error) {
          if (mine !== seq) return;
          fill(scroll, el("div", {class: "job3-grid"}, el("section", {class: "job3-hero"},
            backLink(), el("h1", {class: "display-xl", text: "This job could not be opened"}),
            el("p", {class: "on-canvas-2", text: error.message}))));
        }
      }

      function backLink() {
        const from = window.JobPage.from;
        const label = ROUTE_BACK[from] || "Back";
        return el("button", {type: "button", class: "btn btn-text job3-back", onclick: () => {
          if (from && from !== "job") window.App.go(from);
          else history.back();
        }}, "← ", el("span", {text: label}));
      }

      // The job's stage: the tracker's status once there is one, else Tailored when a round has finished.
      const stageOf = ({app, rounds}) => app && STATUS_STAGE[app.status] ? STATUS_STAGE[app.status]
        : rounds.some(r => r.status === "done") ? "tailored" : "saved";

      // ---------- Layout ----------
      let parts = {};
      function render() {
        parts = {
          hero: el("section", {class: "job3-hero", "aria-labelledby": "job3-title"}),
          decide: el("section", {class: "paper job3-decide", "aria-label": "Next step"}),
          path: el("section", {class: "paper job3-path", "aria-labelledby": "job3-path-h"}),
          req: el("section", {class: "paper job3-req", "aria-labelledby": "job3-req-h"}),
          side: el("div", {class: "job3-side"}),
          pay: el("section", {class: "paper job3-pay", "aria-labelledby": "job3-pay-h", hidden: true}),
          notes: el("section", {class: "paper job3-notes", "aria-labelledby": "job3-notes-h"}),
          reflect: el("section", {class: "paper job3-reflect", "aria-labelledby": "job3-reflect-h", hidden: true}),
          journal: el("section", {class: "paper job3-reflect", "aria-labelledby": "job3-journal-h", hidden: true}),
          references: el("section", {class: "paper job3-reflect", "aria-labelledby": "job3-references-h", hidden: true}),
          interviews: el("section", {class: "paper job3-reflect", "aria-labelledby": "job3-interviews-h", hidden: true}),
          similar: el("section", {class: "paper job3-similar", "aria-labelledby": "job3-similar-h", hidden: true}),
          semantic: el("section", {class: "paper job3-semantic", "aria-labelledby": "job3-semantic-h", hidden: true}),
          posting: el("section", {class: "paper job3-posting", "aria-labelledby": "job3-posting-h"}),
        };
        parts.side.append(parts.pay, parts.notes, parts.reflect, parts.journal, parts.references, parts.interviews, parts.similar, parts.semantic);
        fill(scroll, el("div", {class: "job3-grid"}, parts.hero, parts.decide, parts.path, parts.req, parts.side, parts.posting));
        fillHero();
        fillDecide();
        fillPath();
        fill(parts.req, el("div", {class: "paper-head"}, el("h2", {id: "job3-req-h", text: "What they're asking for"})),
          el("p", {class: "ink-2", text: "Comparing with your resume…"}));
        fillNotes();
        fillReflections();
        fillJournal();
        fillReferencePeople();
        fillInterviews();
        fillPosting();
        window.UI?.stagger?.(scroll.querySelector(".job3-grid"), 40, 6);
      }

      // ---------- Title and facts ----------
      function fillHero() {
        const {job} = current;
        const words = (job.position_title || "Untitled job").trim().split(/\s+/);
        const lastWord = words.pop();
        //the same facts, in the same order, as the listing in Find jobs
        const facts = [
          el("span", {class: "fact", translate: "no"}, el("b", {}, window.CompanyDrawer?.companyName(job.company_name) || job.company_name || "Unknown company")),
          ...window.Listing.facts(job).filter(f => f.kind !== "fresh").map(f =>
            el("span", {class: "fact"}, f.kind === "pay" ? el("b", {text: f.text}) : f.text)),
          job.created_at ? el("span", {class: "fact", text: `Saved ${ago(job.created_at)}`}) : null,
          job.close_date ? el("span", {class: "fact", text: `Closes ${shortDate(job.close_date)}`}) : null,
        ];
        const state = job.trashed_at ? "This job is in the Trash. Restore it to keep it."
          : job.archived_at ? "This job is archived: hidden from Saved jobs, nothing deleted." : "";
        // what the board posting has been doing since searches first saw it.
        const signals = window.Hints?.lifecycle(job.lifecycle) || [];
        fill(parts.hero,
          backLink(),
          el("h1", {id: "job3-title", class: "display-xl", translate: "no"},
            words.length ? `${words.join(" ")} ` : "", el("span", {class: "underlined"}, lastWord, ink("underline"))),
          el("div", {class: "job3-facts"}, facts),
          el("div", {class: "glance-reqs", hidden: true, "aria-label": "What the posting asks for"}),
          window.Listing.flagNote(job.red_flags),
          state ? el("p", {class: "job3-state", text: state}) : null,
          signals.length ? el("div", {class: "job3-lifecycle", role: "note", "aria-label": "Posting history"},
            el("span", {class: "ink-2", text: "Posting history"}),
            signals.map(s => el("span", {class: `tag job3-lifecycle-${s.kind}`, text: s.text, title: s.detail})),
            el("ul", {class: "ink-2 job3-lifecycle-detail"}, signals.map(s => el("li", {text: s.detail})))) : null,
          el("div", {class: "job3-dupe", hidden: true}));
      }

      // say so when an earlier application looks like this job. Informs only, never blocks.
      async function loadDuplicate(mine) {
        const [match] = await window.DupGuard.find(current.job.id);
        const slot = parts.hero?.querySelector(".job3-dupe");
        if (mine !== seq || !match || !slot) return;
        slot.replaceChildren(window.DupGuard.notice(match));
        slot.hidden = false;
      }

      //Tailor opens on this job, and its Back button returns here.
      //Tailor's scripts load on demand, so make sure they are ready before opening it.
      const tailor = () => window.App.ensure("tailor").then(() => window.Tailor.open(current.job.id, {back: {label: current.job.position_title || "this job", go: () => window.JobPage.open(current.job.id)}}));

      // ---------- The one next step ----------
      function nextStep() {
        const {job, app, latest, pending} = current;
        const stage = stageOf(current);
        if (job.trashed_at) return {label: "Restore job", run: () => act(() => api().jobs.restore(job.id))};
        if (app?.status === "Rejected") return {label: job.archived_at ? "Unarchive" : "Archive job",
          run: () => act(() => job.archived_at ? api().jobs.unarchive(job.id) : api().jobs.archive(job.id, {archive_application: true}))};
        if (stage === "offer") return {label: "Compare offers", run: () => window.App.ensure("tracker").then(() => window.Tracker.open(app.id))};
        if (stage === "interview") return {label: "Prep for the interview", run: () => window.App.ensure("tracker").then(() => window.Tracker.open(app.id))};
        if (stage === "applied") return {label: app.next_step_date ? "Change follow-up date" : "Set a follow-up date", run: () => editNextStep()};
        if (latest && ["queued", "running"].includes(latest.status)) return {label: "See suggestions as they arrive", run: tailor};
        if (pending) return {label: pending === 1 ? "Review 1 change" : `Review ${pending} changes`, run: tailor};
        if (stage === "tailored") return {label: "Mark as applied", run: () => setStatus("Applied")};
        return {label: "Tailor resume", run: tailor};
      }

      function fillDecide(fit = null) {
        const {job, app, pending} = current;
        const step = nextStep();
        const stage = stageOf(current);
        const trend = fit && fit.total ? window.Hints?.fitTrend(window.Hints.recordFit(localStorage, job.id, fit.percent), window.I18n?.locale?.()) : "";
        const sub = fit === null ? "Comparing with your resume…"
          : fit.total ? `${fit.have} of ${fit.total} required skills are on your resume${trend ? `, ${trend}` : ""}` : "This posting lists no required skills to compare";
        const kitStatus = el("p", {class: "job3-kit-status ink-2", role: "status"});
        const actions = [
          stage === "tailored" && !pending ? el("button", {type: "button", class: "btn", text: "Open tailored resume", onclick: tailor}) : null,
          job.company_name ? el("button", {type: "button", class: "btn", text: "Company dossier", onclick: () => window.CompanyDrawer.open(job.company_name)}) : null,
          app ? el("button", {type: "button", class: "btn", text: "Open in tracker", onclick: () => window.App.ensure("tracker").then(() => window.Tracker.open(app.id))}) : null,
          el("button", {type: "button", class: "btn", text: "Compare with\u2026", onclick: event => window.JobCompare.pick(job, {opener: event.currentTarget})}),
          el("button", {type: "button", class: "btn", text: "Plan an interview", onclick: () => window.CalendarView.plan({job_id: job.id, kind: "interview"})}),
          safeURL(job.listing_url || job.company_url) ? el("a", {class: "btn", href: safeURL(job.listing_url || job.company_url), target: "_blank", rel: "noopener noreferrer", text: "Open the listing"}) : null,
          job.trashed_at ? null : job.archived_at
            ? el("button", {type: "button", class: "btn", text: "Unarchive", onclick: () => act(() => api().jobs.unarchive(job.id))})
            : el("button", {type: "button", class: "btn", text: "Archive", onclick: () => act(() => api().jobs.archive(job.id, {archive_application: Boolean(app)}), {leftList: true})}),
          app ? el("button", {type: "button", class: "btn job3-kit", text: "Download application kit", onclick: async event => {
            const button = event.currentTarget;
            button.disabled = true;
            kitStatus.classList.remove("error");
            kitStatus.textContent = "Saving the application kit…";
            try {
              const result = await api().applications.exportKit(app.id);
              kitStatus.textContent = result?.saved ? `Application kit saved to ${result.path}` : "Application kit not saved.";
            } catch (error) {
              kitStatus.classList.add("error");
              kitStatus.textContent = error.message;
            } finally {
              button.disabled = false;
            }
          }}) : null,
          job.trashed_at || app ? null : el("button", {type: "button", class: "btn job3-danger", text: "Move to Trash", onclick: trash}),
          el("button", {type: "button", class: "btn job3-danger", text: "Delete now", onclick: remove}),
        ].filter(Boolean);
        fill(parts.decide,
          el("div", {class: "job3-fit"},
            (n => { if (fit && fit.total) window.UI.stat(n, fit.percent, `job:fit:${window.JobPage.jobId}`, "%"); return n; })(el("span", {class: "job3-fit-n num", text: fit === null ? "—" : fit.total ? `${fit.percent}%` : "n/a"})),
            el("span", {class: "job3-fit-l", text: "fit"})),
          el("p", {class: "ink-2 job3-fit-sub", text: sub}),
          fit && !fit.total ? el("button", {type: "button", class: "btn job3-fit-cta", text: "Paste the posting",
            onclick: async () => {
              await window.App.go("jobs");
              //the Jobs view mounts on demand; wait for its tab switcher before switching
              for (let i = 0; i < 20 && typeof window.JobParser?.selectTab !== "function"; i++) await new Promise(r => setTimeout(r, 100));
              window.JobParser?.selectTab?.("paste");
            }}) : null,
          el("button", {type: "button", class: "btn btn-primary job3-go", text: step.label, onclick: step.run}),
          el("details", {class: "job3-more"}, el("summary", {class: "btn btn-text", text: "More actions"}),
            el("div", {class: "job3-more-list"}, actions, kitStatus)),
          app && app.status === "Interviewing" ? prepSection(app) : null);
      }

      // the interview prep pack. The backend built it when the application moved to
      // Interviewing (and builds one on first read if it missed); this shows it. Deterministic:
      // the questions come from the posting and the person's own records, never a model.
      function prepSection(app) {
        const body = el("div", {class: "job3-prep-body ink-2", role: "status", text: "Open to load the prep pack."});
        let loaded = false;
        const details = el("details", {class: "job3-prep"},
          el("summary", {class: "btn btn-text", text: "Interview prep pack"}), body);
        details.addEventListener("toggle", async () => {
          if (!details.open || loaded) return;
          loaded = true;
          body.textContent = "Loading…";
          try {
            const out = await api().applications.prep(app.id);
            const prep = out?.prep || {};
            const questions = prep.questions || [];
            const kids = [];
            if (prep.notes) kids.push(el("p", {class: "job3-prep-notes"}, "Your notes: ", prep.notes));
            if (questions.length) {
              kids.push(el("ul", {class: "job3-prep-questions"}, questions.map(q => el("li", {text: q}))));
            } else {
              kids.push(el("p", {}, "No questions yet — the posting lists none to ask about."));
            }
            kids.push(el("p", {class: "job3-prep-meta ink-2",
              text: `Prepared ${shortDate(String(out?.generated_at || "").slice(0, 10))} · deterministic, from the posting and your records`}));
            body.replaceChildren(...kids);
          } catch (error) {
            loaded = false;
            body.textContent = error.message;
          }
        });
        return details;
      }

      // ---------- Where it stands ----------
      function fillPath() {
        const {job, app} = current;
        const stage = stageOf(current);
        const at = STAGES.findIndex(s => s.key === stage);
        const rejected = app?.status === "Rejected";
        const note = key => key === "saved" ? shortDate(job.created_at)
          : key === "tailored" ? (current.pending ? (current.pending === 1 ? "1 change to decide" : `${current.pending} changes to decide`) : current.latest?.status === "done" ? "Ready" : "")
          : key === "applied" ? (app?.date_applied ? shortDate(app.date_applied) : stage === "tailored" ? "After you send it" : "")
          : key === "interview" && stage === "interview" && app?.next_step_date ? shortDate(app.next_step_date) : "";
        const select = el("select", {class: "job3-stage-select", "aria-label": "Change stage", onchange: e => setStatus(e.target.value)},
          !app ? el("option", {value: "", text: "Not tracked"}) : null,
          STATUSES.map(s => el("option", {value: s, text: STATUS_LABEL[s], selected: app?.status === s ? true : undefined})));
        fill(parts.path,
          el("div", {class: "paper-head"}, el("h2", {id: "job3-path-h", text: "Where this job stands"}),
            el("label", {class: "job3-stage-change"}, el("span", {class: "ink-2", text: "Stage"}), select)),
          styled(el("ol", {class: rejected ? "job3-stops closed" : "job3-stops"},
            STAGES.map((s, i) => {
              //a job can be applied to without a tailored version; that stop is passed, not done
              const skipped = s.key === "tailored" && i < at && !current.rounds.some(r => r.status === "done");
              return el("li", {class: ["job3-stop", i < at && !skipped && "done", skipped && "skipped", i === at && !rejected && "now"].filter(Boolean).join(" "), "aria-current": i === at ? "step" : undefined},
                el("span", {class: "job3-dot", "aria-hidden": "true"}, i < at && !skipped ? ink("check") : null),
                el("b", {text: s.label}),
                el("span", {class: "ink-2", text: skipped ? "Skipped" : note(s.key) || "—"}));
            })), {"--done": String(Math.max(at, 0) / (STAGES.length - 1))}),
          rejected ? el("p", {class: "job3-closed-note"}, el("span", {class: "tag", text: "Not moving forward"}), " Archive it from More actions when you're ready.") : null);
      }

      // ---------- Requirements against the resume ----------
      async function loadAnalysis(mine) {
        const {job, master} = current;
        try {
          const a = await api().jobs.analyze(job.id);
          if (mine !== seq) return;
          const host = el("div", {class: "job3-fitpanel"});
          fill(parts.req, el("div", {class: "paper-head"}, el("h2", {id: "job3-req-h", text: "What they're asking for"})), host);
          window.FitPanel.render(host, {
            analysis: a, master, key: window.Fit.keyFor(job),
            //the score beside "Next step" and the glance under the title follow every correction
            onChange: adj => {
              fillDecide({have: adj.required.have.length, total: adj.total, percent: adj.percent});
              window.Listing.fillRequirements(parts.hero.querySelector(".glance-reqs"), adj, {onMore: () => parts.req.scrollIntoView({block: "start", behavior: window.UI.fullMotion() ? "smooth" : "auto"})});
            },
          });
        } catch (error) {
          if (mine !== seq) return;
          fillDecide({have: 0, total: 0, percent: 0});
          fill(parts.req, el("div", {class: "paper-head"}, el("h2", {id: "job3-req-h", text: "What they're asking for"})),
            el("p", {class: "ink-2", text: error.message}),
            error.code === "conflict" ? el("button", {type: "button", class: "btn", text: "Start your resume", onclick: () => window.App.go("resume")}) : null);
        }
      }

      // ---------- Pay and place ----------
      const PAY = {well_above: "Well above market", above: "Above market", in_line: "At market", below: "Below market", well_below: "Well below market"};
      const BENEFITS = {strong: "Strong", decent: "Decent", basic: "Limited", unclear: "Unclear", unlisted: "Not listed"};
      const TONE = {well_above: "good", above: "good", in_line: "warn", below: "urgent", well_below: "urgent",
        comfortable: "good", okay: "warn", tight: "urgent", short: "urgent",
        strong: "good", decent: "warn", basic: "urgent"};
      const LIFE = {comfortable: "Comfortable", okay: "Workable", tight: "Tight", short: "Short"};
      async function loadMarket(mine, cost) {
        const {job} = current;
        //The bundled market figures are US-only; never put a US median or H-1B note beside a posting
        //the cost panel already marks as outside the United States.
        if (cost && cost.supported === false) {
          const host = document.getElementById("job3-market");
          if (host) { host.hidden = true; host.replaceChildren(); }
          return;
        }
        try {
          const sig = await window.Market.signals(job.position_title || "", job.raw_text || "", job.location || "", []);
          if (mine !== seq) return;
          let host = document.getElementById("job3-market");
          if (!host) {
            host = el("div", {class: "job3-market", id: "job3-market"});
            parts.pay.appendChild(host);
            parts.pay.hidden = false;
          }
          const ls = window.Market.lines(sig);
          if (!ls.length) { host.hidden = true; return; }
          fill(host, ls.map(line => el("p", {class: "ink-2 job3-market-line", text: line})));
          host.hidden = false;
        } catch { /* market lines are additive; the rest of the page stands */ }
      }

      async function loadCost(mine) {
        const {job} = current;
        if (!job.raw_text && !job.pay_min && !job.position_title) return;
        try {
          const c = await api().cost.analyze({title: job.position_title || "", location: job.location || "", work_mode: job.work_mode || "",
            pay_min: job.pay_min || 0, pay_max: job.pay_max || 0, text: job.raw_text || ""});
          if (mine !== seq || !c) return undefined;
          const p = c.pay;
          let scale = null;
          if (p?.market_low && p?.market_high) {
            const lo = Math.min(p.market_low, p.min || p.market_low) * 0.85;
            const hi = Math.max(p.market_high, p.max || p.market_high) * 1.1;
            const pos = n => `${((n - lo) / (hi - lo)) * 100}%`;
            scale = el("div", {class: "job3-scale-wrap"},
              el("div", {class: "job3-scale", "aria-hidden": "true"},
                styled(el("i"), {left: pos(p.market_low), width: `calc(${pos(p.market_high)} - ${pos(p.market_low)})`}),
                p.listed ? styled(el("em"), {left: pos(((p.min || 0) + (p.max || p.min || 0)) / 2)}) : null),
              el("p", {class: "ink-2 job3-scale-l"}, `Typical here: ${money(p.market_low)} to ${money(p.market_high)}`,
                p.listed ? [" · ", el("span", {text: "posted midpoint in gold"})] : null));
          }
          const b = c.benefits;
          const bTag = b?.rating && BENEFITS[b.rating]
            ? el("span", {class: `tag${TONE[b.rating] ? ` tag-${TONE[b.rating]}` : ""}`, text: BENEFITS[b.rating]})
            : null;
          fill(parts.pay,
            el("div", {class: "paper-head"}, el("h2", {id: "job3-pay-h", text: "Pay and place"}),
              p?.verdict && PAY[p.verdict] ? el("span", {class: `tag tag-${TONE[p.verdict]}`, text: PAY[p.verdict]}) : null),
            payLine(job) ? el("div", {class: "job3-amt display", text: payLine(job)}) : null,
            // a silent posting shows the market band, always called an estimate, with its source and date
            !payLine(job) && p && !p.listed && p.market_low && p.market_high ? [
              el("div", {class: "job3-amt display", text: `Estimated ${money(p.market_low)} to ${money(p.market_high)}`}),
              el("p", {class: "ink-2 job3-est", text: `Estimated by Fistbump for this role and place, not listed by the employer. Data from ${c.data_updated_at || "the bundled figures"}${(c.sources || []).filter(x => x.category === "pay").map(x => `, ${x.name}`).join("")}.`})] : null,
            window.Listing.marketChip(c),
            scale,
            el("p", {class: "job3-pay-sum", text: c.summary}),
            bTag ? el("p", {class: "ink-2 job3-life"}, "Benefits: ", bTag,
              b.found?.length ? ` ${b.found.slice(0, 4).join(", ")}${b.found.length > 4 ? ` +${b.found.length - 4}` : ""}` : "") : null,
            c.lifestyle ? el("p", {class: "ink-2 job3-life"}, `Living in ${c.location?.label || "this area"}: `,
              el("span", {class: `tag tag-${TONE[c.lifestyle.verdict] || "warn"}`, text: LIFE[c.lifestyle.verdict] || c.lifestyle.verdict}),
              ` ${(c.lifestyle.headline || "").replace(/^[A-Za-z]+:\s*/, "")}`) : null, //the tag already says the verdict
            el("p", {class: "ink-2 job3-est", text: "Estimates from average figures, not live prices."}),
            window.Listing.payTransparency(c, safeURL),
            el("div", {class: "job3-market", id: "job3-market"}),
            window.Listing.sources(c, safeURL));
          parts.pay.hidden = false;
          return c;
        } catch {
          //the rest of the page stands without it
        }
      }

      // ---------- More like this ----------
      // Saved jobs with a similar title and company, matched locally from cached vectors. The
      // section stays hidden when no embedding model is installed or nothing is similar.
      async function loadSimilar(mine) {
        const {job} = current;
        try {
          const res = await api().jobs.similar(job.id);
          if (mine !== seq || !res?.similar?.length) return;
          fill(parts.similar,
            el("div", {class: "paper-head"}, el("h2", {id: "job3-similar-h", text: "More like this"})),
            el("p", {class: "ink-2 job3-similar-note", text: "Saved jobs with a similar title and company, matched on this computer."}),
            el("div", {class: "job3-similar-list"}, res.similar.map(s =>
              el("button", {type: "button", class: "btn btn-text job3-similar-open", onclick: () => window.JobPage.open(s.id)},
                el("b", {text: s.position_title || "Untitled job"}),
                el("span", {class: "ink-2", text: ` · ${s.company_name || "Unknown company"}`}),
                el("span", {class: "tag", text: `${Math.round(s.similarity * 100)}% similar`})))));
          parts.similar.hidden = false;
        } catch {
          //No embedding model, or nothing similar: the rest of the page stands without it.
        }
      }

      // ---------- Related experience ----------
      // Resume sections the local semantic comparison found related to this posting, next to
      // the deterministic skill analysis, which stays the default view. Hidden when there is no
      // model, nothing clears the threshold, or the user hid it.
      const SEMANTIC_DISMISS_KEY = "fistbump:semantic-related-dismissed";
      const semanticDismissed = id => {
        try {
          return JSON.parse(localStorage.getItem(SEMANTIC_DISMISS_KEY) || "[]").includes(id);
        } catch {
          return false;
        }
      };
      async function loadSemanticRelated(mine) {
        const {job} = current;
        if (semanticDismissed(job.id)) return;
        try {
          const res = await api().jobs.semanticRelated(job.id);
          if (mine !== seq || !res?.related?.length) return;
          fill(parts.semantic,
            el("div", {class: "paper-head"}, el("h2", {id: "job3-semantic-h", text: "Related experience"}),
              el("button", {type: "button", class: "btn btn-text", text: "Hide", onclick: () => {
                try {
                  const list = JSON.parse(localStorage.getItem(SEMANTIC_DISMISS_KEY) || "[]");
                  localStorage.setItem(SEMANTIC_DISMISS_KEY, JSON.stringify([...new Set([...list, job.id])]));
                } catch { /* storage trouble must not break the page */ }
                parts.semantic.hidden = true;
              }})),
            el("p", {class: "ink-2 job3-similar-note", text: "Resume sections related to this posting, matched on this computer. The skill analysis stays deterministic."}),
            el("div", {class: "job3-semantic-list"}, res.related.map(r =>
              el("div", {class: "job3-semantic-item"},
                el("div", {},
                  el("b", {text: r.section}),
                  el("span", {class: "tag", text: `${Math.round(r.score * 100)}% related`}),
                  r.excerpt ? el("p", {class: "ink-2 job3-semantic-excerpt", text: r.excerpt}) : null)))));
          parts.semantic.hidden = false;
        } catch {
          //No embedding model, or nothing related: the rest of the page stands without it.
        }
      }

      // ---------- Notes ----------
      function fillNotes() {
        const {app, job} = current;
        const area = el("textarea", {class: "job3-notes-area", rows: "5", "aria-labelledby": "job3-notes-h",
          placeholder: "Recruiter names, what to ask, how it went. Saved as you type."});
        area.value = app?.notes || "";
        const status = el("span", {class: "ink-2 job3-saved", "aria-live": "polite"});
        let timer = null;
        const mySeq = seq;
        const targetJobId = job.id;
        area.addEventListener("input", () => {
          clearTimeout(timer);
          status.textContent = "";
          const text = area.value;
          timer = setTimeout(async () => {
            if (mySeq !== seq) return;
            try {
              if (current.app && current.job?.id === targetJobId) {
                current.app = await api().applications.update(current.app.id, {notes: text});
              } else {
                const created = await api().applications.create({job_id: targetJobId, notes: text});
                if (mySeq !== seq) return;
                current.app = created;
                notify("applications");
                fillPath();
                fillReflections();
              }
              if (mySeq === seq) status.textContent = "Saved";
            } catch (error) {
              if (mySeq === seq) status.textContent = error.message;
            }
          }, 600);
        });
        fill(parts.notes,
          el("div", {class: "paper-head"}, el("h2", {id: "job3-notes-h", text: "Notes"}), status),
          area,
          !app ? el("p", {class: "ink-2 job3-notes-hint", text: "Writing a note starts tracking this job."}) : null,
          window.Templates?.forStatus(app?.status, job) ? el("button", {type: "button", class: "quiet", text: "Copy a message for this stage", onclick: async event => {
            const button = event.currentTarget;
            try { await navigator.clipboard.writeText(window.Templates.forStatus(current.app?.status, job)); status.textContent = "Message copied"; }
            catch { status.textContent = "Could not copy"; }
            button.blur();
          }}) : null);
      }

      // ---------- After the interview ----------
      //A short note per interview planned for this job: what was asked, how it went, what to study. Kept on this
      //computer; later prep packs for the same company quote it.
      async function fillReflections() {
        const {job, app} = current;
        const host = parts.reflect;
        if (!app) { host.hidden = true; return; }
        let notes = [], plans = [];
        try {
          [notes, plans] = await Promise.all([
            api().reflections.list(app.id),
            api().events.list({}).then(list => (list || []).filter(e => e.kind === "interview" && e.job_id === job.id)),
          ]);
        } catch { host.hidden = true; return; }
        if (parts.reflect !== host || current.app?.id !== app.id) return; //another job was opened meanwhile
        const reflected = new Set(notes.map(n => n.event_id));
        const open = plans.filter(e => !reflected.has(e.id)).sort((a, b) => (a.starts_at < b.starts_at ? 1 : -1));
        host.hidden = !notes.length && !open.length;
        if (host.hidden) return;
        const day = iso => (iso || "").slice(0, 10);
        const status = el("span", {class: "ink-2 job3-saved", role: "status"});
        const redraw = () => fillReflections();
        const form = (event, existing) => {
          const rating = el("select", {class: "jl3-move", "aria-label": "How it went, 1 to 5"},
            el("option", {value: "0", text: "Not rated"}), [1, 2, 3, 4, 5].map(n => el("option", {value: String(n), text: `${n} of 5`})));
          rating.value = String(existing?.rating || 0);
          const area = (label, value, placeholder) => el("textarea", {class: "job3-notes-area job3-reflect-area", rows: "2", "aria-label": label, placeholder, maxlength: "4000"}, value || "");
          const asked = area("What was asked", existing?.asked, "What they asked");
          const went = area("How it went", existing?.how_it_went, "How it went");
          const study = area("What to study", existing?.study, "What to study before the next round");
          const save = el("button", {type: "button", class: "btn btn-primary", text: existing ? "Save changes" : "Save reflection"});
          save.addEventListener("click", async () => {
            save.disabled = true;
            const body = {rating: Number(rating.value), asked: asked.value, how_it_went: went.value, study: study.value};
            try {
              if (existing) await api().reflections.update(existing.id, body);
              else await api().reflections.create(app.id, {...body, event_id: event.id});
              redraw();
            } catch (error) { status.textContent = error.message; save.disabled = false; }
          });
          return el("div", {class: "job3-reflect-form"}, rating, asked, went, study, el("div", {class: "job3-reflect-actions"}, save));
        };
        const pick = el("select", {class: "jl3-move", "aria-label": "Which interview"}, open.map(e => el("option", {value: String(e.id), text: `${e.title} · ${day(e.starts_at)}`})));
        const formHost = el("div", {});
        const showNew = () => { const e = open.find(x => String(x.id) === pick.value); fill(formHost, e ? form(e, null) : null); };
        pick.addEventListener("change", showNew);
        const card = n => {
          const view = el("div", {class: "job3-reflect-card"});
          const read = () => fill(view,
            el("div", {class: "job3-reflect-head"}, el("b", {text: `${n.event_title || "Interview"} · ${day(n.event_at)}`}),
              n.rating ? el("span", {class: "tag", text: `${n.rating}/5`}) : null),
            n.asked ? el("p", {}, el("b", {text: "Asked: "}), n.asked) : null,
            n.how_it_went ? el("p", {}, el("b", {text: "How it went: "}), n.how_it_went) : null,
            n.study ? el("p", {}, el("b", {text: "To study: "}), n.study) : null,
            el("div", {class: "job3-reflect-actions"},
              el("button", {type: "button", class: "btn btn-text", text: "Edit", onclick: () => fill(view, form(null, n))}),
              el("button", {type: "button", class: "btn btn-text job3-danger", text: "Delete", onclick: async () => {
                try { await api().reflections.delete(n.id); redraw(); } catch (error) { status.textContent = error.message; }
              }})));
          read();
          return view;
        };
        fill(host,
          el("div", {class: "paper-head"}, el("h2", {id: "job3-reflect-h", text: "After the interview"}), status),
          notes.map(card),
          open.length ? el("div", {class: "job3-reflect-new"},
            el("p", {class: "ink-2", text: notes.length ? "Another interview to reflect on:" : "Capture what you learned while it is fresh. It stays on this computer and shows up in your next prep sheet for this company."}),
            pick, formHost) : null);
        if (open.length) showNew();
      }


      // ---------- Interview journal ----------
      // What happened, the feedback, and lessons for the next round, per interview.
      // Lessons reach the next prep pack for this company.
      async function fillJournal() {
        const {job, app} = current;
        const host = parts.journal;
        if (!app) { host.hidden = true; return; }
        let entries = [], plans = [];
        try {
          [entries, plans] = await Promise.all([
            api().journal.list(app.id),
            api().events.list({}).then(list => (list || []).filter(e => e.kind === "interview" && e.job_id === job.id)),
          ]);
        } catch { host.hidden = true; return; }
        if (parts.journal !== host || current.app?.id !== app.id) return;
        host.hidden = !entries.length && !plans.length;
        if (host.hidden) return;
        const day = iso => (iso || "").slice(0, 10);
        const status = el("span", {class: "ink-2 job3-saved", role: "status"});
        const redraw = () => fillJournal();
        const OUTCOMES = window.Journal?.outcomes || [["advanced", "Advanced"], ["rejected", "Rejected"], ["no_response", "No response"], ["withdrawn", "Withdrawn"], ["other", "Other"]];
        const form = (event, existing) => {
          const outcome = el("select", {class: "jl3-move", "aria-label": "Outcome"}, OUTCOMES.map(([v, label]) => el("option", {value: v, text: label})));
          outcome.value = existing?.outcome || "advanced";
          const area = (label, value, placeholder) => el("textarea", {class: "job3-notes-area job3-reflect-area", rows: "2", "aria-label": label, placeholder, maxlength: "4000"}, value || "");
          const feedback = area("Feedback received", existing?.feedback, "What they said afterwards");
          const lessons = area("Lessons for next time", existing?.lessons, "What to do differently next round");
          const save = el("button", {type: "button", class: "btn btn-primary", text: existing ? "Save changes" : "Save journal entry"});
          save.addEventListener("click", async () => {
            save.disabled = true;
            const body = {outcome: outcome.value, feedback: feedback.value, lessons: lessons.value};
            try {
              if (existing) await api().journal.update(existing.id, body);
              else await api().journal.create(app.id, {...body, event_id: event.id});
              redraw();
            } catch (error) { status.textContent = error.message; save.disabled = false; }
          });
          return el("div", {class: "job3-reflect-form"}, outcome, feedback, lessons, el("div", {class: "job3-reflect-actions"}, save));
        };
        const pick = el("select", {class: "jl3-move", "aria-label": "Which interview"}, plans.map(e => el("option", {value: String(e.id), text: `${e.title} · ${day(e.starts_at)}`})));
        const formHost = el("div", {});
        const showNew = () => { const e = plans.find(x => String(x.id) === pick.value); fill(formHost, e ? form(e, null) : null); };
        pick.addEventListener("change", showNew);
        const card = n => {
          const view = el("div", {class: "job3-reflect-card"});
          const read = () => fill(view,
            el("div", {class: "job3-reflect-head"}, el("b", {text: `${n.event_title || "Interview"} · ${day(n.event_at)}`}),
              el("span", {class: "tag", text: n.outcome})),
            n.feedback ? el("p", {}, el("b", {text: "Feedback: "}), n.feedback) : null,
            n.lessons ? el("p", {}, el("b", {text: "Lesson: "}), n.lessons) : null,
            el("div", {class: "job3-reflect-actions"},
              el("button", {type: "button", class: "btn btn-text", text: "Edit", onclick: () => fill(view, form(null, n))}),
              el("button", {type: "button", class: "btn btn-text job3-danger", text: "Delete", onclick: async () => {
                try { await api().journal.delete(n.id); redraw(); } catch (error) { status.textContent = error.message; }
              }})));
          read();
          return view;
        };
        fill(host,
          el("div", {class: "paper-head"}, el("h2", {id: "job3-journal-h", text: "Interview journal"}), status),
          entries.map(card),
          plans.length ? el("div", {class: "job3-reflect-new"},
            el("p", {class: "ink-2", text: "Record what happened and what you learned. Lessons show up in your next prep sheet for this company."}),
            pick, formHost) : null);
        if (plans.length) showNew();
      }


      // ---------- References ----------
      async function fillReferencePeople() {
        const {app} = current;
        const host = parts.references;
        if (!app) { host.hidden = true; return; }
        let list = [];
        try { list = await api().references.list(app.id); } catch { host.hidden = true; return; }
        if (parts.references !== host || current.app?.id !== app.id) return;
        host.hidden = false;
        const status = el("span", {class: "ink-2 job3-saved", role: "status"});
        const redraw = () => fillReferencePeople();
        const name = el("input", {type: "text", "aria-label": "Reference name", placeholder: "Rae Lin"});
        const contact = el("input", {type: "text", "aria-label": "Reference contact", placeholder: "Email or phone"});
        const notes = el("textarea", {class: "job3-notes-area job3-reflect-area", rows: "2", "aria-label": "Reference notes", placeholder: "How you know them"});
        let versions = [];
        try { versions = await api().resumes.list() || []; } catch {}
        if (parts.references !== host || current.app?.id !== app.id) return;
        let editing = null;
        const shared = el("fieldset", {class: "job3-shared-versions"});
        // A version deleted since it was shared keeps its name, so editing does not drop it.
        const drawShared = chosen => {
          const labels = [...new Set([...versions.map(v => v.version_label), ...chosen])].filter(Boolean);
          shared.hidden = !labels.length;
          fill(shared, el("legend", {text: "Resume versions shared"}),
            labels.map(label => {
              const box = el("input", {type: "checkbox", value: label});
              box.checked = chosen.includes(label);
              return el("label", {}, box, el("span", {text: label}));
            }));
        };
        drawShared([]);
        const add = el("button", {type: "button", class: "btn btn-primary", text: "Add reference"});
        const cancel = el("button", {type: "button", class: "btn btn-text", text: "Cancel", hidden: "hidden", onclick: () => redraw()});
        add.addEventListener("click", async () => {
          const body = {name: name.value, contact: contact.value, notes: notes.value,
            resume_versions: [...shared.querySelectorAll("input:checked")].map(box => box.value)};
          try {
            if (editing) await api().references.update(editing, body);
            else await api().references.create(app.id, body);
            redraw();
          } catch (error) { status.textContent = error.message; }
        });
        const edit = r => {
          editing = r.id;
          name.value = r.name;
          contact.value = r.contact || "";
          notes.value = r.notes || "";
          drawShared(r.resume_versions || []);
          add.textContent = "Save changes";
          cancel.hidden = false;
          name.focus();
        };
        fill(host,
          el("div", {class: "paper-head"}, el("h2", {id: "job3-references-h", text: "References"}), status),
          (list || []).map(r => el("div", {class: "job3-reflect-card"},
            el("div", {class: "job3-reflect-head"}, el("b", {text: r.name})),
            r.contact ? el("p", {text: r.contact}) : null,
            r.notes ? el("p", {text: r.notes}) : null,
            r.resume_versions?.length ? el("p", {class: "ink-2", text: `Shared: ${r.resume_versions.join(", ")}`}) : null,
            el("button", {type: "button", class: "btn btn-text", text: "Edit", onclick: () => edit(r)}),
            el("button", {type: "button", class: "btn btn-text job3-danger", text: "Delete", onclick: async () => {
              try { await api().references.delete(r.id); redraw(); } catch (error) { status.textContent = error.message; }
            }}))),
          el("div", {class: "job3-reflect-form"}, name, contact, notes, shared,
            el("div", {class: "job3-reflect-actions"}, add, cancel)));
      }

      // interview scheduling with IANA timezones.
      async function fillInterviews() {
        const {app} = current;
        const host = parts.interviews;
        if (!app) { host.hidden = true; return; }
        let list = [];
        try { list = await api().interviews.list(app.id); } catch { host.hidden = true; return; }
        if (parts.interviews !== host || current.app?.id !== app.id) return;
        host.hidden = false;
        const status = el("span", {class: "ink-2 job3-saved", role: "status"});
        const startsAt = el("input", {type: "datetime-local", "aria-label": "Interview start"});
        const zone = el("select", {"aria-label": "Interview timezone"},
          ["UTC", "America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "Europe/London", "Europe/Berlin", "Asia/Tokyo", "Australia/Sydney"].map(z => el("option", {value: z}, z)));
        const label = el("input", {type: "text", "aria-label": "Interview label", placeholder: "Final round"});
        const add = el("button", {type: "button", class: "btn btn-primary", text: "Schedule interview"});
        add.addEventListener("click", async () => {
          if (!startsAt.value) { status.textContent = "Choose a date and time first."; return; }
          const parsed = new Date(startsAt.value);
          if (Number.isNaN(parsed.getTime())) { status.textContent = "That date and time could not be read."; return; }
          add.disabled = true;
          add.setAttribute("aria-busy", "true");
          status.textContent = "";
          try {
            await api().interviews.create(app.id, {starts_at: parsed.toISOString(), timezone: zone.value, duration_minutes: 60, label: label.value});
            fillInterviews();
          } catch (error) {
            status.textContent = error.message;
            add.disabled = false;
            add.removeAttribute("aria-busy");
          }
        });
        const fmtTime = iso => {
          const d = new Date(iso);
          return Number.isNaN(d.getTime()) ? iso : new Intl.DateTimeFormat(window.I18n?.locale?.() || undefined, {dateStyle: "medium", timeStyle: "short"}).format(d);
        };
        fill(host,
          el("div", {class: "paper-head"}, el("h2", {id: "job3-interviews-h", text: "Interviews"}), status),
          (list || []).map(i => el("div", {class: "job3-reflect-card"}, el("p", {text: `${i.label || "Interview"} — ${fmtTime(i.starts_at)} (${i.timezone}, ${i.duration_minutes} min)`}))),
          el("div", {class: "job3-reflect-form"}, startsAt, zone, label,
            el("div", {class: "job3-reflect-actions"}, add)));
      }

      // ---------- The posting ----------
      function fillPosting() {
        const {job} = current;
        const reqs = Array.isArray(job.requirements) ? job.requirements.filter(Boolean) : [];
        const full = (job.raw_text || "").trim();
        const text = (job.description || "").trim() || full;
        const body = el("div", {id: "job3-posting-copy", class: "posting-copy job3-posting-text", translate: "no"});
        fill(parts.posting,
          el("div", {class: "paper-head"}, el("h2", {id: "job3-posting-h", text: "The posting"})),
          reqs.length ? el("ul", {class: "job3-reqs", "aria-label": "Requirements"}, reqs.slice(0, 8).map(r => el("li", {text: r, translate: "no"}))) : null,
          text ? body : el("p", {class: "ink-2", text: "No posting text was saved for this job."}));
        if (text) window.Listing.posting(body, {preview: text, full: full || text}); //opens in place, like the listing in Find jobs
      }

      // ---------- Actions ----------
      async function act(run, {leftList = false} = {}) {
        try {
          await run();
          notify("jobs");
          notify("applications");
          if (leftList) forgetListing();
          await refresh();
          return true;
        } catch (error) {
          window.UI.alert(error.message);
          return false;
        }
      }

      const forgetListing = () => {
        try {
          const kept = JSON.parse(localStorage.getItem("fistbump.last-listing") || "null");
          if (kept?.id === current.job.id) localStorage.removeItem("fistbump.last-listing");
        } catch {}
      };

      async function setStatus(status) {
        const {job, app} = current;
        if (!status) return;
        try {
          if (status === "Applied" && app?.status !== "Applied") window.DupGuard.warn(job.id);
          current.app = app ? await api().applications.update(app.id, {status}) : await api().applications.create({job_id: job.id, status});
          notify("applications");
          await refresh();
        } catch (error) {
          const id = error.details?.application_id;
          if (id) return window.App.ensure("tracker").then(() => window.Tracker.open(id));
          window.UI.alert(error.message);
        }
      }

      function editNextStep() {
        const {app} = current;
        const input = el("input", {type: "date", class: "job3-date", value: app?.next_step_date || "", "aria-label": "Follow-up date"});
        const save = el("button", {type: "button", class: "btn btn-primary", text: "Save date", onclick: async () => {
          try {
            current.app = await api().applications.update(app.id, {next_step_date: input.value || null});
            notify("applications");
            await refresh();
          } catch (error) {
            window.UI.alert(error.message);
          }
        }});
        const go = parts.decide.querySelector(".job3-go");
        go.replaceWith(el("div", {class: "job3-date-row"}, input, save));
        input.focus();
      }

      async function trash() {
        const {job, app} = current;
        if (app) {
          if (!await window.UI.ask("This job has an application in the Tracker, so it cannot go to the Trash.\n\nArchive keeps the job hidden without deleting it, and can be undone. Archive it instead?",
            {confirm: "Archive it", title: "Can't trash this job: it has an application"})) return;
          return act(() => api().jobs.archive(job.id, {archive_application: true}), {leftList: true});
        }
        if (!await act(() => api().jobs.trash(job.id), {leftList: true})) return; //a failed move says so; no Undo for what did not happen
        window.UI.undoable(`Moved “${job.position_title}” to the Trash`, {undo: async () => {
          await api().jobs.restore(job.id);
          notify("jobs");
          if (current?.job?.id === job.id) await refresh();
        }});
      }

      async function remove() {
        const {job} = current;
        try {
          if (!await api().confirmJobDeletion([job.id])) return;
          forgetListing();
          notify("jobs");
          notify("applications");
          window.App.go("list");
        } catch (error) {
          window.UI.alert(error.message);
        }
      }

      refresh();
      return refresh;
    },
  };
})();

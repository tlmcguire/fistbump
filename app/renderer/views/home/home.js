// The Home view (v3, "Paper on Night"): a greeting with where things stand, the one thing to do next, this
// month's Pico with a tip, the next seven days, the pipeline as company tiles, and new matches.
// Every panel opens the place it names. It reads the same data the other views keep, so it is drawn again
// every time it is shown. See DESIGN.md for the visual rules and docs/mockups/home-v3.html for the target.
(() => {
  const api = () => window.FistBumpAPI;
  const {el, fill} = window.DomHelpers;

  const HISTORY_KEY = "fistbump.search-history";
  const LISTING_KEY = "fistbump.last-listing";

  const readJSON = key => {
    try {
      return JSON.parse(localStorage.getItem(key) || "null");
    } catch {
      return null;
    }
  };

  //dates follow the app's language, not only the system's
  const locale = () => window.I18n?.locale() || undefined;

  //"Today", "Yesterday" or "Oct 24"
  const day = iso => {
    const then = new Date(iso);
    if (!iso || Number.isNaN(then.getTime())) return "";
    const start = d => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
    const days = Math.round((start(new Date()) - start(then)) / 86400000);
    if (days === 0) return "Today";
    if (days === 1) return "Yesterday";
    return then.toLocaleDateString(locale(), {month: "short", day: "numeric"});
  };

  const greeting = () => {
    const hour = new Date().getHours();
    return hour < 12 ? "Good morning" : hour < 18 ? "Good afternoon" : "Good evening";
  };

  // ---------- Time away ----------

  //When Fistbump was last open. It is read once, when the app starts, so Home can welcome someone back
  //for the rest of that run, and then kept current while the app is open.
  const SEEN_KEY = "fistbump.last-seen";
  const AWAY = [
    {days: 180, text: "It's been over six months. Pico dusted itself off for you."},
    {days: 90, text: "It's been about three months since you were here."},
    {days: 30, text: "It's been about a month since you were here."},
    {days: 14, text: "It's been a couple of weeks since you were here."},
    {days: 7, text: "It's been a week since you were here."},
  ];
  const away = (() => {
    const last = Date.parse(readJSON(SEEN_KEY) || "");
    if (Number.isNaN(last)) return null;
    const days = (Date.now() - last) / 86400000;
    return AWAY.find(a => days >= a.days) || null;
  })();
  const seen = () => {
    try {
      localStorage.setItem(SEEN_KEY, JSON.stringify(new Date().toISOString()));
    } catch {}
  };
  seen();
  setInterval(seen, 10 * 60 * 1000);
  window.addEventListener("beforeunload", seen);

  //Pico, the mascot. Home shows this month's pose, the same art all month, as a season marker.
  const MASCOTS = "views/graphics/mascots";
  const MONTHS = ["01-january", "02-february", "03-march", "04-april", "05-may", "06-june",
    "07-july", "08-august", "09-september", "10-october", "11-november", "12-december"];
  const monthPose = () => `${MASCOTS}/monthly/${MONTHS[new Date().getMonth()]}.png`;

  //A hand-drawn mark from the sprite (#ink-*), drawn in currentColor.
  const ink = (id, cls = "") => {
    const ns = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(ns, "svg");
    svg.setAttribute("class", `ink ink-${id} ${cls}`.trim());
    svg.setAttribute("aria-hidden", "true");
    const use = document.createElementNS(ns, "use");
    use.setAttribute("href", `#ink-${id}`);
    svg.append(use);
    return svg;
  };

  // ---------- Where each row goes ----------

  const openResume = target => {
    window.App.go("resume");
    window.App.ensure("resume").then(() => window.ResumeBuilder.reveal?.(target));
  };
  const openJobs = () => window.App.go("jobs");

  // ---------- What the master resume still lacks ----------

  //Each gap is a row that opens the Resume view at the field or entry to fill in.
  function resumeGaps(master) {
    const p = master.profile;
    if (!p) return [];
    const gaps = [];
    if (!p.full_name) gaps.push({title: "Add your name", detail: "It heads every resume you send", target: {field: "full_name"}});
    if (!p.email && !p.phone) gaps.push({title: "Add how to reach you", detail: "An email address or phone number", target: {field: "email"}});
    if (!p.summary) gaps.push({title: "Write a short summary", detail: "Two or three sentences about what you do best", target: {field: "summary"}});
    if (!master.experiences.length) gaps.push({title: "Add your work experience", detail: "Jobs, internships or volunteer roles", target: {add: "experience"}});
    for (const e of master.experiences.filter(e => !e.impact).slice(0, 2)) {
      gaps.push({title: `Add impact to ${e.job_title}`, detail: e.company_name, target: {kind: "experience", id: e.id, field: "impact"}});
    }
    if (!master.education.length) gaps.push({title: "Add your education", detail: "Schools, degrees or certificates", target: {add: "education"}});
    return gaps;
  }

  // ---------- What needs you ----------

  //Steps due or overdue, suggestions still to decide, and saved jobs with no tailored resume yet: the work in
  //flight, most urgent first. Kept to a few rows; the Tracker and Tailor hold the rest.
  async function pipeline(limit = 4, preloadedApps = null, preloadedJobs = null) {
    //Tracker loads on demand, so fall back to this computer's own date, not the UTC one.
    const today = window.Tracker?.localToday?.() || isoDay(new Date());
    // Home's first paint waits on these, so they are asked for together.
    const [apps, jobs, next, settings] = await Promise.all([
      preloadedApps !== null ? Promise.resolve(preloadedApps) : api().applications.list({}).catch(() => []),
      preloadedJobs !== null ? Promise.resolve(preloadedJobs) : api().jobs.list("").catch(() => []),
      api().interviews?.next().catch(() => null),
      window.api?.settings?.get?.().catch(() => null),
    ]);
    const items = [];
    const named = a => [a.position_title, a.company_name || "Unknown company"].filter(Boolean).join(" at ");
    const soon = isoDay(addDays(new Date(), 14));
    for (const a of (apps || []).filter(a => a.status === "Offered" && !a.archived_at && a.offer_deadline && a.offer_deadline <= soon)) {
      const days = Math.round((new Date(`${a.offer_deadline}T12:00`) - new Date(`${today}T12:00`)) / 86400000);
      items.push({kind: "due", title: named(a), aside: "Open", onclick: () => window.JobPage.open(a.job_id),
        detail: days < 0 ? "The offer deadline has passed" : days === 0 ? "Offer decision due today" : days === 1 ? "Offer decision due in 1 day" : `Offer decision due in ${days} days`});
    }
    if (next?.interview && next.hours_left >= 0 && next.hours_left <= 14 * 24) {
      const a = (apps || []).find(x => x.id === next.interview.application_id);
      if (a) {
        const days = Math.floor(next.hours_left / 24);
        items.push({kind: "due", title: named(a), aside: "Open", onclick: () => window.JobPage.open(a.job_id),
          detail: days === 0 ? `Interview in ${next.hours_left} hours` : days === 1 ? "Interview in 1 day" : `Interview in ${days} days`});
      }
    }
    for (const a of (apps || []).filter(a => a.next_step_date && a.next_step_date <= today && !a.archived_at)
      .sort((x, y) => x.next_step_date < y.next_step_date ? -1 : 1)) {
      items.push({
        kind: "due",
        title: [a.position_title, a.company_name || "Unknown company"].filter(Boolean).join(" at "),
        detail: a.next_step_date < today ? "Next step is overdue" : "Next step is due today",
        aside: "Open", onclick: () => window.JobPage.open(a.job_id),
      });
    }
    const cadence = window.Hints?.cadence(settings);
    for (const {app: a, days} of (window.Hints?.followUps(apps, Date.now(), cadence) || []).slice(0, 2)) {
      if (items.length >= limit) break;
      items.push({kind: "follow", title: [a.position_title, a.company_name || "Unknown company"].filter(Boolean).join(" at "),
        detail: a.status === "Applied" ? `Applied ${days} days ago. Time to follow up?` : `No update in ${days} days. Time to follow up?`, aside: "Open", onclick: () => window.JobPage.open(a.job_id)});
    }
    for (const {app: a, detail} of (window.AppDeadlines?.items(apps, today) || [])) {
      if (items.length >= limit) break;
      items.push({kind: "due", title: [a.position_title, a.company_name || "Unknown company"].filter(Boolean).join(" at "),
        detail, aside: "Open", onclick: () => window.JobPage.open(a.job_id)});
    }
    const tracked = new Set((apps || []).map(a => a.job_id));
    for (const job of (jobs || []).slice(0, 6)) {
      if (items.length >= limit) break;
      const rounds = await api().revisions.list(job.id).catch(() => []);
      const name = [job.position_title, job.company_name].filter(Boolean).join(" at ");
      const latest = rounds?.[0];
      if (latest?.status === "done") {
        const full = await api().revisions.get(latest.id).catch(() => null);
        const left = full ? full.suggestions.filter(s => s.state === "pending").length : 0;
        if (left) {
          items.push({kind: "review", title: name, detail: left === 1 ? "1 suggestion to decide" : `${left} suggestions to decide`,
            aside: "Review", onclick: () => window.App.ensure("tailor").then(() => window.Tailor.open(job.id))});
          continue;
        }
      }
      if (!rounds?.length && !tracked.has(job.id)) {
        items.push({kind: "tailor", title: name, detail: "Saved, not tailored yet", aside: "Tailor", onclick: () => window.App.ensure("tailor").then(() => window.Tailor.open(job.id))});
      }
    }
    return items.slice(0, limit);
  }

  // ---------- Jobs that fit you ----------

  //Matches come from the same Greenhouse search as Find jobs, run with what the profile says: the target
  //positions, the home location and the preferred work mode. They are rated against the resume, so the best
  //fits come first. A search scans many boards, so the answer is kept for half an hour and drawn after Home.
  const MATCH_TTL = 30 * 60 * 1000;
  const MATCH_SHOWN = 5;
  let matchCache = null; // {key, at, items}
  let matchLoad = null; // {key, promise}
  const invalidateMatches = () => {
    matchCache = null;
    matchLoad = null;
  };
  const clearLastListing = () => {
    try { localStorage.removeItem(LISTING_KEY); } catch {}
  };

  const modeOf = p => ["Remote", "Hybrid", "On-site"].includes(p.preferred_mode) ? p.preferred_mode : "Any";
  const matchQuery = p => ({
    keywords: (p.target_positions || []).map(t => String(t).trim()).filter(Boolean).slice(0, 5),
    location: (p.home_location || "").trim(),
    work_mode: modeOf(p),
    use_resume: true,
    sort: "relevance",
    limit: 30,
    //only boards a search has already listed: showing Home must not send a request to every board
    cached_only: true,
  });
  const matchKey = p => JSON.stringify([matchQuery(p), p.updated_at]);

  const payLine = job => {
    const k = n => `$${Math.round(n / 1000)}k`;
    if (job.pay_min && job.pay_max) return job.pay_min === job.pay_max ? k(job.pay_min) : `${k(job.pay_min)}–${k(job.pay_max)}`;
    return job.pay_min || job.pay_max ? k(job.pay_min || job.pay_max) : "";
  };

  async function findMatches(p) {
    const [data, saved] = await Promise.all([
      api().suggest(matchQuery(p)),
      api().jobs.list("", {archived: "include"}).catch(() => []),
    ]);
    const have = new Set((saved || []).filter(j => j.board && j.external_id).map(j => `${j.board}/${j.external_id}`));
    const items = (data.postings || [])
      //a posting that shows less than two in five of its required skills is a stretch, not a match
      .filter(j => !have.has(`${j.board}/${j.external_id}`) && (!j.fit || j.fit.percent >= 40))
      .slice(0, MATCH_SHOWN);
    items.rateLimited = Boolean(data.rate_limited); //Greenhouse skipped some boards or descriptions
    items.nothingCached = !data.boards_searched; //no search has listed any board yet
    items.offline = window.OfflineBanner.isOffline(data); // sources unreachable, or the browser says so
    items.boardsCached = data.boards_cached || 0;
    return items;
  }

  //"Data Analyst, Security Analyst · Remote · Austin, TX"
  const matchScope = p => [
    (p.target_positions || []).slice(0, 3).join(", "),
    modeOf(p) === "Any" ? "" : modeOf(p),
    p.home_location,
  ].filter(Boolean).join(" · ");

  // ---------- Recent searches ----------

  //The search history the Jobs view keeps, described in a line: what, then where and how.
  function recentSearches(limit = 4) {
    const list = readJSON(HISTORY_KEY);
    if (!Array.isArray(list)) return [];
    const seen = new Set();
    const out = [];
    for (const entry of list.filter(entry => entry?.fields && typeof entry.fields === "object")) {
      const f = entry.fields;
      //keywords as a clean line: no stray commas, so a title never reads "data analyst,"
      const text = id => id === "search-keywords"
        ? String(f[id] ?? "").split(",").map(w => w.trim()).filter(Boolean).join(", ")
        : String(f[id] ?? "").trim();
      const title = text("search-keywords") || (text("search-company") && `Jobs at ${text("search-company")}`) || entry.industry || "All jobs";
      const detail = [
        text("search-location"),
        text("search-keywords") && text("search-company") && `at ${text("search-company")}`,
        text("search-work-mode") && text("search-work-mode") !== "Any" && text("search-work-mode"),
        text("search-keywords") && entry.industry,
      ].filter(Boolean).join(" \u00b7 ") || "Anywhere";
      //the same search run twice is one line
      const key = `${title}|${detail}`.toLowerCase();
      if (seen.has(key)) continue;
      seen.add(key);
      out.push({title, detail, aside: day(entry.at), onclick: () => {
        openJobs();
        window.App.ensure("jobs").then(() => window.JobParser.runSearch(f));
      }});
      if (out.length === limit) break;
    }
    return out;
  }

  // ---------- Dates for the next seven days ----------

  const pad = n => String(n).padStart(2, "0");
  const isoDay = d => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  const addDays = (d, n) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);

  //US public holidays and a few days most offices close, by date. The cost figures are US-only too.
  function holidays(year) {
    const nth = (month, weekday, n) => { //the nth weekday of a month; n = -1 is the last
      if (n > 0) {
        const first = new Date(year, month, 1);
        return new Date(year, month, 1 + ((weekday - first.getDay() + 7) % 7) + (n - 1) * 7);
      }
      const last = new Date(year, month + 1, 0);
      return new Date(year, month, last.getDate() - ((last.getDay() - weekday + 7) % 7));
    };
    const list = [
      [new Date(year, 0, 1), "New Year's Day"], [nth(0, 1, 3), "Martin Luther King Jr. Day"], [nth(1, 1, 3), "Presidents' Day"],
      [nth(4, 1, -1), "Memorial Day"], [new Date(year, 5, 19), "Juneteenth"], [new Date(year, 6, 4), "Independence Day"],
      [nth(8, 1, 1), "Labor Day"], [new Date(year, 10, 11), "Veterans Day"], [nth(10, 4, 4), "Thanksgiving"],
      [new Date(year, 11, 24), "Christmas Eve"], [new Date(year, 11, 25), "Christmas Day"], [new Date(year, 11, 31), "New Year's Eve"],
    ];
    return new Map(list.map(([d, name]) => [isoDay(d), name]));
  }

  //What a next step is called, from where the application stands. The tracker keeps a date, not a label.
  const STEP = {
    Interviewing: {label: "Interview", verb: "Prep", tone: "good"},
    Applied: {label: "Follow up", verb: "Open", tone: "urgent"},
    Offered: {label: "Reply to the offer", verb: "Open", tone: "mark"},
    Saved: {label: "Next step", verb: "Open", tone: ""},
  };

  //The next seven days as columns. Overdue steps land on today. Empty Saturday and Sunday share one column.
  function weekColumns(apps, jobs) {
    const now = new Date();
    const today = isoDay(now);
    const days = Array.from({length: 7}, (_, i) => addDays(now, i));
    const last = isoDay(days[6]);
    const off = new Map([...holidays(now.getFullYear()), ...holidays(now.getFullYear() + 1)]);
    const events = new Map(days.map(d => [isoDay(d), []]));
    for (const a of apps) {
      if (!a.next_step_date || a.archived_at || a.status === "Rejected" || a.next_step_date > last) continue;
      const step = STEP[a.status] || STEP.Saved;
      const overdue = a.next_step_date < today;
      events.get(overdue ? today : a.next_step_date)?.push({
        title: overdue ? `${step.label}, overdue` : step.label,
        who: a.company_name || a.position_title || "",
        verb: step.verb,
        tone: overdue ? "urgent" : step.tone,
        open: () => a.status === "Interviewing" ? window.App.ensure("tracker").then(() => window.Tracker.open(a.id)) : openSavedJob(a.job_id),
      });
    }
    const tracked = new Set(apps.map(a => a.job_id));
    for (const j of jobs) {
      const close = (j.close_date || "").slice(0, 10);
      if (!close || close < today || close > last) continue;
      events.get(close)?.push({
        title: "Posting closes",
        who: j.company_name || j.position_title || "",
        verb: tracked.has(j.id) ? "Open" : "Tailor",
        tone: "mark",
        open: () => tracked.has(j.id) ? openSavedJob(j.id) : window.App.ensure("tailor").then(() => window.Tailor.open(j.id)),
      });
    }
    const columns = [];
    for (let i = 0; i < days.length; i++) {
      const d = days[i];
      const key = isoDay(d);
      const next = days[i + 1];
      //an empty weekend is one column, so the week spends its width on days that hold something
      if (d.getDay() === 6 && next && !events.get(key).length && !events.get(isoDay(next)).length && !off.has(key) && !off.has(isoDay(next))) {
        columns.push({date: d, weekend: true, events: []});
        i++;
        continue;
      }
      columns.push({date: d, today: key === today, holiday: off.get(key), events: events.get(key)});
    }
    return columns;
  }

  // ---------- Stages, for the pipeline ----------

  const STAGES = [
    {key: "saved", label: "Saved"}, {key: "tailored", label: "Tailored"}, {key: "applied", label: "Applied"},
    {key: "interview", label: "Interview"}, {key: "offer", label: "Offer"},
  ];
  const APP_STAGE = {Applied: "applied", Interviewing: "interview", Offered: "offer"};

  //Each active job in one stage: the tracker's status once it has applied; before that, Tailored when a round of
  //suggestions has finished, else Saved. Rejected and archived jobs are left out.
  async function stagesOf(apps, jobs) {
    const appOf = new Map(apps.filter(a => !a.archived_at).map(a => [a.job_id, a]));
    const list = jobs.slice(0, 60);
    const rounds = await Promise.all(list.map(j => {
      const a = appOf.get(j.id);
      return a && APP_STAGE[a.status] ? null : api().revisions.list(j.id).catch(() => []);
    }));
    const byStage = Object.fromEntries(STAGES.map(s => [s.key, []]));
    list.forEach((j, i) => {
      const a = appOf.get(j.id);
      if (a?.status === "Rejected") return;
      const stage = a && APP_STAGE[a.status] ? APP_STAGE[a.status] : rounds[i]?.some(r => r.status === "done") ? "tailored" : "saved";
      byStage[stage].push({job: j, app: a});
    });
    return byStage;
  }

  // ---------- Pico's tip: the skill your jobs ask for most that the resume lacks ----------

  const TIP_KEY = "fistbump.home-tip-dismissed";
  async function gapTip(byStage) {
    const active = ["saved", "tailored", "applied", "interview"].flatMap(k => byStage[k]).map(e => e.job).slice(0, 25);
    if (active.length < 2) return null;
    // One round trip for all of them: the batch endpoint answers per job, unknown ids carry an error.
    const batch = await api().jobs.analyzeBatch(active.map(j => j.id)).catch(() => null);
    const results = (batch?.results || []).map(r => r.error ? null : r.result);
    const count = new Map();
    for (const r of results) {
      for (const skill of new Set(r?.required?.tech?.missing || [])) count.set(skill, (count.get(skill) || 0) + 1);
    }
    const dismissed = readJSON(TIP_KEY) || [];
    const [skill, n] = [...count].filter(([k]) => !dismissed.includes(k)).sort((a, b) => b[1] - a[1])[0] || [];
    return skill && n >= 2 ? {skill, n, of: active.length} : null;
  }
  const dismissTip = skill => {
    const list = readJSON(TIP_KEY) || [];
    try { localStorage.setItem(TIP_KEY, JSON.stringify([...new Set([...list, skill])].slice(-40))); } catch {}
  };

  const openSavedJob = id => window.JobPage.open(id);

  // ---------- The cards, for the layout ----------

  //Each card Home draws has a stable id. The default order is today's layout, so nothing moves until the person
  //edits it. A card added elsewhere registers itself the same way (see js/home-layout.js) and Home draws it.
  function registerCards() {
    const add = window.HomeLayout?.register;
    if (!add) return;
    add({id: "hero", label: "Greeting and next step", hide: false}); //it holds the page's heading, so it stays
    add({id: "scene", label: "Pico"});
    add({id: "agenda", label: "Today's agenda"});
    add({id: "activity", label: "Search activity"});
    add({id: "goal", label: "Weekly goal"});
    add({id: "week", label: "Next 7 days"});
    add({id: "pipe", label: "Your jobs"});
    add({id: "matches", label: "New matches"});
  }
  registerCards();
  //Enabled optional widgets are restored here, after their default-position anchors exist.
  window.HomeWidgets?.restore?.();

  // ---------- The view ----------

  //Home's grid redraw, for Settings (suggested layouts and Reset) while Home is not the visible view.
  let homeRedraw = null;
  let homeInvalidateCard = null;

  function mount(container) {
    container.classList.add("v3", "home3");
    const scroll = el("div", {class: "home3-scroll"});
    //the Edit layout bar or panel sits above the grid and outlives every redraw of the cards
    const grid = el("div", {class: "home3-grid"});
    container.replaceChildren(scroll);

    let seq = 0;
    async function refresh() {
      const mine = ++seq;
      const [master, apps, jobs] = await Promise.all([
        api().resume.get().catch(() => null),
        api().applications.list({}).catch(() => []),
        api().jobs.list("").catch(() => []),
      ]);
      const [needs, byStage] = await Promise.all([
        pipeline(8, apps || [], jobs || []).catch(() => []),
        stagesOf(apps || [], jobs || []).catch(() => Object.fromEntries(STAGES.map(s => [s.key, []]))),
      ]);
      if (mine !== seq) return;
      // Drop the remembered "Keep reading" listing if it was a saved job that was deleted, trashed, or archived.
      const kept = readJSON(LISTING_KEY);
      if (kept?.id && !(jobs || []).some(j => j.id === kept.id)) clearLastListing();
      const state = {master: master || {profile: null, experiences: [], education: []}, apps: apps || [], jobs: jobs || [], needs, byStage, tip: null};
      render(state);
      celebrate(state);
      //the tip runs the skill analysis over every active job, so it arrives after the rest of Home
      const tip = await gapTip(byStage).catch(() => null);
      if (mine !== seq || !tip) return;
      state.tip = tip;
      fillScene(state, true);
    }

    let parts = {};
    // ---------- Jiggle mode: hold a card and the whole grid offers to move ----------
    //No menu to open: hold any card for a moment and every card shakes, ready to be dragged
    //anywhere; clicking the background, pressing Escape or the Done pill ends it. Hidden cards come
    //back from Settings, and a keyboard person enters with the same control Tab finds first.
    let jiggling = false;
    const L = () => window.HomeLayout;
    const labelOf = id => L().get(id)?.label || id;
    const skillLabel = value => window.UI?.skillLabel?.(value) || value;
    const knownIds = () => L().list().filter(c => parts[c.id]).map(c => c.id);
    const currentLayout = () => L().resolve(window.Prefs.get("homeLayout"), knownIds());
    const saveLayout = layout => {
      const saved = L().normalize(window.Prefs.get("homeLayout"));
      const present = new Set(L().list().map(c => c.id));
      const next = L().toPref(layout, L().list().map(c => c.id));
      if (next.order.length) {
        next.order.push(...saved.order.filter(id => !present.has(id)));
        next.hidden.push(...saved.hidden.filter(id => !present.has(id)));
        next.pinned.push(...saved.pinned.filter(id => !present.has(id)));
      }
      const unknownScales = Object.fromEntries(Object.entries(saved.scales || {}).filter(([id]) => !present.has(id)));
      if (Object.keys(unknownScales).length) next.scales = {...(next.scales || {}), ...unknownScales};
      window.Prefs.set("homeLayout", next);
    };
    const jiggleDone = el("button", {type: "button", class: "home3-jiggle-done", hidden: true, onclick: () => setJiggle(false, jiggleEntry)}, "Done");
    const jiggleEntry = el("button", {type: "button", id: "home-jiggle-entry", class: "visually-hidden", onclick: () => setJiggle(true)}, "Rearrange Home cards");
    const setJiggle = (on, returnFocusTo = null) => {
      if (jiggling === on) return;
      if (on && !lastState?.master?.profile) return; //the first-run screen has no layout to move
      jiggling = on;
      if (!on) {
        clearHold?.();
        window.HomeDrag?.cancel?.();
      }
      grid.classList.toggle("jiggling", on);
      jiggleDone.hidden = !on;
      for (const card of [...grid.children]) {
        if (!card.dataset.card) continue;
        if (on) card.setAttribute("tabindex", "0");
        else card.removeAttribute("tabindex");
        drawBadges(card);
      }
      if (on) {
        window.UI?.announce?.("Rearranging Home. Drag a card to a highlighted drop zone, resize it with the + and − badges, or move the focused card with Alt and the arrow keys. Click away or press Escape to finish.");
        (returnFocusTo?.isConnected ? returnFocusTo : grid.querySelector("[data-card]"))?.focus({preventScroll: true});
      } else if (returnFocusTo) returnFocusTo.focus({preventScroll: true});
    };
    const restoreBadgeFocus = (id, cls) => {
      const target = grid.querySelector(`[data-card="${id}"] > .home3-badge.${cls}`);
      if (target && !target.disabled) target.focus({preventScroll: true});
      else grid.querySelector(`[data-card="${id}"]`)?.focus({preventScroll: true});
    };
    //While jiggling, each card carries the iOS-style badges: hide, pin to top, and size.
    const drawBadges = card => {
      if (!card.dataset.card) return;
      const id = card.dataset.card;
      const layout = currentLayout();
      let created = false;
      const make = (cls, glyph, label, pressed, act) => {
        let b = card.querySelector(`:scope > .home3-badge.${cls}`);
        if (!jiggling) { b?.remove(); return; }
        if (!b) {
          b = el("button", {type: "button", class: `home3-badge ${cls}`, onclick: event => { event.stopPropagation(); act(); }});
          card.prepend(b);
          created = true;
        }
        b.replaceChildren(glyph);
        b.setAttribute("aria-label", label);
        b.title = label;
        if (pressed !== null) b.setAttribute("aria-pressed", String(pressed));
      };
      const pinned = layout.pinned.includes(id);
      if (L().get(id)?.hide !== false) {
        make("hide", ink("x"), `Hide ${labelOf(id)}`, null, () => {
          const nextSiblingId = card.nextElementSibling?.matches?.("[data-card]") ? card.nextElementSibling.dataset.card : null;
          saveLayout(L().setHidden(currentLayout(), id, true));
          window.UI?.announce?.(`Hid ${labelOf(id)}. Restore it from Settings, in Home layout.`);
          placeCards(lastState);
          const nextTarget = nextSiblingId ? grid.querySelector(`[data-card="${nextSiblingId}"]`) : null;
          (nextTarget || grid.querySelector("[data-card]") || jiggleDone)?.focus({preventScroll: true});
        });
      }
      make("pin", ink("bookmark"), `${pinned ? "Unpin" : "Pin to top"}, ${labelOf(id)}`, pinned, () => {
        const on = !pinned;
        saveLayout(L().setPinned(currentLayout(), id, on));
        window.UI?.announce?.(on ? `Pinned ${labelOf(id)} to the top.` : `Unpinned ${labelOf(id)}.`);
        placeCards(lastState);
        restoreBadgeFocus(id, "pin");
      });
      const scale = L().scaleOf(layout, id);
      const changeScale = (delta, cls) => {
        const next = L().scaleBy(layout, id, delta);
        if (next === layout) return;
        saveLayout(next);
        const percent = Math.round(L().scaleOf(next, id) * 100);
        window.UI?.announce?.(`${labelOf(id)} is now ${percent}% size.`);
        placeCards(lastState);
        restoreBadgeFocus(id, cls);
      };
      make("scale-down", el("span", {"aria-hidden": "true", text: "−"}), `Make ${labelOf(id)} smaller`, null, () => changeScale(-1, "scale-down"));
      make("scale-up", el("span", {"aria-hidden": "true", text: "+"}), `Make ${labelOf(id)} larger`, null, () => changeScale(1, "scale-up"));
      const down = card.querySelector(":scope > .home3-badge.scale-down");
      const up = card.querySelector(":scope > .home3-badge.scale-up");
      if (down) { down.disabled = scale <= L().SCALE_STEPS[0]; down.dataset.scale = String(scale); }
      if (up) { up.disabled = scale >= L().SCALE_STEPS[L().SCALE_STEPS.length - 1]; up.dataset.scale = String(scale); }
      //Keep the established keyboard order stable when badges are created: pin, hide, then
      //smaller/larger. Re-prepending existing badges would steal focus from the active button.
      if (created) {
        for (const cls of ["scale-up", "scale-down", "hide", "pin"]) {
          const badge = card.querySelector(`:scope > .home3-badge.${cls}`);
          if (badge) card.prepend(badge);
        }
      }
    };
    const drawBadgesAll = () => { for (const card of [...grid.children]) drawBadges(card); };
    window.HomeDrag?.attach(grid, {
      canDrag: () => jiggling,
      pinnedCount: () => currentLayout().pinned.filter(id => grid.querySelector(`[data-card="${id}"]`)?.getClientRects().length).length,
      isPinned: id => currentLayout().pinned.includes(id),
      onDrop: (ids, id) => {
        const current = currentLayout();
        const visible = new Set(ids);
        const queue = [...ids];
        //Keep every non-dragged slot (content cards with no data, user-hidden cards) where it was;
        //only the visible cards trade places. Appending hidden ids instead would move them on every drop.
        const order = current.order.map(cardId => visible.has(cardId) ? queue.shift() : cardId).filter(Boolean);
        saveLayout({...current, order: [...order, ...queue]});
        if (id) window.UI?.announce?.(`Moved ${labelOf(id)} to position ${ids.indexOf(id) + 1} of ${ids.length}.`);
        drawBadgesAll();
      },
      onCancel: drawBadgesAll,
    });
    //Hold a card for a moment and the grid shakes; the same held pointer then becomes the drag,
    //so nothing is ever dropped and picked up again.
    let holdTimer = 0;
    let clearHold = null;
    grid.addEventListener("pointerdown", event => {
      if (jiggling || event.button !== 0) return;
      //Buttons, links and fields inside a card own their press; holding one must not shake the grid.
      if (event.target.closest?.("button, a, input, select, textarea, summary, label, [role='button']")) return;
      let card = event.target;
      while (card && card.parentElement !== grid) card = card.parentElement;
      if (!card?.dataset.card) return;
      //Clear any pending hold from a previous pointerdown so two quick presses don't both fire.
      clearHold?.();
      const start = {x: event.clientX, y: event.clientY};
      const clear = () => {
        clearTimeout(holdTimer);
        holdTimer = 0;
        clearHold = null;
        window.removeEventListener("pointermove", onHoldMove);
        window.removeEventListener("pointerup", clear);
        window.removeEventListener("pointercancel", clear);
      };
      clearHold = clear;
      const onHoldMove = e => { if (Math.hypot(e.clientX - start.x, e.clientY - start.y) > 6) clear(); };
      //Capture fresh coordinates at fire time, not the stale pointerdown event from 450ms ago.
      holdTimer = setTimeout(() => {
        clear();
        setJiggle(true, card);
        const fresh = {clientX: start.x, clientY: start.y, target: card, button: 0};
        window.HomeDrag?.begin?.(fresh);
      }, 450);
      window.addEventListener("pointermove", onHoldMove);
      window.addEventListener("pointerup", clear);
      window.addEventListener("pointercancel", clear);
    });
    //Clicking the background ends the jiggle, the way it does on a phone.
    document.addEventListener("pointerdown", event => {
      if (!jiggling) return;
      if (event.target.closest?.(".home3-grid > *, .home3-jiggle-done")) return;
      setJiggle(false);
    }, true);
    //Leaving Home ends the mode too: a grid that shakes on the way back in is a surprise, not a feature.
    window.addEventListener("hashchange", () => setJiggle(false));
    //Escape ends it (and cancels any pending long-press); Alt+arrow moves or resizes the focused card.
    document.addEventListener("keydown", event => {
      if (event.key === "Escape" && holdTimer) {
        clearHold?.();
        return;
      }
      if (!jiggling) return;
      if (event.key === "Escape") {
        event.stopPropagation();
        setJiggle(false, jiggleEntry);
        return;
      }
      const arrows = ["ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight"];
      if (!event.altKey || !arrows.includes(event.key)) return;
      const card = event.target.closest?.("[data-card]");
      if (!card) return;
      event.preventDefault();
      const id = card.dataset.card;
      if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
        const layout = currentLayout();
        const resized = L().scaleBy(layout, id, event.key === "ArrowLeft" ? -1 : 1);
        if (resized === layout) return;
        saveLayout(resized);
        window.UI?.announce?.(`${labelOf(id)} is now ${Math.round(L().scaleOf(resized, id) * 100)}% size.`);
        placeCards(lastState);
        return;
      }
      const layout = currentLayout();
      const moved = L().move(layout, id, event.key === "ArrowUp" ? -1 : 1);
      if (moved === layout) return;
      saveLayout(moved);
      window.UI?.announce?.(`Moved ${labelOf(id)} to position ${moved.order.indexOf(id) + 1} of ${moved.order.length}.`);
      window.HomeDrag?.flip(grid, () => placeCards(lastState), 240);
    });
    homeRedraw = () => placeCards(lastState);
    homeInvalidateCard = id => { delete parts[id]; };
    let lastState = null;

    let checksRequest = 0;
    let activityKey;
    let scheduled = [];
    let checksError = "";
    let totals = null;

    // the trailing seven days of stored run rows. The weekly totals
    // line matches the runs table exactly — no estimation, no re-scoring.
    const WEEK_MS = 7 * 24 * 60 * 60 * 1000;
    const weekTotals = histories => {
      const cutoff = Date.now() - WEEK_MS;
      let found = 0;
      let searches = 0;
      for (const runs of histories || []) {
        const inWeek = (runs || []).filter(run => Date.parse(run.finished_at) >= cutoff);
        if (!inWeek.length) continue;
        searches += 1;
        found += inWeek.reduce((sum, run) => sum + (run.new_count || 0), 0);
      }
      return {found, searches};
    };

    const renderActivity = () => {
      if (!parts.activity) return;
      const approvals = window.AgentApprovals.count?.() || 0;
      const key = JSON.stringify([approvals, scheduled, checksError, totals]);
      if (key === activityKey) return;
      activityKey = key;
      const section = parts.activity;
      section.hidden = !approvals && !scheduled.length && !checksError;
      if (section.hidden) return;
      const focusId = document.activeElement?.id;
      const entryRows = scheduled.map(([entry, schedule]) => {
        const timestamp = schedule.last_run_at && new Date(schedule.last_run_at).toLocaleString(locale(), {dateStyle: "medium", timeStyle: "short"});
        return el("li", {class: "search-check-row"},
          el("div", {}, el("strong", {text: entry.name}),
            el("p", {text: [window.SearchChecks.summary(schedule), timestamp].filter(Boolean).join(" · ")})),
          el("button", {type: "button", id: `home-check-${entry.id}`, "aria-label": `View latest check for ${entry.name}`,
            onclick: () => window.SearchChecks.open(entry, schedule)}, schedule.last_run_at ? "View check" : "Schedule"));
      });
      const changes = new Map();
      for (const [search, schedule] of scheduled) {
        for (const posting of schedule.latest_changes || []) {
          if (!posting.identity) continue;
          const change = changes.get(posting.identity);
          if (change) change.searches.add(search.name);
          else changes.set(posting.identity, {posting, searches: new Set([search.name])});
        }
      }
      const digest = changes.size ? el("details", {},
        el("summary", {text: `${changes.size} distinct listings changed in latest checks`}),
        el("ul", {class: "approval-rows", "aria-label": "Changed listings"},
          [...changes.values()].map(({posting, searches}) => el("li", {class: "search-check-row"},
            el("div", {}, window.SearchChecks.postingLink(posting),
              el("p", {text: [...searches].join(" · ")})))))) : null;
      const totalsLine = totals?.searches ? el("p", {id: "home-search-totals", role: "status",
        text: `${totals.found} new ${totals.found === 1 ? "role" : "roles"} across ${totals.searches} ${totals.searches === 1 ? "search" : "searches"} this week`}) : null;
      fill(section, el("h2", {id: "home-activity-h", text: "Search activity"}),
        totalsLine,
        approvals ? el("div", {class: "search-check-row"},
          el("strong", {text: approvals === 1 ? "1 agent proposal to review" : `${approvals} agent proposals to review`}),
          el("button", {type: "button", id: "home-open-approvals", onclick: () => window.AgentApprovals.open()}, "Open approvals")) : null,
        checksError ? el("p", {role: "status", text: checksError}) : null, digest,
        entryRows.length ? el("ul", {class: "approval-rows", "aria-label": "Scheduled searches"}, entryRows) : null,
        el("p", {class: "home3-activity-manage"},
          el("button", {type: "button", class: "link-button", onclick: () => window.App?.go("automations")}, "Manage schedules in Automations")));
      if (focusId) section.querySelector(`#${CSS.escape(focusId)}`)?.focus();
    };

    async function loadChecks() {
      const searches = window.api?.savedSearches;
      if (!searches?.schedules || container.hidden || document.hidden) return;
      const current = ++checksRequest;
      try {
        const runs = await api().request(() => searches.schedules());
        const entries = runs.length ? await api().savedSearches.list() : [];
        if (current !== checksRequest) return;
        const byId = new Map(entries.map(entry => [entry.id, entry]));
        scheduled = runs.filter(run => byId.has(run.search_id))
          .sort((a, b) => Number(Boolean(b.last_error)) - Number(Boolean(a.last_error))
            || (b.last_run_at || "").localeCompare(a.last_run_at || ""))
          .map(run => [byId.get(run.search_id), run]);
        checksError = "";
        // weekly totals over the scheduled searches' stored run history.
        totals = scheduled.length && searches.history ? weekTotals(await Promise.all(
          scheduled.map(([entry]) => api().request(() => searches.history(entry.id)).catch(() => [])))) : null;
        if (current !== checksRequest) return;
      } catch (error) {
        if (current !== checksRequest) return;
        checksError = `Could not load scheduled searches. ${error.message}`;
        totals = null;
      }
      renderActivity();
    }

    function render(state) {
      const p = state.master.profile;
      parts = {
        hero: el("section", {class: "home3-hero", "data-card": "hero", "aria-labelledby": "home-greeting"}),
        scene: el("section", {class: "home3-scene", "data-card": "scene", "aria-label": "Pico"}),
        adjacentHost: el("div", {id: "adjacent-nudge-host", hidden: true}),
        agenda: el("section", {class: "paper home3-agenda", "data-card": "agenda", "aria-labelledby": "home-agenda-h"}),
        activity: el("section", {class: "paper home3-activity", "data-card": "activity", "aria-labelledby": "home-activity-h", hidden: true}),
        goal: el("section", {class: "paper home3-goal", "data-card": "goal", "aria-labelledby": "home-goal-h", hidden: true}),
        week: el("section", {class: "paper home3-week", "data-card": "week", "aria-labelledby": "home-week-h"}),
        pipe: el("section", {class: "home3-pipe", "data-card": "pipe", "aria-labelledby": "home-pipe-h"}),
        matches: el("section", {class: "paper home3-matches", "data-card": "matches", "aria-labelledby": "home-matches-h"}),
      };
      for (const c of window.HomeLayout?.list() || []) {
        if (c.build && !parts[c.id]) {
          try { parts[c.id] = c.build({state, refresh}); } catch { /* one broken card does not stop Home */ }
        }
      }
      lastState = state;
      scroll.replaceChildren(jiggleEntry, jiggleDone, grid);
      placeCards(state);
      fillHero(state);
      fillScene(state);
      if (p) fillAgenda(state);
      loadAdjacent();
      activityKey = undefined;
      renderActivity();
      loadChecks();
      if (!p) return;
      loadGoal();
      fillWeek(state);
      fillPipe(state);
      renderMatches(p);
      window.UI?.stagger?.(scroll.querySelector(".home3-grid"), 45, 6);
    }

    //The grid holds the cards in the saved order, minus the hidden ones. The first-run screen has no layout.
    function placeCards(state) {
      if (!state) return;
      if (!state.master.profile) {
        grid.replaceChildren(parts.hero, parts.scene, parts.activity, howItWorks());
        for (const card of grid.querySelectorAll("[data-card]")) {
          card.style.setProperty("--home-card-scale", "1");
          card.dataset.scale = "1";
        }
        return;
      }
      //A widget can be added by Settings or the in-app SDK after the first render. Build only the
      //missing card here; a layout-only redraw should not reload every other Home panel.
      for (const c of window.HomeLayout.list()) {
        if (!c.build || parts[c.id]) continue;
        try { parts[c.id] = c.build({state, refresh}); } catch { /* one broken card does not stop Home */ }
      }
      const layout = window.HomeLayout.resolve(window.Prefs.get("homeLayout"), window.HomeLayout.list().filter(c => parts[c.id]).map(c => c.id));
      const locked = id => window.HomeLayout.get(id)?.hide === false;
      const cards = layout.order.filter(id => !layout.hidden.includes(id) || locked(id)).map(id => parts[id]);
      grid.replaceChildren(...cards);
      for (const card of cards) {
        const scale = window.HomeLayout.scaleOf(layout, card.dataset.card);
        card.style.setProperty("--home-card-scale", String(scale));
        card.dataset.scale = String(scale);
      }
      drawBadgesAll();
    }

    // ----- The journey: where you are between a blank profile and an interview -----
    function journey(state) {
      const gaps = resumeGaps(state.master);
      const past = key => state.byStage[key].length;
      const steps = [
        {label: "Resume ready", done: !gaps.length,
          pose: "14-writing.png", line: "Let’s finish your resume together.", then: gaps[0]?.title},
        {label: "Job saved", done: state.jobs.length > 0,
          pose: "05-searching-wide.png", line: "Find a job you like and save it. I’ll check it against your resume."},
        {label: "Tailored", done: past("tailored") + past("applied") + past("interview") + past("offer") > 0,
          pose: "17-tailoring-in-progress.png", line: "Open a saved job and tailor your resume to it. You approve every change."},
        {label: "Applied", done: past("applied") + past("interview") + past("offer") > 0,
          pose: "home/03-youve-got-this.png", line: "Your tailored resume is ready. Time to send one. You’ve got this."},
        {label: "Interview", done: past("interview") + past("offer") > 0,
          pose: "home/03-youve-got-this.png", line: "Keep them coming. Interviews follow applications."},
      ];
      const cur = steps.findIndex(x => !x.done);
      return {steps, cur, doneCount: cur < 0 ? steps.length : cur};
    }

    //The thread under the greeting: finished steps are ticked, the next one is circled by hand. It goes away once it is all done.
    function thread(state) {
      const {steps, cur} = journey(state);
      if (cur < 0) return null;
      return el("ol", {class: "home3-thread", "aria-label": "Your progress"}, steps.map((x, i) => el("li", {
        class: x.done ? "done" : i === cur ? "now" : "", "aria-current": i === cur ? "step" : null},
        el("span", {class: "home3-node"}, x.done ? ink("check") : el("span", {class: "home3-num", text: String(i + 1)}), i === cur ? ink("circle") : null),
        el("span", {class: "home3-step-label", text: x.label}))));
    }

    //A step finished since the last visit is Pico's moment (UI.moment). The first visit only records where you are.
    function celebrate(state) {
      const {doneCount} = journey(state);
      let seen = null;
      try { seen = JSON.parse(localStorage.getItem("fistbump.journey")); } catch {}
      try { localStorage.setItem("fistbump.journey", JSON.stringify(doneCount)); } catch {}
      if (!Number.isInteger(seen) || doneCount <= seen) return;
      window.UI?.moment?.(doneCount - 1);
    }

    // ----- Greeting and Up next -----
    function fillHero(state) {
      const {master, needs} = state;
      const p = master.profile;
      const gaps = resumeGaps(master);
      const kept = readJSON(LISTING_KEY);
      const listing = typeof kept?.raw_text === "string" ? kept : null;
      const today = new Date().toLocaleDateString(locale(), {weekday: "long", month: "long", day: "numeric"});
      const firstName = (p?.full_name || "").split(/\s+/)[0];

      if (!p) {
        fill(parts.hero,
          el("h1", {id: "home-greeting", class: "display-xl"}, "Welcome to ", el("span", {class: "underlined", translate: "no"}, "Fistbump", ink("underline"))),
          el("p", {class: "home3-sub"}, "Start with your master resume. Every version you tailor for a job begins from it, and you can import one you already have."),
          upNext({kicker: "Start here", title: "Your master resume", detail: "Import a file, paste text or fill it in", action: "Begin",
            onclick: () => openResume({field: "full_name"})}));
        return;
      }

      const hello = away ? "Welcome back" : greeting();
      const due = needs.filter(n => n.kind === "due").length;
      const review = needs.filter(n => n.kind === "review").length;
      const waiting = due + review;
      const sub = el("p", {class: "home3-sub"}, el("span", {translate: "no", text: today}));
      const add = (...nodes) => sub.append(" · ", ...nodes);
      if (away) add(away.text);
      else if (waiting === 1) add(el("b", {text: "1 thing needs you today"}));
      else if (waiting) add(el("b", {text: `${waiting} things`}), " need you today");
      else add("Nothing is due today");
      if (gaps.length) {
        add("resume: ", el("a", {href: "#", text: gaps[0].title,
          onclick: event => { event.preventDefault(); openResume(gaps[0].target); }}));
      } else add("resume ready to tailor");

      const next = needs[0];
      const card = listing && !next ? upNext({
        kicker: "Keep reading", own: true, title: [listing.position_title || "Unknown position", listing.company_name].filter(Boolean).join(" at "),
        detail: [listing.location, listing.work_mode].filter(Boolean).join(" · "), action: "Open",
        onclick: () => { openJobs(); window.App.ensure("jobs").then(() => window.JobParser.openListing(listing)); },
      }) : next ? upNext({
        kicker: next.kind === "due" ? "Due now" : next.kind === "review" ? "Ready for your review" : "Up next",
        urgent: next.kind === "due", own: true,
        title: next.title, detail: next.detail,
        action: next.kind === "review" ? "Review changes" : next.kind === "tailor" ? "Tailor resume" : "Open",
        onclick: next.onclick,
      }) : upNext({
        kicker: "Up next", title: "Find your next role", detail: "Search Greenhouse, Lever and Ashby boards by title, place or company",
        action: "Search", onclick: () => window.Omnibox?.focus(),
      });

      fill(parts.hero,
        el("h1", {id: "home-greeting", class: "display-xl"}, hello, ", ", //the greeting alone, so it matches its translation
          el("span", {class: "underlined", translate: "no"}, firstName ? `${firstName}.` : "friend.", ink("underline"))),
        sub, card, p ? thread(state) : null);
    }

    //First run: the three steps, so a new user sees the whole path before starting it.
    function howItWorks() {
      const steps = [
        ["Your master resume", "Everything you have done, in one place. Each tailored version starts from it."],
        ["Add a job", "Search the job boards, paste a link, or paste the posting into the bar below."],
        ["Tailor and review", "See which skills the job asks for, then accept, reject or edit each suggested change."],
      ];
      return el("section", {class: "paper home3-how", "aria-labelledby": "home-how-h"},
        el("div", {class: "paper-head"}, el("h2", {id: "home-how-h", text: "How Fistbump works"})),
        el("div", {class: "home3-steps"}, steps.map(([title, text], i) => el("div", {class: "home3-step"},
          el("span", {class: "num-mark", text: String(i + 1)}), el("b", {text: title}), el("p", {text})))));
    }

    function upNext({kicker, title, detail, action, onclick, urgent = false, own = false}) {
      return el("div", {class: "paper home3-next"},
        el("div", {class: "home3-next-text"},
          urgent ? el("span", {class: "home3-kicker urgent", text: kicker}) : null, //only a deadline earns a label above the heading
          el("h2", {class: "display-l", translate: own ? "no" : undefined, text: title}), //a job's name is not translated
          detail ? el("p", {class: "ink-2", text: detail}) : null),
        el("button", {type: "button", class: "btn btn-primary", text: action, onclick}));
    }

    // ----- Pico and its one bubble -----
    function fillScene(state, animate = false) {
      const p = state.master.profile;
      let bubble = null;
      if (!p) {
        fill(parts.scene,
          el("div", {class: "bubble tail-right"},
            el("h2", {class: "display-m", text: "Hi, I'm Pico."}),
            el("p", {text: "Your job-search sidekick. Everything stays on this computer, and you approve every word."})),
          el("img", {class: "pico", src: monthPose(), alt: ""}));
        return;
      }
      const interview = state.apps.find(a => a.status === "Interviewing" && a.next_step_date
        && a.next_step_date >= isoDay(new Date()) && a.next_step_date <= isoDay(addDays(new Date(), 6)));
      if (state.tip) {
        const {skill, n, of} = state.tip;
        bubble = el("div", {class: "bubble tail-right"},
          el("h2", {class: "display-m"}, el("span", {translate: "no", text: skillLabel(skill)}), ` shows up in ${n} of your ${of} jobs.`),
          el("p", {text: n === 2 ? "Used it? Add it to your resume and your fit goes up on both." : `Used it? Add it to your resume and your fit goes up on all ${n}.`}),
          el("div", {class: "home3-bubble-acts"},
            el("button", {type: "button", class: "btn btn-primary", text: "Add to resume", onclick: () => openResume({add: "experience"})}),
            el("button", {type: "button", class: "btn", text: "Not now", onclick: () => { dismissTip(skill); state.tip = null; fillScene(state); }})));
      } else if (interview) {
        const when = new Date(`${interview.next_step_date}T12:00`).toLocaleDateString(locale(), {weekday: "long"});
        bubble = el("div", {class: "bubble tail-right"},
          el("h2", {class: "display-m"}, `Interview ${when}`, el("span", {translate: "no", text: interview.company_name ? ` with ${interview.company_name.replace(/\.$/, "")}` : ""}), "."), //"Corp." does not end in two dots
          el("p", {text: "Want to prep? The tracker has practice questions for it."}),
          el("div", {class: "home3-bubble-acts"},
            el("button", {type: "button", class: "btn btn-primary", text: "Prep", onclick: () => window.App.ensure("tracker").then(() => window.Tracker.open(interview.id))})));
      } else if (away) {
        bubble = el("div", {class: "bubble tail-right"}, el("p", {class: "home3-bubble-line", text: away.text}));
      }
      let pose = monthPose();
      if (!bubble) {
        const {steps, cur} = journey(state);
        if (cur >= 0 && steps[cur].line) {
          pose = `${MASCOTS}/${steps[cur].pose}`;
          bubble = el("div", {class: "bubble tail-right"}, el("p", {class: "home3-bubble-line"},
            el("span", {text: steps[cur].line}), steps[cur].then ? [" ", el("b", {text: steps[cur].then})] : null));
        }
      }
      fill(parts.scene, bubble, el("img", {class: "pico", src: pose, alt: ""}));
      if (animate && bubble) window.UI?.play?.(bubble, "enter", 320);
    }

    // ----- Weekly goal and streak: opt-in, local, the backend does the counting -----
    const GOAL_PROMPT_KEY = "fistbump.goalPromptDismissed";
    let goalSeq = 0;
    async function loadGoal() {
      const mine = ++goalSeq;
      const goal = await api().applications?.goal?.().catch(() => null);
      if (mine !== goalSeq || !goal) return;
      fillGoal(goal);
    }
    async function saveGoal(n) {
      try {
        await api().settings.put({"goal.weekly_applications": n});
      } catch { return; }
      loadGoal();
    }
    function fillGoal(g) {
      const section = parts.goal;
      if (!section) return;
      if (!g.goal) {
        //off: one gentle, dismissible question the first time, then nothing at all
        let dismissed = false;
        try { dismissed = !!localStorage.getItem(GOAL_PROMPT_KEY); } catch {}
        section.hidden = dismissed;
        if (dismissed) return;
        const input = el("input", {type: "number", min: "1", max: "100", step: "1", value: "5", id: "home-goal-input", "aria-label": "Applications per week"});
        const set = () => {
          const n = Math.round(Number(input.value));
          if (n >= 1 && n <= 100) saveGoal(n);
        };
        input.addEventListener("keydown", event => { if (event.key === "Enter") { event.preventDefault(); set(); } });
        fill(section,
          el("div", {class: "paper-head"}, el("h2", {id: "home-goal-h", text: "Weekly goal"})),
          el("p", {class: "ink-2", text: "Want a gentle weekly goal? Pick a number of applications to aim for. It stays on this computer, and you can turn it off any time."}),
          el("div", {class: "home3-goal-ask"}, input,
            el("button", {type: "button", class: "btn btn-primary", id: "home-goal-set", text: "Set goal", onclick: set}),
            el("button", {type: "button", class: "btn", id: "home-goal-dismiss", text: "No thanks", onclick: () => {
              try { localStorage.setItem(GOAL_PROMPT_KEY, "1"); } catch {}
              section.hidden = true;
            }})));
        return;
      }
      section.hidden = false;
      const pct = Math.min(100, Math.round(g.applied / g.goal * 100));
      const bar = el("div", {class: "home3-goal-bar", role: "progressbar", "aria-valuemin": "0", "aria-valuemax": String(g.goal),
        "aria-valuenow": String(Math.min(g.applied, g.goal)), "aria-label": "Applications this week"},
        el("span"));
      bar.firstChild.style.width = `${pct}%`;
      fill(section,
        el("div", {class: "paper-head"}, el("h2", {id: "home-goal-h", text: "Weekly goal"}),
          el("a", {href: "#/jobs/settings/search/pref-weekly-goal", text: "Change goal"})),
        el("div", {class: "home3-goal-body"},
          g.met ? el("img", {class: "home3-goal-pico", src: `${MASCOTS}/07-results-found.png`, alt: ""}) : null,
          el("div", {class: "home3-goal-main"},
            el("p", {class: "home3-goal-count", id: "home-goal-count", text: `${g.applied} of ${g.goal} this week`}),
            bar,
            g.streak > 0 ? el("p", {class: "home3-goal-streak ink-2", id: "home-goal-streak",
              text: g.streak === 1 ? "1 week in a row" : `${g.streak} weeks in a row`}) : null,
            g.met ? el("p", {class: "home3-goal-line", id: "home-goal-line", text: "You hit your goal this week. Nicely done."}) : null)),
        heatmap(g.days || []));
    }

    //A contribution-graph style grid: one square per day, a column per week (Monday first), four shades.
    function heatmap(days) {
      const dayLabel = iso => new Date(`${iso}T12:00`).toLocaleDateString(locale(), {weekday: "short", day: "numeric", month: "short"});
      const tip = d => d.count === 1 ? `1 application on ${dayLabel(d.date)}` : `${d.count} applications on ${dayLabel(d.date)}`;
      const total = days.reduce((n, d) => n + d.count, 0);
      const busy = days.filter(d => d.count > 0);
      const label = total === 1 ? "1 application in the last 26 weeks" : `${total} applications in the last 26 weeks`;
      return el("div", {class: "home3-heat"},
        el("div", {class: "home3-heat-grid", id: "home-heatmap", role: "img", "aria-label": label},
          days.map(d => el("span", {class: `home3-heat-cell lv${d.level}`, "data-date": d.date, "data-count": String(d.count), title: tip(d)}))),
        el("div", {class: "home3-heat-foot"},
          el("span", {class: "ink-2", text: label}),
          el("span", {class: "home3-heat-legend", "aria-hidden": "true"},
            el("span", {text: "Less"}), [0, 1, 2, 3, 4].map(n => el("span", {class: `home3-heat-cell lv${n}`})), el("span", {text: "More"}))),
        el("details", {class: "home3-heat-table"},
          el("summary", {text: "View as table"}),
          busy.length ? el("table", {},
            el("thead", {}, el("tr", {}, el("th", {text: "Day"}), el("th", {text: "Applications"}))),
            el("tbody", {}, busy.map(d => el("tr", {}, el("td", {text: dayLabel(d.date)}), el("td", {translate: "no", text: String(d.count)})))))
            : el("p", {class: "ink-2", text: "No applications in this window yet."})));
    }

    // ----- Today's agenda with effort -----
    //Every item that needs you, each with how long it usually takes (from its type), and a switch between the
    //urgent-first order and the shortest-first order so the day can be planned around the time there is.
    async function loadAdjacent() {
      try {
        const host = parts.adjacentHost;
        if (!host) return;
        if (!host.isConnected) parts.agenda.before(host);
        const nudges = await window.Adjacent.load();
        window.Adjacent.render(host, nudges);
      } catch { /* nudges are additive */ }
    }

    function fillAgenda(state) {
      const items = state.needs || [];
      parts.agenda.hidden = !items.length;
      if (!items.length) return;
      const sort = window.Prefs?.get("agendaSort") === "effort" ? "effort" : "priority";
      const shown = sort === "effort" ? window.Hints.byEffort(items) : items;
      const total = window.Hints.totalEffort(items);
      const choice = (value, text) => el("button", {type: "button", class: "agenda-sort", "aria-pressed": String(sort === value), "data-sort": value, text,
        onclick: () => { window.Prefs.set("agendaSort", value); fillAgenda(state); }});
      fill(parts.agenda,
        el("div", {class: "paper-head"}, el("h2", {id: "home-agenda-h", text: "Today's agenda"}),
          el("span", {class: "aside", title: "Estimated time for everything on the agenda", text: window.Hints.effortLabel(total)})),
        el("div", {class: "agenda-sorts", role: "group", "aria-label": "Sort the agenda"}, choice("priority", "Most urgent first"), choice("effort", "Shortest first")),
        el("ul", {class: "agenda-list"}, shown.map(item => {
          const e = window.Hints.effort(item.kind);
          return el("li", {}, el("button", {type: "button", class: "agenda-row", "data-kind": item.kind, onclick: item.onclick},
            el("span", {class: "agenda-text"}, el("b", {translate: "no", text: item.title}), el("span", {class: "ink-2", text: item.detail})),
            el("span", {class: `agenda-effort agenda-${e.band}`, "data-minutes": String(e.minutes), title: "About how long this usually takes", text: window.Hints.effortLabel(e.minutes)}),
            el("span", {class: "ink-2 num", text: item.aside})));
        })));
    }

    // ----- Next seven days -----
    function fillWeek(state) {
      const cols = weekColumns(state.apps, state.jobs);
      const anything = cols.some(c => c.events.length);
      fill(parts.week,
        el("div", {class: "paper-head"}, el("h2", {id: "home-week-h", text: "Next 7 days"}),
          el("a", {href: "#/calendar", text: "Open calendar"})),
        el("div", {class: "home3-days"}, cols.map(c => {
          const num = el("b", {class: "num", translate: "no", text: String(c.date.getDate())});
          const label = c.weekend ? "Sat · Sun" : c.today ? "Today"
            : c.date.getDate() === 1 ? c.date.toLocaleDateString(locale(), {month: "short"})
            : c.date.toLocaleDateString(locale(), {weekday: "short"});
          return el("div", {class: ["home3-day", c.today && "today", (c.holiday || c.weekend) && "off", !c.events.length && "empty"].filter(Boolean).join(" ")},
            el("div", {class: "home3-date"}, c.today ? el("span", {class: "circled"}, num, ink("circle")) : num, el("span", {text: label})),
            c.holiday ? el("span", {class: "home3-free", text: c.holiday}) : null,
            c.weekend ? el("span", {class: "home3-free", text: anything ? "Free. A good time to prep." : "Free"}) : null,
            c.events.map(e => el("button", {type: "button", class: `home3-ev ${e.tone}`, onclick: e.open},
              el("span", {}, el("b", {text: e.title}), el("span", {translate: "no", text: e.who})),
              el("span", {class: "home3-verb", text: e.verb}))));
        })),
        anything ? null : el("p", {class: "home3-week-note ink-2", text: "Nothing scheduled this week. Next steps you set in the tracker, and closing dates of saved jobs, show up here."}));
    }

    // ----- Pipeline as company tiles -----
    function fillPipe(state) {
      const {byStage, apps} = state;
      const total = STAGES.reduce((n, s) => n + byStage[s.key].length, 0);
      const month = isoDay(new Date()).slice(0, 7);
      const sent = apps.filter(a => (a.date_applied || "").startsWith(month)).length;
      const interviews = apps.filter(a => a.status === "Interviewing" || a.status === "Offered").length;
      const tile = (entry, stage) => el("button", {
        type: "button", class: stage === "interview" ? "tile tile-mark" : "tile",
        title: [entry.job.position_title, entry.job.company_name].filter(Boolean).join(", "),
        "aria-label": [entry.job.position_title, entry.job.company_name].filter(Boolean).join(", "),
        text: (entry.job.company_name || entry.job.position_title || "?").trim().charAt(0).toUpperCase(),
        onclick: () => openSavedJob(entry.job.id),
      });
      fill(parts.pipe,
        el("div", {class: "paper-head"}, el("h2", {id: "home-pipe-h", text: total === 1 ? "Your 1 job" : `Your ${total} jobs`}),
          el("a", {href: "#", text: "All jobs", onclick: event => { event.preventDefault(); document.getElementById("nav-jobs").click(); }})),
        total ? el("div", {class: "home3-stages"}, STAGES.map(s => {
          const list = byStage[s.key];
          const shown = list.slice(0, list.length > 4 ? 3 : 4);
          return el("div", {class: "home3-stage"},
            window.UI.stat(el("b", {class: "num", text: String(list.length)}), list.length, `home:stage:${s.key}`),
            el("div", {class: "home3-stack"},
              list.length ? shown.map(e => tile(e, s.key)) : el("span", {class: "tile tile-slot", title: s.key === "offer" ? "Your first offer goes here" : `Nothing ${s.label.toLowerCase()} yet`},
                s.key === "offer" ? ink("star") : null),
              list.length > shown.length ? el("span", {class: "tile home3-more", text: `+${list.length - shown.length}`}) : null),
            el("span", {class: "home3-stage-label", text: s.label}));
        })) : el("p", {class: "ink-2 home3-empty", text: "Save a job from a search or a pasted posting, and it starts here."}),
        el("div", {class: "home3-pipe-foot ruled-top"},
          el("span", {class: "ink-2", text: sent === 1 ? "1 application sent this month" : `${sent} applications sent this month`}),
          interviews ? el("span", {class: "ink-2"}, el("b", {text: String(interviews)}), interviews === 1 ? " reached an interview" : " reached interviews") : null));
    }

    // ----- New matches, or recent searches when there are no target roles -----
    let matchSeq = 0;
    function renderMatches(p, force = false) {
      const mine = ++matchSeq;
      const section = parts.matches;
      const targets = (p?.target_positions || []).filter(t => String(t).trim());
      const searches = recentSearches(3);
      const head = aside => el("div", {class: "paper-head"}, el("h2", {id: "home-matches-h", text: targets.length ? "New for you" : "Search again"}),
        aside ? el("span", {class: "aside", text: aside}) : null);
      const searchRows = () => searches.length ? el("div", {class: "ruled"}, searches.map(s => el("button", {type: "button", class: "home3-row", onclick: s.onclick},
        el("span", {}, el("b", {text: s.title}), el("span", {class: "ink-2", text: s.detail})), el("span", {class: "ink-2 num", text: s.aside}))))
        : el("p", {class: "ink-2 home3-empty", text: "Searches you run show up here, so you can run them again."});
      if (!targets.length) {
        fill(section, head(""), searchRows(),
          el("p", {class: "ink-2 home3-note"}, "Add target roles to your ", el("a", {href: "#", text: "profile", onclick: e => { e.preventDefault(); openResume({field: "target_positions"}); }}), " and new matches show up here."));
        return;
      }
      const key = matchKey(p);
      const retry = (waitSeconds = 0) => {
        const button = el("button", {type: "button", class: "btn btn-text", text: "Search again", onclick: () => renderMatches(p, true)});
        if (waitSeconds > 0) {
          let left = waitSeconds;
          button.disabled = true;
          button.textContent = `Search again in ${left}s`;
          const tick = setInterval(() => {
            left--;
            if (!button.isConnected || left <= 0) {
              clearInterval(tick);
              button.disabled = false;
              button.textContent = "Search again";
              return;
            }
            button.textContent = `Search again in ${left}s`;
          }, 1000);
        }
        return button;
      };
      const RATE_WAIT = 30;
      const matchRow = job => el("button", {type: "button", class: "home3-row home3-match", title: window.Places.summary(job.location).full,
        onclick: () => { openJobs(); window.App.ensure("jobs").then(() => window.JobParser.openListing(job)); }},
        el("span", {class: "tile", "aria-hidden": "true", text: (job.company_name || "?").charAt(0).toUpperCase()}),
        el("span", {},
          el("b", {text: job.position_title || "Unknown position"}),
          job.fit?.missing?.[0] ? el("span", {class: "tag tag-urgent"}, "missing: ", el("span", {translate: "no", text: job.fit.missing[0]})) : null,
          job.semantic_score > 0 ? el("span", {class: "tag", title: job.semantic_why?.length
            ? `Matched words: ${job.semantic_why.join(", ")}`
            : "Semantic similarity to your search, computed on this computer"}, `${Math.round(job.semantic_score * 100)}% similar`) : null,
          el("span", {class: "ink-2", text: [job.company_name, window.Places.summary(job.location).short, payLine(job)].filter(Boolean).join(" · ")})),
        job.fit ? el("span", {class: "home3-pc num", text: `${job.fit.percent}%`}) : null);
      const show = (items, animate = false) => {
        if (mine !== matchSeq) return;
        const note = items.length ? null
          : items.nothingCached ? "Run a search and matches show up here. Home reuses what that search loaded, so it never adds load on the job boards."
          : items.rateLimited ? "Job boards are limiting requests right now. Try again in a minute or two."
          : `No strong matches for ${matchScope(p)} right now.`;
        // say so when these are saved results and the connection is down; Try again asks again
        const banner = el("div", {class: "home3-offline"});
        const offline = window.OfflineBanner.mount(banner, {offline: items.offline, boards_cached: items.boardsCached}, {
          shown: items.length, onRetry: () => renderMatches(p, true),
          emptyText: "You appear to be offline. Nothing is saved on this computer yet. Matches show up once you are back online and have run a search.",
        });
        fill(section, head(matchScope(p)),
          offline ? banner : null,
          items.length ? el("div", {class: "ruled"}, items.slice(0, 3).map(matchRow)) : offline ? null : el("p", {class: "ink-2 home3-empty", text: note}),
          items.length || offline ? null : retry(items.rateLimited && !items.length ? RATE_WAIT : 0));
        if (animate) window.UI?.stagger?.(section.querySelector(".ruled") || section, 55, 6);
      };
      if (!force && matchCache && matchCache.key === key && Date.now() - matchCache.at < MATCH_TTL) return show(matchCache.items);
      fill(section, head(matchScope(p)), el("p", {class: "ink-2 home3-empty", text: "Looking for roles that match…"}));
      if (!matchLoad || matchLoad.key !== key || force) matchLoad = {key, promise: findMatches(p)};
      const load = matchLoad;
      load.promise.then(items => {
        if (!items.offline && (items.length || !(items.rateLimited || items.nothingCached))) matchCache = {key, at: Date.now(), items};
        else matchLoad = null;
        show(items, true);
      }, error => {
        if (matchLoad === load) matchLoad = null;
        if (mine !== matchSeq) return;
        const limited = /limiting/i.test(error?.message || "");
        fill(section, head(matchScope(p)), el("p", {class: "ink-2 home3-empty", text: limited
          ? "Job boards are limiting requests right now. Search again when the countdown ends."
          : `Couldn't look for matches just now. ${error?.message || ""}`.trim()}), retry(limited ? RATE_WAIT : 0));
      });
    }

    const refreshIfVisible = () => {
      if (!container.hidden) refresh();
    };
    const onDataChange = event => {
      const detail = event?.detail || {};
      if (detail.invalidateMatches !== false) invalidateMatches();
      if (detail.clearListing) clearLastListing();
      refreshIfVisible();
    };
    window.addEventListener("fistbump:history", () => {
      invalidateMatches();
      refreshIfVisible();
    });
    window.addEventListener("fistbump:versions", refreshIfVisible);
    //The backend can start after the window; when it announces itself, fill Home in.
    window.api?.onBackendReady?.(() => refreshIfVisible());
    window.addEventListener("fistbump:jobs", onDataChange);
    window.addEventListener("fistbump:applications", onDataChange);
    window.addEventListener("fistbump:storage-cleaned", onDataChange);
    window.addEventListener("storage", event => {
      if (!event.key || event.key === HISTORY_KEY || event.key === LISTING_KEY) {
        invalidateMatches();
        refreshIfVisible();
      }
    });

    window.addEventListener("fistbump:approvals", renderActivity);
    window.addEventListener("fistbump:search-schedule", loadChecks);
    // Push updates: a finished run or a resync refreshes the activity
    // section as it happens, so the interval is only a fallback where the bus
    // is absent (test harnesses, mocks).
    window.addEventListener("fistbump:events", event => {
      const name = event.detail?.name;
      if (name === "saved-search-run" || name === "state") loadChecks();
    });
    window.addEventListener("focus", loadChecks);
    if (!window.api?.eventsBus?.available) setInterval(() => { if (!document.hidden) loadChecks(); }, 60_000);
    window.Home.refresh = refresh;
    refresh();
    return refresh;
  }

  window.Home = {mount, recentSearches, openResume, resumeGaps, invalidate: invalidateMatches, redraw: () => homeRedraw?.(), invalidateCard: id => homeInvalidateCard?.(id)};
})();

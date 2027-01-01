// Desktop integration, each part off until turned on in Settings:
//  - a global shortcut (Cmd/Ctrl+Alt+Space) that brings Fistbump forward with the search box focused,
//  - a menu-bar item that says what is due today,
//  - notifications for follow-ups that are due and interviews today or tomorrow, once each,
// plus, always: fistbump:// deep links, and files dropped anywhere on the window (a posting opens in Paste a job,
// a resume goes to the Resume view to import). The shell side lives in src-tauri/src/desktop.rs.
(() => {
  const desk = window.api?.desktop;
  const api = () => window.FistBumpAPI;
  const NOTIFIED_KEY = "fistbump.notified"; //what has been notified, by day, so nothing is said twice

  const pad = n => String(n).padStart(2, "0");
  const isoDay = d => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  const today = () => isoDay(new Date());
  const tomorrow = () => { const d = new Date(); d.setDate(d.getDate() + 1); return isoDay(d); };
  const who = a => [a.position_title, a.company_name].filter(Boolean).join(" at ") || "A job";

  //What needs you now: steps due today or overdue, and interviews today or tomorrow.
  async function dueNow() {
    const apps = await api().applications.list({}).catch(() => []);
    const t = today();
    const items = [];
    //Follow-up nudges follow the cadence set in Automations, and only notify when that is turned on.
    const settings = await window.api?.settings?.get?.().catch(() => null);
    if (settings?.["followup.nudge_notifications"] === "on") {
      const cadence = window.Hints?.cadence(settings);
      for (const {app: a, days} of window.Hints?.followUps(apps, Date.now(), cadence) || []) {
        items.push({kind: "follow-up-due", key: `nudge:${a.id}`, title: "Time to follow up", body: `${who(a)} \u00b7 applied ${days} days ago`, id: a.job_id});
      }
    }
    for (const a of apps || []) {
      if (!a.next_step_date || a.archived_at || a.status === "Rejected") continue;
      if (a.status === "Interviewing" && (a.next_step_date === t || a.next_step_date === tomorrow())) {
        items.push({kind: "interview", key: `interview:${a.id}:${a.next_step_date}`, title: a.next_step_date === t ? "Interview today" : "Interview tomorrow", body: who(a), id: a.job_id});
      } else if (a.next_step_date <= t) {
        items.push({kind: "follow-up-due", key: `due:${a.id}:${a.next_step_date}`, title: a.next_step_date < t ? "Next step overdue" : "Follow up today", body: who(a), id: a.job_id});
      }
    }
    return items;
  }

  // ---------- routing ----------
  //Every notification travels through the router: right away, held for the daily digest, or dropped, as the
  //person's rules say. With no rules saved every kind is immediate, as before.
  const QUIET_KINDS = {"follow-up-due": "due", interview: "interview", "new-matches": "matches", "model-download": "download", "agent-approvals": "approvals"};
  const ROUTE_KINDS = {notifyNewMatches: "new-matches", notifyDownloadFinished: "model-download", notifyAgentApprovals: "agent-approvals"};
  let rules = window.NotifyRouting.parseRules("");
  const router = window.NotifyRouting.create({
    //routing decides whether and when; quiet hours then hold whatever is not urgent
    deliver: (title, body, kinds) => {
      const quiet = kinds.map(k => QUIET_KINDS[k] || k);
      const urgent = window.Quiet.urgentKinds(window.Prefs.get("quietUrgent"));
      return deliver(quiet.find(k => urgent.includes(k)) || quiet[0], title, body);
    },
    sound: () => window.Sound?.cue("alert", {background: true}),
    storage: localStorage,
    getRules: () => rules,
  });
  const route = (kind, title, body) => router.send(kind, title, body).catch(() => "dropped");
  async function loadRules() {
    try {
      const values = await window.FistBumpAPI.settings.get();
      rules = window.NotifyRouting.parseRules(values["notifications.routing"] || "");
    } catch {}
    router.flush().catch(() => {});
  }

  const readNotified = () => {
    try {
      const v = JSON.parse(localStorage.getItem(NOTIFIED_KEY) || "{}");
      return v.day === today() ? v : {day: today(), keys: []};
    } catch { return {day: today(), keys: []}; }
  };
  const saveNotified = v => { try { localStorage.setItem(NOTIFIED_KEY, JSON.stringify(v)); } catch {} };

  // ---------- quiet hours and the digest ----------
  //Every automatic notification goes through deliver(): inside quiet hours a non-urgent one is queued, and the
  //queue goes out as one digest when the window ends. The Settings test button bypasses this on purpose.
  const QUEUE_KEY = "fistbump.digest-queue";
  const readQueue = () => { try { const v = JSON.parse(localStorage.getItem(QUEUE_KEY) || "[]"); return Array.isArray(v) ? v : []; } catch { return []; } };
  const saveQueue = q => { try { localStorage.setItem(QUEUE_KEY, JSON.stringify(q.slice(-100))); } catch {} };
  const quietNow = kind => window.Quiet.route({
    kind, enabled: window.Prefs.get("quietHours"), start: window.Prefs.get("quietStart"), end: window.Prefs.get("quietEnd"),
    urgent: window.Prefs.get("quietUrgent"),
  });
  async function deliver(kind, title, body) {
    if (!desk) return;
    if (quietNow(kind) === "queue") {
      saveQueue([...readQueue(), {kind, title, body, at: Date.now()}]);
      return;
    }
    await desk.notify(title, body).catch(() => {});
  }
  //Sends whatever either hold has due: the routing digest first, then the quiet-hours queue.
  async function flushDigest() {
    await router.flush().catch(() => {});
    await flushQuiet();
  }
  //When the window is over, the queued events go out as one notification.
  async function flushQuiet() {
    if (!desk) return;
    const queue = readQueue();
    if (!queue.length) return;
    const start = window.Prefs.get("quietStart"), end = window.Prefs.get("quietEnd");
    if (window.Prefs.get("quietHours") && window.Quiet.inQuietHours(new Date(), start, end)) return;
    saveQueue([]);
    const note = window.Quiet.digest(queue);
    if (note) await desk.notify(note.title, note.body).catch(() => {});
  }

  const STALLED_KEY = "fistbump.notified-stalled"; //application id to the updated_at it was said for
  async function sayStalled() {
    if (!window.Prefs.get("notifyStalled")) return;
    const apps = await api().applications.list({}).catch(() => []);
    const days = window.Prefs.get("stalledDays");
    let said = {};
    try { said = JSON.parse(localStorage.getItem(STALLED_KEY)) || {}; } catch {}
    const fresh = window.Stalled.unsaid(window.Stalled.find(apps, Date.now(), days), said);
    if (!fresh.length) return;
    const note = window.Stalled.message(fresh, days);
    await route("stalled", note.title, note.body);
    for (const a of fresh) said[a.id] = a.updated_at;
    try { localStorage.setItem(STALLED_KEY, JSON.stringify(said)); } catch {}
  }

  let syncing = null;
  let syncAgain = false;
  async function sync() {
    if (!desk) return;
    if (syncing) {
      syncAgain = true;
      return syncing;
    }
    syncing = (async () => {
      const showDue = window.Prefs.get("menuBarItem");
      const notify = window.Prefs.get("notifyDue");
      const keepRunning = window.Prefs.get("keepSearchesRunning");
      const items = showDue || notify ? await dueNow() : [];
      const n = showDue ? items.length : 0;
      const status = showDue
        ? n === 0 ? "Nothing due today" : n === 1 ? "1 thing needs you today" : `${n} things need you today`
        : "Scheduled checks can run while Fistbump is in the tray";
      const tray = await desk.setTray(showDue, {status, count: n, keep_searches_running: keepRunning})
        .catch(error => ({error: {message: error.message}}));
      window.Desktop.trayProblem = tray?.error?.message || "";
      window.dispatchEvent(new CustomEvent("fistbump:desktop"));
      if (notify) {
        const done = readNotified();
        for (const item of items.filter(i => !done.keys.includes(i.key))) {
          await route(item.kind, item.title, item.body);
          done.keys.push(item.key);
        }
        saveNotified(done);
      }
      await sayStalled();
    })().finally(() => {
      syncing = null;
      if (syncAgain) {
        syncAgain = false;
        sync();
      }
    });
    return syncing;
  }

  // ---------- push notification kinds ----------
  //Two kinds ride on signals the app already has: the event bus says when a scheduled
  //search finished with new roles, and the Settings download poller says when a model
  //download completes. Each is off until its setting is on, and each fires at most once
  //per signal (a search run, a download), so a reconnect or a re-read never repeats.
  const EVENTS_KEY = "fistbump.notified-events"; //dedupe keys already sent, newest last
  const readEventKeys = () => {
    try {
      const v = JSON.parse(localStorage.getItem(EVENTS_KEY) || "[]");
      return Array.isArray(v) ? v : [];
    } catch { return []; }
  };
  const saveEventKeys = keys => {
    try { localStorage.setItem(EVENTS_KEY, JSON.stringify(keys.slice(-200))); } catch {}
  };

  //Says one notification if its kind is enabled and its signal has not been said before.
  //Returns true when the notification went out (or was already sent once).
  async function notifyOnce(prefKey, title, body, dedupeKey, kind) {
    if (!desk || !window.Prefs.get(prefKey)) return false;
    if (dedupeKey && readEventKeys().includes(dedupeKey)) return false;
    await route(kind || ROUTE_KINDS[prefKey], title, body);
    if (dedupeKey) {
      const keys = readEventKeys();
      keys.push(dedupeKey);
      saveEventKeys(keys);
    }
    return true;
  }

  //A finished scheduled-search run with new roles. The run's own
  //timestamp is the dedupe key, so the same run is only ever said once.
  window.addEventListener("fistbump:events", async event => {
    const detail = event.detail || {};
    if (detail.name !== "saved-search-run") return;
    const data = detail.data || {};
    const count = Number(data.new_count || 0);
    if (!count) return;
    const key = data.at ? `run:${data.id}:${data.at}` : null;
    await notifyOnce("notifyNewMatches",
      count === 1 ? "1 new role from a saved search" : `${count} new roles from a saved search`,
      data.name ? `“${data.name}” found new listings. Open Fistbump to review them.` : "Open Fistbump to review them.",
      key, "new-matches");
  });

  //A weekly review was written. The event carries only the week label; one notice per week.
  window.addEventListener("fistbump:events", async event => {
    const detail = event.detail || {};
    if (detail.name !== "weekly_digest") return;
    const week = String(detail.data?.week || "");
    await notifyOnce("notifyWeeklyDigest", "Your weekly review is ready",
      "Open Settings → Weekly review to see how the week went.", week ? `digest:${week}` : null);
  });

  //The shortcut can be taken by another app; Settings shows what the shell said.
  window.Desktop = {problem: "", trayProblem: "", sync, notifyOnce, notifyKind: route, reloadRouting: loadRules, deliver, flushDigest};
  async function applyShortcut() {
    if (!desk) return;
    const r = await desk.setShortcut(window.Prefs.get("globalShortcut")).catch(error => ({error: {message: error.message}}));
    window.Desktop.problem = r?.error?.message || "";
    window.dispatchEvent(new CustomEvent("fistbump:desktop"));
  }

  if (desk) {
    applyShortcut();
    loadRules();
    if (window.Prefs.get("keepSearchesRunning")) sync();
    else setTimeout(sync, 3000); //after the first view has settled
    setInterval(sync, 30 * 60 * 1000);
    setInterval(flushDigest, 60 * 1000);
    window.addEventListener("focus", flushDigest);
    window.addEventListener("fistbump:applications", () => sync());
    window.Prefs.onChange(key => {
      if (key === "globalShortcut") applyShortcut();
      if (["menuBarItem", "notifyDue", "keepSearchesRunning", "notifyStalled", "stalledDays"].includes(key)) sync();
      if (["quietHours", "quietStart", "quietEnd"].includes(key)) flushDigest();
    });
    desk.onFocusSearch(() => {
      const settingsSearch = document.getElementById("settings-search");
      if (settingsSearch?.offsetParent) {
        settingsSearch.focus();
        settingsSearch.select();
      } else {
        window.Omnibox?.focus();
      }
    });
    desk.onDeepLink(link => openLink(link));
  }

  // ---------- fistbump:// links ----------
  //fistbump://open?url=<job link>   opens a job posting, as if pasted in the search box
  //fistbump://job/<id>              opens a saved job
  //fistbump://search?q=<words>      runs a search
  function openLink(link) {
    let url;
    try { url = new URL(link); } catch { return; }
    if (url.protocol !== "fistbump:") return;
    const where = (url.hostname || url.pathname.replace(/^\/+/, "").split("/")[0]).toLowerCase();
    const rest = url.pathname.replace(/^\/+/, "").split("/").filter(Boolean);
    if (where === "open") {
      const target = url.searchParams.get("url") || "";
      if (/^https?:\/\//i.test(target)) window.Omnibox?.route(target);
    } else if (where === "job") {
      const id = Number(rest[rest.length - 1]);
      if (Number.isInteger(id) && id > 0) window.JobPage?.open(id);
    } else if (where === "search") {
      const q = (url.searchParams.get("q") || "").trim();
      if (q) window.Omnibox?.route(q);
    }
  }

  // ---------- double-click opens a row, as in a file manager ----------
  document.addEventListener("dblclick", event => {
    const t = event.target;
    if (!(t instanceof Element) || t.closest("button, a, input, select, textarea, label, summary, [role='button']")) return;
    const tr = t.closest("tr[data-id]");
    const card = t.closest("[data-job]");
    const open = tr?.querySelector(".tr3-title") || card?.querySelector(".jl3-card-open, .jl3-open");
    if (open) { window.getSelection?.()?.removeAllRanges(); open.click(); }
  });

  // ---------- the drop veil: a file dragged over the window says what dropping it will do ----------
  //While dragging, the browser shows the file's type but not its name, so the hint follows the type.
  const DROP_HINTS = [
    [/^(application\/pdf|application\/vnd\.openxmlformats-officedocument\.wordprocessingml\.document|application\/vnd\.oasis\.opendocument\.text)$/, "Drop to import your resume", "resume"],
    [/^message\/rfc822$/, "Drop to import job alerts", "find"],
    [/^text\/calendar$/, "Drop to import a calendar invite", "calendar"],
    [/^text\//, "Drop to paste a job posting", "paste"],
  ];
  let veil = null;
  let depth = 0;
  const live = () => document.getElementById("drop-live") || Object.assign(document.body.appendChild(document.createElement("div")), {id: "drop-live", className: "sr-only", role: "status"});
  const hint = event => {
    const item = [...(event.dataTransfer?.items || [])].find(i => i.kind === "file");
    const type = item?.type || "";
    //Some systems give no type for .eml or .md files while dragging; an empty type stays the generic message.
    if (type && !DROP_HINTS.some(([re]) => re.test(type))) return [null, "Can’t import this kind of file", "none"];
    return DROP_HINTS.find(([re]) => re.test(type)) || [null, "Drop to import", "any"];
  };
  const showVeil = event => {
    const [, text, dest] = hint(event);
    if (!veil) {
      veil = document.createElement("div");
      veil.className = "drop-veil";
      veil.setAttribute("aria-hidden", "true");
      veil.append(document.createElement("div"));
      document.body.appendChild(veil);
    }
    if (veil.dataset.dest === dest && veil.firstChild.textContent === text) return;
    if (veil.dataset.dest !== dest) live().textContent = window.I18n?.t(text) || text;
    veil.dataset.dest = dest;
    veil.firstChild.textContent = text;
    document.body.dataset.dropDest = dest;
  };
  const hideVeil = () => { depth = 0; veil?.remove(); veil = null; delete document.body.dataset.dropDest; const l = document.getElementById("drop-live"); if (l) l.textContent = ""; };
  const hasFiles = event => [...(event.dataTransfer?.types || [])].includes("Files");
  document.addEventListener("dragenter", event => { if (hasFiles(event)) { depth++; showVeil(event); } });
  document.addEventListener("dragover", event => { if (hasFiles(event)) showVeil(event); });
  document.addEventListener("dragleave", event => { if (hasFiles(event)) { depth = Math.max(0, depth - 1); if (depth === 0) hideVeil(); } });
  document.addEventListener("drop", hideVeil, true);
  document.addEventListener("keydown", event => { if (event.key === "Escape" && veil) hideVeil(); }, true);
  window.addEventListener("blur", hideVeil);

  // ---------- files dropped on the window ----------
  const POSTING = ["txt", "md", "markdown", "html", "htm"];
  const RESUME = ["pdf", "docx", "odt"];
  document.addEventListener("drop", async event => {
    const file = event.dataTransfer?.files?.[0];
    if (!file) return;
    //the Resume view and the omnibox take their own drops
    if (event.target.closest?.("#view-resume, #omnibox")) return;
    const ext = (/\.([^.]+)$/.exec(file.name) || [])[1]?.toLowerCase();
    if (ext === "eml") {
      event.preventDefault();
      window.App.openTab("tab-find");
      window.AlertImport.open(file);
    } else if (ext === "ics") {
      event.preventDefault();
      window.IcsImport.open(file);
    } else if (RESUME.includes(ext)) {
      window.App.go("resume");
      //The resume view loads on demand; import once it is ready.
      window.App.ensure("resume").then(() => window.ResumeBuilder.importFile?.(file));
    } else if (POSTING.includes(ext) && file.size < 2 * 1024 * 1024) {
      let text = await file.text();
      if (/^html?$/.test(ext)) text = new DOMParser().parseFromString(text, "text/html").body?.innerText || text;
      window.App.openTab("tab-paste");
      const area = document.getElementById("paste-text");
      area.value = text;
      area.dispatchEvent(new Event("input", {bubbles: true}));
      area.focus();
    } else {
      //Nothing here reads this kind of file; say so calmly instead of dropping it silently.
      const note = window.I18n?.t("Can’t import this kind of file") || "Can’t import this kind of file";
      window.UI.undoable(`${note}: ${file.name}`, {ms: 5000, label: window.I18n?.t("OK") || "OK"});
    }
  });

  window.Desktop.openLink = openLink;

  // ---------- the menu bar ----------
  //Each item runs the same code as the button it stands for (src-tauri/src/menus.rs names them).
  const SIZES = ["small", "default", "large", "larger"];
  const step = by => {
    const at = SIZES.indexOf(window.Prefs.get("textSize"));
    window.Prefs.set("textSize", SIZES[Math.max(0, Math.min(SIZES.length - 1, at + by))]);
  };
  const findHere = () => {
    const view = document.querySelector(".app > .main:not([hidden])");
    const box = [...(view?.querySelectorAll('input[type="search"]:not([hidden])') || [])].find(el => el.offsetParent);
    if (box) { box.focus(); box.select(); } else window.Omnibox?.focus();
  };
  const MENU = {
    "check-updates": () => { window.App.openSettings("about", "check-updates"); document.getElementById("check-updates")?.click(); },
    "new-search": () => window.Omnibox?.openFind(),
    "paste-job": () => { window.App.openTab("tab-paste"); document.getElementById("paste-text")?.focus(); },
    "import-resume": () => { window.App.go("resume"); window.App.ensure("resume").then(() => window.ResumeBuilder.openImport?.()); },
    "export-csv": () => { window.App.go("tracker"); window.App.ensure("tracker").then(() => window.Tracker.exportCsv?.()); },
    find: findHere,
    search: () => window.Omnibox?.focus(),
    "mode-night": () => window.Prefs.set("mode", "night"),
    "mode-darker": () => window.Prefs.set("mode", "darker"),
    "mode-day": () => window.Prefs.set("mode", "day"),
    "mode-system": () => window.Prefs.set("mode", "system"),
    "bar-top": () => window.Prefs.set("barPosition", window.Prefs.get("barPosition") === "top" ? "bottom" : "top"),
    "text-bigger": () => step(1),
    "text-smaller": () => step(-1),
    "text-actual": () => window.Prefs.set("textSize", "default"),
    back: () => history.back(),
    forward: () => history.forward(),
    "go-home": () => document.getElementById("nav-home").click(),
    "go-jobs": () => document.getElementById("nav-jobs").click(),
    "go-resume": () => document.getElementById("nav-resume").click(),
    "go-tracker": () => document.getElementById("nav-tracker").click(),
    "go-tailor": () => document.getElementById("nav-tailor").click(),
    "go-calendar": () => document.getElementById("nav-calendar").click(),
    shortcuts: () => window.App.openSettings("desktop", "set-keys"),
    report: () => window.Report?.open(),
    about: () => window.MenuStrip?.about(),
  };
  window.Desktop.menu = action => MENU[action]?.();
  if (desk?.onMenu) {
    desk.onMenu(action => window.Desktop.menu(action));
    //the ticks in View follow Settings
    const tell = () => desk.setMenuState?.({mode: window.Prefs.get("mode"), barTop: window.Prefs.get("barPosition") === "top"}).catch(() => {});
    tell();
    window.Prefs.onChange(key => { if (key === "mode" || key === "barPosition") tell(); });
  }
})();

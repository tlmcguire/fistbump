// Mark the platform on the page so the styles can follow its conventions, then start the router
//prefs.js already guessed the platform before first paint (so the bar does not jump); the bridge's word wins here.
document.documentElement.classList.remove?.("platform-darwin", "platform-win32", "platform-linux", "platform-web");
document.documentElement.classList.add(`platform-${window.api?.platform || "web"}`);
document.documentElement.classList.toggle("typed-css", typeof window.CSS?.registerProperty === "function");

// A file dropped on the window is ignored instead of opening in it.
for (const type of ["dragover", "drop"]) {
  document.addEventListener(type, event => event.preventDefault());
}

// Selections grey out while the window is in the background.
window.addEventListener("blur", () => document.documentElement.classList.add("window-inactive"));
window.addEventListener("focus", () => document.documentElement.classList.remove("window-inactive"));

// Hash routes. Each view is mounted the first time it is shown and is only hidden after that, so
// unsaved edits, an open import, results and scroll positions are still there when you come back.
// The Jobs view (from phases 1 and 2) is written into index.html and binds to it once.
// Home holds nothing to lose and shows what the other views keep, so it is drawn again each time it is shown.
// View scripts load on first use (scripts below): only Home and the shared helpers are needed for
// the first paint, so boot parses far less code and the window can appear sooner.
const VIEWS = {
  home: {
    container: "view-home",
    mount: container => window.Home.mount(container),
    redraw: true,
  },
  jobs: {
    container: "main",
    mount: () => window.JobParser.mount(),
    //job-parser renders skill matches with ResumeBuilder helpers, so ResumeBuilder loads first.
    scripts: ["views/resume-builder/resume-builder.js", "views/job-parser/job-parser.js"],
  },
  resume: {
    container: "view-resume",
    mount: container => window.ResumeBuilder.mount(container),
    //The version-compare drawer renders word-level diffs with the same component the Tailor uses.
    scripts: ["js/pdf-preview.js", "js/worddiff.js", "views/resume-builder/resume-builder.js"],
  },

  tailor: {
    container: "view-tailor",
    mount: container => window.Tailor.mount(container),
    redraw: true,
    selfAnimated: true,
    scripts: ["js/pdf-preview.js", "views/resume-builder/resume-builder.js", "js/worddiff.js", "js/review-keys.js", "js/stream-speech.js", "views/diff-view/diff-view.js"],
  },

  // The application tracker, loaded again each time it is shown
  tracker: {
    container: "view-tracker",
    mount: container => window.Tracker.mount(container),
    redraw: true,
    scripts: ["views/tracker/rejection.js", "views/tracker/tracker.js"],
  },

  //the calendar: interviews and follow-ups by week or month, at #/calendar. Drawn again each time it is shown.
  calendar: {
    container: "view-calendar",
    mount: container => window.CalendarView.mount(container),
    redraw: true,
  },

  //Intelligence: what Fistbump has learned, the numbers behind the search, and the automations that run it, at
  //#/intelligence/<overview|taste|automations>. Drawn again each time it is shown. #/automations opens its last tab.
  intelligence: {
    container: "view-intelligence",
    mount: container => window.Intelligence.mount(container),
    redraw: true,
    scripts: ["views/automations/automations.js", "views/intelligence/career.js", "views/intelligence/intelligence.js"],
  },

  //v3: every job in one list, at #/list. Drawn again each time it is shown.
  list: {
    container: "view-list",
    mount: container => window.JobsList.mount(container),
    redraw: true,
  },

  //the tailored-resume library: search, sort and preview every tailored resume, at #/library. Drawn again each time.
  //library.js exports and previews resumes, so ResumeBuilder and the PDF preview load first.
  library: {
    container: "view-library",
    mount: container => window.Library.mount(container),
    redraw: true,
    scripts: ["js/pdf-preview.js", "views/resume-builder/resume-builder.js", "views/library/library.js"],
  },

  //v3: one saved job, at #/job/<id>. Drawn again each time, and when the id changes.
  job: {
    container: "view-job",
    mount: container => window.JobPage.mount(container),
    redraw: true,
  },
};
//The Settings pane lives inside the Jobs view and its script binds the static controls; it loads on
//the first Settings tab instead of at boot.
const SETTINGS_SCRIPT = "views/settings/settings.js";

// A hidden pane forgets how far it was scrolled, so the offsets are noted before hiding and put back after showing.
window.ViewState = {
  saved: new WeakMap(),
  hide(root) {
    const offsets = [];
    for (const node of [root, ...root.querySelectorAll("*")]) {
      if (node.scrollTop || node.scrollLeft) offsets.push([node, node.scrollTop, node.scrollLeft]);
    }
    this.saved.set(root, offsets);
    root.hidden = true;
  },
  show(root) {
    root.hidden = false;
    for (const [node, top, left] of this.saved.get(root) || []) {
      node.scrollTop = top;
      node.scrollLeft = left;
    }
    this.saved.delete(root);
  },
};

const app = document.querySelector(".app");
const mounted = new Map(); // view name -> its redraw function, for views drawn again when shown
const mounting = new Map(); // view name -> the promise that finishes its first mount
const scriptsLoaded = new Map(); // script src -> the promise that loads it
let current = null;
function loadScript(src) {
  if (!scriptsLoaded.has(src)) {
    scriptsLoaded.set(src, new Promise((resolve, reject) => {
      const script = document.createElement("script");
      script.src = src;
      script.onload = () => resolve();
      script.onerror = () => {
        //A failed load is not cached: the next visit retries instead of failing forever.
        scriptsLoaded.delete(src);
        reject(new Error(`Could not load ${src}`));
      };
      document.body.appendChild(script);
    }));
  }
  return scriptsLoaded.get(src);
}
//Loads a view's scripts and mounts it the first time; once mounted, calls resolve at once. This does
//not navigate: show() still decides what is on screen, this only makes a view ready. Call sites in
//another view that open a view directly (Tracker.open from Home) use window.App.ensure.
function mountWhenReady(name) {
  if (mounted.has(name)) return Promise.resolve();
  if (mounting.has(name)) return mounting.get(name);
  const view = VIEWS[name];
  if (!view) return Promise.resolve();
  const promise = (async () => {
    for (const src of view.scripts || []) await loadScript(src);
    const container = document.getElementById(view.container);
    const redraw = view.mount(container);
    mounted.set(name, view.redraw ? redraw : null);
  })();
  mounting.set(name, promise);
  promise.catch(error => {
    //The console keeps the reason, and the next open of the view retries the load and mount.
    mounting.delete(name);
    console.error(`view "${name}" failed to load`, error);
  });
  return promise;
}
let settingsMounted = false;
function ensureSettings({refresh = true} = {}) {
  if (settingsMounted) return Promise.resolve();
  settingsMounted = true;
  return loadScript(SETTINGS_SCRIPT)
    .then(() => {
      window.Settings.mount();
      //The Jobs view asks Settings to refresh when its tab is picked, but that call happens
      //before this script finishes loading; refresh here so the first open is filled in.
      if (refresh) window.Settings.refresh();
    })
    .catch(error => {
      settingsMounted = false;
      console.error("settings view failed to load", error);
    });
}
const jobsMounted = () => mounted.has("jobs");
const routeName = () => {
  const name = location.hash.replace(/^#\/?/, "").split(/[/?]/)[0];
  //Automations moved into Intelligence; the old address still works and is rewritten to the new one.
  if (name === "automations") return "intelligence";
  return Object.hasOwn(VIEWS, name) ? name : "";
};
//Shows a view. Returns a promise that resolves when the view is mounted and ready (immediately when
//it already is), so callers that act after a mount — re-passing a tab click — can wait for it.
//The pages in the bar; a route change glides the new page in over the old one (see show()).
let routeTransition;
let routeGen = 0;

function show(name) {
  if (current === name) {
    if (name === "job") mounted.get(name)?.(); //another job opened over this one
    return mounted.has(name) ? Promise.resolve() : mountWhenReady(name);
  }
  document.querySelector(".pdf-preview.expanded")?.collapse?.();
  //Every swap supersedes any transition still waiting to run its update, so an older glide can
  //never land on top of a newer plain change.
  //The view being glided to counts as arrived from now on: a same-name call while a glide is in
  //flight is the early return above, and a stale swap can never resurrect the view we left.
  const boot = current === null;
  current = name;
  const gen = ++routeGen;
  const view = VIEWS[name];
  const container = document.getElementById(view.container);
  //On a cold start no page is on screen yet, so the bar marks the destination at once while a first
  //visit's scripts load: the pill is measured against the real items before any content arrives.
  //There is nothing to glide from at boot, so the first page takes the plain swap.
  if (boot) {
    app.dataset.route = name;
    markCurrent();
  }
  const swap = (animated, gen = -1) => {
    if (animated && gen !== routeGen) return; //superseded: a newer navigation owns the screen now
    for (const [key, v] of Object.entries(VIEWS)) {
      const c = document.getElementById(v.container);
      if (key !== name && !c.hidden) window.ViewState.hide(c);
    }
    window.ViewState.show(container);
    app.dataset.route = name;
    markCurrent();
    //Animate the new content in place, so navigation and focus are immediate in every webview.
    //When a view transition carries the arrival, the container does not play it twice.
    if (!view.selfAnimated && !animated) {
      if (container.classList.contains("v3")) window.UI.play(container, "arriving", 1250);
      else window.UI.play(container, "view-enter", 280);
    }
  };
  const cold = !mounted.has(name);
  const ready = cold ? mountWhenReady(name) : (mounted.get(name)?.(), Promise.resolve());
  //The page glides: the old picture fades out while the new one settles in with the app's own
  //arrival ease, over a bar that holds still. A slide was tried and read as jarring; the settle
  //matches the in-place entrances, so a page change feels like the app coming to rest.
  //Reduced motion takes the plain swap, like everything else.
  //Wait for a first visit to mount before starting the transition: otherwise the snapshot
  //captures an empty pane and the content pops in after the glide finishes.
  const run = () => {
    if (gen !== routeGen) return;
    if (!boot && !routeTransition && window.UI.motion() && !document.hidden && document.startViewTransition) {
      //A navigation that arrives while one glide is still in flight takes the screen plainly: skipping
      //the older transition would discard its update and log a console error, and waiting would drop
      //the click. The generation makes the older update a no-op instead.
      const rootEl = document.documentElement;
      const nav = document.querySelector(".bottombar-nav");
      rootEl.dataset.vt = "route";
      //Capture the marker at its final position, then let its own view-transition group morph it.
      //The live marker turns transparent in the same update, before the first transition frame, so
      //it never paints beside the moving snapshot while its box still bounds the new capture.
      nav?.classList.add("nav-still");
      const t = document.startViewTransition(() => {
        swap(true, gen);
        nav?.classList.add("nav-capture-done");
      });
      routeTransition = t;
      //A skipped transition rejects its ready promise; unhandled, it is a page error.
      t.ready?.catch?.(() => {});
      const finish = () => {
        if (routeTransition !== t) return; //a newer transition took over; it owns the cleanup
        routeTransition = null;
        //A language or theme transition started meanwhile owns the attribute now.
        if (rootEl.dataset.vt === "route") delete rootEl.dataset.vt;
        nav?.classList.remove("nav-still", "nav-capture-done");
      };
      t.finished.then(finish, finish);
    } else {
      swap(false);
    }
  };
  //Only a first visit that will glide waits for its scripts: otherwise the snapshot would capture
  //an empty pane and the content would pop in after the glide. Plain swaps stay synchronous.
  if (cold && !boot && !routeTransition && window.UI.motion() && !document.hidden && document.startViewTransition) {
    ready.then(run, run);
    return ready;
  }
  run();
  return ready;
}

// The bottom bar marks Home, Jobs or Resume; Jobs stays marked on Tracker and Tailor, which live under it for now.
// Settings is a tab of the Jobs view, so while it is open nothing in the bar but the gear is marked.
const JOBS_AREA = new Set(["jobs", "tracker", "tailor", "job", "list", "library"]);
function markCurrent() {
  const name = app.dataset.route;
  const settingsOpen = name === "jobs" && document.getElementById("tab-settings").getAttribute("aria-selected") === "true";
  app.classList.toggle("settings-open", settingsOpen);
  //Find is the Search page; Paste and the other job places count as Jobs
  const finding = name === "jobs" && !settingsOpen && document.getElementById("tab-find").getAttribute("aria-selected") === "true";
  //The Find page carries its own keywords and location fields, so the bar's search steps aside.
  app.classList.toggle("search-page", finding);
  const marks = [["nav-home", name === "home"], ["nav-jobs", JOBS_AREA.has(name) && !settingsOpen && !finding], ["nav-search", finding], ["nav-search-compact", finding], ["nav-resume", name === "resume"], ["nav-calendar", name === "calendar"],
    ["nav-tracker", name === "tracker"], ["nav-intelligence", name === "intelligence"], ["nav-tailor", name === "tailor"], ["nav-list", name === "list"]];
  for (const [id, on] of marks) {
    const item = document.getElementById(id);
    if (on) item.setAttribute("aria-current", "page");
    else item.removeAttribute("aria-current");
  }
  navMarker();
}

//The active place in the bar is one item-sized pill that slides between items instead of popping from one to the
//next. It is placed from the live rects, so it follows every bar layout, top edge or bottom.
function navMarker() {
  const nav = document.querySelector(".bottombar-nav");
  if (!nav) return;
  let marker = nav.querySelector(":scope > .nav-marker");
  if (!marker) {
    marker = document.createElement("span");
    marker.className = "nav-marker nav-marker-init";
    marker.setAttribute("aria-hidden", "true");
    nav.append(marker);
    requestAnimationFrame(() => marker.classList.remove("nav-marker-init"));
  }
  const active = nav.querySelector('.bar-item[aria-current="page"]');
  document.documentElement.classList.toggle("nav-marker-none", !active);
  if (!active) { marker.style.opacity = "0"; return; }
  //On narrow windows the nav scrolls instead of pushing the toolbar controls off-screen. Keep the
  //current destination visible without scrolling the page itself; reduced motion takes the jump.
  if (nav.scrollWidth > nav.clientWidth && nav.clientWidth) {
    const left = active.offsetLeft;
    const right = left + active.offsetWidth;
    const visibleLeft = nav.scrollLeft;
    const visibleRight = visibleLeft + nav.clientWidth;
    const target = left < visibleLeft ? left : right > visibleRight ? right - nav.clientWidth : null;
    if (target !== null) {
      const behavior = window.UI?.fullMotion?.() && document.documentElement.dataset.vt !== "route" ? "smooth" : "auto";
      if (typeof nav.scrollTo === "function") nav.scrollTo({left: Math.max(0, target), behavior});
      else nav.scrollLeft = Math.max(0, target);
    }
  }
  marker.style.opacity = "1";
  //Measure from the live rects so the pill lands on the item's exact subpixel edges instead of
  //rounding to offsetLeft/offsetWidth and snapping by half a pixel at the end of every slide.
  const navRect = nav.getBoundingClientRect();
  const activeRect = active.getBoundingClientRect();
  const width = active.offsetWidth;
  const height = active.offsetHeight;
  const x = activeRect.left - navRect.left + nav.scrollLeft;
  const y = activeRect.top - navRect.top;
  const geometry = `${x}:${y}:${width}:${height}`;
  if (marker._navGeometry !== geometry) {
    marker.style.width = `${width}px`;
    marker.style.height = `${height}px`;
    marker.style.top = `${y}px`;
    marker.style.transform = `translateX(${x}px)`;
    marker._navGeometry = geometry;
  }
}
//A late font or a resized window can move the items under the pill; the pill follows.
let navResizeFrame = 0;
window.addEventListener("resize", () => {
  if (navResizeFrame) return;
  navResizeFrame = requestAnimationFrame(() => {
    navResizeFrame = 0;
    navMarker();
  });
}, {passive: true});
window.I18n?.onChange?.(() => requestAnimationFrame(navMarker));
document.fonts?.ready?.then(() => navMarker());

// Every launch starts on Home; it shows new users how to begin.
const defaultRoute = () => "home";

const settingsAddress = () => location.hash.match(/^#\/jobs\/settings(?:\/([a-z]+))?(?:\/([a-z0-9-]+))?$/);

//Runs on start and every hashchange
function route() {
  if (location.hash.replace(/^#\/?/, "").split(/[/?]/)[0] === "automations") history.replaceState(null, "", "#/intelligence/automations");
  const name = routeName();
  if (name) {
    const ready = show(name);
    if (name === "jobs") {
      const address = settingsAddress();
      const isSettings = document.getElementById("tab-settings").getAttribute("aria-selected") === "true";
      if (address) {
        //The Jobs view and the Settings pane load on demand; the tab and the category follow once
        //both are ready, so a cold link to #/jobs/settings/... fills in instead of failing.
        Promise.all([ready, ensureSettings()]).then(() => {
          if (!isSettings) window.JobParser?.selectTab?.("settings");
          window.Settings?.openCategory?.(address[1], address[2]);
          markCurrent();
        }).catch(() => {});
      } else if (isSettings) {
        window.JobParser?.selectTab?.("find");
      }
      markCurrent();
    }
    return;
  }
  history.replaceState(null, "", `#/${defaultRoute()}`);
  show(routeName());
}

window.addEventListener("hashchange", route);

//Home and Resume open their views, and the Jobs tabs and Settings return to the Jobs view (the view then picks the tab).
//The Jobs view adds its tab listeners when it first mounts, so a click that mounts it is passed on again.
function openJobsTab(tab) {
  if (routeName() === "jobs") return;
  const firstMount = !jobsMounted();
  location.hash = "#/jobs";
  const ready = show("jobs");
  //A click() inside the click that got us here is ignored by the browser, and the view's scripts may
  //still be loading, so a first visit selects the tab once the view is ready.
  if (firstMount) ready.then(() => window.JobParser?.selectTab?.(tab.id.replace(/^tab-/, ""))).catch(() => {});
}
//Saved jobs live in the Jobs list now, so anything that opens the Saved tab lands on the list.
document.getElementById("tab-saved").addEventListener("click", () => { location.hash = "#/list"; });
document.getElementById("nav-list").addEventListener("click", () => { location.hash = "#/list"; });
for (const id of ["tab-find", "tab-paste"]) {
  const tab = document.getElementById(id);
  tab.addEventListener("click", () => {
    if (settingsAddress()) location.hash = "#/jobs";
    openJobsTab(tab);
    setTimeout(markCurrent);
  });
}
document.getElementById("tab-settings").addEventListener("click", () => {
  if (!settingsAddress()) window.App.openSettings("appearance");
});
//Jobs is the Jobs list. Find and Paste open from the omnibox; Tracker and Tailor from the list and the Job page.
document.getElementById("nav-search-compact")?.addEventListener("click", () => {
  if (window.Omnibox?.openFind) window.Omnibox.openFind();
  else document.getElementById("nav-search")?.click();
});
document.getElementById("nav-jobs").addEventListener("click", () => { location.hash = "#/list"; });
document.getElementById("nav-home").addEventListener("click", () => { location.hash = "#/home"; });
document.getElementById("nav-resume").addEventListener("click", () => { location.hash = "#/resume"; });
document.getElementById("nav-tailor").addEventListener("click", () => { location.hash = "#/tailor"; });
document.getElementById("nav-tracker").addEventListener("click", () => { location.hash = "#/tracker"; });
document.getElementById("nav-automations").addEventListener("click", () => { location.hash = "#/intelligence/automations"; });
document.getElementById("nav-intelligence").addEventListener("click", () => { location.hash = "#/intelligence"; });
document.getElementById("nav-calendar").addEventListener("click", () => { location.hash = "#/calendar"; });

// What Home needs to open the other views: go("resume") shows a view at once, openTab("tab-find") a Jobs tab.
// ensure(name) makes a view ready without navigating, for call sites that open it directly.
window.App = {
  go(name) {
    //"automations" is a tab of Intelligence now
    if (name === "automations") {
      if (!location.hash.startsWith("#/intelligence/automations")) location.hash = "#/intelligence/automations";
      //already showing it: show() would return early, so ask the view to read its data again
      const ready = show("intelligence");
      if (current === "intelligence") mounted.get("intelligence")?.();
      return ready;
    }
    if (routeName() !== name) location.hash = `#/${name}`;
    show(name);
  },
  openTab: id => document.getElementById(id).click(),
  openSettings(category, control) {
    const address = `#/jobs/settings/${category}${control ? `/${control}` : ""}`;
    if (location.hash !== address) {
      history.pushState(null, "", address);
      route();
    }
  },
  ensure: name => (VIEWS[name] ? mountWhenReady(name) : Promise.resolve()),
  ensureSettings,
};

// an agent's committed change arrives on the event bus as `data-changed` with the kinds of
// data it touched. The view on screen is drawn again when it shows that data; other views are drawn
// again when next shown anyway. A redraw waits while a dialog is open or the person is typing in the
// view, so nothing they are doing is replaced under them.
const VIEW_DATA = {
  home: ["jobs", "applications", "calendar", "approvals", "searches", "tailored"],
  list: ["jobs", "catalog"],
  tracker: ["applications", "jobs"],
  library: ["tailored", "resume"],
  job: ["jobs", "applications", "drafts", "tailored"],
  intelligence: ["searches", "applications", "jobs"],
};
let staleView = null;
let staleTimer = null;
const busy = container => document.querySelector("dialog[open]") ||
  (container.contains(document.activeElement) && document.activeElement.matches("input, textarea, select, [contenteditable='true']"));
function redrawStale() {
  clearTimeout(staleTimer);
  staleTimer = null;
  if (!staleView || staleView !== current) { staleView = null; return; }
  const container = document.getElementById(VIEWS[current].container);
  if (busy(container)) { staleTimer = setTimeout(redrawStale, 1000); return; }
  staleView = null;
  mounted.get(current)?.();
}
window.addEventListener("fistbump:events", event => {
  const {name, data} = event.detail || {};
  if (name !== "data-changed") return;
  const kinds = Array.isArray(data?.kinds) ? data.kinds : [];
  if (kinds.includes("approvals")) window.AgentApprovals?.refresh?.();
  if (!current || !mounted.get(current) || !(VIEW_DATA[current] || []).some(kind => kinds.includes(kind))) return;
  staleView = current;
  //a burst of agent writes (a batch import) redraws once
  clearTimeout(staleTimer);
  staleTimer = setTimeout(redrawStale, 250);
});

// The menu's Settings item (Cmd/Ctrl+,) works from any view.
window.api?.app?.onOpenSettings?.(() => window.App.openTab("tab-settings"));

// Keyboard: Cmd/Ctrl+1..5 go to Home, Jobs, Resume, Tracker and Tailor; "/" goes to the search box on the view.
document.addEventListener("keydown", event => {
  if (event.defaultPrevented || document.querySelector("dialog[open]")) return;
  const modifier = window.api?.platform === "darwin" ? event.metaKey : event.ctrlKey;
  if (modifier && !event.shiftKey && !event.altKey && event.key === ",") {
    event.preventDefault();
    window.App.openTab("tab-settings");
    return;
  }
  const action = window.Keymap.actionFor(event);
  if (action.startsWith("nav-")) {
    event.preventDefault();
    document.getElementById(action).click();
    return;
  }
  if (event.key === "/" && !event.metaKey && !event.ctrlKey && !/^(INPUT|TEXTAREA|SELECT)$/.test(event.target.tagName)) {
    const view = document.getElementById(VIEWS[routeName()]?.container);
    const settingsSearch = document.getElementById("settings-search");
    const box = settingsSearch?.offsetParent ? settingsSearch : view?.querySelector('input[type="search"]');
    if (box) {
      event.preventDefault();
      box.focus();
      box.select();
    }
  }
});

// Tooltips name each place and its shortcut.
{
  const mac = window.api?.platform === "darwin";
  const mod = mac ? "\u2318" : "Ctrl+";
  const label = () => {
    for (const action of window.Keymap.ACTIONS.filter(a => a.id.startsWith("nav-"))) {
      const item = document.getElementById(action.id);
      item.title = action.label;
      item.dataset.shortcut = window.Keymap.show(window.Keymap.combo(action.id), mac);
    }
  };
  label();
  window.Prefs.onChange(key => { if (key === "shortcuts") label(); });
  const settingsTab = document.getElementById("tab-settings");
  settingsTab.title = "Settings";
  settingsTab.dataset.shortcut = `${mod},`;
  const filters = document.getElementById("filters-toggle");
  filters.title = "Show or hide search filters";
  document.getElementById("history-toggle").dataset.tip = "Recent searches you can run again";
}
//Settings also owns launch-time work (the update prompt, the refresh after a backend restart), so it
//still mounts once the app is idle, or on first open, whichever comes first.
(window.requestIdleCallback || (fn => setTimeout(fn, 600)))(() => ensureSettings({refresh: false}), {timeout: 1500});
window.AgentApprovals.mount(window.api);
window.Commands.mount();
route();
//Plugin widgets are data, not scripts. Load their bounded definitions once at startup; the command
//palette refreshes the same list when a plugin is installed, enabled or removed.
Promise.resolve(window.PluginSettings?.loadWidgets?.()).catch(() => {});

//The last search that worked is read again once the app is idle, so its answer is fresh when the person gets to Find jobs.
setTimeout(() => window.SearchState?.prewarm(query => window.FistBumpAPI.search(query),
  {isBusy: () => Boolean(window.JobParser?.searching)}), 2500);

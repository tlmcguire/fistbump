// Preferences for this computer: accessibility, search defaults and updates. Kept in local storage and
// applied to the page at once, so the app looks right from its first paint.
window.Prefs = (() => {
  const KEY = "fistbump.prefs";
  //Windows and Linux desktops (not Android); false where there is no navigator
  function desktopOs() {
    if (typeof navigator === "undefined") return false;
    const ua = navigator.userAgent || "";
    return /Win|Linux/i.test(navigator.platform || ua) && !/Android/i.test(ua);
  }
  const DEFAULTS = {
    theme: "classic",        // classic | bubblegum | techno | cyber | retro | auto-season | january..december
    mode: "night",           // night | darker (near-black canvas, dimmer paper) | day | system (follows the system's light or dark appearance)
    themeSchedule: "off",    // off | times (day and night start at set times) | system (day while the computer is light, night while dark)
    dayTheme: "classic",     // the theme for the day part of a schedule (any value of theme)
    nightTheme: "midnight-gold", // the theme for the night part
    dayStart: "07:00",       // HH:MM, local time: when the day theme starts (times only)
    nightStart: "19:00",     // HH:MM, local time: when the night theme starts; may be before dayStart (a day across midnight)
    scheduleAppearance: true, // a schedule also switches Day and Night (Darker stays Darker at night)
    paper: "cream",          // the panels: cream | white | tinted (a wash of the accent)
    inkMarks: true,          // hand-drawn underlines, circles and stars
    accent: "theme",         // theme (the theme's own) | gold | coral | mint | sky | violet | rose
    barPosition: "top",      // where the navigation bar sits: top | bottom
    globalShortcut: false,   // Cmd/Ctrl+Alt+Space brings Fistbump forward with the search box, from any app
    keepSearchesRunning: false, // close to the tray so scheduled checks can continue
    menuBarItem: false,      // a menu-bar (tray) item that shows what is due
    notifyAgentApprovals: false, // generic notifications for pending agent proposals
    notifyDue: false,        // notifications for follow-ups due and interviews coming up
    notifyStalled: false,    // one notice when applications stop moving
    stalledDays: 21,         // days without a change before an application counts as stalled
    notifyNewMatches: false, // OS notification when a scheduled search finds new roles
    notifyWeeklyDigest: false, // OS notification when a weekly review has been written
    notifyDownloadFinished: false, // OS notification when a model download completes
    trackerView: "table",    // the Tracker shows a table | board
    trackerGroup: "none",    // the Tracker table is flat (none) or grouped by role family (role)
    agendaSort: "priority",  // the Home agenda: priority (most urgent first) | effort (shortest first)
    quietHours: false,       // hold non-urgent notifications inside a daily window and send one digest after it
    quietStart: "22:00",     // HH:MM the quiet window starts
    quietEnd: "07:00",       // HH:MM it ends; a window may cross midnight
    quietUrgent: "interview", // kinds that ignore quiet hours, comma-separated (interview, due, matches, download, approvals)
    calendarView: "week",    // the calendar shows a week | month
    calendarTarget: "ask",   // where "Add to calendar" sends a plan: ask | ics (the calendar app here) | google | outlook
    calendarAuto: false,     // add each new plan there as soon as it is saved
    weekStart: "monday",     // monday | sunday
    communityUse: false,     // search the job boards other people shared (fetched from the relay about once a day)
    sharePluginInstalls: false, // tell the catalog a plugin was installed (its ID and version only), so installs can be counted
    communityShare: false,   // send the boards added to the watchlist to the shared list (only "ats:token")
    language: "system",      // system | en | es | fr | de
    textSize: "default",     // small | default | large | larger
    reduceMotion: desktopOs() ? "off" : "system",  // system | on (no motion) | gentle (short fades only) | off (full motion)
    picoChat: "standard",    // how much Pico speaks: quiet | standard | lively
    shortcuts: {},           // keyboard shortcuts the person changed, by action (js/keymap.js)
    soundCues: false,        // soft tones for milestones; off unless turned on
    soundCuesFine: false,    // also a quieter tick for small actions (accept, reject, copy, save); off unless turned on
    glass: true,             // native Liquid Glass behind the window in the Pure Glass theme on macOS; off = solid backdrop
    highContrast: false,
    underlineLinks: false,
    pageSize: 20,            // 20 | 30 | 50 results a page
    defaultSort: "relevance",
    showLogos: true,
    pdfStyle: "classic",     // classic | modern | minimal | compact | executive
    resumePages: 1,          // the length the resume should fit, in pages: 1, 2, or a custom number up to 10
    notifyUpdates: true,     // look for a new version when Fistbump opens, and say so
    homeLayout: {order: [], hidden: [], pinned: []}, // Home cards: ids in the person's order, the hidden ones and the pinned ones; empty is the default layout (js/home-layout.js)
    homeWidgets: [],       // optional Home widgets enabled from Settings → Home layout
    onboarded: false,        // the first-run setup has been finished or left (js/wizard.js)
    skippedUpdate: "",       // a version the user chose not to hear about again
  };
  const ZOOM = {small: 0.9, default: 1, large: 1.15, larger: 1.3};
  const SEASONAL_THEMES = [
    "january", "february", "march", "april", "may", "june",
    "july", "august", "september", "october", "november", "december",
  ];
  const STYLE_THEMES = [
    "classic", "bubblegum", "techno", "cyber", "retro",
    "vaporwave", "dracula", "matcha", "midnight-gold", "ocean-abyss", "arcade", "glass",
  ];
  const ALLOWED = {
    theme: [...STYLE_THEMES, "auto-season", ...SEASONAL_THEMES],
    mode: ["night", "darker", "day", "system"],
    themeSchedule: ["off", "times", "system"],
    paper: ["cream", "white", "tinted"],
    trackerView: ["table", "board"],
    trackerGroup: ["none", "role"],
    calendarView: ["week", "month"],
    calendarTarget: ["ask", "ics", "google", "outlook"],
    weekStart: ["monday", "sunday"],
    accent: ["theme", "gold", "coral", "mint", "sky", "violet", "rose"],
    barPosition: ["bottom", "top"],
    language: ["system", "en", "es", "fr", "de"],
    textSize: Object.keys(ZOOM),
    reduceMotion: ["system", "on", "gentle", "off"],
    agendaSort: ["priority", "effort"],
    pageSize: [20, 30, 50],
    defaultSort: ["relevance", "newest"],
    pdfStyle: ["classic", "modern", "minimal", "compact", "executive"],
    resumePages: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10],
  };
  ALLOWED.dayTheme = ALLOWED.theme;
  ALLOWED.nightTheme = ALLOWED.theme;
  //values checked by shape rather than from a list
  const TIME = /^([01]\d|2[0-3]):([0-5]\d)$/;
  const SHAPES = {dayStart: TIME, nightStart: TIME};
  const allowed = (key, value) => SHAPES[key]
    ? typeof value === "string" && SHAPES[key].test(value)
    : ALLOWED[key] ? ALLOWED[key].includes(value) : typeof value === typeof DEFAULTS[key];

  //Prefs whose value is not one of a short list: each reduces what was saved to a valid value, or undefined to refuse it.
  const idList = v => Array.isArray(v) ? [...new Set(v.filter(id => typeof id === "string" && id && id.length <= 64))].slice(0, 60) : [];
  const HOME_SCALES = [0.75, 0.875, 1, 1.125, 1.25];
  const scaleMap = v => {
    const out = {};
    if (!v || typeof v !== "object" || Array.isArray(v)) return out;
    for (const [id, scale] of Object.entries(v).slice(0, 60)) {
      if (typeof id === "string" && id && id.length <= 64 && typeof scale === "number"
        && HOME_SCALES.includes(scale) && scale !== 1) out[id] = scale;
    }
    return out;
  };
  const CLEAN = {
    homeLayout: v => {
      if (!v || typeof v !== "object" || Array.isArray(v)) return undefined;
      const out = {order: idList(v.order), hidden: idList(v.hidden), pinned: idList(v.pinned)};
      const scales = scaleMap(v.scales);
      if (Object.keys(scales).length) out.scales = scales;
      return out;
    },
    homeWidgets: v => Array.isArray(v) ? idList(v) : undefined,
  };

  let values = {...DEFAULTS};
  try {
    const saved = JSON.parse(localStorage.getItem(KEY) || "{}");
    for (const [key, value] of Object.entries(saved)) {
      if (!(key in DEFAULTS)) continue;
      if (CLEAN[key]) {
        const clean = CLEAN[key](value);
        if (clean !== undefined) values[key] = clean;
      } else if (allowed(key, value)) values[key] = value;
    }
  } catch {
    //unreadable preferences fall back to the defaults
  }

  const listeners = new Set();
  const systemMotion = window.matchMedia?.("(prefers-reduced-motion: reduce)");
  const systemLight = window.matchMedia?.("(prefers-color-scheme: light)");

  //The theme schedule (js/theme-schedule.js, loaded first): "day", "night", or null when it is off.
  const schedule = () => window.ThemeSchedule;
  const currentPeriod = (now = new Date()) => {
    if (values.themeSchedule === "off" || !schedule()) return null;
    return schedule().period(now, {
      source: values.themeSchedule,
      dayStart: values.dayStart,
      nightStart: values.nightStart,
      systemLight: !!systemLight?.matches,
    });
  };
  let shownPeriod = null;

  //applies the preferences that change how the whole page looks
  const apply = () => {
    const root = document.documentElement;
    //The platform class carries layout (the traffic-light padding on macOS, window buttons elsewhere),
    //so it belongs on the page before first paint, not when app.js arrives and shoves the bar sideways.
    //This is the same UA guess the bridge falls back to; app.js replaces it with the bridge's own word.
    const ua = typeof navigator !== "undefined" ? navigator.userAgent || "" : "";
    root.classList.add?.(`platform-${/Mac/.test(ua) ? "darwin" : /Win/.test(ua) ? "win32" : /Linux/.test(ua) ? "linux" : "web"}`);
    //Windows and Linux report "reduce" whenever the OS animation switch is off (VMs, remote desktop, power saver,
    //many GTK setups), so there "Match system" keeps short fades instead of cutting all motion. macOS is reliable.
    const osReduce = !!systemMotion?.matches;
    const onDesktop = desktopOs();
    const reduce = values.reduceMotion === "on" || (values.reduceMotion === "system" && osReduce && !onDesktop);
    root.classList.toggle("reduce-motion", reduce);
    root.classList.toggle("motion-gentle", values.reduceMotion === "gentle" || (values.reduceMotion === "system" && osReduce && onDesktop));
    const period = currentPeriod();
    shownPeriod = period;
    const scheduledLook = period && values.scheduleAppearance;
    const day = scheduledLook
      ? period === "day"
      : values.mode === "day" || (values.mode === "system" && !!systemLight?.matches);
    root.classList.toggle("day", day);
    root.classList.toggle("darker", values.mode === "darker" && !day);
    if (root.dataset) {
      if (period) root.dataset.period = period;
      else delete root.dataset.period;
    }
    root.classList.toggle("no-marks", !values.inkMarks);
    if (root.dataset) {
      if (values.paper && values.paper !== "cream") root.dataset.paper = values.paper;
      else delete root.dataset.paper;
    }
    root.classList.toggle("no-glass", values.glass === false);
    root.classList.toggle("high-contrast", values.highContrast);
    root.classList.toggle("underline-links", values.underlineLinks);
    root.classList.toggle("bar-top", values.barPosition === "top");
    //at the top, the bar is also where the window is dragged from
    const bar = document.querySelector?.(".bottombar");
    if (bar) values.barPosition === "top" ? bar.setAttribute("data-tauri-drag-region", "") : bar.removeAttribute("data-tauri-drag-region");
    if (root.dataset) {
      if (values.accent && values.accent !== "theme") root.dataset.accent = values.accent;
      else delete root.dataset.accent;
    }
    const chosen = period ? values[period === "day" ? "dayTheme" : "nightTheme"] : values.theme;
    const resolvedTheme = chosen === "auto-season"
      ? SEASONAL_THEMES[new Date().getMonth()]
      : chosen;
    if (root.dataset) {
      if (resolvedTheme && resolvedTheme !== "classic") root.dataset.theme = resolvedTheme;
      else delete root.dataset.theme;
    }
    //Text size scales the whole page with CSS zoom (styles/base.css reads data-text-size), so it works in the desktop
    //shell and a browser alike, and is in place before the first paint
    if (root.dataset) {
      if (values.textSize && values.textSize !== "default") root.dataset.textSize = values.textSize;
      else delete root.dataset.textSize;
    }
    root.style?.setProperty?.("--text-scale", String(ZOOM[values.textSize] ?? 1));
  };

  systemMotion?.addEventListener?.("change", () => {
    if (values.reduceMotion === "system") apply();
  });
  //a change the person did not make here: the third argument says why
  const tell = (key, value, reason) => listeners.forEach(fn => fn(key, value, reason));

  //Looks again at which part of the day it is, and switches the theme live when that has changed: at the
  //boundary (a timer), on waking or coming back to the window (focus, visibility) and when the system
  //appearance flips. The switch crossfades through UI.transition, which does nothing fancy under Reduce motion.
  let timer = null;
  const recheck = () => {
    const period = currentPeriod();
    if (period !== shownPeriod) {
      const update = () => apply();
      if (window.UI?.transition) window.UI.transition(update, "theme");
      else update();
      tell("period", period, "schedule");
    }
    arm();
  };
  const arm = () => {
    if (typeof clearTimeout === "function" && timer !== null) clearTimeout(timer);
    timer = null;
    if (values.themeSchedule !== "times" || !schedule() || typeof setTimeout !== "function") return;
    timer = setTimeout(recheck, schedule().delayUntilNext(new Date(), values.dayStart, values.nightStart));
  };
  window.addEventListener?.("focus", recheck);
  window.addEventListener?.("pageshow", recheck);
  document.addEventListener?.("visibilitychange", () => {
    if (!document.hidden) recheck();
  });

  systemLight?.addEventListener?.("change", () => {
    if (values.themeSchedule === "system") recheck();
    else if (values.mode === "system") apply();
  });

  return {
    DEFAULTS,
    SCALES: ZOOM,
    get: key => values[key],
    set(key, value) {
      if (!(key in DEFAULTS)) return;
      if (CLEAN[key]) {
        value = CLEAN[key](value);
        if (value === undefined) return;
      } else if (!allowed(key, value)) return;
      //Picking a theme by hand is a choice for now: it turns the schedule off, and says why.
      const stopsSchedule = key === "theme" && values.themeSchedule !== "off";
      values = {...values, [key]: value, ...(stopsSchedule ? {themeSchedule: "off"} : {})};
      try {
        localStorage.setItem(KEY, JSON.stringify(values));
      } catch {
        //the change still applies for this session
      }
      apply();
      arm();
      listeners.forEach(fn => fn(key, value));
      if (stopsSchedule) tell("themeSchedule", "off", "manual-theme");
    },
    onChange: fn => listeners.add(fn),
    apply,
    //"day" or "night" while a theme schedule is on, else null; recheck() looks at the clock again now
    period: () => currentPeriod(),
    recheck,
  };
})();
window.Prefs.apply();
window.Prefs.recheck();
//Run again once the page and the desktop bridge exist: the bar's drag region and the zoom need them.
document.addEventListener?.("DOMContentLoaded", () => window.Prefs.apply(), {once: true});

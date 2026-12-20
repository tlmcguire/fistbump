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
    paper: "cream",          // the panels: cream | white | tinted (a wash of the accent)
    inkMarks: true,          // hand-drawn underlines, circles and stars
    accent: "theme",         // theme (the theme's own) | gold | coral | mint | sky | violet | rose
    barPosition: "top",      // where the navigation bar sits: top | bottom
    globalShortcut: false,   // Cmd/Ctrl+Alt+Space brings Fistbump forward with the search box, from any app
    keepSearchesRunning: false, // close to the tray so scheduled checks can continue
    menuBarItem: false,      // a menu-bar (tray) item that shows what is due
    notifyAgentApprovals: false, // generic notifications for pending agent proposals
    notifyDue: false,        // notifications for follow-ups due and interviews coming up
    notifyNewMatches: false, // OS notification when a scheduled search finds new roles (item 15)
    notifyDownloadFinished: false, // OS notification when a model download completes (item 15)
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
    soundCues: false,        // soft tones for milestones; off unless turned on
    soundCuesFine: false,    // also a quieter tick for small actions (accept, reject, copy, save); off unless turned on
    highContrast: false,
    underlineLinks: false,
    pageSize: 20,            // 20 | 30 | 50 results a page
    defaultSort: "relevance",
    showLogos: true,
    pdfStyle: "classic",     // classic | modern | minimal | compact | executive
    resumePages: 1,          // the length the resume should fit, in pages: 1, 2, or a custom number up to 10
    notifyUpdates: true,     // look for a new version when Fistbump opens, and say so
    homeLayout: {order: [], hidden: [], pinned: []}, // Home cards: ids in the person's order, the hidden ones and the pinned ones; empty is the default layout (js/home-layout.js)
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
    "vaporwave", "dracula", "matcha", "midnight-gold", "ocean-abyss", "arcade",
  ];
  const ALLOWED = {
    theme: [...STYLE_THEMES, "auto-season", ...SEASONAL_THEMES],
    mode: ["night", "darker", "day", "system"],
    paper: ["cream", "white", "tinted"],
    calendarView: ["week", "month"],
    calendarTarget: ["ask", "ics", "google", "outlook"],
    weekStart: ["monday", "sunday"],
    accent: ["theme", "gold", "coral", "mint", "sky", "violet", "rose"],
    barPosition: ["bottom", "top"],
    language: ["system", "en", "es", "fr", "de"],
    textSize: Object.keys(ZOOM),
    reduceMotion: ["system", "on", "gentle", "off"],
    pageSize: [20, 30, 50],
    defaultSort: ["relevance", "newest"],
    pdfStyle: ["classic", "modern", "minimal", "compact", "executive"],
    resumePages: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10],
  };

  //Prefs whose value is not one of a short list: each reduces what was saved to a valid value, or undefined to refuse it.
  const idList = v => Array.isArray(v) ? [...new Set(v.filter(id => typeof id === "string" && id && id.length <= 64))].slice(0, 60) : [];
  const CLEAN = {
    homeLayout: v => v && typeof v === "object" && !Array.isArray(v)
      ? {order: idList(v.order), hidden: idList(v.hidden), pinned: idList(v.pinned)} : undefined,
  };

  let values = {...DEFAULTS};
  try {
    const saved = JSON.parse(localStorage.getItem(KEY) || "{}");
    for (const [key, value] of Object.entries(saved)) {
      if (!(key in DEFAULTS)) continue;
      if (CLEAN[key]) {
        const clean = CLEAN[key](value);
        if (clean !== undefined) values[key] = clean;
      } else if (ALLOWED[key] ? ALLOWED[key].includes(value) : typeof value === typeof DEFAULTS[key]) values[key] = value;
    }
  } catch {
    //unreadable preferences fall back to the defaults
  }

  const listeners = new Set();
  const systemMotion = window.matchMedia?.("(prefers-reduced-motion: reduce)");
  const systemLight = window.matchMedia?.("(prefers-color-scheme: light)");

  //applies the preferences that change how the whole page looks
  const apply = () => {
    const root = document.documentElement;
    //Windows and Linux report "reduce" whenever the OS animation switch is off (VMs, remote desktop, power saver,
    //many GTK setups), so there "Match system" keeps short fades instead of cutting all motion. macOS is reliable.
    const osReduce = !!systemMotion?.matches;
    const onDesktop = desktopOs();
    const reduce = values.reduceMotion === "on" || (values.reduceMotion === "system" && osReduce && !onDesktop);
    root.classList.toggle("reduce-motion", reduce);
    root.classList.toggle("motion-gentle", values.reduceMotion === "gentle" || (values.reduceMotion === "system" && osReduce && onDesktop));
    const day = values.mode === "day" || (values.mode === "system" && !!systemLight?.matches);
    root.classList.toggle("day", day);
    root.classList.toggle("darker", values.mode === "darker");
    root.classList.toggle("no-marks", !values.inkMarks);
    if (root.dataset) {
      if (values.paper && values.paper !== "cream") root.dataset.paper = values.paper;
      else delete root.dataset.paper;
    }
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
    const resolvedTheme = values.theme === "auto-season"
      ? SEASONAL_THEMES[new Date().getMonth()]
      : values.theme;
    if (root.dataset) {
      if (resolvedTheme && resolvedTheme !== "classic") root.dataset.theme = resolvedTheme;
      else delete root.dataset.theme;
    }
    //The desktop shell zooms the whole page, layout included; a browser preview has no such call and stays at 100%
    window.api?.setZoom?.(ZOOM[values.textSize]);
  };

  systemMotion?.addEventListener?.("change", () => {
    if (values.reduceMotion === "system") apply();
  });
  systemLight?.addEventListener?.("change", () => {
    if (values.mode === "system") apply();
  });

  return {
    DEFAULTS,
    get: key => values[key],
    set(key, value) {
      if (!(key in DEFAULTS)) return;
      if (ALLOWED[key] && !ALLOWED[key].includes(value)) return;
      if (CLEAN[key]) {
        value = CLEAN[key](value);
        if (value === undefined) return;
      }
      values = {...values, [key]: value};
      try {
        localStorage.setItem(KEY, JSON.stringify(values));
      } catch {
        //the change still applies for this session
      }
      apply();
      listeners.forEach(fn => fn(key, value));
    },
    onChange: fn => listeners.add(fn),
    apply,
  };
})();
window.Prefs.apply();
//Run again once the page and the desktop bridge exist: the bar's drag region and the zoom need them.
document.addEventListener?.("DOMContentLoaded", () => window.Prefs.apply(), {once: true});

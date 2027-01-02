// Small shared pieces for the views: a confirm and alert that live in the page, the confirm-by-pressing-twice
// button, drawn icons, and the one place that decides whether motion plays.
window.UI = (() => {
  const root = document.documentElement;

  //Motion is off when the Reduce motion setting says so (or the system does). Script-driven animation asks here;
  //the stylesheets are switched off by the same .reduce-motion class.
  const motion = () => !root.classList.contains("reduce-motion");
  //Full motion includes travel; Gentle keeps fades but drops movement. Use this for drag, FLIP and
  //smooth scrolling, which are movement rather than feedback.
  const fullMotion = () => motion() && !root.classList.contains("motion-gentle");

  //Liquid Glass is a native macOS material for the window chrome (see js/native-glass.js and
  //src-tauri/src/liquid_glass.rs). Surfaces in the page stay solid paper and ink.

  //The one place that speaks to a screen reader. Two hidden live regions (polite, and assertive for errors that
  //need interrupting) are made on first use and kept; the text is cleared and set a moment later so the same
  //sentence said twice is still read twice. Callers pass the sentence already translated (I18n.t), once per event,
  //never per token or per tick. The text stays for a few seconds, then clears, so browse mode does not re-read it.
  const announcers = {};
  const announce = (text, {assertive = false} = {}) => {
    const key = assertive ? "assertive" : "polite";
    let slot = announcers[key];
    if (!slot || !slot.node.isConnected) {
      const node = make("div", {class: "visually-hidden", role: assertive ? "alert" : "status", "aria-live": key, "aria-atomic": "true", "data-announcer": key, translate: "no"});
      document.body.append(node);
      slot = announcers[key] = {node, set: null, clear: null};
    }
    clearTimeout(slot.set);
    clearTimeout(slot.clear);
    slot.node.textContent = "";
    if (!text) return;
    slot.set = setTimeout(() => { slot.node.textContent = text; }, 30);
    slot.clear = setTimeout(() => { slot.node.textContent = ""; }, 12000);
  };

  //Icon gestures play on a chosen nav/tab item, and on a click or keyboard focus for a control with an
  //icon. They stay off hover: firing them on every pointer pass causes subpixel text jitter in WebKit.

  const make = (tag, attrs = {}, ...kids) => {
    const node = document.createElement(tag);
    for (const [key, value] of Object.entries(attrs)) {
      if (value === null || value === undefined || value === false) continue;
      if (key === "text") node.textContent = value;
      else if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
      else node.setAttribute(key, value === true ? "" : value);
    }
    node.append(...kids.flat().filter(kid => kid !== null && kid !== undefined && kid !== false));
    return node;
  };

  //An icon from the sprite in index.html
  //Short tech names stay recognisable in prose: sql -> SQL, not Sql.
  const ACRONYMS = new Set(["sql", "nosql", "aws", "gcp", "api", "apis", "css", "html", "php", "sqlite", "postgres", "mysql", "graphql", "rest", "json", "yaml", "xml", "ux", "ui", "qa", "ci", "cd", "nlp", "llm", "llms", "etl", "bi", "crm", "erp", "sap", "pmp", "cpa", "mba"]);
  const skillLabel = value => {
    const word = String(value || "").trim();
    if (!word) return word;
    return ACRONYMS.has(word.toLowerCase()) ? word.toUpperCase() : word.charAt(0).toUpperCase() + word.slice(1);
  };

  //Icons are inlined from the sprite rather than referenced through <use>. A <use> shadow tree
  //cannot inherit the host's animation custom properties into the symbol's own rules, so every
  //part gesture (the settings sliders, the clock hand, drawn ticks) would otherwise stay at none.
  const fillIcon = (svg, name) => {
    const symbol = document.getElementById(`i-${name}`);
    if (!symbol) return false;
    svg.setAttribute("viewBox", symbol.getAttribute("viewBox") || "0 0 24 24");
    svg.setAttribute("data-icon", name);
    svg.replaceChildren(...[...symbol.childNodes].map(node => node.cloneNode(true)));
    return true;
  };
  const icon = (name, className = "icon") => {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("class", className);
    svg.setAttribute("aria-hidden", "true");
    fillIcon(svg, name);
    return svg;
  };
  const hydrateIcons = (scope = document) => {
    for (const use of scope.querySelectorAll('svg.icon > use[href^="#i-"]')) {
      const svg = use.parentElement;
      if (fillIcon(svg, use.getAttribute("href").slice(3))) svg.setAttribute("class", svg.getAttribute("class") || "icon");
    }
  };
  hydrateIcons();

  //Adds a top-right close button and backdrop-click-to-close to any modal dialog.
  const wireDialogClose = (dialog, onClose) => {
    if (!dialog || dialog.dataset.closeWired) return;
    dialog.dataset.closeWired = "1";
    const closeBtn = make("button", {
      type: "button",
      class: "dialog-close",
      "aria-label": "Close",
      title: "Close (Esc)",
      onclick: () => onClose(),
    }, icon("x"));
    dialog.prepend(closeBtn);
    dialog.addEventListener("click", event => {
      if (event.target !== dialog) return;
      const rect = dialog.getBoundingClientRect();
      const outside = event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom;
      if (outside) onClose();
    });
  };

  //Asks a question in a dialog and gives true or false. Esc, backdrop click, and Cancel give false.
  //{confirm, cancel, danger, title}; cancel: null makes it a notice with one button.
  const ask = (message, {confirm = "OK", cancel = "Cancel", danger = false, title = null, pose = null} = {}) => new Promise(resolve => {
    const previous = document.activeElement;
    const dialog = make("dialog", {class: "ask", "aria-label": title || "Confirm"});
    let done = false;
    const finish = answer => {
      if (done) return;
      done = true;
      resolve(answer);
      const close = () => {
        dialog.close();
        dialog.remove();
        if (previous && previous.isConnected) previous.focus();
      };
      if (motion()) {
        dialog.classList.add("closing");
        setTimeout(close, 140);
      } else {
        close();
      }
    };
    const yes = make("button", {type: "button", class: danger ? "danger-solid" : "primary", text: confirm, onclick: () => finish(true)});
    const no = cancel === null ? null : make("button", {type: "button", text: cancel, onclick: () => finish(false)});
    dialog.append(...[
      pose ? pico(pose, "ask-pico") : null,
      title ? make("h2", {text: title}) : null,
      make("p", {text: message}),
      make("div", {class: "ask-actions"}, no, yes),
    ].filter(Boolean));
    wireDialogClose(dialog, () => finish(false));
    dialog.addEventListener("cancel", event => { event.preventDefault(); finish(false); });
    document.body.append(dialog);
    dialog.showModal();
    (danger && no ? no : yes).focus();
  });

  //An alert is nearly always bad news, so Pico stands in it with the "something went wrong" pose; a plain notice passes {pose: null}.
  const alert = (message, title = null, {pose = "29-something-went-wrong.png"} = {}) => ask(message, {cancel: null, title, pose});

  //A button for something that cannot be undone asks to be pressed again within a few seconds.
  const confirmFirst = (button, label, action) => {
    let original = button.textContent;
    let timer = null;
    const reset = () => {
      clearTimeout(timer);
      button.classList.remove("confirming");
      button.textContent = original;
    };
    button.addEventListener("click", async event => {
      if (!button.classList.contains("confirming")) {
        event.stopImmediatePropagation();
        original = button.textContent;
        button.classList.add("confirming");
        button.textContent = label;
        timer = setTimeout(reset, 4000);
        return;
      }
      reset();
      button.disabled = true;
      try {
        await action();
      } finally {
        button.disabled = false;
      }
    });
    button.addEventListener("blur", reset);
    return button;
  };

  //The mascot, drawn as an image with its own pop-in class
  const pico = (file, className = "mascot") => make("img", {class: className, src: `views/graphics/mascots/${file}`, alt: ""});

  //Track active animation timers per element so rapid updates do not strip classes mid-animation.
  const timers = new WeakMap();
  const after = (node, key, ms, fn) => {
    let map = timers.get(node);
    if (!map) { map = new Map(); timers.set(node, map); }
    clearTimeout(map.get(key));
    map.set(key, setTimeout(() => { map.delete(key); fn(); }, ms));
  };

  //One-shot icon gesture: a click or a keyboard focus asks the icon to act once. Hover is deliberately
  //not listened to, so moving across a toolbar never repaints text. Gentle motion keeps fades only.
  const icoPlay = node => {
    if (!motion() || root.classList.contains("motion-gentle")) return;
    const host = node?.closest?.("button, a, [role='tab'], [role='button'], [role='option'], [role='menuitem'], summary");
    if (!host || !host.querySelector("svg.icon")) return;
    host.setAttribute("data-ico", "");
    after(host, "ico", 1000, () => host.removeAttribute("data-ico"));
  };
  //A search field's icon scans once when the field takes focus, so every search box in the app
  //answers the same way the omnibox does.
  const icoPulse = (host, key = "ico") => {
    if (!host || !motion() || root.classList.contains("motion-gentle")) return;
    host.setAttribute("data-ico", "");
    after(host, key, 1000, () => host.removeAttribute("data-ico"));
  };
  document.addEventListener("click", event => icoPlay(event.target), true);
  document.addEventListener("focusin", event => {
    const target = event.target;
    if (target?.matches?.('input[type="search"], input[type="text"][role="searchbox"]')) {
      const scope = target.closest(".field.has-lead-icon, .omnibox, .jl3-search, .st3-search-field, .bank-search, #search-form, #saved-form, .toolbar-form, label") || target.parentElement;
      icoPulse(scope?.querySelector("svg.icon, .icon"), "search-ico");
      return;
    }
    if (target?.matches?.(":focus-visible")) icoPlay(target);
  }, true);

  //Plays a one-shot class on a node, then takes it off again. Does nothing when motion is off.
  const play = (node, className, ms = 600) => {
    if (!motion() || !node) return;
    if (node.classList.contains(className)) {
      node.classList.remove(className);
      void node.offsetWidth;
    }
    node.classList.add(className);
    after(node, className, ms, () => node.classList.remove(className));
  };

  //Lets rows that are going away fade and lift out (160ms, faster than an arrival), then resolves so the caller can
  //redraw. With motion off it resolves at once.
  const leave = (nodes, ms = 160) => {
    const list = [...nodes].filter(Boolean);
    if (!motion() || !list.length) return Promise.resolve();
    for (const node of list) node.classList.add("row-leaving");
    return new Promise(done => setTimeout(done, ms + 10));
  };

  //Makes a list's children arrive one after another, then cleans up .stagger so view switches never replay it.
  const stagger = (parent, step = 20, max = 8) => {
    if (!motion() || !parent) return;
    const count = parent.children.length;
    [...parent.children].forEach((child, i) => child.style.setProperty("--i", String(Math.min(i, max) * step) + "ms"));
    //Cleanup must outlast the longest child animation: #result-list uses card-feed-in 380ms,
    //other staggered lists use arrive-up 220ms. 400ms covers both plus the delay of the last child.
    play(parent, "stagger", Math.min(count, max) * step + 400);
  };

  //The selected tab or segment answers with a pill that slides to its new home instead of swapping
  //instantly. One element per segmented control, moved with a transform so the slide never reflows
  //the row. Its transition is plain CSS, so Reduce motion turns the slide into a jump like everything
  //else, and Gentle keeps the pill but stops it travelling.
  const segContainers = new Set();
  const segGroups = ".jl3-stages, .jl3-view, .st3-jump";
  const segMarker = container => {
    if (!container) return;
    if (!container.isConnected) { segContainers.delete(container); return; }
    let marker = container.querySelector(":scope > .seg-marker");
    if (!marker) {
      marker = document.createElement("span");
      marker.className = "seg-marker seg-marker-init";
      marker.setAttribute("aria-hidden", "true");
      container.prepend(marker);
      container.classList.add("seg-sliding");
    }
    segContainers.add(container);
    const sel = container.querySelector(':scope > [aria-selected="true"], :scope > [aria-checked="true"], :scope > [aria-current="page"]');
    if (!sel) {
      marker._segGeometry = "";
      if (marker.style.opacity !== "0") marker.style.opacity = "0";
      return;
    }
    const c = container.getBoundingClientRect();
    const s = sel.getBoundingClientRect();
    if (!c.width || !s.width) {
      if (marker.style.opacity !== "0") marker.style.opacity = "0";
      return;
    }
    const x = s.left - c.left;
    const y = s.top - c.top;
    const geometry = `${s.width}:${s.height}:${x}:${y}`;
    if (marker._segGeometry !== geometry) {
      marker.style.width = `${s.width}px`;
      marker.style.height = `${s.height}px`;
      marker.style.transform = `translate(${x}px, ${y}px)`;
      marker._segGeometry = geometry;
    }
    if (marker.style.opacity !== "1") marker.style.opacity = "1";
    if (container._observedSel !== sel) {
      if (container._observedSel) segSizes?.unobserve(container._observedSel);
      container._observedSel = sel;
      segSizes?.observe(sel);
    }
    if (marker.classList.contains("seg-marker-init")) requestAnimationFrame(() => marker.classList.remove("seg-marker-init"));
  };
  //A counter can change text every frame without changing the selected control's geometry. Observe
  //actual resize instead of treating every text mutation as a reason to move the pill.
  //Disconnected targets are unobserved so redrawn views don't accumulate detached elements.
  const segSizes = typeof ResizeObserver === "function" ? new ResizeObserver(entries => {
    for (const entry of entries) {
      const target = entry.target;
      if (!target.isConnected) { segSizes.unobserve(target); continue; }
      const container = target.matches?.(segGroups) ? target : target.closest?.(segGroups);
      if (container) segMarker(container);
    }
  }) : null;
  //Anything that moves the row moves the pill: a click on a segment or section link, a resize, a language change.
  document.addEventListener("click", event => {
    const control = event.target.closest?.("button, a");
    if (!control) return;
    const container = control.closest?.(segGroups);
    if (container) requestAnimationFrame(() => segMarker(container));
  }, true);
  const repositionSegs = () => {
    for (const c of segContainers) {
      if (!c.isConnected) { segContainers.delete(c); continue; }
      segMarker(c);
    }
  };
  //While the window itself is being dragged, pills snap with it (body.resizing drops their transition
  //in motion.css) instead of trailing a quarter-second behind their tabs; one frame at a time, coalesced.
  let resizeFrame = 0, resizeTimer = 0;
  window.addEventListener("resize", () => {
    document.body.classList.add("resizing");
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => document.body.classList.remove("resizing"), 140);
    if (resizeFrame) return;
    resizeFrame = requestAnimationFrame(() => { resizeFrame = 0; repositionSegs(); });
  }, {passive: true});
  window.I18n?.onChange?.(repositionSegs);
  //A segment or section that appears or is redrawn anywhere gets its pill placed without anyone asking: one
  //observer over the document, batched to a frame, so heavy renders only pay for a scan of the batch.
  //Selection attributes matter too: Settings moves aria-current without replacing its navigation links.
  const hasElementNode = list => {
    if (!list) return false;
    for (let i = 0; i < list.length; i++) if (list[i].nodeType === 1) return true;
    return false;
  };
  const hasElementMutation = record => record.type === "attributes" || hasElementNode(record.addedNodes) || hasElementNode(record.removedNodes);
  const segScan = records => {
    const containers = new Set();
    const segGroupsList = new Set();
    const attrTargets = new Set();
    const treeTargets = new Set();
    for (const record of records) {
      const target = record.target;
      if (!target || target.nodeType !== 1) continue;
      if (record.type === "attributes") attrTargets.add(target);
      else treeTargets.add(target);
    }
    const sg = window.Segments?.GROUPS || "";
    const addTarget = (target, deep) => {
      const container = target.closest?.(segGroups);
      if (container) containers.add(container);
      if (target.matches?.(segGroups)) containers.add(target);
      if (deep) target.querySelectorAll?.(segGroups).forEach(item => containers.add(item));
      if (sg) {
        const sContainer = target.closest?.(sg);
        if (sContainer) segGroupsList.add(sContainer);
        if (target.matches?.(sg)) segGroupsList.add(target);
        if (deep) target.querySelectorAll?.(sg).forEach(item => segGroupsList.add(item));
      }
    };
    for (const target of treeTargets) addTarget(target, true);
    for (const target of attrTargets) if (!treeTargets.has(target)) addTarget(target, false);
    for (const container of containers) segMarker(container);
    if (window.Segments) for (const group of segGroupsList) window.Segments.watch(group);
  };
  let segQueued = false;
  let segPending = [];
  new MutationObserver(records => {
    let added = false;
    for (let i = 0; i < records.length; i++) {
      const r = records[i];
      if (hasElementMutation(r)) { segPending.push(r); added = true; }
    }
    if (!added || segQueued) return;
    segQueued = true;
    requestAnimationFrame(() => {
      segQueued = false;
      const batch = segPending;
      segPending = [];
      segScan(batch);
    });
  }).observe(document.documentElement, {
    childList: true,
    subtree: true,
    attributes: true,
    attributeFilter: ["aria-selected", "aria-checked", "aria-current", "aria-pressed", "hidden"],
  });
  document.querySelectorAll(segGroups).forEach(segMarker);

  //Counts a number up to its value (progress, scores). Plain text under reduced motion. With a key, the last value
  //shown under that key is remembered, so a redraw counts on from it instead of from zero and an unchanged number
  //stays still. suffix is appended to every frame ("%").
  //The displayed value at progress t (0..1). With overshoot the number passes
  //slightly above its target mid-flight and settles back onto it.
  const countValue = (from, value, t, overshoot = false) => {
    const eased = 1 - Math.pow(1 - t, 3);
    const lift = overshoot ? 1 + 0.08 * Math.sin(Math.PI * t) : 1;
    return Math.round(from + (value - from) * eased * lift);
  };
  const counted = new Map();
  const countFrames = new WeakMap(); //active rAF id per node, so a new count cancels the old one
  const countTo = (node, value, ms = 500, key = null, suffix = "", overshoot = false) => {
    const from = key && counted.has(key) ? counted.get(key) : Number(node.dataset.value || 0);
    if (key) {
      counted.delete(key);
      counted.set(key, value);
      //Cap the map in insertion order: drop the oldest keys beyond 200 so long sessions don't leak.
      while (counted.size > 200) { counted.delete(counted.keys().next().value); }
    }
    node.dataset.value = String(value);
    //Cancel any in-flight count on this node first, even when the new call returns early, so an old
    //loop can never overwrite the settled text with intermediate values.
    const prev = countFrames.get(node);
    if (prev) { cancelAnimationFrame(prev); countFrames.delete(node); }
    if (!motion() || from === value) { node.textContent = `${value}${suffix}`; return; }
    const start = performance.now();
    const tick = now => {
      const t = Math.min(1, (now - start) / ms);
      node.textContent = `${countValue(from, value, t, overshoot)}${suffix}`;
      if (t < 1) countFrames.set(node, requestAnimationFrame(tick));
      else countFrames.delete(node);
    };
    countFrames.set(node, requestAnimationFrame(tick));
  };
  //A stat: the node, counted to its value. Used where a number is built into the page.
  const stat = (node, value, key, suffix = "", overshoot = false) => { countTo(node, value, 450, key, suffix, overshoot); return node; };

  //Runs a change that redraws much of the window as a view transition: the old picture fades out as the new
  //one comes in. type picks the style in motion.css.
  let activeTransition;
  const transition = (update, type) => {
    if (!motion() || document.hidden) { update(); return; }
    if (!document.startViewTransition) {
      update();
      play(document.querySelector(".app"), "language-enter", 240);
      return;
    }
    activeTransition?.skipTransition();
    root.dataset.vt = type;
    const t = document.startViewTransition(update);
    activeTransition = t;
    const finish = () => {
      if (activeTransition !== t) return;
      activeTransition = null;
      //A route glide may have taken over the attribute; it owns its own cleanup then.
      if (root.dataset.vt === type) delete root.dataset.vt;
    };
    t.finished.then(finish, finish);
    //A transition the browser skips (a newer one started, or a skip) rejects its ready promise too;
    //left unhandled it surfaces as a page error, and the console must stay clean.
    t.ready?.catch?.(() => {});
  };

  //The small answer to a click that saves something, given where the click happened. answerAt(event) rings the spot at once
  //(before the save has finished); .done("Saved") then lifts a short note away from the same place. .cancel() takes the ring
  //back when the save failed. Under Reduce motion the ring is skipped and the note simply stays for a moment.
  const answerAt = (event, fallback) => {
    const box = (fallback || event?.currentTarget || event?.target)?.getBoundingClientRect?.();
    const at = event && (event.clientX || event.clientY)
      ? {x: event.clientX, y: event.clientY}
      : box ? {x: box.left + box.width / 2, y: box.top + box.height / 2} : {x: innerWidth / 2, y: innerHeight / 2};
    const put = node => {
      node.style.setProperty("--x", `${Math.round(at.x)}px`); //a style attribute would break the page's CSP; the CSSOM does not
      node.style.setProperty("--y", `${Math.round(at.y)}px`);
      document.body.append(node);
      return node;
    };
    const ring = motion() ? put(make("span", {class: "answer-ring", "aria-hidden": "true"})) : null;
    return {
      done(text) {
        ring?.remove();
        const note = put(make("span", {class: "answer-note", role: "status"}, icon("check"), text));
        setTimeout(() => note.remove(), motion() ? 900 : 1400);
      },
      cancel() { ring?.remove(); },
    };
  };

  //Pico marks a first: the first job imported, the first draft finished. Each shows once, ever, on this computer, and then
  //the same action goes by quietly. {pose, title, text, action, onAction}; answers whether it was shown.
  const MILESTONES_KEY = "fistbump.milestones";
  const milestone = (id, {pose, title, text, action = "", onAction = null}) => {
    if (window.Prefs?.get?.("picoChat") === "quiet") return false; //not recorded, so it can still be said later
    let done = [];
    try { done = JSON.parse(localStorage.getItem(MILESTONES_KEY) || "[]"); } catch {}
    if (!Array.isArray(done) || done.includes(id) || document.querySelector(".milestone")) return false;
    try { localStorage.setItem(MILESTONES_KEY, JSON.stringify([...done, id])); } catch {}
    window.Sound?.cue("done");
    let timer = null;
    const close = () => {
      clearTimeout(timer);
      if (!card.isConnected) return;
      if (motion()) {
        card.classList.add("leaving");
        setTimeout(() => card.remove(), 160);
      } else {
        card.remove();
      }
    };
    const card = make("aside", {class: "milestone", role: "status", "aria-label": title},
      pico(pose, "milestone-pico"),
      make("div", {class: "milestone-body"}, make("b", {text: title}), make("p", {text})),
      action ? make("button", {type: "button", class: "primary", text: action, onclick: () => { close(); onAction?.(); }}) : null,
      make("button", {type: "button", class: "quiet milestone-x", "aria-label": "Dismiss", onclick: close}, icon("x")));
    document.body.append(card);
    timer = setTimeout(close, 9000);
    return true;
  };

  //The first two steps of Home's journey each get one moment, shown once, ever. The later steps (tailored, sent, an
  //interview, an offer) are achievements now: js/achievements.js shows their toast from the same catalog the gallery reads.
  const MOMENTS = {
    0: {pose: "14-writing.png", title: "Your resume is ready", text: "Every version you tailor will start from it."},
    1: {pose: "07-results-found.png", title: "A job to aim at", text: "Now we can see what it asks for and what you already have."},
  };
  const moment = key => MOMENTS[key] ? milestone(`journey-${key}`, MOMENTS[key]) : false;

  //A quiet notice with an Undo, for an action that can be taken back: it does the thing at once and leaves a few seconds
  //to change one's mind, instead of asking first. undoable("Moved to Trash", {undo: async () => ...}). One shows at a time;
  //a new one replaces it. If undo fails, the failure is said in the notice instead.
  let undoNote = null;
  const undoable = (text, {undo, ms = 8000, label = "Undo"} = {}) => {
    undoNote?.dismiss();
    let timer = null;
    const dismiss = () => {
      clearTimeout(timer);
      if (undoNote?.node === node) undoNote = null;
      if (!motion() || node.classList.contains("leaving")) return node.remove();
      node.classList.add("leaving"); //leaves faster than it came
      node.addEventListener("animationend", event => {
        if (event.target === node && (event.animationName === "undo-out" || event.animationName === "fade-out")) node.remove();
      });
      setTimeout(() => node.remove(), 250);
    };
    const button = make("button", {type: "button", class: "quiet undo-button", text: label, onclick: async () => {
      button.disabled = true;
      clearTimeout(timer);
      try {
        await undo?.();
        window.Sound?.cue("undo");
        dismiss();
      } catch (error) {
        node.firstChild.textContent = error?.message || "Could not undo that.";
        button.remove();
        timer = setTimeout(dismiss, 4000);
      }
    }});
    const node = make("div", {class: "undo-toast", role: "status"}, make("span", {text}), button);
    document.body.append(node);
    timer = setTimeout(dismiss, ms);
    undoNote = {node, dismiss};
    return {dismiss};
  };

  return {motion, fullMotion, announce, transition, make, skillLabel, icon, hydrateIcons, wireDialogClose, ask, alert, confirmFirst, pico, play, leave, stagger, segMarker, countTo, stat, countValue, answerAt, milestone, moment, undoable};
})();

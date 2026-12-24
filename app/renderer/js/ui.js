// Small shared pieces for the views: a confirm and alert that live in the page, the confirm-by-pressing-twice
// button, drawn icons, and the one place that decides whether motion plays.
window.UI = (() => {
  const root = document.documentElement;

  //Motion is off when the Reduce motion setting says so (or the system does). Script-driven animation asks here;
  //the stylesheets are switched off by the same .reduce-motion class.
  const motion = () => !root.classList.contains("reduce-motion");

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

  //Icon gestures play via CSS on active nav/tab selection; avoid firing hover animations on every button
  //across the window, which causes subpixel text jitter in WebKit.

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
  const icon = (name, className = "icon") => {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("class", className);
    svg.setAttribute("aria-hidden", "true");
    const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
    use.setAttribute("href", `#i-${name}`);
    svg.append(use);
    return svg;
  };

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
    play(parent, "stagger", Math.min(count, max) * step + 240);
  };

  //Counts a number up to its value (progress, scores). Plain text under reduced motion. With a key, the last value
  //shown under that key is remembered, so a redraw counts on from it instead of from zero and an unchanged number
  //stays still. suffix is appended to every frame ("%").
  //The displayed value at progress t (0..1). With overshoot the number passes
  //slightly above its target mid-flight and settles back onto it (item 99).
  const countValue = (from, value, t, overshoot = false) => {
    const eased = 1 - Math.pow(1 - t, 3);
    const lift = overshoot ? 1 + 0.08 * Math.sin(Math.PI * t) : 1;
    return Math.round(from + (value - from) * eased * lift);
  };
  const counted = new Map();
  const countTo = (node, value, ms = 500, key = null, suffix = "", overshoot = false) => {
    const from = key && counted.has(key) ? counted.get(key) : Number(node.dataset.value || 0);
    if (key) counted.set(key, value);
    node.dataset.value = String(value);
    if (!motion() || from === value) { node.textContent = `${value}${suffix}`; return; }
    const start = performance.now();
    const tick = now => {
      const t = Math.min(1, (now - start) / ms);
      node.textContent = `${countValue(from, value, t, overshoot)}${suffix}`;
      if (t < 1) requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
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
      delete root.dataset.vt;
    };
    t.finished.then(finish, finish);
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
      node.addEventListener("animationend", () => node.remove(), {once: true});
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

  return {motion, announce, transition, make, icon, wireDialogClose, ask, alert, confirmFirst, pico, play, leave, stagger, countTo, stat, countValue, answerAt, milestone, moment, undoable};
})();

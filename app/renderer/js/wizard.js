// First-run setup: meet Pico, bring in a resume, say what you are looking for, and run a first search.
// An invitation, not a wall: every step can be skipped, Esc leaves, and finishing or leaving marks it done so it
// shows once. It reuses the existing resume import and the Find search; it holds no logic of its own for either.
// The "done" flag lives in preferences (`onboarded`); Settings and the palette can replay it.
window.Wizard = (() => {
  const {el} = window.DomHelpers;
  const STEPS = ["welcome", "resume", "goals", "search"];
  let dialog = null;

  const api = () => window.api;
  const motion = () => !document.documentElement.classList.contains("reduce-motion");

  // Whether to show it unasked: nothing done before, and no profile yet.
  const shouldShow = (prefs, master) => !prefs.get("onboarded") && !(master?.profile && (master.profile.full_name || (master.profile.target_positions || []).length));

  function done() {
    window.Prefs.set("onboarded", true);
    if (!dialog) return;
    const d = dialog;
    dialog = null;
    const finish = () => { d.close(); d.remove(); };
    if (motion()) { d.classList.add("closing"); setTimeout(finish, 140); } else finish();
  }

  function open({from = 0} = {}) {
    if (dialog) return;
    const state = {step: from, goals: {full_name: "", target_positions: "", preferred_mode: "", home_location: ""}, imported: ""};
    dialog = el("dialog", {class: "ask wizard", "aria-label": "Set up Fistbump", "aria-modal": "true"});
    dialog.addEventListener("cancel", event => { event.preventDefault(); done(); });
    const body = el("div", {class: "wizard-body"});
    const dots = el("ol", {class: "wizard-dots", "aria-label": "Progress"});
    const actions = el("div", {class: "ask-actions wizard-actions"});
    dialog.append(el("button", {type: "button", class: "dialog-close", "aria-label": "Close setup", onclick: done}, window.UI.icon("x")), body, dots, actions);

    let drawnOnce = false;
    const go = n => { state.step = Math.max(0, Math.min(STEPS.length - 1, n)); draw(); };
    const button = (label, onclick, cls = "") => el("button", {type: "button", class: cls || null, onclick}, label);
    const field = (label, key, attrs = {}) => {
      const input = el("input", {type: "text", value: state.goals[key], autocomplete: "off", ...attrs});
      input.addEventListener("input", () => { state.goals[key] = input.value; });
      return el("label", {class: "wizard-field"}, el("span", {}, label), input);
    };

    async function saveGoals() {
      const g = state.goals;
      const list = g.target_positions.split(",").map(s => s.trim()).filter(Boolean);
      if (!g.full_name.trim() && !list.length && !g.home_location.trim() && !g.preferred_mode) return;
      try {
        const current = (await api().resume.get())?.profile || {};
        const next = {...current};
        if (g.full_name.trim()) next.full_name = g.full_name.trim();
        if (list.length) next.target_positions = list;
        if (g.home_location.trim()) next.home_location = g.home_location.trim();
        if (g.preferred_mode) next.preferred_mode = g.preferred_mode;
        await api().resume.putProfile(next);
      } catch (err) {
        window.UI?.alert?.(err.message || "Could not save your goals", "Setup");
      }
    }

    function firstSearch() {
      const query = state.goals.target_positions.split(",")[0]?.trim() || "";
      done();
      window.App.openTab("tab-find");
      const keywords = document.getElementById("search-keywords");
      if (!keywords) return;
      keywords.value = query;
      const loc = document.getElementById("search-location");
      if (loc && state.goals.home_location.trim()) loc.value = state.goals.home_location.trim();
      if (state.goals.preferred_mode === "Remote") {
        const mode = document.getElementById("search-work-mode");
        if (mode) mode.value = "Remote";
      }
      if (query) document.getElementById("search-form")?.requestSubmit?.();
      else keywords.focus();
    }

    function draw() {
      body.replaceChildren();
      actions.replaceChildren();
      [...STEPS].forEach((name, i) => {
        const dot = el("li", {class: i === state.step ? "on" : i < state.step ? "past" : ""});
        if (i === state.step) dot.setAttribute("aria-current", "step");
        dot.append(el("span", {class: "sr-only"}, `Step ${i + 1} of ${STEPS.length}`));
        dots.replaceChildren(...[...dots.children].slice(0, i), dot, ...[...dots.children].slice(i + 1));
      });
      const name = STEPS[state.step];
      const back = state.step > 0 ? button("Back", () => go(state.step - 1)) : null;
      if (name === "welcome") {
        body.append(
          el("img", {class: "wizard-pico", src: "views/graphics/mascots/intro/meet-pico.png", alt: ""}),
          el("h2", {}, "Welcome to Fistbump"),
          el("p", {}, "I’m Pico. Everything here stays on this computer, and every change to your resume is yours to accept, reject or edit. Four quick steps get you to your first matches."));
        actions.append(button("Skip setup", done), button("Let’s go", () => go(1), "primary"));
      } else if (name === "resume") {
        const file = el("input", {type: "file", accept: ".pdf,.docx,.odt,.md,.txt", class: "sr-only", id: "wizard-file", tabindex: "-1"});
        const status = el("p", {class: "ink-2 wizard-status", role: "status"}, state.imported ? `Imported ${state.imported}.` : "");
        file.addEventListener("change", () => {
          const f = file.files?.[0];
          if (!f) return;
          state.imported = f.name;
          status.textContent = `Importing ${f.name}…`;
          window.App.ensure("resume").then(() => window.ResumeBuilder.importFile?.(f)).then(() => { status.textContent = `Imported ${f.name}.`; }).catch(err => { state.imported = ""; status.textContent = err?.message || "That file could not be read."; });
        });
        body.append(el("h2", {}, "Bring in your resume"),
          el("p", {}, "A PDF, Word or text file becomes your master resume. Every tailored version starts from it. You can also do this later."),
          el("label", {class: "button", for: "wizard-file", role: "button", tabindex: "0", onkeydown: e => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); file.click(); } }}, "Choose a file…"), file, status);
        actions.append(back, button(state.imported ? "Next" : "Skip for now", () => go(2), "primary"));
      } else if (name === "goals") {
        const mode = el("select", {}, [["", "No preference"], ["Remote", "Remote"], ["Hybrid", "Hybrid"], ["On-site", "On-site"]].map(([v, t]) => el("option", {value: v, text: t, selected: state.goals.preferred_mode === v})));
        mode.addEventListener("change", () => { state.goals.preferred_mode = mode.value; });
        body.append(el("h2", {}, "What are you looking for?"),
          el("p", {}, "These shape the matches on Home and your first search."),
          el("div", {class: "wizard-form"},
            field("Your name", "full_name", {autofocus: true, placeholder: "e.g. Ada Okafor"}),
            field("Target positions", "target_positions", {placeholder: "e.g. Analyst, Engineer"}),
            field("Location", "home_location", {placeholder: "e.g. City, State"}),
            el("label", {class: "wizard-field"}, el("span", {}, "Work mode"), mode)));
        actions.append(back, button("Skip", () => go(3)), button("Save and continue", async () => { await saveGoals(); go(3); }, "primary"));
      } else {
        const query = state.goals.target_positions.split(",")[0]?.trim();
        body.append(el("h2", {}, "Run your first search"),
          el("p", {}, query ? `I’ll search job boards for “${query}” using what you told me. You can change anything afterward.` : "Add a job title in the search bar, or paste a link to a posting you already like."),
          el("p", {class: "ink-2"}, "Found something? Open it for a fit check, tailor your resume, and track it."));
        actions.append(back, button(query ? "Search now" : "Open search", firstSearch, "primary"));
      }
      (body.querySelector("input, select, [role='button']") || actions.querySelector(".primary"))?.focus?.({preventScroll: true});
      //Steps arrive, they do not cut: the first draw rides the dialog's own entrance, later ones rise.
      if (drawnOnce) window.UI?.play?.(body, "enter", 320);
      drawnOnce = true;
    }
    dots.replaceChildren(...STEPS.map(() => el("li")));
    document.body.append(dialog);
    draw();
    dialog.showModal();
    //showModal puts focus on the first control, the close button; the step's own first control or primary action is where a person starts.
    (body.querySelector("input, select, [role='button']") || actions.querySelector(".primary"))?.focus?.({preventScroll: true});
    return dialog;
  }

  // First run: once the backend answers, show it if nothing has been done yet. Never raised twice, never over a dialog.
  async function maybeShow(tries = 6) {
    if (window.Prefs.get("onboarded")) return;
    try {
      const master = await window.api.resume.get();
      if (shouldShow(window.Prefs, master) && !document.querySelector("dialog[open]")) open();
      else if (!shouldShow(window.Prefs, master)) window.Prefs.set("onboarded", true);
    } catch {
      if (tries > 0) setTimeout(() => maybeShow(tries - 1), 1500);
    }
  }
  if (window.api?.resume?.get && !window.__noWizard) setTimeout(maybeShow, 600);

  window.Fistbump?.commands.add({id: "replay-setup", label: "Replay setup", words: "setup wizard welcome first run onboarding", go: () => open()});
  return {open, shouldShow, maybeShow};
})();
document.getElementById("replay-setup")?.addEventListener("click", () => window.Wizard.open());

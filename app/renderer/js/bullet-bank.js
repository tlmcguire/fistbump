// Item 96: the master bullet bank. Strong resume bullets saved once, with the skills they show, and reused when
// tailoring. Three pieces live here so the Tailor and Resume views stay small:
//   manager()            the Bullet bank section of the Resume view: browse, filter, add, edit, delete
//   fromSuggestion(s)    "Save to bullet bank" on an accepted or edited suggestion in the Tailor review
//   entryText(text, e)   one master-resume role's text, a line at a time, each with "Save to bullet bank"
//   panel({...})         "From your bullet bank" in the Tailor: bullets ranked for the open job, with Insert
// Everything runs on this computer. The ranking is the backend's deterministic skill match, never a model.
window.BulletBank = (() => {
  const {el, fill} = window.DomHelpers;
  const bank = () => window.FistBumpAPI.bullets;
  const MAX = 400; //the backend's cap on one bullet
  const SOURCE = {manual: "Typed in", resume: "From your resume", accepted_suggestion: "From an accepted suggestion"};

  const plain = text => (window.WordDiff?.plain ? window.WordDiff.plain(String(text || "")) : String(text || ""));
  //one clean line: no list marker, no stray spacing (the backend does the same)
  const clean = text => String(text || "").replace(/\s+/g, " ").replace(/^[\s\-*\u2022\u2013\u00b7\\]+/, "").trim();
  const linesOf = text => plain(text).split("\n").map(clean).filter(Boolean);
  const splitSkills = text => String(text || "").split(",").map(s => s.trim()).filter(Boolean);
  const changed = () => window.dispatchEvent(new CustomEvent("fistbump:bullet-bank"));
  const roleName = e => [e.job_title, e.company_name].filter(Boolean).join(", ");
  const hasText = e => Boolean((e.description || "").trim() || (e.impact || "").trim());

  // The form that saves or edits one bullet. choices (optional) lets the person pick which line of a longer text.
  const bulletForm = ({text = "", choices = [], skills = null, save, onSaved, onCancel, saveLabel = "Save to bullet bank"}) => {
    const area = el("textarea", {rows: 2, maxlength: MAX, "aria-label": "Bullet text", class: "bank-text", placeholder: "e.g. Cut dashboard build time from a day to an hour"});
    area.value = text;
    const skillBox = el("input", {type: "text", class: "bank-skills", "aria-label": "Skills this bullet shows, separated by commas", placeholder: "sql, python, leadership"});
    const error = el("p", {class: "bank-error", role: "alert", hidden: true});
    let touched = skills !== null;
    if (skills) skillBox.value = skills.join(", ");
    skillBox.addEventListener("input", () => { touched = true; });
    //the skill dictionary reads the skills out of the text until the person has set them
    let timer = null;
    const prefill = () => {
      clearTimeout(timer);
      timer = setTimeout(async () => {
        if (touched || !area.value.trim()) return;
        try {
          const r = await bank().skills(area.value);
          if (!touched) skillBox.value = (r.skills || []).join(", ");
        } catch { /* the skills stay as they are */ }
      }, 250);
    };
    area.addEventListener("input", prefill);
    if (skills === null) prefill();

    const pick = choices.length > 1
      ? el("select", {"aria-label": "Which line to save", class: "bank-pick"}, choices.map((c, i) => el("option", {value: String(i), text: c.length > 70 ? c.slice(0, 67) + "…" : c})))
      : null;
    pick?.addEventListener("change", () => { area.value = choices[Number(pick.value)]; prefill(); });

    const go = el("button", {type: "submit", class: "btn btn-primary"}, saveLabel);
    const cancel = el("button", {type: "button", class: "btn btn-text", onclick: () => onCancel?.()}, "Cancel");
    const form = el("form", {class: "bank-form", novalidate: true},
      pick ? el("label", {class: "bank-row"}, el("span", {text: "Line"}), pick) : null,
      el("label", {class: "bank-row"}, el("span", {text: "Bullet"}), area),
      el("label", {class: "bank-row"}, el("span", {text: "Skills"}), skillBox),
      el("p", {class: "hint bank-hint", text: "Skills let the bank offer this bullet for jobs that ask for them. Edit the list as you like."}),
      error,
      el("div", {class: "bank-actions"}, cancel, go));
    form.addEventListener("submit", async event => {
      event.preventDefault();
      const value = clean(area.value);
      if (!value) { error.textContent = "Write the bullet"; error.hidden = false; return; }
      go.disabled = true;
      error.hidden = true;
      try {
        const saved = await save({text: value, skills: splitSkills(skillBox.value)});
        onSaved?.(saved);
      } catch (err) {
        error.textContent = err.message || "Could not save the bullet";
        error.hidden = false;
        go.disabled = false;
      }
    });
    form.addEventListener("keydown", event => {
      if (event.key === "Escape") { event.preventDefault(); event.stopPropagation(); onCancel?.(); }
    });
    queueMicrotask(() => area.focus());
    return form;
  };

  const savedNote = () => el("p", {class: "bank-saved", role: "status"}, "Saved to your bullet bank.");

  // ---------- Tailor: save an accepted suggestion ----------
  const fromSuggestion = suggestion => {
    if (suggestion.section !== "experience") return null;
    const final = suggestion.state === "edited" ? suggestion.edited_text : suggestion.proposed_text;
    const before = new Set(linesOf(suggestion.original_text).map(l => l.toLowerCase()));
    let choices = linesOf(final).filter(l => !before.has(l.toLowerCase()));
    if (!choices.length) choices = linesOf(final);
    choices = choices.filter(l => l.length <= MAX);
    if (!choices.length) return null;
    const host = el("div", {class: "t3-bank"});
    const closed = () => fill(host, el("button", {type: "button", class: "btn btn-text", onclick: open}, "Save to bullet bank"));
    const open = () => fill(host, bulletForm({
      text: choices[0], choices,
      save: body => bank().create({...body, source: "accepted_suggestion", experience_id: suggestion.target_id || null}),
      onSaved: () => { changed(); fill(host, savedNote()); },
      onCancel: closed,
    }));
    closed();
    return host;
  };

  // ---------- Resume: save any line of a role ----------
  const entryText = (text, entry) => {
    const rows = linesOf(text).length ? String(text).split("\n").map(l => l.trim()).filter(Boolean) : [];
    if (!rows.length) return el("p", {class: "entry-text", text});
    return el("div", {class: "bank-lines"}, rows.map(line => {
      const value = clean(line);
      const row = el("div", {class: "bank-line"});
      const closed = () => fill(row,
        el("p", {class: "entry-text", text: line}),
        value && value.length <= MAX
          ? el("button", {type: "button", class: "btn btn-text bank-save-line", "aria-label": `Save to bullet bank: ${value}`, onclick: open}, "Save to bullet bank")
          : null);
      const open = () => fill(row, el("p", {class: "entry-text", text: line}), bulletForm({
        text: value,
        save: body => bank().create({...body, source: "resume", experience_id: entry.id}),
        onSaved: () => { changed(); fill(row, el("p", {class: "entry-text", text: line}), savedNote()); },
        onCancel: closed,
      }));
      closed();
      return row;
    }));
  };

  // ---------- Resume: the manager ----------
  const manager = () => {
    const section = el("section", {class: "resume-section paper paper-adapt bank-section", "aria-labelledby": "resume-bank-h"});
    const list = el("ul", {class: "bank-list"});
    const status = el("p", {class: "hint bank-status", role: "status"});
    const search = el("input", {type: "search", class: "bank-search", "aria-label": "Search the bullet bank", placeholder: "Search bullets"});
    const skillFilter = el("select", {class: "bank-skill-filter", "aria-label": "Show bullets for one skill"}, el("option", {value: "", text: "All skills"}));
    const addButton = el("button", {type: "button", class: "btn"}, "Add bullet");
    const adding = el("div", {class: "bank-adding"});
    let known = [];
    let timer = null;

    const card = b => {
      const item = el("li", {class: "bank-item"});
      const show = () => fill(item,
        el("p", {class: "bank-item-text", translate: "no", text: b.text}),
        b.skills.length ? el("ul", {class: "chips", "aria-label": "Skills"}, b.skills.map(s => el("li", {class: "chip", text: s}))) : null,
        el("p", {class: "bank-meta"}, `${SOURCE[b.source] || b.source} · ${b.uses === 1 ? "used once" : `used ${b.uses} times`}`),
        el("div", {class: "bank-actions"},
          (window.Quantify?.ideas(b.text) || []).map(idea => el("button", {type: "button", class: "btn btn-text bank-quantify",
            "aria-label": `Add a number: ${idea}`, onclick: () => edit(window.Quantify.withIdea(b.text, idea))}, `Add: ${idea}`)),
          el("button", {type: "button", class: "btn btn-text", "aria-label": `Edit bullet: ${b.text}`, onclick: () => edit()}, "Edit"),
          el("button", {type: "button", class: "btn btn-text danger", "aria-label": `Delete bullet: ${b.text}`, onclick: remove}, "Delete")));
      const edit = draft => fill(item, bulletForm({
        text: draft || b.text, skills: b.skills, saveLabel: "Save",
        save: body => window.Quantify?.unfilled(body.text)
          ? Promise.reject(new Error("Replace each [placeholder] with your own figure, or remove it."))
          : bank().update(b.id, body),
        onSaved: () => { changed(); load(); },
        onCancel: show,
      }));
      const remove = async () => {
        if (!await window.UI.ask("Delete this bullet from your bank?\n\nYour resume and the tailored resumes you made are not changed.", {confirm: "Delete", danger: true, title: "Delete bullet"})) return;
        try { await bank().delete(b.id); changed(); load(); } catch (err) { status.textContent = err.message; }
      };
      show();
      return item;
    };

    const load = async () => {
      if (!section.isConnected && section.dataset.mounted) return;
      try {
        const all = await bank().list();
        known = [...new Set(all.flatMap(b => b.skills))].sort();
        const chosen = skillFilter.value;
        fill(skillFilter, el("option", {value: "", text: "All skills"}), known.map(s => el("option", {value: s, text: s})));
        skillFilter.value = known.includes(chosen) ? chosen : "";
        const shown = (search.value.trim() || skillFilter.value)
          ? await bank().list({q: search.value.trim(), skill: skillFilter.value}) : all;
        status.textContent = "";
        fill(list, shown.map(card));
        if (!all.length) status.textContent = "Nothing here yet. Save a bullet from a role below, from an accepted suggestion in the Tailor, or add one here.";
        else if (!shown.length) status.textContent = "No bullet matches.";
        section.dataset.mounted = "1";
      } catch (err) {
        status.textContent = err.message;
      }
    };

    addButton.addEventListener("click", () => {
      addButton.disabled = true;
      const done = () => { fill(adding); addButton.disabled = false; };
      fill(adding, bulletForm({
        save: body => bank().create({...body, source: "manual"}),
        onSaved: () => { done(); changed(); load(); },
        onCancel: done,
        saveLabel: "Add to bullet bank",
      }));
    });
    search.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(load, 200); });
    skillFilter.addEventListener("change", load);
    window.addEventListener("fistbump:bullet-bank", () => { if (section.isConnected) load(); });

    fill(section,
      el("div", {class: "section-head"}, el("h2", {id: "resume-bank-h", text: "Bullet bank"}), addButton),
      el("p", {class: "hint", text: "Your strongest bullets, saved once and offered when you tailor your resume for a job that asks for the same skills. Stays on this computer."}),
      adding,
      el("div", {class: "bank-filters"}, search, skillFilter),
      status, list);
    load();
    return section;
  };

  // ---------- Tailor: the panel for the open job ----------
  const panel = ({jobId, revision, experiences = [], onInserted}) => {
    const roles = experiences.filter(hasText);
    const body = el("div", {class: "bank-panel-body"});
    const count = el("span", {class: "bank-count"});
    const host = el("details", {class: "v3 t3-bank-panel"}, el("summary", {}, "From your bullet bank", count), body);
    const note = text => el("p", {class: "hint", text});

    const row = m => {
      const select = el("select", {class: "bank-role", "aria-label": `Add “${m.text}” to`}, roles.map(e => el("option", {value: String(e.id), text: roleName(e)})));
      if (m.experience_id && roles.some(e => e.id === m.experience_id)) select.value = String(m.experience_id);
      const error = el("p", {class: "bank-error", role: "alert", hidden: true});
      const insert = el("button", {type: "button", class: "btn", disabled: m.on_resume || !roles.length,
        "aria-label": `Insert “${m.text}” into the chosen role`,
        onclick: async () => {
          insert.disabled = true;
          error.hidden = true;
          try {
            await bank().insert(m.id, {revision_id: revision.id, experience_id: Number(select.value)});
            changed();
            await onInserted?.();
          } catch (err) {
            error.textContent = err.message || "Could not insert the bullet";
            error.hidden = false;
            insert.disabled = false;
          }
        }}, "Insert");
      return el("li", {class: "bank-match"},
        el("p", {class: "bank-item-text", translate: "no", text: m.text}),
        el("p", {class: "bank-why"}, "Matches:", " ", m.why.join(", "), m.gaps.length ? [" · ", el("span", {class: "bank-gap", text: `fills a gap: ${m.gaps.join(", ")}`})] : null),
        el("p", {class: "bank-meta"}, m.on_resume ? "Already on your resume" : m.uses ? `Used ${m.uses === 1 ? "once" : `${m.uses} times`} before` : "Not used yet"),
        el("div", {class: "bank-actions"}, roles.length ? select : null, insert),
        error);
    };

    (async () => {
      try {
        const matches = await bank().suggest(jobId);
        count.textContent = matches.length ? ` (${matches.length})` : "";
        if (!matches.length) {
          fill(body, note("Nothing in your bank matches this job’s skills yet. Save strong bullets from your resume, or from suggestions you accept."));
        } else {
          fill(body,
            note(roles.length
              ? "Ranked by the skills this job asks for. Insert adds the bullet to the role you choose as one more change to review below: nothing is added until you accept it."
              : "Add responsibilities to a role in your resume to insert bullets."),
            el("ul", {class: "bank-matches"}, matches.map(row)));
        }
      } catch (err) {
        fill(body, note(err.message));
      }
    })();
    return host;
  };

  return {manager, fromSuggestion, entryText, panel};
})();

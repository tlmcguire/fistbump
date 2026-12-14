// The resume-fit panel, shared by Find jobs' listing and the Job page. It leads with the score and the two things
// that explain it (the strongest evidence and the biggest gap), lists every required skill with the resume bullet
// behind it, and lets the person fix what the app got wrong. A fix redraws the panel at once and tells the page, so
// the score beside it follows. Corrections are kept per listing by window.Fit.
window.FitPanel = (() => {
  const make = (tag, attrs, ...kids) => window.UI.make(tag, attrs, ...kids);

  const D = skill => window.Fit.display(skill);
  const verdictWord = percent => percent >= 70 ? "Strong fit" : percent >= 40 ? "Partial fit" : "Big gaps";

  //Goes to the resume at the entry (and field) a bullet came from.
  const openInResume = (experienceId, field) => {
    window.App?.go("resume");
    //The resume view loads on demand; reveal the entry once it is ready.
    window.App?.ensure?.("resume")?.then(() => window.ResumeBuilder?.reveal?.({kind: "experience", id: experienceId, field}));
  };

  //A bullet from the resume with the skill picked out, and a button to open it there.
  const bulletNode = (bullet, skill) => {
    const parts = window.Fit.split(bullet.text, skill);
    const quote = make("q", {class: "fit-bullet-text"}, ...(parts ? [parts[0], make("mark", {text: parts[1]}), parts[2]] : [bullet.text]));
    return make("p", {class: "fit-bullet"}, quote,
      make("small", {class: "fit-where", text: bullet.where ? ` ${bullet.where}` : ""}),
      " ",
      make("button", {type: "button", class: "quiet fit-open", "aria-label": `Open this bullet in your resume (${skill})`,
        onclick: () => openInResume(bullet.experience_id, bullet.field), text: "Open in resume"}));
  };

  //render(host, {analysis, master, key, onChange, onMissing})
  //  analysis: the backend's skill comparison. master: the resume (experiences), or null. key: Fit's listing key, or "" for
  //  a posting that cannot keep corrections. onChange(adjusted) runs after each draw, so the page can follow the score.
  const render = (host, {analysis, master, key = "", onChange} = {}) => {
    const experiences = master?.experiences || [];
    const titles = Object.fromEntries(experiences.map(x => [x.id, [x.job_title, x.company_name].filter(Boolean).join(", ")]));
    let focusAfter = null; //the skill whose button was used, so keyboard focus stays on that row

    const draw = () => {
      const overrides = window.Fit.get(key);
      const adj = window.Fit.adjust(analysis, overrides);
      const req = adj.required;
      const correct = (skill, kind) => { window.Fit.set(key, skill, kind); focusAfter = skill; draw(); };
      const canCorrect = Boolean(key);
      const button = (label, skill, kind, extra = "") => make("button", {type: "button", class: `quiet fit-fix ${extra}`.trim(),
        "aria-label": `${label}: ${skill}`, onclick: () => correct(skill, kind), text: label});

      //----- the headline: the score and the two facts behind it
      const strong = adj.strongest;
      const strongBullets = strong ? window.Fit.bulletsFor(strong.skill, strong.experience_ids, experiences, 1) : [];
      const explain = [];
      if (adj.total) {
        explain.push(make("p", {class: "fit-point fit-point-have"},
          make("span", {class: "fit-point-label", text: "Strongest evidence"}), " ",
          strong
            ? [make("b", {text: D(strong.skill)}),
               (strong.experience_ids || []).length > 1 ? `, in ${(strong.experience_ids).length} of your roles` : strong.experience_ids?.length ? ", in your resume" : ", in your skills list"]
            : "None of the required skills is on your resume yet."));
        if (strongBullets.length) explain.push(bulletNode(strongBullets[0], strong.skill));
        const gap = adj.gap;
        explain.push(make("p", {class: "fit-point fit-point-gap"},
          make("span", {class: "fit-point-label", text: "Biggest gap"}), " ",
          gap ? [make("b", {text: D(gap)}), ": required, and not on your resume."] //its own row below has the buttons
              : "Nothing required is missing."));
      }
      const head = make("div", {class: "fit-head"},
        adj.total
          ? make("div", {class: "fit-score", "data-level": adj.percent >= 70 ? "high" : adj.percent >= 40 ? "mid" : "low"},
              make("span", {class: "fit-score-n num", text: `${adj.percent}%`}),
              make("span", {class: "fit-score-l", text: verdictWord(adj.percent)}))
          : null,
        make("div", {class: "fit-explain"},
          make("h3", {text: adj.total ? "Why this score" : "This posting lists no required skills"}), ...explain));

      //----- every required skill, each with where the resume shows it
      const row = (state, skill, ...detail) => make("li", {class: `fit-row fit-${state}`, "data-skill": window.Fit.norm(skill)},
        make("span", {class: "skill-mark", "aria-hidden": "true", text: {have: "✓", likely: "~", gap: "×", ignored: "–"}[state]}),
        make("div", {class: "fit-row-body"}, make("b", {translate: "no", text: D(skill)}), ...detail));
      const haveRow = m => {
        const bullets = window.Fit.bulletsFor(m.skill, m.experience_ids, experiences, 2);
        const where = (m.experience_ids || []).map(id => titles[id]).filter(Boolean).slice(0, 2).join("; ");
        return make("li", {class: `fit-row fit-have${m.claimed ? " fit-claimed" : ""}`, "data-skill": window.Fit.norm(m.skill)},
          make("span", {class: "skill-mark", "aria-hidden": "true", text: "✓"}),
          make("div", {class: "fit-row-body"},
            make("b", {translate: "no", text: D(m.skill)}),
            m.claimed ? make("small", {class: "fit-note", text: " You said you have this"})
              : !bullets.length ? make("small", {class: "fit-note", text: where ? ` Listed in your skills (${where})` : " Listed in your skills"}) : null,
            ...bullets.map(b => bulletNode(b, m.skill)),
            canCorrect ? make("span", {class: "fit-fixes"}, m.claimed ? button("Undo", m.skill, null)
              : button("Not a requirement", m.skill, "ignore-have")) : null));
      };
      const likelyRow = l => row("likely", l.skill,
        make("small", {class: "fit-note", text: l.because ? ` Not listed, but you list ${l.because}` : " Not listed, but a related skill is"}),
        canCorrect ? make("span", {class: "fit-fixes"}, button("I have this", l.skill, "have"), button("Not a requirement", l.skill, "ignore")) : null);
      const gapRow = skill => row("gap", skill, make("small", {class: "fit-note", text: " Not on your resume"}),
        canCorrect ? make("span", {class: "fit-fixes"},
          button("I have this", skill, "have"), button("Not a requirement", skill, "ignore"),
          make("button", {type: "button", class: "quiet fit-fix", text: "Add to skills", "aria-label": `Add ${skill} to the skills on your resume`,
            onclick: () => { window.App?.go("resume"); window.App?.ensure?.("resume")?.then(() => window.ResumeBuilder?.reveal?.({field: "skills", append: D(skill)})); }})) : null);
      const ignoredRow = i => row("ignored", i.skill, make("small", {class: "fit-note", text: " You marked this as not a requirement"}),
        make("span", {class: "fit-fixes"}, button("Undo", i.skill, null)));

      const requiredRows = [...req.missing.map(gapRow), ...req.likely.map(likelyRow), ...req.have.map(haveRow), ...req.ignored.map(ignoredRow)];
      const niceRows = [
        ...adj.preferred.missing.map(s => row("gap", s, canCorrect ? make("span", {class: "fit-fixes"}, button("I have this", s, "have")) : null)),
        ...adj.preferred.likely.map(l => row("likely", l.skill)),
        ...adj.preferred.have.map(m => row("have", m.skill, m.claimed ? make("small", {class: "fit-note", text: " You said you have this"}) : null)),
      ];
      const soft = [...(analysis?.required?.soft?.unmentioned || []), ...(analysis?.required?.soft?.missing || [])];

      const body = [
        requiredRows.length ? make("ul", {class: "fit-rows", "aria-label": "Required skills"}, requiredRows) : null,
        soft.length ? make("p", {class: "fit-soft hint"}, "They also mention ", make("span", {translate: "no", text: soft.join(", ")}),
          ". Resumes rarely list these, so they are not held against you.") : null,
        niceRows.length ? make("details", {class: "fit-nice"}, make("summary", {text: `Nice to have (${niceRows.length})`}),
          make("ul", {class: "fit-rows", "aria-label": "Nice-to-have skills"}, niceRows)) : null,
        adj.corrected && canCorrect ? make("p", {class: "fit-corrections hint"},
          `${adj.corrected} ${adj.corrected === 1 ? "correction" : "corrections"} applied to this score. `,
          make("button", {type: "button", class: "quiet", text: "Reset", onclick: () => { window.Fit.reset(key); focusAfter = null; draw(); }})) : null,
      ];
      host.replaceChildren(head, ...body.filter(Boolean));
      host.hidden = false;
      if (focusAfter) {
        const next = [...host.querySelectorAll("[data-skill]")].find(node => node.dataset.skill === window.Fit.norm(focusAfter));
        (next?.querySelector("button") || host.querySelector(".fit-fix"))?.focus({preventScroll: true});
        focusAfter = null;
      }
      onChange?.(adj);
    };
    draw();
  };

  return {render, verdictWord};
})();

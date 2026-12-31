// The Career tab of the Intel page: what keeps Fistbump useful after the search is won. It holds the
// "I landed" switch, the pay check against the market, the log of wins that turns into resume bullets, and
// the packet for a review or promotion. Everything here is sealed in the database by the backend; this file
// only draws it and sends the person's edits back. The Intel view hands it the page's shared helpers.
window.IntelCareer = (() => {
  const today = () => new Date().toISOString().slice(0, 10);
  const longDay = iso => {
    try {
      return new Date(`${iso}T12:00:00`).toLocaleDateString(window.I18n?.locale?.() || undefined, {year: "numeric", month: "short", day: "numeric"});
    } catch {
      return iso;
    }
  };
  const pay = n => `$${Math.round(n).toLocaleString()}`;

  // ---------- the pay check ----------
  //Shown on the Overview too, once the person has landed and given their pay.
  function leverageCard(ui, id = "int3-leverage") {
    const {el, card, empty, data} = ui;
    const career = data.career, lv = data.leverage;
    if (!career.landed) return null;
    if (!lv) {
      return card("Is the market paying more?", "Add what you earn and Fistbump compares it with the postings it finds.",
        el("div", {class: "ask-actions"}, el("button", {type: "button", class: "btn", onclick: () => { location.hash = "#/intelligence/career"; }}, "Add your pay")));
    }
    const verdict = lv.fires
      ? `${lv.above} of ${lv.postings} comparable postings with a listed salary pay at least 8% more than you earn. The typical one pays ${Math.round(lv.median_uplift * 100)}% more. Worth knowing before your next review.`
      : lv.postings
        ? `${lv.postings} comparable ${lv.postings === 1 ? "posting lists" : "postings list"} a salary and ${lv.above} pay${lv.above === 1 ? "s" : ""} clearly more. That is not enough to say anything yet.`
        : "No comparable postings with a listed salary have turned up in the last 90 days.";
    return el("section", {class: `paper int3-card int3-leverage${lv.fires ? " fires" : ""}`, id, role: "region", "aria-label": "Market pay"},
      el("header", {class: "int3-card-head"}, el("h2", {text: lv.fires ? "The market is paying more" : "Is the market paying more?"}),
        el("p", {class: "ink-2", text: "Postings from the last 90 days that match what you like and fit your role. Only postings that list a salary count."})),
      el("p", {class: "int3-verdict", text: verdict}),
      lv.top.length && lv.fires ? el("ul", {class: "int3-rows"}, lv.top.map(j => el("li", {class: "int3-row"},
        el("div", {class: "int3-row-main"}, el("b", {translate: "no", text: j.title}), el("span", {class: "ink-2", translate: "no", text: `${j.company} · ${pay(j.pay)}`})),
        el("span", {class: "int3-pol pos", text: `+${Math.round(j.uplift * 100)}%`}),
        el("button", {type: "button", class: "btn", onclick: () => window.JobPage?.open(j.job_id)}, "Open")))) : null,
      !data.career.watch ? el("p", {class: "ink-2"}, "Market watch is off. Turn it on in the Career tab to keep this check running.") : null);
  }

  // ---------- landing ----------
  function careerCard(ui) {
    const {el, card, run, say, data} = ui;
    const c = data.career;
    const field = (label, input) => el("label", {class: "int3-field"}, el("span", {text: label}), input);
    const company = el("input", {type: "text", id: "int3-career-company", maxlength: 120, autocomplete: "off", placeholder: "e.g. Acme Corp", value: c.company || data.landing?.company || ""});
    const title = el("input", {type: "text", id: "int3-career-title", maxlength: 120, autocomplete: "off", placeholder: "e.g. Senior Data Analyst", value: c.title || data.landing?.title || ""});
    const since = el("input", {type: "date", id: "int3-career-since", value: c.since || (c.landed ? "" : today())});
    const amount = el("input", {type: "number", id: "int3-career-pay", min: "0", step: "1000", inputmode: "numeric", placeholder: "e.g. 120000", value: c.pay || data.landing?.pay || ""});
    const review = el("input", {type: "date", id: "int3-career-review", value: c.last_review || ""});
    const watch = el("input", {type: "checkbox", id: "int3-career-watch", checked: c.landed ? c.watch : true});
    const pause = el("input", {type: "checkbox", id: "int3-career-pause", checked: true});
    const body = () => ({landed: true, company: company.value, title: title.value, since: since.value, pay: Number(amount.value) || 0,
      last_review: review.value, watch: watch.checked});

    if (!c.landed) {
      const landing = data.landing;
      return card("Landed a job?", "Fistbump stays useful after the search: it keeps your wins, tracks your skills and tells you when the market pays more than you earn.",
        landing ? el("p", {class: "int3-hint", id: "int3-landing-hint", text: `You have an offer from ${landing.company}. It is filled in below.`}) : null,
        el("div", {class: "int3-fields"}, field("Company", company), field("Your title", title), field("Started", since), field("Yearly pay", amount)),
        el("label", {class: "auto-toggle"}, watch, el("span", {text: "Keep an eye on the market for better pay"})),
        el("label", {class: "auto-toggle"}, pause, el("span", {text: "Pause my scheduled searches"})),
        el("div", {class: "ask-actions"}, el("button", {type: "button", class: "btn btn-mark", id: "int3-landed", onclick: () => {
          if (!company.value.trim() && !title.value.trim()) { say("Say where you landed first."); company.focus(); return; }
          run(() => window.api.intelligence.putCareer({...body(), pause_searches: pause.checked}));
        }}, "I landed this job")));
    }
    return card(`${c.title || "Your role"}${c.company ? ` at ${c.company}` : ""}`, c.since ? `Since ${longDay(c.since)}` : null,
      el("div", {class: "int3-fields"}, field("Company", company), field("Your title", title), field("Started", since), field("Yearly pay", amount), field("Last review or raise", review)),
      el("label", {class: "auto-toggle"}, watch, el("span", {text: "Keep an eye on the market for better pay"})),
      el("div", {class: "ask-actions"},
        el("button", {type: "button", class: "btn btn-mark", id: "int3-career-save", onclick: () => run(() => window.api.intelligence.putCareer(body()))}, "Save"),
        el("button", {type: "button", class: "btn", id: "int3-back-to-search", onclick: () => run(() => window.api.intelligence.putCareer({...body(), landed: false}))}, "Back to job search")),
      el("p", {class: "ink-2"}, "Going back to the job search does not turn your scheduled searches back on. You can do that in Automations."));
  }

  // ---------- wins ----------
  function winsCard(ui) {
    const {el, card, empty, run, say, data} = ui;
    const what = el("input", {type: "text", id: "int3-win-title", maxlength: 200, placeholder: "What you got done", "aria-label": "What you got done", autocomplete: "off"});
    const result = el("input", {type: "text", id: "int3-win-impact", maxlength: 200, placeholder: "The result, with a number if you have one", "aria-label": "The result", autocomplete: "off"});
    const day = el("input", {type: "date", id: "int3-win-day", value: today(), "aria-label": "When"});
    const tags = el("input", {type: "text", id: "int3-win-tags", maxlength: 120, placeholder: "Tags, comma separated", "aria-label": "Tags", autocomplete: "off"});
    const add = async () => {
      if (!what.value.trim()) { say("Say what you got done first."); what.focus(); return; }
      await run(() => window.api.intelligence.putWin({title: what.value, impact: result.value, occurred_on: day.value, tags: tags.value.split(",").map(t => t.trim()).filter(Boolean)}),
        () => { what.value = ""; result.value = ""; tags.value = ""; });
    };
    const form = el("form", {class: "int3-form win", onsubmit: event => { event.preventDefault(); add(); }},
      what, result, day, tags, el("button", {type: "submit", class: "btn btn-mark", id: "int3-win-add"}, "Log it"));

    const row = w => el("li", {class: `int3-win ${w.state}`, "data-win": String(w.id)},
      el("div", {class: "int3-row-main"},
        el("b", {translate: "no", text: w.title}),
        el("span", {class: "ink-2", translate: "no", text: [longDay(w.occurred_on), w.impact].filter(Boolean).join(" · ")}),
        w.tags.length ? el("span", {class: "int3-chips"}, w.tags.map(t => el("span", {class: "chip", translate: "no", text: t}))) : null,
        w.state === "new" ? el("code", {class: "int3-bullet", translate: "no", text: w.bullet}) : null,
        w.state === "used" ? el("span", {class: "int3-pol pos int3-used", text: "On your resume"}) : null),
      el("div", {class: "int3-win-actions"},
        w.state === "new" ? el("button", {type: "button", class: "btn", "data-act": "use", title: "Adds the line above to your current role on the master resume",
          onclick: () => run(() => window.api.intelligence.useWin(w.id))}, "Add to resume") : null,
        w.state === "new" ? el("button", {type: "button", class: "btn btn-text", "data-act": "skip", onclick: () => run(() => window.api.intelligence.dismissWin(w.id))}, "Skip") : null,
        el("button", {type: "button", class: "btn btn-text", "aria-label": `Delete ${w.title}`, onclick: () => run(() => window.api.intelligence.deleteWin(w.id))}, "Delete")));

    const recent = data.wins.some(w => w.occurred_on >= new Date(Date.now() - 7 * 864e5).toISOString().slice(0, 10));
    return card("What you got done", "A quick line whenever something goes well. Each one becomes a resume bullet you can add with one click, and material for your next review.",
      data.career.landed && !recent ? el("p", {class: "int3-hint", id: "int3-win-nudge", text: "Nothing logged this week. Anything worth writing down?"}) : null,
      form,
      data.wins.length ? el("ul", {class: "int3-rows int3-wins"}, data.wins.map(row)) : empty("Nothing logged yet. The small wins count too."));
  }

  // ---------- review packet ----------
  function packetCard(ui) {
    const {el, card, run, say, data} = ui;
    const since = el("input", {type: "date", id: "int3-packet-since", value: data.career.last_review || "", "aria-label": "Start of the period"});
    const out = el("pre", {class: "int3-brief", id: "int3-packet", hidden: true});
    const actions = el("div", {class: "ask-actions", hidden: true});
    const write = async () => {
      try {
        const result = await ui.api().request(() => window.api.intelligence.packet(since.value || undefined));
        out.textContent = result.markdown;
        out.hidden = false;
        actions.hidden = false;
        say("");
      } catch (error) {
        say(error.message);
      }
    };
    actions.append(
      el("button", {type: "button", class: "btn", id: "int3-packet-copy", onclick: async event => {
        const button = event.currentTarget;
        try {
          await navigator.clipboard.writeText(out.textContent);
          say("");
          button.textContent = "Copied";
          setTimeout(() => { button.textContent = "Copy"; }, 1500);
        } catch {
          say("Copy is not available here. Select the text and copy it.");
        }
      }}, "Copy"),
      el("button", {type: "button", class: "btn", id: "int3-packet-save", onclick: () => {
        const link = Object.assign(document.createElement("a"), {href: URL.createObjectURL(new Blob([out.textContent], {type: "text/markdown"})), download: "review-packet.md"});
        link.click();
        setTimeout(() => URL.revokeObjectURL(link.href), 1000);
      }}, "Save as file"));
    return card("Review packet", "One page for a review or a promotion case: what you did, what you learned and what the market pays, since the date you choose. Blank means since your last review, or the past year.",
      el("div", {class: "int3-form"}, el("label", {class: "int3-field inline"}, el("span", {text: "Since"}), since),
        el("button", {type: "button", class: "btn btn-mark", id: "int3-packet-make", onclick: write}, "Write my packet")),
      out, actions);
  }

  // ---------- skills over time ----------
  function timelineCard(ui) {
    const {el, card, empty, data} = ui;
    return card("Skills over time", "When you started on each skill. A tick means you use it at work.",
      data.timeline.length ? el("ul", {class: "int3-timeline"}, data.timeline.map(q => el("li", {},
        el("b", {text: q.quarter}), el("span", {class: "int3-chips"}, q.skills.map(s => el("span", {class: "chip", translate: "no", text: s})))))) : empty("Add a skill on the Taste & skills tab and it shows here."));
  }

  function draw(ui) {
    return [ui.data.leverage || ui.data.career.landed ? leverageCard(ui) : null, careerCard(ui), winsCard(ui), packetCard(ui), timelineCard(ui)].filter(Boolean);
  }

  return {draw, leverageCard};
})();

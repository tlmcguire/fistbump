// One reading experience for every listing, whether it came from search, a pasted link, or the saved jobs:
// a glance at the top (where, how it works, what it pays, how fresh, what it asks for), then the full posting and
// the pay and cost-of-living sources opening in place. Find jobs' detail pane and the Job page both build from this.
window.Listing = (() => {
  const make = (tag, attrs, ...kids) => window.UI.make(tag, attrs, ...kids);

  const k = n => `$${Math.round(n / 1000)}k`;
  //a yearly range such as "$120k–$150k", or "" when the posting lists none
  const payLine = job => {
    const lo = Number(job?.pay_min) || 0, hi = Number(job?.pay_max) || 0;
    if (!lo && !hi) return "";
    return lo && hi && lo !== hi ? `${k(lo)}–${k(hi)}` : k(hi || lo);
  };

  const ago = (iso, now = Date.now()) => {
    const then = new Date(iso);
    if (!iso || Number.isNaN(then.getTime())) return "";
    const days = Math.max(0, Math.floor((now - then.getTime()) / 86400000));
    if (days === 0) return "Updated today";
    if (days === 1) return "Updated yesterday";
    if (days < 14) return `Updated ${days} days ago`;
    if (days < 60) return `Updated ${Math.floor(days / 7)} weeks ago`;
    return `Updated ${Math.floor(days / 30)} months ago`;
  };

  //The facts a reader weighs first, in the order they weigh them. The work mode is left out when the place already says it.
  const facts = job => {
    const place = window.Places?.summary?.(job?.location).short || job?.location || "";
    const mode = job?.work_mode || "";
    const modeShown = mode && !String(place).toLowerCase().includes(mode.toLowerCase());
    return [
      {kind: "place", text: place || "Location not listed"},
      modeShown ? {kind: "mode", text: mode} : null,
      payLine(job) ? {kind: "pay", text: payLine(job)} : null,
      job?.updated_at ? {kind: "fresh", text: ago(job.updated_at)} : null,
    ].filter(f => f && f.text);
  };

  //The glance block: the facts now, the requirements when the comparison comes back.
  const glance = job => {
    const node = make("div", {class: "glance"},
      make("ul", {class: "glance-facts", "aria-label": "At a glance"},
        facts(job).map(f => make("li", {class: `glance-fact glance-${f.kind}`, text: f.text}))),
      make("div", {class: "glance-reqs", hidden: true, "aria-label": "What the posting asks for"}),
      flagNote(job?.red_flags));
    return node;
  };

  const MARK = {have: "✓", likely: "~", gap: "×"};
  const NOTE = {have: "On your resume", likely: "Probably covered by a related skill", gap: "Not on your resume"};

  //The top requirements as chips, the gaps first because they are what changes a decision. host is .glance-reqs.
  const fillRequirements = (host, adj, {max = 6, onMore} = {}) => {
    if (!host) return;
    if (!adj || !adj.total) { host.hidden = true; host.replaceChildren(); return; }
    const chips = [
      ...adj.required.missing.map(skill => ({skill, state: "gap"})),
      ...adj.required.likely.map(l => ({skill: l.skill, state: "likely"})),
      ...adj.required.have.map(m => ({skill: m.skill, state: "have"})),
    ];
    const shown = chips.slice(0, max);
    const head = make("p", {class: "glance-reqs-head"},
      make("span", {class: "glance-reqs-label", text: "Asks for"}),
      ` ${adj.required.have.length} of ${adj.total} required skills on your resume`);
    const list = make("ul", {class: "chips glance-chips"}, shown.map(c => make("li",
      {class: `chip skill skill-${c.state}`, title: NOTE[c.state]},
      make("span", {class: "skill-mark", "aria-hidden": "true", text: MARK[c.state]}), window.Fit?.display(c.skill) ?? c.skill)));
    if (chips.length > shown.length) {
      list.append(make("li", {class: "glance-more"}, make("button", {type: "button", class: "quiet", onclick: () => onMore?.(),
        text: `+${chips.length - shown.length} more`})));
    }
    host.replaceChildren(head, list);
    host.hidden = false;
  };

  //The posting text, opening in place. A posting with a shorter summary shows that first; otherwise a long one is cut
  //short by the page and opened with the same button. host is the .posting-copy element; its button follows it.
  const posting = (host, {preview = "", full = ""} = {}) => {
    const complete = (full || preview || "").trim();
    const short = (preview || "").trim();
    host.nextElementSibling?.classList.contains("posting-toggle") && host.nextElementSibling.remove();
    if (!complete) {
      host.textContent = "No description was given.";
      host.classList.remove("clamped");
      return;
    }
    const swaps = short && short !== complete;
    const long = complete.length > 900 || complete.split("\n").length > 14;
    if (!swaps && !long) {
      window.PostingText.render(host, complete, "h4");
      host.classList.remove("clamped");
      return;
    }
    let open = false;
    const draw = () => {
      window.PostingText.render(host, open || !swaps ? complete : short, "h4");
      host.classList.toggle("clamped", !open && !swaps);
      toggle.setAttribute("aria-expanded", String(open));
      toggle.textContent = open ? "Show less" : "Read the full posting";
      if (open) window.UI.play(host, "settle-in", 200);
    };
    const toggle = make("button", {type: "button", class: "quiet posting-toggle", "aria-expanded": "false",
      onclick: () => { open = !open; draw(); if (!open) host.scrollIntoView?.({block: "nearest"}); }});
    if (host.id) toggle.setAttribute("aria-controls", host.id);
    host.after(toggle);
    draw();
  };

  //Where the pay and cost-of-living figures come from, opening in place under them
  const sources = (c, safeURL = url => url) => {
    if (!Array.isArray(c?.sources) || !c.sources.length) return null;
    const freshness = [c.data_updated_at ? `Updated ${c.data_updated_at}` : "",
      c.refresh_days ? `Refreshes automatically every ${c.refresh_days} days` : "",
      c.next_update_at ? `next check ${c.next_update_at}` : ""].filter(Boolean).join(" · ");
    const items = c.sources.map(src => {
      const href = safeURL(src.url);
      const link = href ? make("a", {href, target: "_blank", rel: "noopener noreferrer", text: src.name}) : make("strong", {text: src.name});
      return make("li", {}, link, src.description ? `: ${src.description}` : "");
    });
    return make("details", {class: "cost-sources"},
      make("summary", {text: freshness ? `Data sources (${freshness})` : "Data sources"}),
      make("ul", {class: "cost-source-list"}, items));
  };

  //Item 89: the pay-range law behind a posting's place, as a chip, a gentle note when the posting lists no pay,
  //and the law's details opening in place. Static reference data from the cost analysis (c.pay_transparency);
  //information, not legal advice. Null when no law applies or the place is not known.
  const payTransparency = (c, safeURL = url => url) => {
    const pt = c?.pay_transparency;
    if (!pt || !pt.jurisdiction) return null;
    const href = safeURL(pt.source_url);
    const lines = [
      make("li", {text: `Law: ${pt.citation}`}),
      make("li", {text: pt.effective ? `Effective ${pt.effective}` : "Effective date: check the official source"}),
      make("li", {text: pt.employees_min ? `Covers employers with ${pt.employees_min} or more employees` : "Employer size: check the official source"}),
      make("li", {text: pt.disclosure === "range_benefits" ? "The posting must include a pay range and a general description of benefits" : "The posting must include a pay range"}),
      make("li", {text: pt.remote === "covered" ? "Remote roles: covered when the job is tied to this place" : "Remote roles: check the official source"}),
    ];
    if (pt.also?.length) lines.push(make("li", {text: `Also applies here: ${pt.also.join(", ")}`}));
    const chip = pt.basis === "home" ? `${pt.jurisdiction} may require pay ranges in postings for remote roles`
      : `${pt.jurisdiction} requires pay ranges in postings`;
    return make("div", {class: "pay-law"},
      make("p", {class: "pay-law-chip"}, make("span", {class: "tag", text: chip})),
      pt.pay_listed ? null : make("p", {class: "ink-2 pay-law-note", text: "This posting lists no pay, though the law may require it. You can ask the employer."}),
      make("details", {class: "pay-law-details"},
        make("summary", {text: "About this law"}),
        make("ul", {class: "pay-law-list"}, lines),
        make("p", {class: "pay-law-src"}, "Official source: ",
          href ? make("a", {href, target: "_blank", rel: "noopener noreferrer", text: pt.source_name}) : make("strong", {text: pt.source_name})),
        make("p", {class: "ink-2 pay-law-src", text: `Reference data as of ${pt.as_of}. Information, not legal advice. Check the official source before relying on it.`})));
  };

  //The pay-vs-market chip: "12% below market" with an estimate mark, from cost.analyze's pay.market_compare.
  //Returns null (nothing is drawn, nothing is guessed) when the posting lists no pay, the role or place cannot be
  //placed, or the pay is not in US dollars. The text is built from fixed phrases so every language can translate it.
  const marketChip = c => {
    const m = c?.pay?.market_compare;
    if (!m || !m.direction || !Number.isFinite(m.percent)) return null;
    const pct = Math.abs(m.percent);
    const label = m.direction === "above" ? `${pct}% above market` : m.direction === "below" ? `${pct}% below market` : "At market";
    const tone = m.direction === "above" ? "good" : m.direction === "below" ? "bad" : "warn";
    const money = n => `$${Math.round(Number(n) || 0).toLocaleString("en-US")}`;
    const tip = `Estimate, not a quote. Posted midpoint ${money(m.mid)} against a market midpoint of ${money(m.market_mid)} for ${m.role || "this role"} in ${m.area}. Source: ${m.source || "bundled pay data"}, data from ${m.updated_at}.`;
    return make("span", {class: `market-chip market-chip-${tone}`, title: tip, "data-direction": m.direction, "data-percent": String(m.percent)},
      make("span", {class: "market-chip-label", text: label}),
      make("span", {class: "market-chip-est", text: "estimate"}));
  };

  //Item 66: scam and "AI training" gig signs the core found in a posting. Each names its reason and quotes the
  //words that raised it; nothing is hidden. A chip for a result row, a note for the job page.
  const scam = flags => (flags || []).some(f => f.kind === "scam");
  const gig = flags => (flags || []).some(f => f.kind === "gig");
  const flagChip = flags => {
    if (!flags?.length) return null;
    const label = scam(flags) ? "Check before applying" : gig(flags) ? "AI training gig" : "Wording to ask about";
    return make("small", {class: `result-state result-flag ${scam(flags) ? "flag-scam" : "flag-gig"}`, text: label,
      title: flags.map(f => f.quote ? `${f.label}: “${f.quote}”` : f.label).join("\n")});
  };
  const flagNote = flags => {
    if (!flags?.length) return null;
    const isScam = scam(flags);
    return make("aside", {class: `job-flags ${isScam ? "flag-scam" : "flag-gig"}`, role: "note", "aria-label": "Red flags in this posting"},
      make("strong", {text: isScam ? "Check before you apply" : gig(flags) ? "About this kind of gig" : "Wording to ask about"}),
      make("ul", {}, flags.map(f => make("li", {}, make("span", {text: f.label}),
        f.quote ? make("q", {translate: "no", text: f.quote}) : null))),
      make("p", {class: "ink-2", text: isScam
        ? "A real employer does not charge you to work or ask for bank or ID details before an offer. Look the company up on its own website before you reply."
        : gig(flags) ? "Many AI training gigs are genuine, but pay, hours and content vary. Check who runs it and what you would be rating before you sign up."
        : "These phrases are common. Ask in an interview about hours, workload and who does what."}));
  };

  return {payLine, ago, facts, glance, fillRequirements, posting, sources, flagChip, flagNote, marketChip, payTransparency};
})();

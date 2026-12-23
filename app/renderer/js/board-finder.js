// Item 88: "Find careers board". Given a company name or a careers page address, the backend works out which
// applicant tracking system the company runs (POST /v1/connectors/discover) and shows what it found with the
// evidence. Nothing is added until the person presses "Add this board", which puts it on the same watchlist
// (connectors.custom_boards) the Settings field edits, so searches use it from then on.
window.BoardFinder = (() => {
  const LABELS = {greenhouse: "Greenhouse", lever: "Lever", ashby: "Ashby", workable: "Workable",
    smartrecruiters: "SmartRecruiters", recruitee: "Recruitee", personio: "Personio", bamboohr: "BambooHR", icims: "iCIMS"};
  const CONFIDENCE = {high: "Strong match", medium: "Likely match", low: "Possible match: check it"};

  // Adds one "ats:token" entry to the watchlist setting. Returns false when it was already there.
  const addToWatchlist = async entry => {
    const api = window.api;
    const vals = await api.settings.get();
    const current = Array.isArray(vals?.["connectors.custom_boards"]) ? vals["connectors.custom_boards"] : [];
    const known = current.map(x => String(x).toLowerCase());
    if (known.includes(entry.toLowerCase()) || (entry.startsWith("greenhouse:") && known.includes(entry.slice(11).toLowerCase()))) return false;
    const res = await api.settings.put({"connectors.custom_boards": [...current, entry]});
    if (res?.error) throw new Error(res.error.message);
    if (/^(greenhouse|lever|ashby):/.test(entry)) window.Community?.share([entry]);
    window.dispatchEvent(new CustomEvent("fistbump:watchlist"));
    return true;
  };

  // Treats text that looks like an address as a careers page and anything else as a company name.
  const looksLikeAddress = text => /^https?:\/\//i.test(text) || /^[^\s/]+\.[a-z]{2,}(\/\S*)?$/i.test(text);

  const open = ({company = "", url = "", onAdded} = {}) => {
    const {el, fill} = window.DomHelpers;
    const dialog = el("dialog", {class: "ask board-finder", "aria-label": "Find careers board"});
    dialog.addEventListener("close", () => dialog.remove(), {once: true});
    const close = () => dialog.close();

    const nameInput = el("input", {type: "text", id: "bf-company", autocomplete: "off", value: company, placeholder: "e.g. Acme Corp"});
    const urlInput = el("input", {type: "text", id: "bf-url", autocomplete: "off", value: url, placeholder: "https://acme.com/careers (optional)"});
    const status = el("p", {class: "ink-2 board-finder-status", role: "status"});
    const results = el("div", {class: "board-finder-results"});
    const findButton = el("button", {type: "submit", class: "primary"}, "Find board");

    const showMatch = (match, ambiguous) => {
      const label = LABELS[match.ats] || match.ats;
      const addButton = el("button", {type: "button", class: ambiguous ? "" : "primary"}, "Add this board");
      addButton.addEventListener("click", async () => {
        addButton.disabled = true;
        try {
          const added = await addToWatchlist(`${match.ats}:${match.token}`);
          fill(card, el("p", {role: "status", class: "board-finder-done"},
            added ? `Added ${label} board ${match.token} to your watchlist.` : `${label} board ${match.token} is already on your watchlist.`));
          if (onAdded) onAdded(match, added);
        } catch (error) {
          addButton.disabled = false;
          status.textContent = error.message || "Could not add the board.";
        }
      });
      const card = el("div", {class: "board-finder-match", "data-ats": match.ats, "data-confidence": match.confidence},
        el("div", {class: "board-finder-head"},
          el("b", {translate: "no", text: `${label} · ${match.token}`}),
          el("span", {class: `board-finder-badge conf-${match.confidence}`, text: CONFIDENCE[match.confidence] || match.confidence})),
        el("p", {class: "ink-2"}, el("span", {translate: "no", text: match.company}), " · ",
          el("span", {text: match.jobs_found === 1 ? "1 open posting" : `${match.jobs_found} open postings`})),
        match.sample_titles?.length ? el("p", {class: "ink-2 board-finder-sample", translate: "no", text: match.sample_titles.join(" · ")}) : null,
        el("ul", {class: "board-finder-evidence"}, (match.evidence || []).map(line => el("li", {text: line}))),
        el("div", {class: "ask-actions"}, addButton));
      return card;
    };

    const run = async () => {
      let name = nameInput.value.trim();
      let address = urlInput.value.trim();
      if (!address && looksLikeAddress(name)) { address = name; name = ""; } //an address pasted into the name box
      if (!name && !address) {
        status.textContent = "Enter a company name or a careers page address.";
        return;
      }
      findButton.disabled = true;
      status.textContent = "Looking for the board…";
      fill(results);
      try {
        const body = {};
        if (name) body.company = name;
        if (address) body.url = address;
        const found = await window.FistBumpAPI.discoverBoard(body);
        const matches = found.matches || [];
        status.textContent = matches.length ? (found.ambiguous ? "More than one board looks like a match. Pick the right one." : "Found a board. Check it, then add it.") : (found.message || "No public board was found.");
        fill(results, matches.map(match => showMatch(match, found.ambiguous)));
        if (found.truncated && matches.length) results.append(el("p", {class: "ink-2", text: "Only some name variations were tried, to keep requests few."}));
      } catch (error) {
        status.textContent = error.message || "The search could not finish.";
      } finally {
        findButton.disabled = false;
      }
    };

    const form = el("form", {class: "board-finder-form", novalidate: ""},
      el("h2", {}, "Find careers board"),
      el("p", {class: "ink-2"}, "Fistbump checks which job-board system the company uses. It reads only the careers page address you give, or the public board of a company name, and adds nothing until you confirm."),
      el("label", {for: "bf-company"}, "Company name"), nameInput,
      el("label", {for: "bf-url"}, "Careers page address"), urlInput,
      el("div", {class: "ask-actions"}, el("button", {type: "button", onclick: close}, "Close"), findButton),
      status, results);
    form.addEventListener("submit", event => { event.preventDefault(); run(); });
    dialog.append(form);
    document.body.append(dialog);
    dialog.showModal();
    (company || url ? findButton : nameInput).focus();
    if (company || url) run();
    return dialog;
  };

  return {open, addToWatchlist, looksLikeAddress};
})();

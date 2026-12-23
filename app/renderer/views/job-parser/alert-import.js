// Preview explicit local files before asking which links to add to the private catalog.
window.AlertImport = (() => {
  function open(initialFile) {
    if (document.querySelector("dialog.alert-import[open]")) return;
    const {el} = window.DomHelpers;
    const request = window.FistBumpAPI.request;
    const api = window.api.catalog;
    const status = el("p", {role: "status"});
    const file = el("input", {type: "file", accept: ".eml,message/rfc822", "aria-label": "Job alert email"});
    const items = el("div", {class: "alert-import-items"});
    const destination = el("select", {"aria-label": "Destination collection"}, el("option", {value: 0, text: "Private catalog"}));
    const importButton = el("button", {type: "submit", class: "primary", disabled: true}, "Add selected jobs");
    const close = el("button", {type: "button", onclick: () => dialog.close()}, "Close");
    const stageHost = el("div", {class: "alert-import-stage"});
    const form = el("form", {}, file, status, stageHost, items, destination, el("div", {class: "ask-actions"}, close, importButton));
    const dialog = el("dialog", {class: "ask alert-import", "aria-labelledby": "alert-import-title"},
      el("h2", {id: "alert-import-title", text: "Import a job alert"}),
      el("p", {text: "Choose a LinkedIn, Indeed, or Handshake .eml file and select the jobs you want to keep. A reply from a recruiter works too: Fistbump suggests a stage move, and nothing changes until you accept it."}), form);
    let previewId = 0;
    let rows = [];
    let saving = false;
    dialog.addEventListener("cancel", event => { if (saving) event.preventDefault(); });
    dialog.addEventListener("close", () => dialog.remove(), {once: true});
    document.body.append(dialog);
    dialog.showModal();

    function refreshSelection() {
      const selected = rows.filter(row => row.selected.checked).length;
      importButton.disabled = saving || !selected || selected > 20;
      importButton.textContent = selected ? `Add ${selected} ${selected === 1 ? "job" : "jobs"}` : "Add selected jobs";
      if (selected > 20) status.textContent = "Choose up to 20 jobs at a time.";
      else if (rows.length) status.textContent = `${rows.length} recognized ${rows.length === 1 ? "link" : "links"}.`;
    }

    //Item 48: a recruiter reply proposes a stage move. Reading is local and changes nothing; the move
    //happens only on the button, and the matched phrases are shown first.
    const SIGNAL_TEXT = {interview: "an interview invitation", offer: "an offer", rejection: "a rejection", update: "a status update",
      mixed: "mixed signals", unclear: "nothing it could classify"};
    async function stageSuggestion(emailText, current) {
      stageHost.replaceChildren();
      let sug;
      try { sug = await request(() => window.api.applications.emailSuggestion({email: emailText})); } catch { return; }
      if (!dialog.open || current !== previewId) return;
      const hasListings = rows.length > 0;
      if (hasListings && (sug.signal === "unclear" || !sug.candidates.length)) return; //a job alert, not a reply
      const stages = ["Saved", "Applied", "Interviewing", "Offered", "Rejected"];
      let apps = sug.candidates.map(c => ({id: c.application_id, label: `${c.position_title} at ${c.company_name} (${c.status})`}));
      if (!apps.length) {
        try { apps = (await request(() => window.api.applications.list({}))).map(a => ({id: a.id, label: `${a.position_title} at ${a.company_name} (${a.status})`})); } catch {}
      }
      if (!dialog.open || current !== previewId) return;
      const pick = el("select", {"aria-label": "Application"}, apps.length > 1 || !sug.candidates.length ? el("option", {value: "", text: "Choose an application…"}) : null,
        apps.map(a => el("option", {value: String(a.id), text: a.label})));
      if (sug.candidates.length === 1) pick.value = String(apps[0].id);
      const stage = el("select", {"aria-label": "Move to stage"}, sug.status ? null : el("option", {value: "", text: "Choose a stage…"}),
        stages.map(name => el("option", {value: name, text: name})));
      stage.value = sug.status || "";
      const move = el("button", {type: "button", class: "primary"}, "Move stage");
      const note = el("p", {role: "status", class: "ink-2"});
      const refresh = () => { move.disabled = !pick.value || !stage.value; };
      pick.addEventListener("change", refresh); stage.addEventListener("change", refresh); refresh();
      move.addEventListener("click", async () => {
        move.disabled = true;
        try {
          const app = await request(() => window.api.applications.emailStage(Number(pick.value), {status: stage.value, evidence: sug.evidence, subject: sug.subject}));
          note.textContent = `Moved to ${app.status}. It is in the application's activity log.`;
          window.dispatchEvent(new CustomEvent("fistbump:applications"));
        } catch (error) { note.textContent = error.message; move.disabled = false; }
      });
      const evidence = sug.evidence.length ? el("p", {class: "ink-2"}, "Matched: ", sug.evidence.map(p => el("q", {text: p})).flatMap((n, i) => i ? [", ", n] : [n])) : null;
      const headline = sug.status && !sug.needs_review
        ? `This looks like ${SIGNAL_TEXT[sug.signal]}. Move the application to ${sug.status}?`
        : sug.signal === "update" ? "This looks like a status update. It does not say the stage changed."
        : `Needs review: this email shows ${SIGNAL_TEXT[sug.signal] || "nothing clear"}. Choose a stage yourself, or leave it.`;
      if (!hasListings && sug.signal !== "unclear") status.textContent = ""; //a recognised reply, so the missing job links need no note
      stageHost.append(el("fieldset", {class: "alert-import-row"},
        el("legend", {text: "Recruiter reply"}), el("p", {}, el("b", {text: headline})),
        sug.subject ? el("p", {class: "ink-2", translate: "no", text: `Subject: ${sug.subject}`}) : null, evidence,
        apps.length ? el("div", {}, pick, stage, move) : el("p", {class: "ink-2", text: "There are no applications to move yet."}), note));
    }

    async function preview(source) {
      if (!source || saving) return;
      const current = ++previewId;
      rows = [];
      stageHost.replaceChildren();
      items.replaceChildren();
      refreshSelection();
      status.textContent = "Reading alert…";
      try {
        if (!/\.eml$/i.test(source.name) || source.size > 1024 * 1024) throw new Error("Choose an .eml file under 1 MB.");
        const body = {email: await source.text()};
        if (new TextEncoder().encode(JSON.stringify(body)).byteLength > 1024 * 1024) throw new Error("This email is too large to preview.");
        const {listings} = await request(() => api.previewAlert(body));
        if (!dialog.open || current !== previewId) return;
        if (!listings.length) {
          status.textContent = "No direct job links found. Open a listing in the alert to get its direct link.";
          await stageSuggestion(body.email, current);
          return;
        }
        rows = listings.map((listing, i) => {
          const existing = Boolean(listing.existing_title);
          const selected = el("input", {type: "checkbox", "aria-label": `Select job ${i + 1}`});
          const title = el("input", {type: "text", placeholder: "Job title", "aria-label": `Job ${i + 1} title`,
            value: listing.existing_title, readOnly: existing, disabled: true});
          const company = el("input", {type: "text", placeholder: "Company", "aria-label": `Job ${i + 1} company`,
            value: listing.existing_company, readOnly: existing, disabled: true});
          selected.addEventListener("change", () => {
            title.disabled = company.disabled = !selected.checked;
            refreshSelection();
          });
          const url = new URL(listing.listing_url);
          const link = url.protocol === "https:" ? el("a", {href: url.href, target: "_blank", rel: "noopener noreferrer",
            text: `${listing.source} · ${url.pathname}${url.search}`}) : null;
          const item = el("fieldset", {class: "alert-import-row"}, selected, link,
            existing ? el("small", {text: "Already in catalog"}) : null, el("div", {}, title, company));
          title.required = company.required = true;
          return {selected, title, company, listing, item};
        });
        items.replaceChildren(...rows.map(row => row.item));
        refreshSelection();
        stageSuggestion(body.email, current);
      } catch (error) {
        if (dialog.open && current === previewId) status.textContent = error.message;
      }
    }

    form.addEventListener("submit", async event => {
      event.preventDefault();
      if (importButton.disabled) return;
      const selected = rows.filter(row => row.selected.checked);
      const listings = selected.map(({title, company, listing}) => ({
        position_title: title.value, company_name: company.value, listing_url: listing.listing_url,
      }));
      saving = file.disabled = close.disabled = destination.disabled = true;
      refreshSelection();
      for (const row of rows) row.selected.disabled = row.title.disabled = row.company.disabled = true;
      try {
        const {added} = await request(() => api.importAlert({collection_id: Number(destination.value), listings}));
        dialog.close();
        const collection = Number(destination.value);
        window.App.openTab("tab-find");
        window.JobParser.runSearch({"search-source": collection ? `catalog:${collection}` : "catalog"});
        document.getElementById("save-search-status").textContent = `${added} added to the private catalog. ${selected.length - added} already in the catalog.`;
      } catch (error) {
        saving = file.disabled = close.disabled = destination.disabled = false;
        for (const row of rows) {
          row.selected.disabled = false;
          row.title.disabled = row.company.disabled = !row.selected.checked;
        }
        refreshSelection();
        status.textContent = error.message;
      }
    });

    file.addEventListener("change", () => preview(file.files[0]));
    request(() => api.collections()).then(collections => {
      if (dialog.open) destination.append(...collections.map(collection => el("option", {value: collection.id, text: collection.name})));
    }).catch(() => {});
    if (initialFile) preview(initialFile);
  }

  document.getElementById("open-alert-import").addEventListener("click", () => open());
  return {open};
})();

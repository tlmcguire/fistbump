// Preview explicit local files before asking which links to add to the private catalog.
window.AlertImport = (() => {
  function open(initialFile) {
    if (document.querySelector("dialog.alert-import[open]")) return;
    const {el} = window.ResumeBuilder;
    const request = window.FistBumpAPI.request;
    const api = window.api.catalog;
    const status = el("p", {role: "status"});
    const file = el("input", {type: "file", accept: ".eml,message/rfc822", "aria-label": "Job alert email"});
    const items = el("div", {class: "alert-import-items"});
    const destination = el("select", {"aria-label": "Destination collection"}, el("option", {value: 0, text: "Private catalog"}));
    const importButton = el("button", {type: "submit", class: "primary", disabled: true}, "Add selected jobs");
    const close = el("button", {type: "button", onclick: () => dialog.close()}, "Close");
    const form = el("form", {}, file, status, items, destination, el("div", {class: "ask-actions"}, close, importButton));
    const dialog = el("dialog", {class: "ask alert-import", "aria-labelledby": "alert-import-title"},
      el("h2", {id: "alert-import-title", text: "Import a job alert"}),
      el("p", {text: "Choose a LinkedIn, Indeed, or Handshake .eml file. Select the jobs you want to keep."}), form);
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

    async function preview(source) {
      if (!source || saving) return;
      const current = ++previewId;
      rows = [];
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

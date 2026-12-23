// Item 91: import the person's own LinkedIn data export. One dialog, opened from the Tracker's toolbar
// and the Resume view. The chosen zip (or CSV files) goes to the local backend, which reads it in
// memory and answers with a preview; only the sections the person ticks are written, and only
// after they confirm. Nothing leaves this computer. See docs/plans/91-linkedin-export-import.md.
window.LinkedInImport = (() => {
  const {el} = window.DomHelpers;
  const MAX_BYTES = 25 * 1024 * 1024;
  const SECTIONS = [
    ["applications", "Job applications, added to the tracker as Applied", "Applications"],
    ["positions", "Positions, added to the master resume", "Positions"],
    ["education", "Education, added to the master resume", "Education"],
    ["skills", "Skills, added to the master resume", "Skills"],
  ];
  const KIND_LABELS = {
    applications: "Job applications", positions: "Positions", education: "Education", skills: "Skills",
    profile: "Profile (not read)", ignored: "Not used",
  };
  const STATE_LABELS = {new: "New", duplicate: "Already saved", skipped: "Skipped"};

  const api = () => window.FistBumpAPI.linkedin;

  //opts.onDone(result) runs after an import wrote something, so the opener can reload what it shows.
  const open = (opts = {}) => {
    const dialog = el("dialog", {class: "ask li-dialog", "aria-label": "Import from LinkedIn"});
    const body = el("div", {class: "li-body"});
    let files = [];
    let preview = null;
    const chosen = new Set();

    const close = () => { dialog.close(); dialog.remove(); };
    const render = (...nodes) => body.replaceChildren(...nodes.flat().filter(Boolean));
    const actions = (...buttons) => el("div", {class: "ask-actions"}, ...buttons);
    const cancel = el("button", {type: "button", onclick: close}, "Cancel");

    const fail = message => {
      render(
        el("p", {class: "hint li-error", role: "alert", text: message}),
        actions(el("button", {type: "button", onclick: showPicker}, "Choose another file"), el("button", {type: "button", onclick: close}, "Close")));
    };

    const readFiles = async list => {
      const out = [];
      let total = 0;
      for (const file of list) {
        total += file.size;
        if (total > MAX_BYTES) throw new Error("The export is larger than 25 MB, which is more than this import reads.");
        out.push({name: file.name, bytes: new Uint8Array(await file.arrayBuffer())});
      }
      return out;
    };

    const handleFiles = async list => {
      if (!list.length) return;
      render(el("p", {class: "hint", role: "status", text: "Reading the export…"}));
      try {
        files = await readFiles(list);
        preview = await api().preview(files);
      } catch (err) {
        return fail(err.message || "Could not read that file.");
      }
      chosen.clear();
      for (const [key] of SECTIONS) if (preview[key]?.new > 0) chosen.add(key);
      showPreview();
    };

    function showPicker() {
      const input = el("input", {type: "file", accept: ".zip,.csv,application/zip,text/csv", multiple: true, "aria-label": "Choose a LinkedIn export (.zip or .csv files)"});
      input.addEventListener("change", () => handleFiles([...input.files]));
      render(
        el("p", {class: "hint", text: "In LinkedIn, open Settings & Privacy, then Data privacy, then Get a copy of your data. Choose the full archive and download the .zip when it is ready."}),
        el("p", {class: "hint", text: "Pick that .zip here (or its CSV files). It is read on this computer and nothing is uploaded. You review everything before anything is saved, and contact details are never imported."}),
        input,
        actions(cancel));
    }

    const sectionCard = ([key, label, short]) => {
      const sec = preview[key];
      const found = sec?.found || 0;
      if (!found) return null;
      const box = el("input", {type: "checkbox", id: `li-${key}`, disabled: !sec.new});
      box.checked = chosen.has(key) && sec.new > 0;
      box.addEventListener("change", () => {
        if (box.checked) chosen.add(key); else chosen.delete(key);
        sync();
      });
      const rows = (sec.items || []).map(it => el("tr", {},
        el("td", {text: it.label || "—"}),
        el("td", {text: it.detail || "—"}),
        el("td", {}, el("span", {class: `li-state ${it.state}`, text: STATE_LABELS[it.state] || it.state})),
        el("td", {class: "hint", text: it.reason || ""})));
      return el("fieldset", {class: "li-section"},
        el("legend", {class: "li-legend"},
          el("label", {class: "li-check", for: `li-${key}`}, box, el("strong", {text: label}))),
        el("p", {class: "hint", text: `${sec.new} new, ${sec.duplicate} already saved, ${sec.skipped} skipped`}),
        el("details", {},
          el("summary", {text: short}),
          el("div", {class: "li-scroll"},
            el("table", {class: "li-table"},
              el("thead", {}, el("tr", {}, ["Entry", "Detail", "Result", "Why"].map(h => el("th", {text: h})))),
              el("tbody", {}, rows))),
          sec.truncated ? el("p", {class: "hint", text: `Showing the first ${sec.items.length} rows.`}) : null));
    };

    let importButton = null;
    function sync() {
      if (importButton) importButton.disabled = !chosen.size || preview.needs_profile;
    }

    function showPreview() {
      const cards = SECTIONS.map(sectionCard).filter(Boolean);
      const known = (preview.files || []).map(f => `${f.name}: ${KIND_LABELS[f.kind] || KIND_LABELS.ignored}`);
      importButton = el("button", {type: "button", class: "primary", onclick: apply}, "Import selected");
      render(
        el("p", {class: "hint", text: "Review before importing. Nothing is saved until you confirm."}),
        preview.needs_profile ? el("p", {class: "hint li-error", role: "alert", text: "Add your name on the Resume page first. Imported entries are saved against your master resume."}) : null,
        cards.length ? cards : el("p", {class: "hint", role: "status", text: "Nothing in these files could be imported. Choose the full archive from LinkedIn, or check that it has Positions.csv, Education.csv, Skills.csv or Job Applications.csv."}),
        (preview.warnings || []).length ? el("ul", {class: "hint"}, preview.warnings.map(w => el("li", {text: w}))) : null,
        known.length ? el("details", {}, el("summary", {text: "Files found"}), el("ul", {class: "hint"}, known.map(k => el("li", {text: k})))) : null,
        actions(el("button", {type: "button", onclick: showPicker}, "Choose another file"), cancel, importButton));
      sync();
    }

    async function apply() {
      importButton.disabled = true;
      importButton.textContent = "Importing…";
      let result;
      try {
        result = await api().apply(files, [...chosen]);
      } catch (err) {
        return fail(err.message || "The import failed. Nothing was saved.");
      }
      const lines = SECTIONS.filter(([key]) => result[key]).map(([key, , short]) => {
        const r = result[key];
        return el("li", {text: `${short}: ${r.imported} added, ${r.duplicates_skipped} already saved, ${r.skipped} skipped`});
      });
      const added = SECTIONS.reduce((n, [key]) => n + (result[key]?.imported || 0), 0);
      render(
        el("p", {role: "status", text: added ? "Import finished." : "Nothing was added."}),
        el("ul", {class: "li-result"}, lines),
        actions(el("button", {type: "button", class: "primary", onclick: close}, "Done")));
      files = [];
      preview = null;
      if (added) {
        try { await opts.onDone?.(result); } catch { /* the opener reloads on its own next time */ }
      }
    }

    dialog.append(el("h2", {text: "Import from LinkedIn"}), body);
    window.UI.wireDialogClose(dialog, close);
    dialog.addEventListener("cancel", event => { event.preventDefault(); close(); });
    document.body.append(dialog);
    showPicker();
    dialog.showModal();
    return dialog;
  };

  return {open};
})();

// Item 77: review the interview invites in a .ics file before anything is saved. Each event gets
// a decision (match an application, create a new one, or skip); the server guesses the company
// and role and the best existing application, and the person confirms every row.
window.IcsImport = (() => {
  const MAX_BYTES = 1 << 20;

  function open(initialFile) {
    if (document.querySelector("dialog.ics-import[open]")) return;
    const {el} = window.DomHelpers;
    const api = window.FistBumpAPI;
    const status = el("p", {role: "status", class: "hint"});
    const file = el("input", {type: "file", accept: ".ics,text/calendar", "aria-label": "Calendar invite file"});
    const skipped = el("p", {class: "hint"});
    const items = el("div", {class: "ics-import-items"});
    const importButton = el("button", {type: "button", class: "primary", disabled: true}, "Import");
    const close = el("button", {type: "button", onclick: () => dialog.close()}, "Close");
    const dialog = el("dialog", {class: "ask ics-import", "aria-labelledby": "ics-import-title"},
      el("h2", {id: "ics-import-title", text: "Import a calendar invite"}),
      el("p", {text: "Choose an .ics file from an interview invite. Check each event, then confirm what to do with it."}),
      file, status, skipped, items, el("div", {class: "ask-actions"}, close, importButton));
    let text = "";
    let rows = [];
    let others = [];
    let saving = false;
    dialog.addEventListener("cancel", event => { if (saving) event.preventDefault(); });
    dialog.addEventListener("close", () => dialog.remove(), {once: true});
    document.body.append(dialog);
    dialog.showModal();

    const when = ev => {
      const d = new Date(ev.all_day ? ev.start + "T00:00:00" : ev.start);
      if (Number.isNaN(d.getTime())) return ev.start;
      return ev.all_day ? `${d.toLocaleDateString(undefined, {dateStyle: "medium"})} (all day)` : d.toLocaleString(undefined, {dateStyle: "medium", timeStyle: "short"});
    };

    const decision = row => {
      const mode = row.mode.value;
      if (mode === "skip") return {uid: row.ev.uid, action: "skip"};
      if (mode === "create") return {uid: row.ev.uid, action: "create", company: row.company.value.trim(), title: row.role.value.trim(), kind: row.kind};
      return {uid: row.ev.uid, action: "match", application_id: Number(mode.slice(4)), kind: row.kind};
    };
    const ready = row => {
      const d = decision(row);
      return d.action === "skip" || d.action === "match" || (d.company && d.title);
    };

    const refresh = () => {
      const active = rows.filter(r => r.mode.value !== "skip");
      importButton.disabled = saving || !active.length || !rows.every(ready);
      importButton.textContent = !active.length ? "Nothing to import" : active.length === 1 ? "Import 1 event" : `Import ${active.length} events`;
      for (const r of rows) r.fields.hidden = r.mode.value !== "create";
    };

    const option = (a, label) => el("option", {value: "app:" + a.application_id, text: label});

    const render = preview => {
      rows = preview.events.map(p => {
        const ev = p.event;
        const mode = el("select", {"aria-label": `What to do with ${ev.summary}`});
        const seen = new Set();
        for (const c of p.candidates) {
          seen.add(c.application_id);
          mode.append(option(c, `Add to ${c.company_name}: ${c.position_title} (${c.status})`));
        }
        if (p.match && !seen.has(p.match.application_id)) {
          seen.add(p.match.application_id);
          mode.append(option(p.match, `Add to ${p.match.company_name}: ${p.match.position_title} (${p.match.status})`));
        }
        mode.append(el("option", {value: "create", text: "Create a new application"}));
        const group = el("optgroup", {label: "Another application"});
        for (const a of others) if (!seen.has(a.id)) group.append(el("option", {value: "app:" + a.id, text: `${a.company_name}: ${a.position_title}`}));
        if (group.children.length) mode.append(group);
        mode.append(el("option", {value: "skip", text: "Skip this event"}));
        const company = el("input", {type: "text", value: p.guess_company, placeholder: "Company", "aria-label": "Company"});
        const role = el("input", {type: "text", value: p.guess_role || (p.guess_company ? "" : ev.summary), placeholder: "Role", "aria-label": "Role"});
        const fields = el("div", {class: "ics-import-fields"}, company, role);
        const row = {ev, mode, company, role, fields, kind: p.kind};
        mode.value = p.match ? "app:" + p.match.application_id : "create";
        if (ev.cancelled && !p.already_imported) mode.value = "skip";
        for (const n of [mode, company, role]) n.addEventListener("input", refresh);
        row.node = el("div", {class: "ics-import-row"},
          el("strong", {text: ev.summary}),
          el("div", {class: "hint", text: [when(ev), ev.location].filter(Boolean).join(" · ")}),
          el("div", {class: "ics-import-tags"},
            p.already_imported ? el("span", {class: "ics-import-tag", text: ev.cancelled ? "Cancelled: will be removed" : "Already imported: will update"}) : null,
            ev.cancelled && !p.already_imported ? el("span", {class: "ics-import-tag", text: "Cancelled"}) : null,
            ev.floating ? el("span", {class: "ics-import-tag", text: "No time zone in the file: read as local time"}) : null),
          mode, fields);
        return row;
      });
      items.replaceChildren(...rows.map(r => r.node));
      status.textContent = rows.length ? `Events found: ${rows.length}` : "No events found.";
      skipped.textContent = preview.warnings?.length ? `Skipped: ${preview.warnings.length}` : "";
      skipped.title = (preview.warnings || []).join("\n");
      refresh();
    };

    const read = async source => {
      if (!source) return;
      items.replaceChildren();
      rows = [];
      refresh();
      if (source.size > MAX_BYTES) { status.textContent = "That file is too large for a calendar invite."; return; }
      status.textContent = "Reading invite…";
      try {
        text = await source.text();
        const [preview, list] = await Promise.all([
          api.events.previewIcs({ics: text}),
          api.applications.list({archived: "include"}).catch(() => []),
        ]);
        others = list || [];
        render(preview);
      } catch (err) {
        status.textContent = err.message || "Could not read that file.";
      }
    };
    file.addEventListener("change", () => read(file.files && file.files[0]));

    importButton.addEventListener("click", async () => {
      saving = true;
      refresh();
      status.textContent = "Importing…";
      try {
        const res = await api.events.applyIcs({ics: text, decisions: rows.map(decision)});
        window.dispatchEvent(new CustomEvent("fistbump:events"));
        window.dispatchEvent(new CustomEvent("fistbump:applications"));
        saving = false;
        const bits = [];
        if (res.created_events) bits.push(`Calendar events added: ${res.created_events}`);
        if (res.updated_events) bits.push(`Calendar events updated: ${res.updated_events}`);
        if (res.removed_events) bits.push(`Calendar events removed: ${res.removed_events}`);
        if (res.created_applications) bits.push(`New applications: ${res.created_applications}`);
        rows = [];
        items.replaceChildren();
        file.hidden = true;
        status.textContent = bits.length ? "Done." : "Nothing imported.";
        skipped.textContent = "";
        items.replaceChildren(...bits.map(b => el("p", {text: b})));
        importButton.hidden = true;
        close.textContent = "Close";
      } catch (err) {
        saving = false;
        status.textContent = err.message || "Could not import.";
        refresh();
      }
    });

    if (initialFile) read(initialFile);
  }

  return {open};
})();

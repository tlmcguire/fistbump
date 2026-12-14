// Compare two saved resume versions: what changed from one to the other, section by section and word by word.
// Read-only on purpose: it is a way to look, never a way to edit. Saved versions only; text still in the editor is not compared.
window.VersionDiff = (() => {
  const {el} = window.DomHelpers;
  const STATUS = {changed: "Changed", added: "Added", removed: "Removed"};
  const SECTION = {header: "Header", summary: "Summary", experience: "Experience", education: "Education", skills: "Skills"};

  const words = list => list.map(w => w.op === "eq" ? w.text : el(w.op === "add" ? "ins" : "del", {text: w.text}));

  function render(result) {
    const changed = result.hunks.filter(h => h.status !== "unchanged");
    if (result.identical || !changed.length) {
      return el("div", {class: "vdiff-empty"},
        el("img", {src: "views/graphics/mascots/34-no-changes.png", alt: "", class: "vdiff-pico"}),
        el("p", {}, "No changes between these versions."),
        el("p", {class: "ink-2"}, "A version is a snapshot of your master resume when you saved it. Edit the master resume, then save another version to see what changed."));
    }
    return el("div", {class: "vdiff-list"}, changed.map(h => el("section", {class: "vdiff-hunk", "data-status": h.status},
      el("h3", {}, SECTION[h.section] || h.section, " ", el("span", {class: "vdiff-tag"}, STATUS[h.status] || h.status)),
      h.heading ? el("p", {class: "vdiff-heading", translate: "no"}, h.heading.replace(/^#+\s*/, "")) : null,
      el("div", {class: "vdiff-text", translate: "no"}, words(h.words || [])))));
  }

  // versions: the saved versions (id, version_label, created_at); current: the one the person clicked Compare on.
  function open(versions, current) {
    const others = versions.filter(v => v.id !== current.id);
    const dialog = el("dialog", {class: "ask vdiff", "aria-label": "Compare versions"});
    const body = el("div", {class: "vdiff-body", "aria-live": "polite"});
    const close = () => { dialog.close(); dialog.remove(); };
    const label = v => `${v.version_label} (${new Date(v.created_at).toLocaleDateString()})`;
    const pick = el("select", {"aria-label": "Compare with"}, others.map(v => el("option", {value: String(v.id), text: label(v)})));
    const load = async () => {
      if (!pick.value) return;
      body.replaceChildren(el("p", {class: "ink-2"}, "Comparing…"));
      try {
        const result = await window.api.resumes.diff(current.id, Number(pick.value));
        body.replaceChildren(render(result));
      } catch (err) {
        body.replaceChildren(el("p", {class: "field-error"}, err.message || "Could not compare these versions."));
      }
    };
    pick.addEventListener("change", load);
    dialog.append(
      el("button", {type: "button", class: "dialog-close", "aria-label": "Close comparison", onclick: close}, window.UI.icon("x")),
      el("h2", {}, "Compare versions"),
      others.length
        ? el("p", {class: "vdiff-pick"}, el("span", {}, "Changes from"), pick, el("span", {}, "to"), el("strong", {text: label(current)}))
        : el("p", {}, "Save another version to compare it with this one."),
      el("p", {class: "ink-2 vdiff-note"}, "Compares saved versions only. Text still in the editor is not included."),
      body);
    dialog.addEventListener("cancel", event => { event.preventDefault(); close(); });
    dialog.addEventListener("mousedown", event => { if (event.target === dialog) close(); });
    document.body.append(dialog);
    dialog.showModal();
    if (others.length) { pick.focus(); load(); }
    return dialog;
  }
  return {open, render};
})();

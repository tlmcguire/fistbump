// The tailored-resume library: every resume Fistbump has tailored to a job, in one place you can search, sort, preview as
// the PDF it would export, and open, export or delete. Route: #/library. Searching matches the job's title and company
// and the words of the resume itself.
window.Library = (() => {
  const api = () => window.FistBumpAPI;
  const STAGE_WORDS = {Saved: "Saved", Applied: "Applied", Interviewing: "Interview", Offered: "Offer", Rejected: "Not moving forward"};
  const FILTERS = [["all", "All"], ["applied", "Applied"], ["open", "Not applied yet"]];

  const when = iso => {
    const then = new Date(iso);
    if (Number.isNaN(then.getTime())) return "";
    const days = Math.floor((Date.now() - then.getTime()) / 86400000);
    if (days <= 0) return "today";
    if (days === 1) return "yesterday";
    if (days < 14) return `${days} days ago`;
    if (days < 60) return `${Math.floor(days / 7)} weeks ago`;
    return then.toLocaleDateString(window.I18n?.locale?.() || undefined, {month: "short", year: "numeric"});
  };

  //The rows that stay after the filter, in the order chosen. Pure, so it can be tested without a page.
  const arrange = (entries, {filter = "all", sort = "newest"} = {}) => {
    const keep = entries.filter(e => filter === "applied" ? Boolean(e.status) && e.status !== "Saved" : filter === "open" ? !e.status || e.status === "Saved" : true);
    const by = {
      newest: (a, b) => b.id - a.id,
      oldest: (a, b) => a.id - b.id,
      company: (a, b) => (a.company_name || "").localeCompare(b.company_name || "") || b.id - a.id,
    }[sort] || ((a, b) => b.id - a.id);
    return [...keep].sort(by);
  };

  function mount(container) {
    const {el, exportFile} = window.ResumeBuilder;
    container.classList.add("v3", "lib3");
    const search = el("input", {type: "search", id: "library-search", placeholder: "Search resumes", autocomplete: "off", "aria-label": "Search tailored resumes"});
    const sortSelect = el("select", {"aria-label": "Sort"}, [["newest", "Newest first"], ["oldest", "Oldest first"], ["company", "Company A to Z"]].map(([v, t]) => el("option", {value: v, text: t})));
    const trackHost = el("div", {class: "tracks-host"});
    const filters = el("div", {class: "lib3-filters", role: "group", "aria-label": "Show"});
    const count = el("p", {class: "hint lib3-count", role: "status", "aria-live": "polite"});
    const list = el("ul", {class: "lib3-list", "aria-label": "Tailored resumes"});
    const listPane = el("div", {class: "lib3-listpane"}, trackHost, el("div", {class: "lib3-tools"}, search, sortSelect), filters, count, list);
    const preview = el("section", {class: "lib3-preview", "aria-label": "Preview"});
    const leave = () => { location.hash = "#/list"; };
    container.replaceChildren(el("div", {class: "lib3-head"},
      el("button", {type: "button", class: "quiet lib3-back", text: "\u2190 Your jobs", onclick: leave}), el("h1", {text: "Tailored resumes"}),
      el("p", {class: "hint", text: "Every resume you have tailored to a job. Pick one to see the PDF it would export."})),
      el("div", {class: "lib3-body"}, listPane, preview));

    //Esc leaves, unless it is closing something (a dialog, the expanded PDF) or the person is typing
    container.addEventListener("keydown", event => {
      if (event.key !== "Escape" || event.defaultPrevented || container.hidden) return;
      if (document.querySelector("dialog[open], .pdf-preview.expanded") || /^(INPUT|TEXTAREA|SELECT)$/.test(event.target.tagName)) return;
      leave();
    });

    let entries = [];
    let filter = "all";
    let selected = 0;
    let seq = 0;
    let pdf = null;
    let timer = null;
    const style = () => window.Prefs?.get("pdfStyle") || "classic";

    const disposePdf = () => { pdf?.dispose?.(); pdf = null; };

    const drawFilters = () => filters.replaceChildren(...FILTERS.map(([key, label]) => el("button", {
      type: "button", class: "chip-button", "aria-pressed": String(filter === key), text: label,
      onclick: () => { filter = key; drawFilters(); drawList(true); },
    })));

    const showPreview = entry => {
      disposePdf();
      if (!entry) {
        const message = !entries.length && search.value.trim() ? "No resumes match this search." : entries.length ? "Choose a resume to preview it." : "Nothing here yet.";
        preview.replaceChildren(el("div", {class: "lib3-empty"}, el("p", {text: message})));
        return;
      }
      const styleSelect = el("select", {"aria-label": "PDF style"}, ["classic", "modern", "minimal", "compact", "executive"].map(v =>
        el("option", {value: v, text: v[0].toUpperCase() + v.slice(1)})));
      styleSelect.value = style();
      pdf = window.PdfPreview.create(async () => (await api().tailored.previewPdf(entry.id, styleSelect.value)).data_base64, {title: "Tailored resume as a PDF"});
      styleSelect.addEventListener("change", () => { window.Prefs?.set("pdfStyle", styleSelect.value); pdf.load(); });
      const say = el("p", {class: "hint", role: "status"});
      const act = (text, run, extra = "") => el("button", {type: "button", class: `quiet ${extra}`.trim(), text, onclick: run});
      preview.replaceChildren(
        el("div", {class: "lib3-previewhead"},
          el("div", {}, el("h2", {text: entry.position_title || "Untitled job"}), el("p", {class: "hint", text: [entry.company_name, `Tailored ${when(entry.created_at)}`, `${entry.words.toLocaleString()} words`].filter(Boolean).join(" · ")})),
          styleSelect),
        el("div", {class: "lib3-actions"},
          act("Open in Tailor", () => window.App.ensure("tailor").then(() => window.Tailor?.open?.(entry.job_id))),
          act("Open the job", () => window.JobPage?.open?.(entry.job_id)),
          act("Export PDF", async () => {
            const r = await exportFile(format => api().tailored.export(entry.id, format, styleSelect.value)).catch(e => ({error: e}));
            say.textContent = r?.error ? (r.error.message || "Could not export.") : "";
          }),
          act("Copy text", async () => {
            try {
              const full = await api().tailored.get(entry.id);
              await navigator.clipboard.writeText(full.content || "");
              say.textContent = "Copied the resume text.";
            } catch { say.textContent = "Could not copy."; }
          }),
          act("Delete", async () => {
            if (!await window.UI.ask(`Delete this tailored resume for ${entry.position_title || "this job"}? The job and your master resume are not touched.`, {confirm: "Delete", danger: true, title: "Delete tailored resume"})) return;
            try {
              await api().tailored.delete(entry.id);
              await window.UI.leave(list.querySelectorAll(`.lib3-row[data-id="${entry.id}"]`));
              await load();
            } catch (e) { say.textContent = e.message || "Could not delete."; }
          }, "job3-danger")),
        say, pdf.node);
      pdf.load();
    };

    const select = (entry, animate = false) => {
      selected = entry?.id || 0;
      for (const row of list.querySelectorAll(".lib3-row")) row.classList.toggle("selected", Number(row.dataset.id) === selected);
      for (const btn of list.querySelectorAll(".lib3-open")) btn.setAttribute("aria-current", String(Number(btn.closest(".lib3-row").dataset.id) === selected));
      showPreview(entry);
      if (animate && entry) window.UI.play(preview, "enter", 220); //a click answers; arrow keys stay instant
    };

    let drawn = false;
    const drawList = (changed = false) => {
      //A genuinely empty library gets one useful empty state, not a blank preview beside another one.
      //A search with no matches keeps the preview available and explains that distinction.
      container.classList.toggle("lib3-empty-library", !entries.length && !search.value.trim());
      const shown = arrange(entries, {filter, sort: sortSelect.value});
      count.textContent = entries.length
        ? `${shown.length.toLocaleString()} of ${entries.length.toLocaleString()} ${entries.length === 1 ? "resume" : "resumes"}${search.value.trim() ? ` matching “${search.value.trim()}”` : ""}`
        : search.value.trim() ? `Nothing matches “${search.value.trim()}”.` : "";
      list.replaceChildren(...shown.map(e => {
        const open = el("button", {type: "button", class: "lib3-open", onclick: () => select(e, true)},
          el("strong", {text: e.position_title || "Untitled job"}),
          el("span", {class: "lib3-meta", text: [e.company_name, when(e.created_at)].filter(Boolean).join(" · ")}),
          e.excerpt ? el("span", {class: "lib3-excerpt", text: e.excerpt}) : null);
        const stage = e.status ? el("small", {class: `lib3-stage lib3-stage-${e.status.toLowerCase()}`, text: STAGE_WORDS[e.status] || e.status}) : null;
        const row = el("li", {class: "lib3-row", "data-id": String(e.id)}, open, stage, e.trashed ? el("small", {class: "lib3-stage", text: "In the Trash"}) : null);
        return row;
      }));
      if (!entries.length) {
        const searching = Boolean(search.value.trim());
        list.replaceChildren(el("li", {class: "lib3-none"},
          searching ? null : window.UI.pico("14-writing.png", "lib3-none-pico"),
          searching ? el("p", {text: "Try fewer words."})
            : el("p", {text: "Choose a saved job, then Tailor resume. Your tailored resumes collect here."}),
          searching ? null : el("button", {type: "button", class: "quiet", text: "Go to your jobs", onclick: () => { location.hash = "#/list"; }})));
      }
      //First paint: rows arrive in order. Later filter/sort changes also stagger, but only when
      //the visible set actually changed (not on every redraw).
      if (shown.length && (!drawn || changed)) window.UI.stagger(list, 18, 8);
      drawn = true;
      const keep = shown.find(e => e.id === selected) || shown[0];
      select(keep);
    };

    //arrow keys move through the list and show each resume
    list.addEventListener("keydown", event => {
      if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
      const rows = [...list.querySelectorAll(".lib3-open")];
      const at = rows.indexOf(document.activeElement);
      if (at < 0) return;
      const next = rows[Math.max(0, Math.min(rows.length - 1, at + (event.key === "ArrowDown" ? 1 : -1)))];
      event.preventDefault();
      next.focus();
      next.click();
    });

    async function load() {
      const mine = ++seq;
      try {
        const rows = await api().tailored.library(search.value.trim(), await window.Tracks?.filterId());
        if (mine !== seq) return;
        entries = rows || [];
      } catch (e) {
        if (mine !== seq) return;
        entries = [];
        count.textContent = e.message || "Could not load your tailored resumes.";
      }
      drawList();
    }

    search.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(load, 200); });
    sortSelect.addEventListener("change", () => drawList(true));
    drawFilters();
    load();
    window.Tracks?.mount(trackHost, () => load());
    return load; //drawn again each time the view is shown
  }

  return {mount, arrange, when};
})();

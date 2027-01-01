//the tracker: every application in one table. edits save as you make them, one PUT each, and a
//failed edit puts the old value back. All text is set with textContent.
(() => {
  const STAGES = ["Saved", "Applied", "Interviewing", "Offered", "Rejected"];
  const EXCLUSIVE = {Offered: "Rejected", Rejected: "Offered"};
  const SCOPES = [["", "Active"], ["only", "Archived"], ["include", "All"]];
  //what each scope holds: an archived application is kept, only hidden
  const SCOPE_HINTS = {
    "": "The applications you are working on.",
    only: "Archived applications. They are hidden from Active, but nothing is deleted.",
    include: "Every application, archived or not.",
  };

  //today as YYYY-MM-DD on this computer's clock, so a step due today is not overdue in the evening
  const localToday = () => {
    const d = new Date();
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  };

  //due today or overdue first, soonest first; then the rest in the order the backend sent (latest update first)
  const order = (list, today) => {
    const due = a => a.next_step_date && a.next_step_date <= today;
    return list
      .map((a, i) => ({a, i}))
      .sort((x, y) => {
        const dx = due(x.a), dy = due(y.a);
        if (dx !== dy) return dx ? -1 : 1;
        if (dx && x.a.next_step_date !== y.a.next_step_date) return x.a.next_step_date < y.a.next_step_date ? -1 : 1;
        return x.i - y.i;
      })
      .map(({a}) => a);
  };

  window.Tracker = {
    focusId: null,
    order,
    localToday,

    //Jobs and Tailor call this to show one application
    open(id) {
      this.focusId = id;
      window.App.go("tracker");
    },

    mount(container) {
      const {el, fill} = window.DomHelpers;
      const {icon, pico, stagger, play} = window.UI;
      const ink = name => {
        const ns = "http://www.w3.org/2000/svg";
        const svg = document.createElementNS(ns, "svg");
        svg.setAttribute("class", `ink ink-${name}`);
        svg.setAttribute("aria-hidden", "true");
        svg.setAttribute("preserveAspectRatio", "none");
        const use = document.createElementNS(ns, "use");
        use.setAttribute("href", `#ink-${name}`);
        svg.append(use);
        return svg;
      };
      const api = window.FistBumpAPI;

      let rows = [];             //the applications shown, in table order
      const selected = new Set();
      const expanded = new Set();      //applications whose activity timeline is open
      const eventCache = new Map();    //application id -> its events, or an error string
      const eventFetching = new Set(); //application ids whose events are loading
      const statuses = new Set(); //empty means every stage
      let scope = "";
      let view = window.Prefs?.get("trackerView") === "board" ? "board" : "table"; // Table or Board
      let sortKey = null;         //null keeps due steps first, then the latest update
      let sortDir = 1;
      let tailoredNames = new Map(); //tailored resume id -> label
      let versionNames = new Map();  //saved resume id -> label
      let topSkillGaps = [];
      let statsData = null;        //latest /v1/applications/stats payload, for the charts
      let loadSeq = 0;

      const status = el("p", {class: "resume-status", role: "status"});
      const say = (message, isError = false) => {
        status.textContent = message;
        status.classList.toggle("error", isError);
      };

      // --- toolbar: search and Active/Archived/All; under it the stage chips ---
      const search = el("input", {type: "search", class: "jl3-filter", "aria-label": "Search applications", placeholder: "Search by company or title"});
      const stageChips = STAGES.map(s => el("button", {
        type: "button", class: "tr3-stage", "data-stage": s, "aria-pressed": "false",
        onclick: () => {
          if (statuses.has(s)) statuses.delete(s);
          else {
            statuses.add(s);
            //an application is offered or rejected, never both: choosing one clears the other
            const other = EXCLUSIVE[s];
            if (other) statuses.delete(other);
          }
          stageChips.forEach(chip => chip.setAttribute("aria-pressed", String(statuses.has(chip.dataset.stage))));
          draw();
        },
      }, el("span", {class: "tr3-dot", "aria-hidden": "true"}), s, el("span", {class: "stage-count num", "aria-hidden": "true"})));
      const scopeButtons = SCOPES.map(([value, label]) => el("button", {
        type: "button", role: "radio", class: "tracker-scope", "aria-checked": String(value === scope), title: SCOPE_HINTS[value],
        onclick: () => {
          scope = value;
          scopeButtons.forEach((b, i) => b.setAttribute("aria-checked", String(SCOPES[i][0] === scope)));
          load();
        },
      }, label));
      // Table / Board, remembered in the preferences
      const VIEWS = [["table", "Table"], ["board", "Board"]];
      const viewButtons = VIEWS.map(([value, label]) => el("button", {
        type: "button", role: "radio", class: "tracker-view", "data-view": value, "aria-checked": String(value === view),
        onclick: () => {
          view = value;
          window.Prefs?.set("trackerView", value);
          viewButtons.forEach(b => b.setAttribute("aria-checked", String(b.dataset.view === view)));
          draw();
        },
      }, label));
      // rows under a heading per role family; the board keeps its stage columns
      let grouped = window.Prefs?.get("trackerGroup") === "role";
      const groupButton = el("button", {
        type: "button", class: "tr3-mini", "aria-pressed": String(grouped),
        onclick: () => {
          grouped = !grouped;
          window.Prefs?.set("trackerGroup", grouped ? "role" : "none");
          groupButton.setAttribute("aria-pressed", String(grouped));
          draw();
        },
      }, "Group by role");
      let searchTimer = null;
      search.addEventListener("input", () => { clearTimeout(searchTimer); searchTimer = setTimeout(load, 200); });

      // --- bulk bar, shown while rows are selected ---
      const bulkCount = el("span");
      const bulkStatus = el("select", {class: "jl3-move", "aria-label": "New status for the selected applications"},
        el("option", {value: "", text: "Set status…"}), STAGES.map(s => el("option", {value: s, text: s})));
      const bulkArchive = el("button", {type: "button", class: "btn", title: "Hide these applications from Active. They are kept, not deleted."}, "Archive");
      const bulkRestore = el("button", {type: "button", class: "btn", title: "Bring these applications back to Active."}, "Unarchive");
      const bulkDelete = el("button", {type: "button", class: "btn job3-danger", title: "Permanently remove the selected tracked applications from your Tracker."}, "Delete selected");
      const bulkBar = el("div", {class: "jl3-bulk tr3-bulk", hidden: true}, el("b", {}, bulkCount), bulkStatus, bulkArchive, bulkRestore, bulkDelete,
        el("button", {type: "button", class: "btn-text", onclick: () => { selected.clear(); draw(); }}, "Clear selection"));

      const notifyAppsChanged = () => {
        window.dispatchEvent(new CustomEvent("fistbump:applications", {detail: {invalidateMatches: false, source: "tracker"}}));
      };
      const runBulk = async fn => {
        const ids = rows.filter(a => selected.has(a.id)).map(a => a.id);
        if (!ids.length) return;
        try {
          await fn(ids);
          selected.clear();
          say(`Updated ${ids.length} application${ids.length === 1 ? "" : "s"}.`);
          notifyAppsChanged();
        } catch (err) {
          say(err.message, true); //all or nothing: no row changed
        }
        load();
      };
      bulkStatus.addEventListener("change", () => {
        const value = bulkStatus.value;
        bulkStatus.value = "";
        if (value) runBulk(ids => api.applications.bulkStatus(ids, value));
      });
      bulkArchive.addEventListener("click", () => runBulk(ids => api.applications.bulkArchive(ids, true)));
      bulkRestore.addEventListener("click", () => runBulk(ids => api.applications.bulkArchive(ids, false)));
      bulkDelete.addEventListener("click", async () => {
        const ids = rows.filter(a => selected.has(a.id)).map(a => a.id);
        if (!ids.length) return;
        const noun = ids.length === 1 ? "tracked application" : "tracked applications";
        const ok = await window.UI.ask(
          `Delete ${ids.length} ${noun}?\n\nThis removes ${ids.length === 1 ? "it" : "them"} from your Tracker permanently. Your saved job postings are not deleted.`,
          {confirm: "Delete", danger: true, title: "Delete tracked applications"}
        );
        if (!ok) return;
        const settled = await Promise.allSettled(ids.map(id => api.applications.delete(id)));
        const deleted = settled.filter(r => r.status === "fulfilled").length;
        const failed = settled.length - deleted;
        selected.clear();
        if (deleted > 0) notifyAppsChanged();
        if (failed) {
          say(`Deleted ${deleted} ${deleted === 1 ? "application" : "applications"}; ${failed} could not be deleted.`, true);
        } else {
          say(`Deleted ${deleted} ${deleted === 1 ? "application" : "applications"}.`);
        }
        load();
      });

      const downloadBlob = (filename, content, type) => {
        const blob = new Blob([content], {type});
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = filename;
        a.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
      };

      const exportCsvButton = el("button", {type: "button", class: "tr3-tool", title: "Save every application shown as a spreadsheet file", onclick: () => {
        const esc = value => {
          let text = String(value ?? "");
          if (/^[\t\r\n]|^\s*[=+\-@＝＋－＠]/u.test(text)) text = "'" + text;
          return '"' + text.replace(/"/g, '""') + '"';
        };
        const header = ["Company", "Position", "Status", "Date Applied", "Next Step Date", "Notes"].map(esc).join(",");
        const lines = rows.map(a => [a.company_name, a.position_title, a.status, a.date_applied || "", a.next_step_date || "", a.notes || ""].map(esc).join(","));
        downloadBlob("Fistbump-Applications.csv", [header, ...lines].join("\r\n") + "\r\n", "text/csv;charset=utf-8");
        say(`Exported ${rows.length} application${rows.length === 1 ? "" : "s"} to CSV.`);
      }}, "Export CSV");

      // --- CSV import: every row is previewed with its state, then committed in one go ---
      let importPanel = null; //null, or {fileName, csvText, preview, includeDuplicates, error}
      const importHost = el("div", {class: "tr3-import-host"});
      const importButton = el("button", {type: "button", class: "tr3-tool", title: "Bring applications in from a CSV or spreadsheet export", onclick: () => {
        importPanel = importPanel ? null : {includeDuplicates: false};
        refreshImportPanel();
      }}, "Import CSV");
      const importIcsButton = el("button", {type: "button", class: "tr3-tool", title: "Bring interview invites in from a calendar (.ics) file", onclick: () => window.IcsImport.open()}, "Import calendar invite");
      const refreshImportPanel = () => {
        if (!importPanel) { importHost.replaceChildren(); return; }
        const p = importPanel;
        const previewRows = p.preview?.rows || [];
        const counts = p.preview?.counts || {};
        const ready = previewRows.filter(r => r.state === "ok" || (r.state === "duplicate" && p.includeDuplicates));
        const fileInput = el("input", {type: "file", accept: ".csv,text/csv", "aria-label": "Choose a CSV to import"});
        fileInput.addEventListener("change", async () => {
          const file = fileInput.files && fileInput.files[0];
          if (!file) return;
          p.preview = null;
          p.error = "";
          p.fileName = file.name;
          try {
            const text = await file.text();
            p.csvText = text;
            p.preview = await api.applications.importCSV({csv: text, dry_run: true});
          } catch (err) {
            p.error = err.message || "Could not read that file.";
          }
          refreshImportPanel();
        });
        const dupBox = el("input", {type: "checkbox", onchange: e => { p.includeDuplicates = e.target.checked; refreshImportPanel(); }});
        dupBox.checked = p.includeDuplicates;
        importHost.replaceChildren(
          el("section", {class: "tr3-import", "aria-label": "CSV import"},
            el("div", {class: "tr3-import-head"},
              el("strong", {text: p.preview ? `Review ${p.fileName}` : "Import a CSV"}),
              el("span", {class: "hint", text: p.error || (p.preview
                ? `${counts.total} rows: ${counts.ok} ready, ${counts.duplicate} duplicate, ${counts.invalid} invalid`
                : "Pick a CSV from a spreadsheet or a Fistbump export; every row is previewed before anything is written.") + (p.preview?.note ? ` ${p.preview.note}` : "")}),
              el("button", {type: "button", class: "quiet", onclick: () => { importPanel = null; refreshImportPanel(); }}, "Cancel")),
            p.preview ? null : fileInput,
            p.preview ? el("div", {class: "tr3-import-scroll"},
              el("table", {class: "tr3-import-table"},
                el("thead", {}, el("tr", {}, ["Row", "Company", "Position", "Status", "Applied", "State", "Why"].map(h => el("th", {text: h})))),
                el("tbody", {}, previewRows.map(r => el("tr", {},
                  el("td", {text: String(r.index)}),
                  el("td", {text: r.company || "—"}),
                  el("td", {text: r.title || "—"}),
                  el("td", {text: r.status || "—"}),
                  el("td", {text: r.date_applied || "—"}),
                  el("td", {}, el("span", {class: `tr3-import-state ${r.state}`, text: r.state})),
                  el("td", {class: "hint", text: r.reason || (r.warnings || []).join("; ")})))))) : null,
            el("div", {class: "tr3-import-actions"},
              p.preview ? el("label", {class: "tr3-import-dup"}, dupBox, "Import duplicates anyway") : null,
              p.preview ? el("button", {type: "button", class: "btn btn-primary", disabled: !ready.length,
                onclick: async () => {
                  try {
                    const res = await api.applications.importCSV({csv: p.csvText, include_duplicates: p.includeDuplicates});
                    say(`Imported ${res.imported} application${res.imported === 1 ? "" : "s"}` +
                      (res.duplicates_skipped ? `, skipped ${res.duplicates_skipped} duplicate${res.duplicates_skipped === 1 ? "" : "s"}` : "") +
                      (res.invalid_skipped ? `, ${res.invalid_skipped} invalid row${res.invalid_skipped === 1 ? "" : "s"} skipped` : "") + ".");
                    importPanel = null;
                    refreshImportPanel();
                    await load();
                  } catch (err) {
                    say(err.message, true);
                  }
                }}, ready.length ? `Import ${ready.length} row${ready.length === 1 ? "" : "s"}` : "Nothing to import") : null)));
      };

      const linkedinButton = el("button", {type: "button", class: "tr3-tool", title: "Bring in the job applications from your LinkedIn data export", onclick: () => {
        window.LinkedInImport.open({onDone: async () => { notifyAppsChanged(); await load(); }});
      }}, "Import from LinkedIn");

      const {money, breakdownSankey} = window.Sankey;

      // --- Side-by-side offer comparison dialog ---
      const COMPARE_PILL = {
        pay: {well_above: "Well above market", above: "Above market", in_line: "At market", below: "Below market", well_below: "Well below market", unknown: "Not compared"},
        benefits: {strong: "Strong", decent: "Decent", basic: "Limited", unclear: "Unclear", unlisted: "Not listed"},
        life: {comfortable: "Comfortable", okay: "Workable", tight: "Tight", short: "Short"},
      };
      const COMPARE_TONE = {
        well_above: "good", above: "good", in_line: "ok", below: "warn", well_below: "bad", unknown: "ok",
        comfortable: "good", okay: "ok", tight: "warn", short: "bad",
        strong: "good", decent: "ok", basic: "warn", unclear: "ok", unlisted: "ok",
      };

      const openCompareOffers = async () => {
        if (rows.length < 2) {
          say("Track at least 2 jobs to compare offers side by side.", true);
          return;
        }
        const picked = rows.filter(a => selected.has(a.id));
        const initial = (picked.length >= 2 ? picked : rows).slice(0, 3);
        const dialog = el("dialog", {class: "ask compare-dialog", "aria-label": "Compare offers side by side"});
        const inputsWrap = el("div", {class: "compare-inputs"});
        const resultBox = el("div", {class: "compare-results"});
        let jobsCache = [];
        let recalcTimer = null;

        const makeField = (label, placeholder, onInput, opts = {}) => {
          const attrs = {type: "number", min: "0", step: opts.step || "1000", placeholder};
          if (opts.max != null) attrs.max = String(opts.max);
          const input = el("input", attrs);
          input.addEventListener("input", onInput);
          return {
            input,
            node: el("label", {class: "compare-field"}, el("span", {text: label}), input),
          };
        };

        const scheduleCompare = () => {
          clearTimeout(recalcTimer);
          recalcTimer = setTimeout(runCompare, 350);
        };

        // deduction estimates the person enters; the last set is remembered so
        //reopening the dialog does not start from zero. Everything stays on this machine.
        const ASSUMPTIONS_KEY = "fistbump.compare.deductions";
        const readAssumptions = () => {
          try { return JSON.parse(localStorage.getItem(ASSUMPTIONS_KEY) || "{}") || {}; } catch { return {}; }
        };
        const assumed = readAssumptions();

        const inputs = initial.map(a => {
          const base = makeField("Base ($/yr)", "From posting", scheduleCompare);
          const bonus = makeField("Bonus ($/yr)", "0", scheduleCompare);
          const equity = makeField("Equity ($/yr)", "0", scheduleCompare);
          const signing = makeField("Signing ($/yr)", "0", scheduleCompare);
          const tax = makeField("Tax (%)", "0", scheduleCompare, {step: "0.1", max: 100});
          const retirement = makeField("Retirement (%)", "0", scheduleCompare, {step: "0.1", max: 100});
          const insurance = makeField("Insurance ($/yr)", "0", scheduleCompare);
          const fillIfSet = (input, value) => { if (value) input.value = String(value); };
          fillIfSet(signing.input, assumed.signing_bonus);
          fillIfSet(tax.input, assumed.tax_percent);
          fillIfSet(retirement.input, assumed.retirement_percent);
          fillIfSet(insurance.input, assumed.insurance_yearly);
          const meta = el("span", {class: "compare-card-meta", text: a.position_title || "Role"});
          const card = el("div", {class: "compare-card"},
            el("div", {class: "compare-card-head"},
              el("strong", {text: a.company_name || "Company"}),
              meta),
            el("div", {class: "compare-fields"}, base.node, bonus.node, equity.node),
            el("div", {class: "compare-fields compare-deductions"}, signing.node, tax.node, retirement.node, insurance.node));
          return {app: a, base: base.input, bonus: bonus.input, equity: equity.input, signing: signing.input, tax: tax.input, retirement: retirement.input, insurance: insurance.input, meta, card};
        });
        inputsWrap.append(...inputs.map(x => x.card));

        const verdictPill = (kind, raw) => {
          if (!raw) return el("span", {class: "compare-muted", text: "\u2014"});
          const label = COMPARE_PILL[kind]?.[raw] || String(raw).replace(/_/g, " ");
          const tone = COMPARE_TONE[raw] || "ok";
          return el("span", {class: `cost-pill ${tone}`, text: label});
        };

        // the salary-breakdown Sankey — one stacked diagram per offer at a shared
        //scale so offers compare at a glance. Static inline SVG: no animation at all, so
        //reduced-motion is honored by construction. Every figure comes from the API's
        //breakdown, deterministic arithmetic on numbers the person entered or posted.

        const runCompare = async () => {
          clearTimeout(recalcTimer);
          resultBox.replaceChildren(el("p", {class: "hint", text: "Calculating comparison\u2026"}));
          try {
            if (!jobsCache.length) {
              jobsCache = await Promise.all(inputs.map(x => api.jobs.get(x.app.job_id)));
              inputs.forEach((x, i) => {
                const job = jobsCache[i];
                const parts = [job?.position_title || x.app.position_title, job?.location || job?.work_mode].filter(Boolean);
                x.meta.textContent = parts.join(" \u00b7 ");
                if (job?.pay_min || job?.pay_max) {
                  const mid = job.pay_min && job.pay_max ? Math.round((job.pay_min + job.pay_max) / 2) : (job.pay_max || job.pay_min);
                  x.base.placeholder = `Est. ${money(mid)}`;
                } else {
                  x.base.placeholder = "Enter base";
                }
              });
            }
            const offers = inputs.map((x, i) => {
              const job = jobsCache[i];
              const customBase = Math.max(0, Number(x.base.value) || 0);
              return {
                label: `${x.app.company_name || "Company"} \u2014 ${x.app.position_title || "Role"}`,
                title: job?.position_title || x.app.position_title || "",
                location: job?.location || "",
                work_mode: job?.work_mode || "",
                pay_min: customBase > 0 ? customBase : (job?.pay_min || 0),
                pay_max: customBase > 0 ? customBase : (job?.pay_max || 0),
                bonus: Math.max(0, Number(x.bonus.value) || 0),
                annual_equity: Math.max(0, Number(x.equity.value) || 0),
                deductions: {
                  tax_percent: Math.max(0, Math.min(100, Number(x.tax.value) || 0)),
                  retirement_percent: Math.max(0, Math.min(100, Number(x.retirement.value) || 0)),
                  insurance_yearly: Math.max(0, Number(x.insurance.value) || 0),
                  signing_bonus: Math.max(0, Number(x.signing.value) || 0),
                },
                text: job?.raw_text || "",
              };
            });
            //remember the first card's deductions as the next dialog's starting assumptions
            try {
              localStorage.setItem(ASSUMPTIONS_KEY, JSON.stringify({
                signing_bonus: Math.max(0, Number(inputs[0].signing.value) || 0),
                tax_percent: Math.max(0, Math.min(100, Number(inputs[0].tax.value) || 0)),
                retirement_percent: Math.max(0, Math.min(100, Number(inputs[0].retirement.value) || 0)),
                insurance_yearly: Math.max(0, Number(inputs[0].insurance.value) || 0),
              }));
            } catch {}
            const res = await api.cost.compare({offers});
            const cols = res.offers || [];

            const bestIndex = (values, mode = "max") => {
              const valid = values.map((v, i) => ({v, i})).filter(x => Number.isFinite(x.v) && x.v > 0);
              if (valid.length < 2) return -1;
              valid.sort((a, b) => mode === "min" ? a.v - b.v : b.v - a.v);
              return valid[0].v === valid[1].v ? -1 : valid[0].i;
            };

            const numRow = (label, getVal, fmt, {mode = "max", emph = false} = {}) => {
              const vals = cols.map(getVal);
              const best = bestIndex(vals, mode);
              return el("tr", {class: emph ? "compare-emph" : null},
                el("th", {scope: "row", text: label}),
                ...vals.map((v, i) => {
                  if (!Number.isFinite(v)) return el("td", {}, el("span", {class: "compare-muted", text: "\u2014"}));
                  return el("td", {class: i === best ? "compare-best" : null, text: fmt(v)});
                }));
            };

            const pillRow = (label, kind, getVal) => el("tr", {},
              el("th", {scope: "row", text: label}),
              ...cols.map(c => el("td", {}, verdictPill(kind, getVal(c)))));

            fill(resultBox,
              breakdownSankey(cols),
              el("div", {class: "compare-table-wrap"},
                el("table", {class: "compare-table"},
                  el("thead", {}, el("tr", {},
                    el("th", {scope: "col", text: "Metric"}),
                    ...inputs.map(x => el("th", {scope: "col"},
                      el("span", {class: "compare-col-company", text: x.app.company_name || "Company"}),
                      el("span", {class: "compare-col-role", text: x.app.position_title || "Role"}))))),
                  el("tbody", {},
                    numRow("Total comp (est. yr)", c => c.total_comp || c.analysis?.lifestyle?.gross || NaN, money, {emph: true}),
                    numRow("Bonus + Equity", c => (c.bonus || 0) + (c.annual_equity || 0), money),
                    numRow("Effective tax rate", c => c.analysis?.lifestyle ? c.analysis.lifestyle.tax_rate : NaN, v => `${v}%`, {mode: "min"}),
                    numRow("Monthly take-home", c => c.analysis?.lifestyle ? c.analysis.lifestyle.net_monthly : NaN, money),
                    numRow("Monthly leftover", c => c.analysis?.lifestyle ? c.analysis.lifestyle.left_monthly : NaN, money, {emph: true}),
                    pillRow("Pay verdict", "pay", c => c.analysis?.pay?.verdict),
                    pillRow("Benefits", "benefits", c => c.analysis?.benefits?.rating),
                    pillRow("Cost of living", "life", c => c.analysis?.lifestyle?.verdict)))));
          } catch (err) {
            resultBox.replaceChildren(el("p", {class: "resume-status error", text: err.message}));
          }
        };
        const close = () => { clearTimeout(recalcTimer); dialog.close(); dialog.remove(); };
        dialog.append(
          el("h2", {text: "Side-by-side offer comparison"}),
          el("p", {class: "hint", text: "Enter an optional base salary (if not listed), annual bonus, or equity to compare total compensation and cost of living. Add your own deduction estimates to draw the salary-breakdown diagram."}),
          inputsWrap,
          resultBox,
          el("div", {class: "ask-actions"},
            el("button", {type: "button", onclick: close}, "Close"),
            el("button", {type: "button", class: "primary", onclick: runCompare}, "Recalculate")));
        window.UI.wireDialogClose(dialog, close);
        dialog.addEventListener("cancel", event => { event.preventDefault(); close(); });
        document.body.append(dialog);
        dialog.showModal();
        runCompare();
      };

      // --- Editable, persistent Interview Prep Sheet dialog (synced with Tailor drafts) ---
      const renderSimpleMarkdown = md => {
        const frag = document.createDocumentFragment();
        const lines = String(md || "").replace(/\r\n/g, "\n").split("\n");
        let listEl = null;
        let listTag = null;
        const flushList = () => { if (listEl) { frag.append(listEl); listEl = null; listTag = null; } };
        for (const raw of lines) {
          const line = raw.trim();
          if (!line) { flushList(); continue; }
          if (/^###\s+/.test(line)) { flushList(); frag.append(el("h4", {text: line.replace(/^###\s+/, "")})); continue; }
          if (/^##\s+/.test(line)) { flushList(); frag.append(el("h3", {text: line.replace(/^##\s+/, "")})); continue; }
          if (/^#\s+/.test(line)) { flushList(); frag.append(el("h2", {text: line.replace(/^#\s+/, "")})); continue; }
          if (/^[-*]\s+/.test(line)) {
            if (listTag !== "ul") { flushList(); listEl = el("ul", {class: "prep-list"}); listTag = "ul"; }
            listEl.append(el("li", {text: line.replace(/^[-*]\s+/, "")}));
            continue;
          }
          if (/^\d+\.\s+/.test(line)) {
            if (listTag !== "ol") { flushList(); listEl = el("ol", {class: "problem-steps"}); listTag = "ol"; }
            listEl.append(el("li", {text: line.replace(/^\d+\.\s+/, "")}));
            continue;
          }
          flushList();
          frag.append(el("p", {text: line}));
        }
        flushList();
        return frag;
      };

      const openPrepSheet = async a => {
        const dialog = el("dialog", {class: "ask prep-dialog", "aria-label": "Interview prep sheet"});
        const body = el("div", {class: "prep-body"}, el("p", {class: "hint", text: "Loading interview prep sheet\u2026"}));
        let mdContent = "";
        let saveTimer = null;
        let saveNow = async () => {};
        const close = async () => {
          clearTimeout(saveTimer);
          await saveNow().catch(() => {});
          dialog.close();
          dialog.remove();
        };
        const copyBtn = el("button", {type: "button", onclick: async () => {
          if (!mdContent.trim()) return;
          try { await navigator.clipboard.writeText(mdContent); prepStatus.textContent = "Copied."; } catch {}
        }}, "Copy");
        const dlBtn = el("button", {type: "button", onclick: () => {
          if (!mdContent.trim()) return;
          downloadBlob(`${(a.company_name || "Interview").replace(/[^a-z0-9_-]+/gi, "-")}-Prep-Sheet.md`, mdContent.trim() + "\n", "text/markdown;charset=utf-8");
          prepStatus.textContent = "Downloaded .md.";
        }}, "Download .md");
        const tailorBtn = el("button", {type: "button", title: "Open this job in Tailor", onclick: async () => {
          await close();
          await window.App.ensure("tailor");
          window.Tailor?.open?.(a.job_id);
        }}, "Open in Tailor");
        const printBtn = el("button", {type: "button", class: "primary", onclick: () => window.print()}, "Print");
        const prepStatus = el("span", {class: "hint prep-status", role: "status"});
        dialog.append(
          el("h2", {text: `Interview prep: ${a.company_name || "Company"} \u2014 ${a.position_title || "Role"}`}),
          body,
          el("div", {class: "ask-actions prep-actions"}, prepStatus, tailorBtn, copyBtn, dlBtn, printBtn, el("button", {type: "button", onclick: close}, "Done")));
        window.UI.wireDialogClose(dialog, close);
        dialog.addEventListener("cancel", event => { event.preventDefault(); close(); });
        document.body.append(dialog);
        dialog.showModal();
        try {
          const [job, analysis, drafts] = await Promise.all([
            api.jobs.get(a.job_id),
            api.jobs.analyze(a.job_id).catch(() => null),
            api.drafts?.list ? api.drafts.list(a.job_id).catch(() => []) : Promise.resolve([]),
          ]);
          const matched = (analysis?.required?.tech?.matched || []).map(x => x.skill);
          const missing = analysis?.required?.tech?.missing || [];
          const buildDefaultPrep = () => [
            `# Interview Prep: ${a.company_name || "Company"}, ${a.position_title || "Role"}`,
            `Stage: ${a.status}${a.next_step_date ? ` · Next step: ${a.next_step_date}` : ""}`,
            a.notes ? `\n## Your Notes\n${a.notes}` : "",
            `\n## Matched Required Skills\n${matched.length ? matched.join(", ") : "None listed"}`,
            `\n## Gaps to Address Honestly\n${missing.length ? `- Skills not yet on your resume: ${missing.slice(0, 5).join(", ")}.\n- Prepare honest framing connecting adjacent fundamentals and how you are ramping up.` : "No major required skill gaps detected."}`,
            `\n## Practice Questions (STAR)\n1. Why ${a.company_name || "this company"} and why the ${a.position_title || "role"} right now?\n2. ${matched.length ? `Walk through a concrete production problem you solved with ${matched.slice(0, 2).join(" and ")} and how you measured impact.` : "Walk through a complex project you owned end-to-end and how you measured success."}\n3. ${missing.length ? `How would you ramp up on ${missing[0]} in your first 30–60 days?` : "Tell me about a tough trade-off you had to make under tight constraints."}\n4. Describe a time you collaborated across teams or resolved a technical disagreement.`,
            `\n## Questions to Ask the Interviewer\n- What does success look like in the first 90 days for this ${a.position_title || "role"}?\n- What are the biggest technical or product challenges the team is tackling this quarter?`,
          ].filter(Boolean).join("\n");

          const isPrepDraft = d => d.kind === "interview_prep" || (d.kind === "qa" && String(d.prompt || "").trim().toLowerCase() === "interview prep");
          let versions = (drafts || []).filter(isPrepDraft).sort((x, y) => (x.created_at < y.created_at ? -1 : x.created_at > y.created_at ? 1 : x.id - y.id));
          let activeDraft = versions.at(-1) || null;
          mdContent = activeDraft?.content || buildDefaultPrep();
          let lastSaved = activeDraft?.content || "";
          let mode = "edit";

          const editor = el("textarea", {class: "prep-editor", rows: 14, "aria-label": "Edit interview prep sheet", placeholder: "Questions to answer, salary range, people to follow up with."});
          editor.value = mdContent;
          const preview = el("div", {class: "prep-preview cost-card", hidden: true});
          const versionsBar = el("div", {class: "draft-versions", role: "group", "aria-label": "Saved prep versions"});
          const wc = el("span", {class: "hint"});
          const syncWC = () => {
            const n = editor.value.trim() ? editor.value.trim().split(/\s+/).length : 0;
            wc.textContent = `${n} word${n === 1 ? "" : "s"}`;
          };
          syncWC();

          const createSavedPrep = async text => {
            if (!api.drafts?.create) return null;
            try {
              return await api.drafts.create(a.job_id, {kind: "interview_prep", prompt: "Interview prep", content: text, generate: false});
            } catch (err) {
              if (/kind must be cover_letter or qa/i.test(err?.message || "")) {
                return await api.drafts.create(a.job_id, {kind: "qa", prompt: "Interview prep", content: text, generate: false});
              }
              throw err;
            }
          };

          const drawVersions = () => {
            versionsBar.hidden = versions.length < 2;
            versionsBar.replaceChildren(...versions.map((v, i) => el("button", {
              type: "button",
              class: "draft-version-chip",
              "aria-pressed": String(activeDraft && v.id === activeDraft.id),
              onclick: async () => {
                await saveNow();
                activeDraft = v;
                mdContent = v.content;
                lastSaved = v.content;
                editor.value = mdContent;
                syncWC();
                if (mode === "preview") preview.replaceChildren(renderSimpleMarkdown(mdContent));
                drawVersions();
              },
            }, `v${i + 1}`)));
          };
          drawVersions();

          saveNow = async () => {
            clearTimeout(saveTimer);
            const text = editor.value;
            mdContent = text;
            if (!text.trim() || text === lastSaved || !api.drafts?.create) return;
            prepStatus.textContent = "Saving…";
            try {
              if (activeDraft) {
                const updated = await api.drafts.update(a.job_id, activeDraft.id, {prompt: activeDraft.prompt || "Interview prep", content: text});
                activeDraft.content = updated.content;
              } else {
                const created = await createSavedPrep(text);
                if (created) {
                  activeDraft = created;
                  versions.push(created);
                  drawVersions();
                }
              }
              lastSaved = text;
              const idx = activeDraft ? versions.findIndex(v => v.id === activeDraft.id) + 1 : 1;
              prepStatus.textContent = `Saved v${idx}`;
            } catch (err) {
              prepStatus.textContent = err?.message || "Could not save";
            }
          };
          editor.addEventListener("input", () => {
            mdContent = editor.value;
            syncWC();
            clearTimeout(saveTimer);
            saveTimer = setTimeout(saveNow, 600);
          });
          editor.addEventListener("blur", saveNow);

          const modeBtns = [["edit", "Edit"], ["preview", "Preview"]].map(([val, label]) => {
            const btn = el("button", {
              type: "button",
              "aria-pressed": String(mode === val),
              onclick: () => {
                mode = val;
                modeBtns.forEach(([v, b]) => b.setAttribute("aria-pressed", String(mode === v)));
                editor.hidden = mode !== "edit";
                preview.hidden = mode !== "preview";
                if (mode === "preview") preview.replaceChildren(renderSimpleMarkdown(editor.value));
              },
            }, label);
            return [val, btn];
          });
          const modeToggle = el("div", {class: "segmented", role: "group", "aria-label": "Prep sheet view"}, modeBtns.map(([, b]) => b));

          const saveNewBtn = el("button", {
            type: "button",
            title: "Keep the current version and save a new snapshot",
            onclick: async () => {
              if (!editor.value.trim() || !api.drafts?.create) return;
              prepStatus.textContent = "Saving new version…";
              try {
                const created = await createSavedPrep(editor.value);
                if (created) {
                  activeDraft = created;
                  versions.push(created);
                  lastSaved = created.content;
                  drawVersions();
                  prepStatus.textContent = `Saved v${versions.length}`;
                }
              } catch (err) {
                prepStatus.textContent = err?.message || "Could not save";
              }
            },
          }, "+ Save new version");

          const aiGenBtn = el("button", {
            type: "button",
            title: "Generate a tailored interview prep sheet using your configured local or remote AI model",
            onclick: async () => {
              if (!api.drafts?.create) return;
              aiGenBtn.disabled = true;
              const started = Date.now();
              prepStatus.textContent = "Generating prep sheet with AI… 0 s";
              const timer = setInterval(() => {
                const sec = Math.round((Date.now() - started) / 1000);
                prepStatus.textContent = sec >= 20
                  ? `Generating prep sheet with AI… ${sec} s (taking longer than usual. Check Settings → AI suggestions)`
                  : `Generating prep sheet with AI… ${sec} s`;
              }, 1000);
              let timeoutId = null;
              try {
                const created = await Promise.race([
                  api.drafts.create(a.job_id, {kind: "interview_prep", prompt: "Interview prep", mode: "ai", generate: true}),
                  new Promise((_, reject) => {
                    timeoutId = setTimeout(() => reject(new Error("AI stalled after 90 s. Check Settings → AI suggestions.")), 90000);
                  }),
                ]);
                const sec = ((Date.now() - started) / 1000).toFixed(1);
                if (created?.content) {
                  activeDraft = created;
                  versions.push(created);
                  mdContent = created.content;
                  lastSaved = created.content;
                  editor.value = mdContent;
                  syncWC();
                  if (mode === "preview") preview.replaceChildren(renderSimpleMarkdown(mdContent));
                  drawVersions();
                  const eng = created.engine === "local" || created.engine === "remote" ? `${created.engine} AI` : "Instant";
                  prepStatus.textContent = `Generated with ${eng} in ${sec} s.`;
                }
              } catch (err) {
                const msg = err?.message || "Could not generate with AI";
                prepStatus.textContent = /unknown field mode|kind must be cover_letter or qa/i.test(msg)
                  ? "Rebuild Go backend (npm run build:go) to enable AI prep sheets."
                  : msg;
              } finally {
                clearInterval(timer);
                clearTimeout(timeoutId);
                aiGenBtn.disabled = false;
              }
            },
          }, "Generate with AI");

          const regenBtn = el("button", {
            type: "button",
            class: "quiet",
            title: "Reset editor to a fresh Instant template from this job and your resume",
            onclick: async () => {
              if (editor.value.trim() && !await window.UI.ask("Replace the editor text with a fresh prep sheet template?", {confirm: "Replace", title: "Reset prep sheet"})) return;
              editor.value = buildDefaultPrep();
              mdContent = editor.value;
              syncWC();
              if (mode === "preview") preview.replaceChildren(renderSimpleMarkdown(mdContent));
              await saveNow();
            },
          }, "Reset template");

          body.replaceChildren(
            el("div", {class: "prep-toolbar"},
              modeToggle,
              versionsBar,
              aiGenBtn,
              saveNewBtn,
              regenBtn,
              wc),
            el("p", {class: "hint", text: `Stage: ${a.status}${a.next_step_date ? ` \u00b7 Next step: ${a.next_step_date}` : ""} · Changes auto-save and stay synced with Tailor.`}),
            editor,
            preview,
            job?.raw_text ? el("details", {class: "cost-sources"},
              el("summary", {text: "Job description reference"}),
              el("pre", {class: "preview-text", text: job.raw_text.slice(0, 3000)})) : null);
        } catch (err) {
          body.replaceChildren(el("p", {class: "resume-status error", text: err.message}));
        }
      };

      const compareButton = el("button", {type: "button", class: "tr3-tool", title: "Compare 2\u20133 tracked offers side by side", onclick: openCompareOffers}, "Compare offers");
      const summary = el("p", {class: "jl3-sum", role: "status", hidden: true});
      const gapsLine = el("p", {class: "tr3-gaps", hidden: true});
      const statsCharts = el("section", {class: "tr3-charts", hidden: true, "aria-label": "Search analytics"});
      const whySection = el("div", {class: "tr3-why-wrap", hidden: true});
      const dueStrip = el("section", {class: "paper tr3-due", "aria-label": "Needs you today", hidden: true});
      const offersHost = el("section", {class: "paper tr3-offers", "aria-label": "Offers"});
      const sheetsHost = el("section", {class: "paper tr3-sheets", "aria-label": "Import from sheets"});
      const batchHost = el("section", {class: "paper tr3-batch", "aria-label": "Batch queue"});
      const nextInterviewHost = el("section", {class: "paper tr3-next-interview", "aria-label": "Next interview"});
      const templatesHost = el("section", {class: "paper tr3-templates", "aria-label": "Pipeline templates"});
      //Built with their empty state already in place, so the async fills below replace like-for-like
      //instead of growing from an empty shell and shoving everything beneath them down the page.
      fill(nextInterviewHost,
        el("div", {class: "paper-head"}, el("h2", {text: "Next interview"})),
        el("p", {class: "ink-2", text: "No interviews scheduled yet."}));
      fill(offersHost,
        el("div", {class: "paper-head"}, el("h2", {text: "Offers"})),
        el("p", {class: "ink-2", text: "No offers yet. Applications you move to Offered appear here with a decision deadline and a negotiation sheet."}));
      fill(batchHost,
        el("div", {class: "paper-head"}, el("h2", {text: "Batch queue"})),
        el("p", {class: "ink-2", text: "Nothing queued. Select jobs in the Jobs list, then queue fit checks or tailoring."}));
      const table = el("div", {class: "tr3-table-wrap"});
      const sheet = el("section", {class: "paper tr3-sheet", "aria-label": "Applications"}, bulkBar, table,
        el("div", {class: "jl3-foot ruled-top"},
          el("span", {class: "ink-2", text: "Changes save as you make them. Archived applications are kept, only hidden."}),
          el("span", {}, el("a", {href: "#/list", class: "link-solo", text: "Back to your jobs"}))));
      container.classList.add("v3", "tr3");
      fill(container, el("div", {class: "jl3-scroll"},
        el("div", {class: "jl3-grid"},
          el("header", {class: "jl3-head tr3-head drag", "data-tauri-drag-region": ""},
            el("h1", {class: "display-xl"}, "Your ", el("span", {class: "underlined"}, "applications", ink("underline"))),
            summary, gapsLine, statsCharts, whySection),
          dueStrip,
          el("div", {class: "jl3-tools"},
            el("div", {class: "jl3-view", role: "radiogroup", "aria-label": "Show"}, scopeButtons),
            el("div", {class: "jl3-view tr3-viewtoggle", role: "radiogroup", "aria-label": "Tracker view"}, viewButtons),
            groupButton,
            el("div", {class: "tr3-stages", role: "group", "aria-label": "Filter by stage"}, stageChips),
            el("label", {class: "jl3-search"}, icon("search"), search),
            el("button", {type: "button", class: "tr3-tool", title: "Add a job listing from Greenhouse, Lever, Ashby, LinkedIn, Indeed, or any site", onclick: () => window.App.openTab("tab-paste")}, "Add listing"),
            el("button", {type: "button", class: "tr3-tool", title: "Interviews and follow-ups by week, with clashes flagged", onclick: () => window.App.go("calendar")}, "Calendar"),
            compareButton, exportCsvButton, importButton, importIcsButton, linkedinButton),
          importHost,
          status,
          nextInterviewHost,
          offersHost,
          sheetsHost,
          batchHost,
          templatesHost,
          sheet)));



      // Items 120 and 121: Sheets/Notion import and the next interview countdown.
      const fillNextInterview = async () => {
        let next = null;
        try { next = await api.interviews.next(); } catch {}
        fill(nextInterviewHost,
          el("div", {class: "paper-head"}, el("h2", {text: "Next interview"})),
          next?.interview ? el("p", {text: `${next.interview.label || "Interview"} at ${next.local_display} (${next.interview.timezone}) — ${next.hours_left} hours left.`}) : el("p", {class: "ink-2", text: "No interviews scheduled yet."}));
      };
      const fillSheetsImport = () => {
        const status = el("span", {class: "ink-2", role: "status"});
        const data = el("textarea", {"aria-label": "Sheets or Notion export", rows: "4", placeholder: "Company,Position,Status\nAcme,Backend Engineer,Applied"});
        const preview = el("ul", {class: "int3-rows tr3-sheet-preview"});
        const rowNote = r => !r.valid ? (r.errors || []).join(", ") : r.duplicate ? "already in your tracker, will be skipped" : "";
        const run = async apply => {
          try {
            // A Notion export can be JSON; anything else is read as CSV.
            const json = /^\s*\ufeff?\s*\[/.test(data.value);
            const res = await api.sheets.import({source: json ? "notion" : "sheets", format: json ? "json" : "csv", data: data.value, apply});
            status.textContent = apply ? `Imported ${res.imported}, skipped ${res.skipped}.` : `${res.rows.length} rows previewed; ${(res.rows || []).filter(r => !r.valid).length} bad.`;
            fill(preview, (res.rows || []).map(r => el("li", {},
              el("span", {text: [r.company, r.position, r.status, r.date_applied].filter(Boolean).join(" · ")}),
              rowNote(r) ? " — " : null,
              rowNote(r) ? el("span", {class: "ink-2", text: rowNote(r)}) : null)));
          } catch (error) { status.textContent = error.message; }
        };
        fill(sheetsHost,
          el("div", {class: "paper-head"}, el("h2", {text: "Import from Sheets or Notion"}, status)),
          el("p", {class: "ink-2", text: "Paste a Sheets CSV (Company, Position, Status, Date) or Notion export. Preview first, then import."}),
          data,
          el("div", {class: "job3-reflect-actions"},
            el("button", {type: "button", text: "Preview import", onclick: () => run(false)}),
            el("button", {type: "button", class: "btn btn-primary", text: "Import", onclick: () => run(true)})),
          preview);
      };
      fillNextInterview();
      fillSheetsImport();
      const fillBatchQueue = async () => {
        let items = [];
        try { items = await api.batchQueue.list(); } catch {}
        fill(batchHost,
          el("div", {class: "paper-head"}, el("h2", {text: "Batch queue"})),
          (items || []).length ? items.map(it => el("div", {class: "tr3-batch-row"},
            el("button", {type: "button", class: "tr3-title", translate: "no", onclick: () => window.JobPage.open(it.job_id)}, it.position_title || "Unknown position"),
            el("span", {class: "ink-2", text: batchSummary(it)}),
            it.decision ? el("span", {class: "tag", text: it.decision === "accept" ? "Accepted" : "Rejected"}) : [
              el("button", {type: "button", text: "Accept", onclick: () => decideBatch(it.id, "accept")}),
              el("button", {type: "button", text: "Reject", onclick: () => decideBatch(it.id, "reject")}),
            ])) : el("p", {class: "ink-2", text: "Nothing queued. Select jobs in the Jobs list, then queue fit checks or tailoring."}));
      };
      const decideBatch = async (id, decision) => {
        try { await api.batchQueue.decide(id, {decision}); fillBatchQueue(); } catch (error) { say(error.message, true); }
      };
      //what processing an item found, from the JSON the backend stored
      const batchSummary = it => {
        let r = {};
        try { r = JSON.parse(it.result || "{}"); } catch {}
        if (r.error) return r.error;
        if (it.kind === "draft") return "Tailoring queued. Review the suggestions on the job.";
        if (!r.total) return "Fit check: the posting names no required skills.";
        return `Fit check: ${r.matched} of ${r.total} required skills.` + (r.missing?.length ? ` Missing: ${r.missing.join(", ")}` : "");
      };
      fillBatchQueue();

      // ---------- Offers (items 110 and 112) ----------
      const fillOffers = async () => {
        let offers = [];
        try { offers = await api.offers.list(); } catch { offers = []; }
        const sheetHost = el("div", {class: "tr3-negotiation", hidden: true});
        const rows = (offers || []).map(offer => {
          const deadline = el("input", {type: "date", "aria-label": `Decision deadline for ${offer.company_name}`});
          deadline.value = offer.offer_deadline || "";
          deadline.addEventListener("change", async () => {
            try { await api.offers.setDeadline(offer.id, deadline.value || null); fillOffers(); }
            catch (error) { say(error.message, true); }
          });
          const sheetBtn = el("button", {type: "button", class: "btn", text: "Negotiation sheet"});
          const showSheet = async useAI => {
            try {
              const sheet = await api.offers.negotiationSheet(offer.id, {use_ai: useAI});
              const text = `${offer.company_name} — ${offer.position_title}\nCounter: ${sheet.counter_min ? `$${sheet.counter_min}–$${sheet.counter_max}` : "10–20% above the posted range"} (${sheet.basis})` +
                (sheet.compensation ? `\n${sheet.compensation}` : "") + `\n\n${sheet.script.join("\n")}\n\n${sheet.leverage.join("\n")}`;
              //model suggestions stay out of the sheet until each one is ticked
              const approved = el("div", {class: "tr3-negotiation-ai"}, (sheet.ai_suggestions || []).map(line => el("label", {},
                el("input", {type: "checkbox", "data-line": line}), el("span", {translate: "no", text: line}))));
              sheetHost.hidden = false;
              fill(sheetHost, el("pre", {text}),
                sheet.ai_error ? el("p", {class: "ink-2", role: "status", text: sheet.ai_error}) : null,
                (sheet.ai_suggestions || []).length ? [el("p", {class: "ink-2", text: "AI suggestions. Tick the ones you want to use."}), approved] : null,
                el("button", {type: "button", class: "btn btn-text", text: "Suggest more with AI", onclick: () => showSheet(true)}),
                el("button", {type: "button", class: "btn btn-text", text: "Copy sheet", onclick: async () => {
                  const lines = [...approved.querySelectorAll("input:checked")].map(i => i.dataset.line);
                  await navigator.clipboard.writeText([text, ...lines].join("\n"));
                  say("Sheet copied.");
                }}));
            } catch (error) { say(error.message, true); }
          };
          sheetBtn.addEventListener("click", () => showSheet(false));
          return el("div", {class: "tr3-offer-row"},
            el("b", {text: `${offer.company_name} — ${offer.position_title}`}),
            offer.days_left != null ? el("span", {class: "tag", text: offer.days_left < 0 ? `${-offer.days_left} days past deadline` : offer.days_left === 0 ? "due today" : `${offer.days_left} days left`}) : el("span", {class: "ink-2", text: "no deadline set"}),
            deadline, sheetBtn);
        });
        fill(offersHost,
          el("div", {class: "paper-head"}, el("h2", {text: "Offers"})),
          rows.length ? rows : el("p", {class: "ink-2", text: "No offers yet. Applications you move to Offered appear here with a decision deadline and a negotiation sheet."}),
          sheetHost);
      };
      fillOffers();
      // ---------- Pipeline templates ----------
      // Canned stage sequences per job type. Applying one starts a new application
      // for a job at the template's first stage. No template = the default sequence.
      const fillTemplates = async () => {
        let templates = [], jobs = [], apps = [];
        try {
          [templates, jobs, apps] = await Promise.all([
            api.pipelineTemplates.list(),
            api.jobs.list("", {limit: 200}),
            api.applications.list({}),
          ]);
        } catch { templates = []; }
        const tracked = new Set((apps || []).map(a => a.job_id));
        const untracked = (jobs || []).filter(j => !tracked.has(j.id));
        const status = el("span", {class: "ink-2", role: "status"});
        const editing = {id: null};
        const name = el("input", {type: "text", "aria-label": "Template name", placeholder: "Contract roles"});
        const jobType = el("input", {type: "text", "aria-label": "Job type", placeholder: "contract, internship…"});
        const checks = STAGES.map(s => el("label", {}, el("input", {type: "checkbox", value: s}), ` ${s}`));
        const save = el("button", {type: "button", class: "btn btn-primary", text: "Save template"});
        save.addEventListener("click", async () => {
          const stages = checks.filter(c => c.querySelector("input").checked).map(c => c.querySelector("input").value);
          const body = {name: name.value.trim(), job_type: jobType.value.trim(), stages};
          try {
            if (editing.id) await api.pipelineTemplates.update(editing.id, body);
            else await api.pipelineTemplates.create(body);
            name.value = ""; jobType.value = ""; checks.forEach(c => { c.querySelector("input").checked = false; });
            editing.id = null; save.textContent = "Save template";
            fillTemplates();
          } catch (error) { status.textContent = error.message; }
        });
        const cards = (templates || []).map(tmpl => {
          const applyBtn = el("button", {type: "button", class: "btn", text: "Apply to job"});
          const target = el("select", {"aria-label": `Job for ${tmpl.name}`},
            untracked.map(j => el("option", {value: String(j.id), text: `${j.company_name} — ${j.position_title}`})));
          applyBtn.addEventListener("click", async () => {
            try {
              await api.pipelineTemplates.apply(tmpl.id, {job_id: Number(target.value)});
              await fillTemplates();
              templatesHost.querySelector('[role="status"]')?.replaceChildren(
                document.createTextNode(`Started ${tmpl.name} at ${window.PipelineTemplates?.firstStage(tmpl.stages) || tmpl.stages[0]}.`));
            } catch (error) { status.textContent = error.message; }
          });
          return el("div", {class: "tr3-template-card"},
            el("b", {text: tmpl.name}), tmpl.job_type ? el("span", {class: "ink-2", text: tmpl.job_type}) : null,
            el("span", {text: window.PipelineTemplates?.stagesText(tmpl.stages) || tmpl.stages.join(" → ")}),
            untracked.length ? el("span", {}, target, applyBtn) : el("span", {class: "ink-2", text: "Every job is tracked already."}),
            el("button", {type: "button", class: "btn btn-text", text: "Edit", onclick: () => {
              editing.id = tmpl.id; name.value = tmpl.name; jobType.value = tmpl.job_type || "";
              checks.forEach(c => { c.querySelector("input").checked = tmpl.stages.includes(c.querySelector("input").value); });
              save.textContent = "Save changes"; name.focus();
            }}),
            el("button", {type: "button", class: "btn btn-text job3-danger", text: "Delete", onclick: async () => {
              try { await api.pipelineTemplates.delete(tmpl.id); fillTemplates(); } catch (error) { status.textContent = error.message; }
            }}));
        });
        fill(templatesHost,
          el("div", {class: "paper-head"}, el("h2", {text: "Pipeline templates"}, status),
          el("p", {class: "ink-2", text: "Stage sequences for a job type. Applications made from a template start at its first stage; the default sequence is unchanged."}),
          cards,
          el("div", {class: "tr3-template-form"}, name, jobType, el("div", {class: "tr3-stage-checks"}, checks), save)));
      };
      fillTemplates();
      // --- one PUT per edit; on failure the old value goes back ---
      const save = async (app, field, value, restore) => {
        try {
          const updated = await api.applications.update(app.id, {[field]: value});
          Object.assign(app, updated);
          eventCache.delete(app.id); //the open timeline re-fetches on the next draw
          say("");
          return updated;
        } catch (err) {
          restore();
          say(err.message, true);
          return null;
        }
      };

      //opens the job on its own page (v3)
      const openJob = jobId => window.JobPage.open(jobId);

      //the company's own site when known, else the listing, in the system browser
      const openSite = async jobId => {
        try {
          const job = await api.jobs.get(jobId);
          const url = job.company_url || job.listing_url;
          if (url) window.open(url, "_blank");
          else say("This job has no website or listing link.", true);
        } catch (err) {
          say(err.message, true);
        }
      };

      // the portal link and closing date, edited in the row's expanded details
      const portalFields = a => {
        const link = el("input", {type: "url", "aria-label": "Portal link", placeholder: "https://"});
        link.value = a.portal_url || "";
        link.addEventListener("change", () => {
          const old = a.portal_url || "";
          save(a, "portal_url", link.value.trim() || null, () => { link.value = old; }).then(updated => { if (updated) draw(); });
        });
        const deadline = dateCell(a, "deadline", "Deadline", "No deadline");
        return el("div", {class: "prep-toolbar tr3-portal"},
          el("label", {}, "Portal link ", link),
          el("span", {}, "Deadline ", deadline.wrap),
          a.portal_url ? el("button", {type: "button", class: "tr3-mini", onclick: () => window.open(a.portal_url, "_blank")}, "Open portal") : null);
      };

      const resumeLabel = a => {
        if (a.tailored_resume_id) return tailoredNames.get(a.tailored_resume_id) || "Tailored resume";
        if (a.base_resume_id) return versionNames.get(a.base_resume_id) || "Saved version";
        return "Master";
      };

      //a date that reads as text and opens the system's date picker when clicked; empty, it says what to add
      const dateCell = (a, field, label, emptyText) => {
        const input = el("input", {type: "date", "aria-label": label, value: a[field] || ""});
        const wrap = el("label", {class: a[field] ? "tr3-date" : "tr3-date blank"}, input, el("span", {class: "tr3-date-empty", "aria-hidden": "true", text: emptyText}));
        input.addEventListener("change", () => {
          const old = a[field] || "";
          wrap.classList.toggle("blank", !input.value);
          save(a, field, input.value || null, () => { input.value = old; wrap.classList.toggle("blank", !old); }).then(updated => { if (updated) draw(); });
        });
        return {wrap, input};
      };

      const icsFor = a => {
        const d = a.next_step_date.replace(/-/g, "");
        const nextDay = new Date(a.next_step_date + "T00:00:00");
        nextDay.setDate(nextDay.getDate() + 1);
        const end = `${nextDay.getFullYear()}${String(nextDay.getMonth() + 1).padStart(2, "0")}${String(nextDay.getDate()).padStart(2, "0")}`;
        const ics = ["BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Fistbump//Tracker//EN", "BEGIN:VEVENT",
          `UID:fistbump-app-${a.id}@local`, `DTSTAMP:${new Date().toISOString().replace(/[-:]|\.\d{3}/g, "")}`,
          `DTSTART;VALUE=DATE:${d}`, `DTEND;VALUE=DATE:${end}`,
          `SUMMARY:${window.ICS.escapeText(`Follow-up: ${a.company_name || "Company"} - ${a.position_title || "Role"}`)}`,
          `DESCRIPTION:${window.ICS.escapeText(`Status: ${a.status}`)}`, "END:VEVENT", "END:VCALENDAR", ""].join("\r\n");
        downloadBlob(`${(a.company_name || "Follow-up").replace(/[^a-z0-9_-]+/gi, "-")}.ics`, ics, "text/calendar;charset=utf-8");
      };

      const packetControls = application => {
        if (!window.api.applications?.recordPacket) return null;
        const input = el("input", {type: "file", accept: ".zip,application/zip", hidden: true});
        const attached = Boolean(application.submitted_packet_sha256);
        const choose = el("button", {
          type: "button", class: "tr3-mini",
          title: attached ? "Replace the ZIP linked to this application" : "Link the exact packet used to apply",
          onclick: () => input.click()
        }, attached ? "Replace packet" : "Attach packet");
        input.addEventListener("change", async () => {
          const file = input.files[0];
          input.value = "";
          if (!file) return;
          if (file.size > 8 * 1024 * 1024) {
            say("Choose a packet ZIP up to 8 MB.", true);
            return;
          }
          if (attached && !await window.UI.ask("Replace the stored packet for this application?",
            {title: "Replace submitted packet", confirm: "Replace"})) return;
          choose.disabled = true;
          try {
            const bytes = new Uint8Array(await file.arrayBuffer());
            const chunks = [];
            for (let start = 0; start < bytes.length; start += 16384) {
              chunks.push(String.fromCharCode(...bytes.subarray(start, start + 16384)));
            }
            await api.applications.recordPacket(application.id, btoa(chunks.join("")));
            say("Submitted packet attached.");
            load();
          } catch (error) {
            say(error.message, true);
          } finally {
            choose.disabled = false;
          }
        });
        const download = attached ? el("button", {
          type: "button", class: "tr3-mini", title: "Download the exact attached ZIP",
          onclick: async () => {
            try {
              const {archive} = await api.applications.submittedPacket(application.id);
              downloadBlob("Submitted application packet.zip", Uint8Array.from(atob(archive), char => char.charCodeAt(0)), "application/zip");
            } catch (error) {
              say(error.message, true);
            }
          }
        }, "Packet ZIP") : null;
        return el("span", {class: "tr3-packet"}, input, choose, download);
      };

      // what rejection.js needs from the tracker, built on demand because SORTS is declared further down
      const rejectionHooks = () => ({
        api, say, draw: () => draw(), colspan: Object.keys(SORTS).length + 4,
        changed: a => { eventCache.delete(a.id); notifyAppsChanged(); refreshStats(); },
        focusPicker: id => table.querySelector(`tr.tr3-why-row[data-for="${id}"] input[type="radio"]`)?.focus(),
      });

      const row = (a, today) => {
        const pick = el("input", {type: "checkbox", class: "jl3-check", "aria-label": `Select ${a.company_name} ${a.position_title}`, checked: selected.has(a.id),
          onchange: event => {
            if (event.target.checked) selected.add(a.id); else selected.delete(a.id);
            event.target.closest("tr").classList.toggle("picked", event.target.checked);
            drawBulk();
          }});

        const stage = el("select", {class: "tr3-stage-select", "aria-label": `Status of ${a.company_name} ${a.position_title}`, "data-stage": a.status}, STAGES.map(s => el("option", {value: s, text: s})));
        stage.value = a.status;
        stage.addEventListener("change", async () => {
          const old = a.status;
          stage.dataset.stage = stage.value;
          const updated = await save(a, "status", stage.value, () => { stage.value = old; stage.dataset.stage = old; });
          if (updated) {
            stage.dataset.stage = updated.status;
            applied.input.value = updated.date_applied || ""; //Applied fills today's date
            play(stage, "pop", 500);
            window.TrackerRejection?.afterStageChange(updated, old, rejectionHooks());
            draw();
            notifyAppsChanged();
          }
        });

        const applied = dateCell(a, "date_applied", "Date applied", "Not yet");
        const next = dateCell(a, "next_step_date", "Next step", "Add a date");
        const due = a.next_step_date && a.next_step_date <= today;

        const notes = el("textarea", {class: "tr3-notes", rows: "1", "aria-label": `Notes on ${a.company_name || "this application"}`, placeholder: "Add a note", value: a.notes || ""});
        notes.value = a.notes || "";
        notes.addEventListener("blur", () => {
          const old = a.notes || "";
          if (notes.value === old) return;
          save(a, "notes", notes.value.trim() ? notes.value : null, () => { notes.value = old; });
        });

        const pdf = a.exported_pdf_path ? el("button", {type: "button", class: "tr3-mini", title: "Show the saved PDF in its folder", onclick: async event => {
          try {
            await api.shell.showItem(a.exported_pdf_path);
          } catch (err) {
            event.target.textContent = err.message;
            event.target.disabled = true;
          }
        }}, "PDF") : null;

        const name = a.company_name || "Unknown company";
        const iconButton = (iconName, title, onclick, cls = "") => el("button", {type: "button", class: `tr3-icon ${cls}`.trim(), title, "aria-label": `${title}: ${name}`, onclick}, icon(iconName));

        const tr = el("tr", {class: [due ? "due" : "", a.archived_at ? "archived" : "", selected.has(a.id) ? "picked" : ""].join(" ").trim() || null, "data-id": String(a.id)},
          el("td", {class: "tr3-pick"}, pick),
          el("td", {class: "tr3-job"},
            el("span", {class: a.status === "Interviewing" || a.status === "Offered" ? "tile tile-mark" : "tile", "aria-hidden": "true", text: name.trim().charAt(0).toUpperCase()}),
            el("span", {class: "tr3-job-words"},
              el("button", {type: "button", class: "tr3-title", translate: "no", onclick: () => openJob(a.job_id)}, a.position_title || "Unknown position"),
              el("span", {class: "tr3-company"},
                window.CompanyDrawer?.companyName(name) || el("span", {translate: "no", text: name}),
                el("button", {type: "button", class: "tr3-site", title: "Open the company's site", "aria-label": `Open ${name}'s site`, onclick: () => openSite(a.job_id)}, icon("external")),
                a.archived_at ? el("span", {class: "tr3-archived", text: "Archived"}) : null))),
          el("td", {}, stage, window.TrackerRejection?.chip(a, rejectionHooks())),
          el("td", {class: "num"}, applied.wrap),
          el("td", {class: "num tr3-next"}, next.wrap,
            due ? el("span", {class: "tr3-due-flag"}, a.next_step_date < today ? "Overdue" : "Due today") : null,
            a.next_step_date ? iconButton("calendar", "Add to calendar (.ics)", () => icsFor(a), "tr3-ics") : null),
          el("td", {class: "tr3-resume"}, el("span", {text: resumeLabel(a)}), pdf),
          el("td", {class: "tr3-notes-cell"}, notes),
          el("td", {class: "tr3-actions"},
            iconButton("clock", expanded.has(a.id) ? "Hide the activity history" : "Show the activity history", () => {
              if (expanded.has(a.id)) expanded.delete(a.id); else expanded.add(a.id);
              draw();
            }, expanded.has(a.id) ? "tr3-history-open" : ""),
            packetControls(a),
            iconButton("file", "Download application kit", async () => {
              say("Saving the application kit…");
              try {
                const result = await api.applications.exportKit(a.id);
                if (result?.saved) {
                  say(`Application kit saved to ${result.path}`);
                  eventCache.delete(a.id);
                } else say("Application kit not saved.");
              } catch (err) {
                say(err.message, true);
              }
            }, "tr3-kit"),
            el("button", {type: "button", class: "tr3-mini", title: "Edit or print the interview prep sheet", onclick: () => openPrepSheet(a)}, "Prep"),
            el("button", {type: "button", class: "tr3-mini", title: "Open this job in Tailor for resume, cover letter, and Q&A", onclick: () => window.App.ensure("tailor").then(() => window.Tailor?.open?.(a.job_id))}, "Tailor"),
            iconButton("archive", a.archived_at ? "Unarchive" : "Archive", async () => {
              try {
                await api.applications.bulkArchive([a.id], !a.archived_at);
                say(a.archived_at ? "Restored application." : "Archived application.");
                eventCache.delete(a.id);
                notifyAppsChanged();
                load();
              } catch (err) {
                say(err.message, true);
              }
            }),
            iconButton("trash", "Delete", async () => {
              const ok = await window.UI.ask(
                `Delete "${a.company_name || "Unknown"}, ${a.position_title || "Role"}" from your Tracker?`,
                {confirm: "Delete", danger: true, title: "Delete tracked application"}
              );
              if (!ok) return;
              try {
                await api.applications.delete(a.id);
                say("Deleted application.");
                notifyAppsChanged();
                load();
              } catch (err) {
                say(err.message, true);
              }
            }, "tr3-danger")));
        const why = window.TrackerRejection?.rows(a, rejectionHooks()) || [];
        return expanded.has(a.id) ? [tr, ...why, timelineRow(a)] : [tr, ...why];
      };

      // --- the activity timeline: an expandable row of timestamped events per application ---
      const EVENT_KINDS = {
        created: "Created", status: "Stage", notes: "Note", resume_attached: "Resume",
        pdf_exported: "PDF exported", email_suggestion: "From an email", next_step: "Next step", rejection_reason: "Why it stopped", archived: "Archived", restored: "Restored", calendar: "Calendar invite",
        kit_exported: "Application kit",
      };
      const EVENT_ICONS = {
        created: "bookmark", status: "chevron", notes: "pencil", resume_attached: "file",
        pdf_exported: "external", email_suggestion: "inbox", next_step: "calendar", rejection_reason: "pencil", archived: "archive", restored: "inbox", calendar: "calendar", kit_exported: "file",
      };

      //SQLite stamps are UTC without a zone marker; make that explicit so the clock math is right.
      const ago = stamp => {
        const text = String(stamp);
        const then = new Date(text.includes("T") ? text : text.replace(" ", "T") + "Z");
        if (Number.isNaN(then.getTime())) return text;
        const secs = Math.round((Date.now() - then.getTime()) / 1000);
        if (secs < 60) return "just now";
        if (secs < 3600) return `${Math.floor(secs / 60)} min ago`;
        if (secs < 86400) return `${Math.floor(secs / 3600)} hours ago`;
        if (secs < 7 * 86400) return `${Math.floor(secs / 86400)} days ago`;
        return then.toLocaleDateString();
      };

      const timelineRow = a => el("tr", {class: "tr3-timeline-row", "data-for": String(a.id)},
        el("td", {colspan: Object.keys(SORTS).length + 4}, window.Journey.card(a, api), portalFields(a), timelineBody(a)));

      //Rapid edits of the same kind within a minute collapse into one line: the newest detail wins
      //and a count pill shows how many events it stands for. Events arrive oldest first.
      const collapse = events => {
        const out = [];
        for (const ev of events) {
          const prev = out[out.length - 1];
          const gap = prev ? new Date(String(ev.created_at).replace(" ", "T") + "Z") - new Date(String(prev.created_at).replace(" ", "T") + "Z") : 0;
          if (prev && prev.kind === ev.kind && prev.batch_id === ev.batch_id && !Number.isNaN(gap) && gap <= 60000) {
            prev.detail = ev.detail || prev.detail;
            prev.count += 1;
          } else out.push({...ev, count: 1});
        }
        return out;
      };

      const timelineBody = a => {
        if (eventCache.has(a.id)) {
          const events = eventCache.get(a.id);
          if (typeof events === "string") return el("span", {class: "tr3-timeline-error", text: events});
          if (!events.length) return el("span", {text: "No history yet."});
          return el("ul", {class: "tr3-timeline"}, collapse(events).map(ev => el("li", {class: ev.batch_id ? "bulk" : ""},
            icon(EVENT_ICONS[ev.kind] || "clock", "icon tr3-ev-icon"),
            el("span", {class: "tr3-ev-kind", text: EVENT_KINDS[ev.kind] || ev.kind}),
            ev.detail ? (ev.kind === "rejection_reason"
              ? el("span", {class: "tr3-ev-detail", text: window.TrackerRejection?.eventDetail(ev.detail) || ev.detail})
              : el("span", {class: "tr3-ev-detail", translate: "no", text: ev.detail})) : null,
            ev.count > 1 ? el("span", {class: "tr3-ev-count", text: `+${ev.count - 1} more`}) : null,
            ev.batch_id ? el("span", {class: "tr3-ev-bulk", text: "bulk"}) : null,
            el("span", {class: "tr3-ev-time", text: ago(ev.created_at)}))));
        }
        if (!eventFetching.has(a.id)) {
          eventFetching.add(a.id);
          api.applications.events(a.id)
            .then(events => eventCache.set(a.id, events))
            .catch(err => eventCache.set(a.id, err.message || "Could not load the history."))
            .finally(() => { eventFetching.delete(a.id); draw(); });
        }
        return el("span", {class: "tr3-timeline-loading", text: "Loading history…"});
      };

      const drawBulk = () => {
        const n = rows.filter(a => selected.has(a.id)).length;
        bulkBar.hidden = n === 0;
        bulkCount.textContent = `${n} selected`;
      };

      const SORTS = {position_title: "Job", status: "Stage", date_applied: "Applied", next_step_date: "Next step"};
      const sortValue = (a, key) => key === "status" ? STAGES.indexOf(a.status) : (a[key] || "");
      const sorted = (list, today) => {
        if (!sortKey) return order(list, today);
        return [...list].sort((x, y) => {
          const vx = sortValue(x, sortKey), vy = sortValue(y, sortKey);
          //blank dates go last whichever way it is sorted
          if (vx === "" || vy === "") return vx === vy ? 0 : vx === "" ? 1 : -1;
          return (vx < vy ? -1 : vx > vy ? 1 : 0) * sortDir;
        });
      };

      const drawDue = today => {
        const dueRows = rows.filter(a => a.next_step_date && a.next_step_date <= today && !a.archived_at);
        dueStrip.hidden = dueRows.length === 0;
        if (!dueRows.length) return;
        fill(dueStrip,
          el("p", {class: "home3-kicker urgent", text: dueRows.length === 1 ? "1 step needs you" : `${dueRows.length} steps need you`}),
          el("ul", {class: "tr3-due-list"}, order(dueRows, today).map(a => el("li", {},
            el("button", {type: "button", class: "tr3-due-item", onclick: () => {
              const tr = table.querySelector(`tr[data-id="${a.id}"], .tr3-card[data-id="${a.id}"]`);
              if (!tr) return;
              tr.scrollIntoView({block: "center", behavior: window.UI.fullMotion() ? "smooth" : "auto"});
              play(tr, "flash", 1400);
            }}, el("span", {class: "tr3-due-what"}, el("b", {translate: "no", text: a.position_title || "Unknown position"}), el("span", {translate: "no", text: a.company_name || "Unknown company"})),
              el("span", {class: "tr3-due-flag", text: a.next_step_date < today ? "Overdue" : "Today"}))))));
      };

      // --- Response-rate analytics charts, inline SVG, no chart library ---
      const SVG_NS = "http://www.w3.org/2000/svg";
      const svg = (tag, attrs = {}, ...children) => {
        const node = document.createElementNS(SVG_NS, tag);
        for (const [key, value] of Object.entries(attrs)) {
          if (value === undefined || value === null || value === false) continue;
          if (key === "text") node.textContent = value;
          else node.setAttribute(key, value === true ? "" : value);
        }
        for (const child of children.flat(Infinity)) {
          if (child === null || child === undefined || child === false) continue;
          node.append(child instanceof Node ? child : document.createTextNode(String(child)));
        }
        return node;
      };

      const pct = rate => `${Math.round(rate * 100)}%`;

      //visible axis labels, not just hover titles: week labels under every bar/dot, and the
      //0% / 100% scale on the rate chart, so touch users see the same numbers
      const weekLabel = b => b.week.slice(5); // "2026-12-21" -> "12-21"
      const axisText = (x, y, text) => svg("text", {x, y, class: "tr3-axis", "text-anchor": "middle"}, text);

      //Week labels are about 27px wide at 10px, so short timelines get a wider step; longer ones
      //label every other week (and the last) so dates never run into each other.
      const weekGeometry = buckets => {
        const count = buckets.length;
        const step = count <= 4 ? 38 : 24;
        const every = count <= 6 ? 1 : 2;
        const labeled = i => i === count - 1 || i % every === 0;
        return {step, labeled};
      };

      //one bar per week; the tallest bar sets the scale, empty weeks still draw a baseline tick
      const weekBars = buckets => {
        const {step, labeled} = weekGeometry(buckets);
        const pad = 8, height = 82, base = height - 20, bar = 14;
        const width = Math.max(120, buckets.length * step + pad * 2);
        const max = Math.max(1, ...buckets.map(b => b.applied));
        return svg("svg", {viewBox: `0 0 ${width} ${height}`, class: "tr3-chart", role: "img",
          "aria-label": `Applications per week for ${buckets.length} weeks`},
          buckets.map((b, i) => {
            const h = Math.round((b.applied / max) * (base - 14));
            const x = pad + (i + 0.5) * step - bar / 2;
            return svg("g", {},
              svg("rect", {
                x, y: b.applied > 0 ? base - h : base - 2,
                width: bar, height: b.applied > 0 ? h : 2, rx: 3, class: "tr3-bar",
              }, svg("title", {text: `Week of ${b.week}: ${b.applied} applied, ${b.responded} responded`})),
              labeled(i) ? axisText(x + bar / 2, height - 6, weekLabel(b)) : null);
          }));
      };

      //solid line is the weekly response rate, dashed line the rolling four-week average
      const rateLine = buckets => {
        const {step, labeled} = weekGeometry(buckets);
        const pad = 34, height = 82, top = 14, base = height - 20;
        const width = Math.max(140, buckets.length * step + pad + 10);
        const pts = buckets.map((b, i) => ({
          x: pad + (i + 0.5) * step,
          y: base - b.response_rate * (base - top),
        }));
        const path = key => buckets.map((b, i) => {
          const y = key === "roll" && b.rolling_rate != null ? base - b.rolling_rate * (base - top) : pts[i].y;
          return `${i ? "L" : "M"}${pts[i].x.toFixed(1)},${y.toFixed(1)}`;
        }).join(" ");
        return svg("svg", {viewBox: `0 0 ${width} ${height}`, class: "tr3-chart", role: "img",
          "aria-label": "Response rate per week"},
          svg("path", {d: path("roll"), class: "tr3-roll-line", fill: "none", "stroke-width": "1.5", "stroke-dasharray": "4 3"}),
          svg("path", {d: path("rate"), class: "tr3-rate-line", fill: "none", "stroke-width": "2"}),
          buckets.map((b, i) => svg("g", {},
            svg("circle", {cx: pts[i].x, cy: pts[i].y, r: 3, class: "tr3-dot"},
              svg("title", {text: `Week of ${b.week}: ${b.responded} of ${b.applied} responded`
                + (b.rolling_rate != null ? `, 4-week average ${pct(b.rolling_rate)}` : "")})),
            labeled(i) ? axisText(pts[i].x, height - 6, weekLabel(b)) : null)),
          axisText(17, top + 3, "100%"), axisText(17, base + 3, "0%"));
      };

      //bar length is the response rate; the label carries the counts so small numbers never mislead
      const roleList = roles => {
        const max = Math.max(1, ...roles.map(r => r.applications));
        return el("div", {class: "tr3-roles"}, roles.map(r => el("div", {class: "tr3-role-row"},
          el("span", {class: "tr3-role-name", text: r.role}),
          el("span", {class: "tr3-role-bar"},
            el("span", {class: "tr3-role-fill", style: `width: ${Math.round((r.applications / max) * 100)}%`})),
          el("span", {class: "tr3-role-count", text: `${r.applications} · ${pct(r.response_rate)}`}))))
      };

      // response rate per resume version. A tailored copy is its own row so the two compare.
      const resumeName = r => r.tailored ? `${r.label} · tailored` : r.label;
      const resumeList = list => {
        const max = Math.max(1, ...list.map(r => r.applications));
        return el("div", {class: "tr3-roles tr3-resumes"}, list.map(r => el("div", {class: "tr3-role-row"},
          el("span", {class: "tr3-role-name", translate: "no", text: resumeName(r), title: resumeName(r)}),
          el("span", {class: "tr3-role-bar"},
            el("span", {class: "tr3-role-fill", style: `width: ${Math.round((r.applications / max) * 100)}%`})),
          el("span", {class: "tr3-role-count", text: `${r.applications} · ${pct(r.response_rate)}`}))));
      };

      //the accessible fallback: the same numbers as a real table
      const headerRow = labels => el("tr", {}, labels.map(label => el("th", {text: label})));
      const chartTable = (buckets, roles, resumes = [], speedRows = []) => el("details", {class: "tr3-chart-table"},
        el("summary", {text: "View as table"}),
        el("table", {},
          el("thead", {}, headerRow(["Week", "Applied", "Responded", "Rate"])),
          el("tbody", {}, buckets.map(b => el("tr", {},
            el("td", {text: b.week}),
            el("td", {text: String(b.applied)}),
            el("td", {text: String(b.responded)}),
            el("td", {text: pct(b.response_rate)}))))),
        roles.length ? el("table", {},
          el("thead", {}, headerRow(["Role", "Applications", "Responded", "Rate"])),
          el("tbody", {}, roles.map(r => el("tr", {},
            el("td", {text: r.role}),
            el("td", {text: String(r.applications)}),
            el("td", {text: String(r.responded)}),
            el("td", {text: pct(r.response_rate)}))))) : null,
        speedTable(speedRows),
        resumes.length ? el("table", {},
          el("thead", {}, headerRow(["Resume", "Applications", "Responded", "Rate"])),
          el("tbody", {}, resumes.map(r => el("tr", {},
            el("td", {translate: "no", text: resumeName(r)}),
            el("td", {text: String(r.applications)}),
            el("td", {text: String(r.responded)}),
            el("td", {text: pct(r.response_rate)}))))) : null);

      // response rate by days from the posting to the application. Bars show the rate, the
      //label carries the counts; the insight needs 10+ applications and a clearly leading bucket.
      const SPEED_LABELS = {"0": "Same day", "1-3": "1 to 3 days", "4-7": "4 to 7 days", "8-14": "8 to 14 days", "15+": "15 or more days"};
      const SPEED_INSIGHTS = {
        "0": "Your replies lean toward applications sent the same day the posting appeared.",
        "1-3": "Your replies lean toward applications sent within 1 to 3 days of the posting.",
        "4-7": "Your replies lean toward applications sent 4 to 7 days after the posting.",
        "8-14": "Your replies lean toward applications sent 8 to 14 days after the posting.",
        "15+": "Your replies lean toward applications sent 15 or more days after the posting.",
      };
      const speedInsight = speed => {
        const total = speed.reduce((n, b) => n + b.applications, 0);
        if (total < 10) return "Too few applications to call a pattern yet, so only the counts are shown.";
        const ranked = speed.filter(b => b.applications >= 3).sort((a, b) => b.response_rate - a.response_rate);
        if (ranked.length >= 2 && ranked[0].responded > 0 && ranked[0].response_rate - ranked[1].response_rate >= 0.15) {
          return SPEED_INSIGHTS[ranked[0].bucket];
        }
        return "No timing stands out yet, so the numbers are shown without a conclusion.";
      };
      const speedBlock = (speed, excluded) => {
        const max = Math.max(1, ...speed.map(b => b.applications));
        return el("div", {class: "tr3-chart-block"},
          el("h2", {class: "tr3-chart-title", text: "By speed to apply"}),
          el("div", {class: "tr3-roles"}, speed.map(b => el("div", {class: "tr3-role-row"},
            el("span", {class: "tr3-role-name", text: SPEED_LABELS[b.bucket] || b.bucket}),
            el("span", {class: "tr3-role-bar"},
              el("span", {class: "tr3-role-fill", style: `width: ${Math.round((b.applications / max) * 100)}%`})),
            el("span", {class: "tr3-role-count", text: `${b.applications} · ${pct(b.response_rate)}`})))),
          el("p", {class: "tr3-chart-note tr3-speed-insight", text: speedInsight(speed)}),
          el("p", {class: "tr3-chart-note", text: "Days are counted from when a search first saw the posting, or when you saved the job."}),
          excluded ? el("p", {class: "tr3-chart-note", text: excluded === 1
            ? "1 application left out: no applied date or posting date to compare."
            : `${excluded} applications left out: no applied date or posting date to compare.`}) : null);
      };
      const speedTable = speed => speed.length ? el("table", {class: "tr3-speed-table"},
        el("thead", {}, headerRow(["Applied after", "Applications", "Responded", "Rate"])),
        el("tbody", {}, speed.map(b => el("tr", {},
          el("td", {text: SPEED_LABELS[b.bucket] || b.bucket}),
          el("td", {text: String(b.applications)}),
          el("td", {text: String(b.responded)}),
          el("td", {text: pct(b.response_rate)}))))) : null;

      // where the jobs come from. Families are fixed words from the backend; a board's own
      //name never reaches the page. Brand names stay as they are; the generic ones translate.
      const SOURCE_NAMES = {
        greenhouse: "Greenhouse", lever: "Lever", ashby: "Ashby", workable: "Workable", smartrecruiters: "SmartRecruiters",
        recruitee: "Recruitee", personio: "Personio", bamboohr: "BambooHR", icims: "iCIMS",
        feeds: "Job feeds", catalog: "Catalog", community: "Community", pasted: "Pasted or manual", other: "Other sources",
      };
      const sourceName = key => SOURCE_NAMES[key] || SOURCE_NAMES.other;
      const fitText = b => b.avg_fit == null ? "no fit yet" : `${Math.round(b.avg_fit)}% fit`;

      //a plain line only when one source clearly leads: at least 10 applications there, and a reply
      //rate 15 points above the other sources pooled (which need 5 applications to compare against)
      const sourceLead = sources => {
        const pool = list => list.reduce((acc, b) => ({applied: acc.applied + b.applied, responded: acc.responded + b.responded}),
          {applied: 0, responded: 0});
        let best = null;
        for (const b of sources) {
          if (b.applied < 10) continue;
          const rest = pool(sources.filter(o => o !== b));
          if (rest.applied < 5) continue;
          const restRate = rest.responded / rest.applied;
          if (b.response_rate - restRate >= 0.15 && (!best || b.response_rate > best.b.response_rate)) best = {b, restRate};
        }
        return best;
      };

      const sourceBlock = sources => {
        const lead = sourceLead(sources);
        return el("div", {class: "tr3-chart-block tr3-sources"},
          el("h2", {class: "tr3-chart-title", text: "Where your jobs come from"}),
          el("div", {class: "tr3-roles"}, sources.map(b => el("div", {class: "tr3-source-row" + (b.small_sample ? " is-small" : "")},
            el("span", {class: "tr3-role-name tr3-source-name", text: sourceName(b.source)}),
            el("span", {class: "tr3-role-bar"},
              el("span", {class: "tr3-role-fill", style: `width: ${Math.round(b.response_rate * 100)}%`})),
            el("span", {class: "tr3-role-count"},
              el("span", {text: b.jobs === 1 ? "1 job" : `${b.jobs} jobs`}), " · ",
              el("span", {text: fitText(b)}), " · ",
              el("span", {text: `${b.applied} applied`}), " · ",
              el("span", {text: `${pct(b.response_rate)} replied`}),
              b.small_sample && b.applied > 0 ? el("span", {class: "tr3-source-small"}, " · ", el("span", {text: "small sample"})) : null)))),
          lead ? el("p", {class: "tr3-chart-note tr3-source-lead",
            text: `${sourceName(lead.b.source)} leads: ${pct(lead.b.response_rate)} of ${lead.b.applied} applications got a reply, against ${pct(lead.restRate)} elsewhere.`}) : null,
          el("p", {class: "tr3-chart-note", text: "Average fit counts saved jobs that list required skills. Rates under 5 applications are a small sample."}));
      };

      const sourceTable = sources => el("table", {class: "tr3-source-table"},
        el("thead", {}, headerRow(["Source", "Jobs saved", "Avg fit", "Applied", "Responded", "Rate", "Offers"])),
        el("tbody", {}, sources.map(b => el("tr", {},
          el("td", {text: sourceName(b.source)}),
          el("td", {text: String(b.jobs)}),
          el("td", {text: b.avg_fit == null ? "–" : `${Math.round(b.avg_fit)}%`}),
          el("td", {text: String(b.applied)}),
          el("td", {text: String(b.responded)}),
          el("td", {text: b.applied ? pct(b.response_rate) : "–"}),
          el("td", {text: String(b.offers)})))));

      const drawCharts = () => {
        const timeline = statsData?.timeline || [];
        const roles = statsData?.by_role || [];
        const speed = statsData?.by_speed || [];
        const resumes = statsData?.by_resume || [];
        //worth showing once there is something to compare: two versions, or a resume next to "none recorded"
        const showResumes = resumes.length > 1;
        const sources = statsData?.by_source || [];
        if (!rows.length || !timeline.length) {
          statsCharts.hidden = true;
          statsCharts.replaceChildren();
          return;
        }
        const ttr = statsData.time_to_response || {avg_days: 0, count: 0};
        statsCharts.hidden = false;
        fill(statsCharts,
          el("div", {class: "tr3-chart-block"},
            el("h2", {class: "tr3-chart-title", text: "Applications per week"}), weekBars(timeline)),
          el("div", {class: "tr3-chart-block"},
            el("h2", {class: "tr3-chart-title", text: "Response rate per week"}), rateLine(timeline)),
          roles.length ? el("div", {class: "tr3-chart-block"},
            el("h2", {class: "tr3-chart-title", text: "By role"}), roleList(roles)) : null,
          showResumes ? el("div", {class: "tr3-chart-block"},
            el("h2", {class: "tr3-chart-title", text: "By resume version"}), resumeList(resumes),
            resumes.some(r => r.applications < 5)
              ? el("p", {class: "tr3-chart-note", text: "Rates on fewer than 5 applications move a lot with each reply."}) : null) : null,
          speed.length ? speedBlock(speed, statsData.speed_basis?.excluded || 0) : null,
          sources.length ? sourceBlock(sources) : null,
          el("p", {class: "tr3-chart-note", text: ttr.count
            ? `Average ${ttr.avg_days} days from applying to first response`
            : "First-response timing needs stage moves recorded in the history"}),
          chartTable(timeline, roles, showResumes ? resumes : [], speed),
          sources.length ? el("details", {class: "tr3-source-details"}, el("summary", {text: "View sources as table"}), sourceTable(sources)) : null);
      };

      const drawStats = () => {
        const countStage = name => rows.filter(a => a.status === name).length;
        const today = localToday();
        const needs = rows.filter(a => a.next_step_date && a.next_step_date <= today && !a.archived_at).length;
        //each part is its own text, so each one matches its translation
        summary.replaceChildren(
          el("b", {text: rows.length === 1 ? "1 tracked" : `${rows.length} tracked`}),
          " · ", el("span", {text: needs === 1 ? "1 thing needs you today" : `${needs} need you today`}),
          " · ", el("span", {text: `${countStage("Applied")} applied`}),
          " · ", el("span", {text: `${countStage("Interviewing")} interviewing`}),
          " · ", el("span", {text: countStage("Offered") === 1 ? "1 offer" : `${countStage("Offered")} offers`}));
        summary.hidden = !rows.length;
        const gaps = topSkillGaps.slice(0, 4);
        gapsLine.hidden = !rows.length; //keeps its room once there are rows, so the page does not move when it fills
        gapsLine.style.visibility = gaps.length ? "" : "hidden"; //no heading with nothing after it
        gapsLine.replaceChildren(el("span", {text: "Skills these jobs ask for that your resume lacks:"}), " ",
          ...gaps.map(g => el("span", {class: "tag", translate: "no", text: `${window.UI?.skillLabel?.(g.skill) || g.skill} ${g.count}`})));
        drawCharts();
        whySection.replaceChildren(window.TrackerRejection?.block(statsData?.by_rejection_reason) || "");
        whySection.hidden = !whySection.childNodes.length || !rows.length;
      };

      // --- The stage board. One column per stage; moving a card goes through the same
      // save() path as the table's stage select, so the activity log, notifications and the
      // server's validation are identical. Drag with the mouse, or focus a card and use the
      // "Move to…" menu or Shift + Left/Right. All text is set with textContent. ---
      let dragId = null;      //the application being dragged
      let boardFocusId = null; //after a keyboard move, the card to put focus back on
      let boardPopId = null;   //the card that just moved, for a short pop

      const displayName = a => a.company_name || "Unknown company";

      //the same update path as the table's stage select: one PUT, the old stage stays on failure
      const moveStage = async (a, stage, {refocus = false} = {}) => {
        if (!a || a.status === stage || !STAGES.includes(stage)) return false;
        const updated = await save(a, "status", stage, () => {});
        if (!updated) return false;
        if (refocus) boardFocusId = a.id;
        boardPopId = a.id;
        draw();
        say(`Moved ${displayName(a)} to ${updated.status}.`);
        notifyAppsChanged();
        return true;
      };

      const cardBodies = list => [...list.querySelectorAll(".tr3-card-body")];

      const boardKeys = (event, a, cols) => {
        if (event.target !== event.currentTarget) return; //keys inside the card's own controls stay theirs
        const body = event.currentTarget;
        const col = body.closest(".tr3-col");
        const here = cardBodies(col);
        const at = here.indexOf(body);
        const stageAt = cols.indexOf(a.status);
        const focusBody = node => { if (node) { node.focus(); return true; } return false; };
        switch (event.key) {
          case "ArrowDown": if (focusBody(here[at + 1])) event.preventDefault(); break;
          case "ArrowUp": if (focusBody(here[at - 1])) event.preventDefault(); break;
          case "ArrowLeft":
          case "ArrowRight": {
            const step = event.key === "ArrowRight" ? 1 : -1;
            if (event.shiftKey) {
              event.preventDefault();
              const target = cols[stageAt + step];
              if (target) moveStage(a, target, {refocus: true});
              break;
            }
            //plain arrows hop to the nearest column that has a card, at the same height where possible
            const columns = [...body.closest(".tr3-board").querySelectorAll(".tr3-col")];
            for (let i = columns.indexOf(col) + step; i >= 0 && i < columns.length; i += step) {
              const there = cardBodies(columns[i]);
              if (there.length) { event.preventDefault(); there[Math.min(at, there.length - 1)].focus(); break; }
            }
            break;
          }
          case "Enter": event.preventDefault(); openJob(a.job_id); break;
        }
      };

      const boardCard = (a, today, cols) => {
        const name = displayName(a);
        const title = a.position_title || "Unknown position";
        const due = a.next_step_date && a.next_step_date <= today;
        const move = el("select", {class: "jl3-move tr3-card-move", "aria-label": `Move ${name} to…`},
          el("option", {value: "", text: "Move to…"}),
          STAGES.filter(s => s !== a.status).map(s => el("option", {value: s, text: s})));
        move.addEventListener("change", () => {
          const value = move.value;
          move.value = "";
          if (value) moveStage(a, value, {refocus: true});
        });
        const body = el("div", {class: "tr3-card-body", role: "group", tabindex: "0", "aria-label": `${name}, ${title}`},
          el("span", {class: "tr3-card-company", translate: "no", text: name}),
          el("span", {class: "tr3-card-title", translate: "no", text: title}),
          a.next_step_date || a.archived_at ? el("span", {class: "tr3-card-meta"},
            a.next_step_date ? el("span", {class: "tr3-card-next num", text: `Next step ${a.next_step_date}`}) : null,
            due ? el("span", {class: "tr3-due-flag", text: a.next_step_date < today ? "Overdue" : "Due today"}) : null,
            a.archived_at ? el("span", {class: "tr3-archived", text: "Archived"}) : null) : null,
          el("span", {class: "tr3-card-actions"},
            el("button", {type: "button", class: "tr3-mini", "aria-label": `Open application: ${name}`, onclick: () => openJob(a.job_id)}, "Open application"),
            move));
        body.addEventListener("keydown", event => boardKeys(event, a, cols));
        const li = el("li", {class: ["tr3-card", due ? "due" : "", a.archived_at ? "archived" : ""].join(" ").trim(), "data-id": String(a.id), draggable: "true"}, body);
        li.addEventListener("dragstart", event => {
          dragId = a.id;
          event.dataTransfer.effectAllowed = "move";
          event.dataTransfer.setData("text/plain", String(a.id));
          li.classList.add("dragging");
        });
        li.addEventListener("dragend", () => {
          dragId = null;
          li.classList.remove("dragging");
          table.querySelectorAll(".tr3-col.drop-target").forEach(c => c.classList.remove("drop-target"));
        });
        return li;
      };

      const boardColumn = (stage, list, today, cols) => {
        const heading = el("h2", {class: "tr3-col-title"},
          el("span", {class: "tr3-dot", "aria-hidden": "true"}), stage, el("span", {class: "tr3-col-count num", text: String(list.length)}));
        const items = el("ul", {class: "tr3-col-list", "aria-label": stage}, order(list, today).map(a => boardCard(a, today, cols)));
        const col = el("section", {class: "tr3-col", "data-stage": stage}, heading, items,
          list.length ? null : el("p", {class: "tr3-col-empty", text: "No applications"}));
        col.addEventListener("dragover", event => {
          if (dragId === null) return;
          event.preventDefault();
          event.dataTransfer.dropEffect = "move";
          col.classList.add("drop-target");
        });
        col.addEventListener("dragleave", event => {
          if (!col.contains(event.relatedTarget)) col.classList.remove("drop-target");
        });
        col.addEventListener("drop", event => {
          event.preventDefault();
          col.classList.remove("drop-target");
          const id = Number(event.dataTransfer.getData("text/plain")) || dragId;
          dragId = null;
          moveStage(rows.find(a => a.id === id), stage);
        });
        return col;
      };

      const drawBoard = (shown, today) => {
        const cols = STAGES.filter(s => !statuses.size || statuses.has(s)); //the stage chips narrow the columns
        fill(table,
          el("p", {class: "hint tr3-board-hint", text: "Drag a card to another column, or focus a card and use Move to…. Shift + Left or Right also moves the focused card."}),
          el("div", {class: "tr3-board", role: "group", "aria-label": "Applications by stage"},
            cols.map(stage => boardColumn(stage, shown.filter(a => a.status === stage), today, cols))));
        const card = id => table.querySelector(`.tr3-card[data-id="${id}"]`);
        if (boardPopId !== null) {
          play(card(boardPopId), "pop", 500);
          boardPopId = null;
        }
        if (boardFocusId !== null) {
          card(boardFocusId)?.querySelector(".tr3-card-body")?.focus();
          boardFocusId = null;
        }
        const focus = window.Tracker.focusId;
        if (focus) {
          window.Tracker.focusId = null;
          const target = card(Number(focus));
          if (target) {
            target.classList.add("focused");
            target.scrollIntoView({block: "center"});
          }
        }
      };

      const draw = () => {
        const today = localToday();
        if (!rows.length && statuses.size) {
          statuses.clear();
          stageChips.forEach(chip => chip.setAttribute("aria-pressed", "false"));
        }
        const shown = statuses.size ? rows.filter(a => statuses.has(a.status)) : rows;
        drawBulk();
        groupButton.hidden = view === "board";
        if (view === "board") bulkBar.hidden = true; //selection belongs to the table
        drawDue(today);
        drawStats();
        for (const chip of stageChips) {
          const n = rows.filter(a => a.status === chip.dataset.stage).length;
          chip.querySelector(".stage-count").textContent = n ? String(n) : "";
        }
        if (!rows.length) {
          const searching = search.value.trim();
          const go = scope === "only" || searching ? null
            : el("button", {type: "button", class: "btn btn-primary", onclick: () => window.App.go("list")}, "Open your jobs");
          fill(table, el("div", {class: "tr3-empty"}, pico("33-empty-tracker.png"),
            el("h2", {text: scope === "only" ? "No archived applications" : searching ? "No applications match your search" : "Nothing tracked yet"}),
            el("p", {text: scope === "only"
              ? "Archived applications are hidden from Active, but nothing is deleted. Unarchive them to bring them back."
              : searching ? "Try another search or view."
              : "Track a job from its listing, or from a tailored resume, and its next step shows up here."}),
            go));
          play(table, "enter", 500);
          return;
        }
        if (!shown.length) {
          fill(table, el("p", {class: "jl3-none ink-2", text: "No applications in the chosen stages."}));
          return;
        }
        if (view === "board") { drawBoard(shown, today); return; }
        const all = el("input", {type: "checkbox", class: "jl3-check", "aria-label": "Select all shown", checked: shown.every(a => selected.has(a.id)),
          onchange: event => { shown.forEach(a => event.target.checked ? selected.add(a.id) : selected.delete(a.id)); draw(); }});
        const head = (key, label) => el("th", {scope: "col", "aria-sort": sortKey === key ? (sortDir === 1 ? "ascending" : "descending") : "none"},
          el("button", {type: "button", class: "sort-button", onclick: () => {
            if (sortKey === key && sortDir === -1) sortKey = null;
            else if (sortKey === key) sortDir = -1;
            else { sortKey = key; sortDir = 1; }
            draw();
          }}, label, el("span", {class: "sort-arrow", "aria-hidden": "true", text: sortKey === key ? (sortDir === 1 ? "\u2191" : "\u2193") : ""})));
        const list = sorted(shown, today);
        const body = el("tbody", {}, grouped
          ? window.RoleFamily.group(list).flatMap(([family, items]) => [
            el("tr", {class: "tr3-group-row"}, el("th", {scope: "colgroup", colspan: Object.keys(SORTS).length + 4},
              el("span", {text: family}), " ", el("span", {class: "num ink-2", text: String(items.length)}))),
            ...items.flatMap(a => row(a, today)),
          ])
          : list.map(a => row(a, today)));
        fill(table, el("table", {class: "tr3-table"},
          el("thead", {}, el("tr", {}, el("th", {scope: "col"}, all),
            Object.entries(SORTS).map(([key, label]) => head(key, label)),
            el("th", {scope: "col", class: "tr3-resume", text: "Resume"}), el("th", {scope: "col", text: "Notes"}), el("th", {scope: "col"}, el("span", {class: "visually-hidden", text: "Actions"})))),
          body));
        if (!draw.seen) { draw.seen = true; stagger(body, 24, 14); }

        const focus = window.Tracker.focusId;
        if (focus) {
          window.Tracker.focusId = null;
          const tr = table.querySelector(`tr[data-id="${Number(focus)}"]`);
          if (tr) {
            tr.classList.add("focused");
            tr.scrollIntoView({block: "center"});
          }
        }
      };

      //the labels for the Resume column: saved versions in one call, each tailored resume once
      const loadNames = async list => {
        if (!versionNames.size && list.some(a => a.base_resume_id && !a.tailored_resume_id)) {
          try {
            versionNames = new Map((await api.resumes.list()).map(v => [v.id, v.version_label]));
          } catch { /* the column says "Saved version" */ }
        }
        const missing = [...new Set(list.map(a => a.tailored_resume_id).filter(id => id && !tailoredNames.has(id)))];
        await Promise.all(missing.map(async id => {
          try {
            const t = await api.tailored.get(id);
            tailoredNames.set(id, `Tailored, ${new Date(t.created_at).toLocaleDateString()}`);
          } catch {
            tailoredNames.set(id, "Tailored resume");
          }
        }));
      };

      //the stats again, after an edit that changes them (a stage move, a reason)
      const refreshStats = () => {
        if (!rows.length || !window.api?.applications?.stats) return;
        const mine = loadSeq;
        api.applications.stats().then(st => {
          if (mine !== loadSeq) return;
          statsData = st || null;
          topSkillGaps = (st?.top_missing_skills || []).slice(0, 4);
          drawStats();
        }).catch(() => {});
      };

      const load = async () => {
        const mine = ++loadSeq;
        try {
          //a focused row may be archived, so it is looked for in every scope
          if (window.Tracker.focusId && scope === "") {
            const focused = await api.applications.get(window.Tracker.focusId).catch(() => null);
            if (focused?.archived_at) {
              scope = "include";
              scopeButtons.forEach((b, i) => b.setAttribute("aria-checked", String(SCOPES[i][0] === scope)));
            }
          }
          const list = await api.applications.list({q: search.value.trim(), archived: scope});
          await loadNames(list);
          if (mine !== loadSeq) return;
          rows = list;
          if (!rows.length) { topSkillGaps = []; statsData = null; }
          for (const id of [...selected]) if (!rows.some(a => a.id === id)) selected.delete(id);
          draw();
          if (rows.length && window.api?.applications?.stats) {
            api.applications.stats().then(st => {
              if (mine !== loadSeq) return;
              statsData = st || null;
              topSkillGaps = (st?.top_missing_skills || []).slice(0, 4);
              drawStats();
            }).catch(() => {
              if (mine !== loadSeq) return;
              statsData = null;
              topSkillGaps = [];
              drawStats();
            });
          }
        } catch (err) {
          if (mine !== loadSeq) return;
          say(err.message, true);
        }
      };

      const onDataChange = event => {
        if (event?.detail?.source === "tracker") return;
        topSkillGaps = [];
        statsData = null;
        versionNames.clear();
        tailoredNames.clear();
        if (!container.hidden) {
          load();
        } else {
          rows = [];
          selected.clear();
          draw();
        }
      };
      window.addEventListener("fistbump:jobs", onDataChange);
      window.addEventListener("fistbump:applications", onDataChange);
      window.addEventListener("fistbump:storage-cleaned", onDataChange);
      window.addEventListener("fistbump:versions", onDataChange);

      //File > Export Applications as CSV: what is shown, once it has loaded
      window.Tracker.exportCsv = async () => { await load(); exportCsvButton.click(); };
      //rows are sketched until the first load arrives, so the sheet does not grow from nothing
      fill(table, [0, 1, 2].map(() => el("div", {class: "tr3-skel", "aria-hidden": "true"})));
      load();
      return load; //drawn again whenever the view is shown
    },
  };
})();

// The auto-shortlist rule for one scheduled search: set it, preview it against the latest check, and review what it added.
window.SearchShortlist = {
  build(searchId, hasSchedule) {
    const {el} = window.ResumeBuilder;
    const request = window.FistBumpAPI.request;
    const api = window.api.savedSearches;
    const section = el("details", {class: "shortlist-rule"}, el("summary", {text: "Auto-shortlist"}));
    if (!hasSchedule) {
      section.append(el("p", {class: "hint", text: "Save a schedule first, then choose which new jobs to shortlist."}));
      return {element: section, refreshEntries() {}};
    }

    const enabled = el("input", {type: "checkbox", id: `shortlist-on-${searchId}`});
    const pay = el("input", {type: "number", min: "0", step: "1000", inputmode: "numeric", "aria-label": "Minimum yearly pay"});
    const fit = el("input", {type: "number", min: "0", max: "100", step: "1", inputmode: "numeric", "aria-label": "Minimum resume fit percent"});
    const semanticFit = el("input", {type: "number", min: "0", max: "100", step: "1", inputmode: "numeric", "aria-label": "Minimum semantic match percent"});
    const select = (label, options) => el("select", {"aria-label": label}, options.map(([value, text]) => el("option", {value, text})));
    const mode = select("Work arrangement", [["", "Any arrangement"], ["Remote", "Remote"], ["Hybrid", "Hybrid"], ["On-site", "On-site"]]);
    const clearance = select("Clearance", [["", "Any clearance"], ["none", "No clearance required"], ["public_trust", "Public Trust"],
      ["secret", "Secret"], ["top_secret", "Top Secret"], ["ts_sci", "TS/SCI"]]);
    const status = el("p", {role: "status", class: "hint"});
    const previewList = el("ul", {class: "shortlist-list"});
    const entryList = el("ul", {class: "shortlist-list"});
    const field = (label, control) => el("label", {class: "shortlist-field"}, el("span", {text: label}), control);

    const read = () => ({
      minimum_pay: Math.max(0, Math.round(Number(pay.value) || 0)),
      minimum_fit: Math.min(100, Math.max(0, Math.round(Number(fit.value) || 0))),
      minimum_semantic_fit: Math.min(100, Math.max(0, Math.round(Number(semanticFit.value) || 0))),
      work_mode: mode.value, clearance: clearance.value,
    });
    // The semantic threshold needs an embedding model: without one the server rejects the rule,
    // so the field is disabled until a model is installed.
    let embedReady = false;
    const sync = () => { for (const control of [pay, fit, mode, clearance]) control.disabled = !enabled.checked; semanticFit.disabled = !enabled.checked || !embedReady; };
    enabled.addEventListener("change", sync);

    const save = el("button", {type: "button", class: "primary", onclick: async () => {
      save.disabled = true;
      try {
        await request(() => api.shortlistRule(searchId, enabled.checked ? read() : null));
        status.textContent = enabled.checked ? "Rule saved. It applies to the next check." : "Auto-shortlist is off.";
      } catch (error) {
        status.textContent = error.message;
      } finally {
        save.disabled = false;
      }
    }}, "Save rule");
    const preview = el("button", {type: "button", onclick: async () => {
      preview.disabled = true;
      try {
        const result = await request(() => api.shortlistPreview(searchId, read()));
        previewList.replaceChildren(...(result.additions || []).map(posting =>
          el("li", {text: [posting.position_title, posting.company_name].filter(Boolean).join(" · ")})));
        status.textContent = result.has_results
          ? `${result.additions.length} of ${result.seen} jobs in the latest check would be shortlisted.${result.partial ? " Coverage was partial." : ""}`
          : "Run a check first to preview this rule.";
      } catch (error) {
        status.textContent = error.message;
      } finally {
        preview.disabled = false;
      }
    }}, "Preview on latest check");

    const refreshEntries = async () => {
      try {
        const {rule, entries} = await request(() => api.shortlist(searchId));
        if (rule && document.activeElement?.closest?.(".shortlist-rule") !== section) {
          enabled.checked = true;
          pay.value = rule.minimum_pay || "";
          fit.value = rule.minimum_fit || "";
          semanticFit.value = rule.minimum_semantic_fit || "";
          mode.value = rule.work_mode || "";
          clearance.value = rule.clearance || "";
        }
        sync();
        section.querySelector("summary").textContent = entries?.length ? `Auto-shortlist (${entries.length})` : "Auto-shortlist";
        entryList.replaceChildren(...(entries || []).map(entry => {
          const label = [entry.posting.position_title, entry.posting.company_name].filter(Boolean).join(" · ");
          const toggle = el("button", {type: "button", "aria-label": `${entry.dismissed ? "Restore" : "Remove"} ${label}`,
            onclick: async () => {
              toggle.disabled = true;
              try {
                await request(() => api.shortlistDismiss(searchId, entry.posting.identity, !entry.dismissed));
                await refreshEntries();
              } catch (error) {
                status.textContent = error.message;
                toggle.disabled = false;
              }
            }}, entry.dismissed ? "Restore" : "Remove");
          return el("li", {class: entry.dismissed ? "dismissed" : ""},
            el("span", {text: label}),
            entry.matched_by ? el("span", {class: "hint", text: `matched ${entry.matched_by}`}) : null,
            toggle);
        }));
      } catch (error) {
        status.textContent = error.message;
      }
    };

    section.append(
      el("p", {class: "hint", text: "Shortlist new jobs that meet every requirement you set."}),
      el("label", {class: "check", for: enabled.id}, enabled, " Shortlist matching new jobs"),
      el("div", {class: "shortlist-grid"}, field("Minimum yearly pay", pay), field("Minimum fit %", fit),
        field("Minimum semantic %", semanticFit), field("Work arrangement", mode), field("Clearance", clearance)),
      el("p", {class: "hint", text: "The semantic minimum compares each job to your search on this computer and needs an embedding model (Settings → AI)."}),
      el("div", {class: "ask-actions"}, preview, save), status, previewList, entryList);
    // Enable the semantic field once an embedding model is installed.
    window.api.models?.list?.().then(models => {
      embedReady = (models || []).some(m => m.role === "embedding" && m.installed);
      sync();
    }).catch(() => { embedReady = false; sync(); });
    sync();
    refreshEntries();
    return {element: section, refreshEntries};
  },
};

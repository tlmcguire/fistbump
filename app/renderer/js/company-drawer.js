// Item 25: the company drawer. One click from a search result, a saved job or a
// tracker row opens everything Fistbump knows about a company: its identity (logo,
// site, ATS sources), the boards known for it, the user's own history with it, and
// a user-initiated live search of its open roles. Live fetching is never automatic:
// the open-roles button runs the existing search pipeline, so fit, rating and
// rate-limit handling stay exactly as they are everywhere else.
window.CompanyDrawer = (() => {
  // A company name that opens the drawer. It renders as a span with role="link" so it can
  // sit inside the buttons that open a posting without nesting interactive elements; its own
  // click handler stops the event before the posting opens. Keyboard: Enter or Space.
  const companyName = (name, extra = {}) => {
    const {el} = window.DomHelpers;
    const company = String(name || "").trim();
    if (!company) return null;
    const {class: cls, ...rest} = extra;
    const node = el("span", {
      class: cls ? `company-link ${cls}` : "company-link",
      role: "link",
      tabindex: "0",
      translate: "no",
      title: `Company history and open roles for ${company}`,
      text: company,
      ...rest,
    });
    const openDrawer = event => { event.stopPropagation(); open(company); };
    node.addEventListener("click", openDrawer);
    node.addEventListener("keydown", event => {
      if (event.key === "Enter" || event.key === " ") { event.preventDefault(); openDrawer(event); }
    });
    return node;
  };

  const open = async (name) => {
    const {el, fill} = window.DomHelpers;
    const company = String(name || "").trim();
    if (!company) return;
    const dialog = el("dialog", {class: "ask company-drawer", "aria-label": `Company: ${company}`});
    const body = el("div", {class: "company-drawer-body", role: "status", text: "Looking up the company…"});
    dialog.append(body);
    dialog.addEventListener("close", () => dialog.remove(), {once: true});
    document.body.append(dialog);
    dialog.showModal();

    const close = () => dialog.close();
    const logoTile = (site, board) => {
      const tile = el("span", {class: "company-drawer-logo", "aria-hidden": "true"});
      const letter = el("span", {text: company.trim().charAt(0).toUpperCase() || "?"});
      let hue = 0;
      for (const ch of company) hue = (hue * 31 + ch.charCodeAt(0)) % 360;
      tile.style.backgroundColor = `hsl(${hue} 45% 40%)`;
      tile.append(letter);
      window.FistBumpAPI.logo(site || "", board || "").then(url => {
        if (!url || !dialog.open) return;
        const image = el("img", {src: url, alt: ""});
        tile.style.backgroundColor = "white";
        fill(tile, image);
      }).catch(() => {});
      return tile;
    };

    const findOpenRoles = () => {
      close();
      // The jobs view may not be mounted yet (the drawer opens from the tracker too).
      Promise.resolve(window.App?.ensure("jobs")).then(() => {
        window.JobParser?.runSearch({"search-company": company});
      });
    };

    const historyBlock = (history) => {
      const jobs = history.jobs || [];
      const apps = history.dossierShown ? [] : history.applications || []; //the dossier above lists the applications
      if (!jobs.length && !apps.length && !history.dossierShown) {
        return el("p", {class: "ink-2 company-drawer-empty",
          text: "No saved jobs or applications for this company yet."});
      }
      const section = el("section", {class: "company-drawer-section", "aria-label": "Your history"});
      section.append(el("h3", {text: "Your history"}));
      if (jobs.length) {
        section.append(el("h4", {text: `Saved jobs (${jobs.length})`}),
          el("ul", {class: "company-drawer-list"}, jobs.map(job => el("li", {},
            el("span", {translate: "no", text: job.position_title || "Untitled job"}),
            el("span", {class: "ink-2", text: [job.location, job.work_mode].filter(Boolean).join(" · ")}),
            job.archived_at ? el("span", {class: "company-drawer-archived", text: "Archived"}) : null,
            el("span", {class: "ink-2 company-drawer-date", text: String(job.searched_at || job.created_at || "").slice(0, 10)})))))
      ;
      }
      if (apps.length) {
        section.append(el("h4", {text: `Applications (${apps.length})`}),
          el("ul", {class: "company-drawer-list"}, apps.map(app => el("li", {},
            el("span", {translate: "no", text: app.position_title || "Untitled role"}),
            el("span", {class: "company-drawer-stage", text: app.status || "Saved"}),
            app.date_applied ? el("span", {class: "ink-2 company-drawer-date", text: String(app.date_applied).slice(0, 10)}) : null,
            app.archived_at ? el("span", {class: "company-drawer-archived", text: "Archived"}) : null))));
      }
      return section;
    };

    //Item 50: everything Fistbump holds about this company, from local data only: every application with its
    //stage and stage moves, the notes, and the reflections written after interviews.
    const dossierBlock = dossier => {
      const apps = dossier?.applications || [];
      const notes = dossier?.reflections || [];
      if (!apps.length && !notes.length && !dossier?.watched) return null;
      const day = value => String(value || "").slice(0, 10);
      const openJob = jobId => { close(); window.JobPage?.open(jobId); };
      const s = dossier.summary || {};
      const parts = [
        `${s.applications || 0} ${s.applications === 1 ? "application" : "applications"}`,
        s.interviewing ? `${s.interviewing} interviewing` : "", s.offered ? `${s.offered} offered` : "",
        s.rejected ? `${s.rejected} not moving forward` : "",
        notes.length ? `${notes.length} ${notes.length === 1 ? "reflection" : "reflections"}` : "",
      ].filter(Boolean);
      const section = el("section", {class: "company-drawer-section company-dossier", "aria-label": "Dossier"});
      section.append(el("h3", {text: "Dossier"}),
        el("p", {class: "ink-2", text: `${parts.join(" · ")}${dossier.watched ? " · On your watchlist" : ""}`}));
      for (const a of apps) {
        section.append(el("div", {class: "company-dossier-app"},
          el("div", {class: "company-dossier-line"},
            el("button", {type: "button", class: "company-dossier-open", translate: "no", onclick: () => openJob(a.job_id), text: a.position_title || "Untitled role"}),
            el("span", {class: "company-drawer-stage", text: a.status || "Saved"}),
            a.archived ? el("span", {class: "company-drawer-archived", text: "Archived"}) : null,
            a.next_step_date ? el("span", {class: "ink-2 company-drawer-date", text: `Next step ${day(a.next_step_date)}`}) : null),
          (a.moves || []).length ? el("ol", {class: "company-dossier-moves ink-2"}, a.moves.map(m =>
            el("li", {text: `${day(m.created_at)} · ${m.detail || "Stage changed"}`}))) : null,
          a.notes ? el("p", {class: "ink-2 company-dossier-notes", text: a.notes.length > 200 ? `${a.notes.slice(0, 200)}…` : a.notes}) : null));
      }
      if (notes.length) {
        section.append(el("h4", {text: "After your interviews"}), el("ul", {class: "company-drawer-list"}, notes.map(n =>
          el("li", {},
            el("span", {translate: "no", text: `${n.event_title || "Interview"} · ${day(n.event_at)}`}),
            n.rating ? el("span", {class: "company-drawer-stage", text: `${n.rating}/5`}) : null,
            n.study ? el("span", {class: "ink-2", text: `Study: ${n.study}`}) : null,
            el("button", {type: "button", class: "company-dossier-open", onclick: () => { const a = apps.find(x => x.id === n.application_id); if (a) openJob(a.job_id); }, text: "Open job"})))));
      }
      return section;
    };

    let overview;
    try {
      overview = await window.FistBumpAPI.companies.overview(company);
    } catch (error) {
      fill(body, el("h2", {text: company}),
        el("p", {class: "company-drawer-error", text: error.message || "Could not look up this company."}),
        el("div", {class: "ask-actions"}, el("button", {type: "button", onclick: close}, "Close")));
      return;
    }
    if (!dialog.open) return; //closed while the lookup was in flight

    const boards = overview.boards || [];
    const possible = overview.possible_matches || [];
    const site = overview.site || "";
    const sources = overview.sources || [];

    const identity = el("section", {class: "company-drawer-section", "aria-label": "Company identity"});
    identity.append(
      el("div", {class: "company-drawer-id"},
        logoTile(site, boards[0]?.token),
        el("div", {},
          el("h2", {translate: "no", text: overview.company || company}),
          site ? el("a", {class: "company-drawer-site", href: site, target: "_blank", rel: "noopener",
            onclick: event => { event.preventDefault(); window.open(site, "_blank"); }, text: site}) : null,
          sources.length ? el("p", {class: "ink-2", text: `Sources: ${sources.join(", ")}`}) : null)));

    const roles = el("section", {class: "company-drawer-section", "aria-label": "Open roles"});
    roles.append(el("h3", {text: "Open roles"}),
      el("p", {class: "ink-2", text: "Searches the boards Fistbump knows for this company, with your fit and rating settings."}),
      el("div", {class: "ask-actions"},
        el("button", {type: "button", class: "primary", onclick: findOpenRoles},
          `Find open roles at ${overview.company || company}`)));
    roles.append(el("div", {class: "ask-actions"},
      el("button", {type: "button", class: "btn btn-text", onclick: () => window.BoardFinder?.open({company: overview.company || company})},
        "Find careers board")));
    if (boards.length) {
      roles.append(el("p", {class: "ink-2 company-drawer-boards",
        text: `Known boards: ${boards.map(board => `${board.ats}/${board.token}`).join(", ")}`}));
    } else if (possible.length) {
      // No exact board: offer the close names instead of guessing one.
      roles.append(el("p", {class: "ink-2", text: "No board matches this name exactly. Closest names:"}),
        el("div", {class: "company-drawer-possible"}, possible.map(board =>
          el("button", {type: "button", class: "btn btn-text",
            onclick: () => { close(); open(board.company); }, text: `${board.company} (${board.ats}/${board.token})`}))));
    } else {
      roles.append(el("p", {class: "ink-2", text: "No board is known for this company. The search below still checks the boards you watch."}));
    }

    fill(body,
      el("div", {class: "company-drawer-head"},
        el("h2", {class: "visually-hidden", text: `Company: ${overview.company || company}`}),
        el("button", {type: "button", class: "company-drawer-close", "aria-label": "Close", onclick: close}, "×")),
      identity, dossierBlock(overview.dossier), roles, historyBlock({...(overview.history || {}), dossierShown: Boolean(overview.dossier?.applications?.length)}));
  };

  return {open, companyName};
})();
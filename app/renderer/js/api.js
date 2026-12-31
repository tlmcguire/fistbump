window.FistBumpAPI = {
    //runs a call and strips any error into a plain Error object
    async request(call) {
      let result;
      try {
        result = await call();
      } catch (err) {
        const msg = String(err?.message || "").replace(
          /^Error invoking remote method '[^']*': (Error: )?/, ""
        );
        throw new Error(msg || "Connection error");
      }
      //updated front end error handling for pahse 03
      //a failed request is {error: {code, message}}. A revision or a test result may carry "error" as a plain
      //string (why a round failed), which is data to show, not a failed request.
      if (result?.error && typeof result.error === "object") {
        const error = new Error(result.error.message || "An unknown error has occurred");
        error.code = result.error.code;
        error.details = result.error.details;
        // The backend is restarting after a crash. The message shows with a button that runs the
        // same call again, because the backend comes back on its own.
        //The app lock closed (idle timer, or the backend restarted): put the lock screen over the window.
        if (error.code === "locked") window.AppLock?.show();
        if (error.code === "unreachable") window.FistBumpAPI.backendDown(call, error);
        throw error;
      }
      return result;
    },

    // The notice at the bottom of the window: what happened, and a Try again button.
    backendDown(call, error) {
      let notice = document.getElementById("backend-notice");
      if (!notice) {
        notice = document.createElement("div");
        notice.id = "backend-notice";
        notice.className = "backend-notice";
        notice.setAttribute("role", "status");
        document.body.appendChild(notice);
      }
      const text = document.createElement("span");
      text.textContent = error?.message || "The backend is not answering.";
      const retry = document.createElement("button");
      retry.type = "button";
      retry.textContent = "Try again";
      retry.addEventListener("click", async () => {
        notice.remove();
        try {
          await window.FistBumpAPI.request(call);
        } catch {
          // The view shows the error. The notice comes back if it fails again.
        }
      });
      notice.replaceChildren(text, retry);
    },
  
    async link(url) {
      if (!window.api?.connectors?.link) {
        throw new Error("Connection error");
      }
      return this.request(() => window.api.connectors.link(url));
    },
  
    async posting(board, jobId) {
      if (!window.api?.connectors?.posting) {
        throw new Error("Connection error");
      }
      return this.request(() => window.api.connectors.posting(board, jobId));
    },

    async categories() {
      if (!window.api?.connectors?.categories) {
        throw new Error("Connection error");
      }
      return this.request(() => window.api.connectors.categories());
    },

    //the company's logo as a data URL, or null when its site has none
    async logo(url, board) {
      if (!window.api?.connectors?.logo) return null;
      try {
        return (await this.request(() => window.api.connectors.logo(url, board))).data_url || null;
      } catch {
        return null;
      }
    },

    //stops the search in progress; the pending search call then fails with "Search canceled"
    cancelSearch() {
      return window.api?.connectors?.cancelSearch?.();
    },

    //How far the search on screen has got: {active, boards_done, boards_total, matches}. Answered from memory by the
    //backend, so asking asks no job board for anything. Null when it cannot be read.
    async progress() {
      try {
        return await window.api?.connectors?.progress?.() ?? null;
      } catch {
        return null;
      }
    },

    //Home's job matches: a search that runs apart from the Find search
    async suggest(query) {
      if (!window.api?.connectors?.suggest) {
        throw new Error("Connection error");
      }
      return this.request(() => window.api.connectors.suggest(query));
    },

    async search(query) {
      if (!window.api?.connectors?.search) {
        throw new Error("Connection error");
      }
      return this.request(() => window.api.connectors.search(query));
    },

    // Item 45: relevance feedback on a search result. The vote is stored on this computer and
    // applied to the next run of a relevance search; it is never sent to a provider.
    async searchFeedback(vote) {
      if (!window.api?.search?.feedback) {
        throw new Error("Connection error");
      }
      return this.request(() => window.api.search.feedback(vote));
    }
  };

  //handles new functions called by resume-builder.js and app.js
  const wrap = (group, names) => Object.fromEntries(names.map(name => [
    name,
    (...args) => window.FistBumpAPI.request(() => window.api[group][name](...args)),
  ]));

  window.FistBumpAPI.resume = wrap("resume", [
    "get", "putProfile", "preview", "createExperience", "updateExperience", "deleteExperience", 
    "createEducation", "updateEducation", "deleteEducation",
    "importFile", "importData", "importText", "importApply", "audit", "health", "export", "previewPdf",
  ]);

  //handles job management in phase 4
  window.FistBumpAPI.lock = wrap("lock", ["status", "enable", "unlock", "lock", "change", "recover", "disable"]);
  window.FistBumpAPI.resumes = wrap("resumes", ["list", "get", "create","update", "delete", "diff"]);
  //item 88: find which ATS a company uses; it only reads, the person confirms before anything is added
  window.FistBumpAPI.discoverBoard = body => window.FistBumpAPI.request(() => window.api.connectors.discover(body));
  //item 69: the log of requests that left this computer
  window.FistBumpAPI.outbound = wrap("outbound", ["list", "clear"]);
  window.FistBumpAPI.importJobs = postings => window.FistBumpAPI.request(() => window.api.connectors.import(postings));
  window.FistBumpAPI.jobs = wrap("jobs", ["parse", "create", "list", "get", "update", "delete", "analyze", "analyzeBatch", "analyzeText",
    "archive", "unarchive", "trash", "restore", "deletePreview", "batch", "similarApplications", "compare", "moreLike"]);

  window.FistBumpAPI.confirmJobDeletion = async ids => {
    const jobs = window.FistBumpAPI.jobs;
    const preview = await jobs.deletePreview({job_ids: ids});
    const linked = preview.filter(job => job.application_id);
    const count = preview.length;
    const selection = count === 1
      ? `Delete “${preview[0].position_title}” at ${preview[0].company_name} permanently?`
      : `Delete ${count} selected jobs permanently?`;
    const applications = linked.length
      ? `\n\nThis also deletes ${linked.length} linked Tracker ${linked.length === 1 ? "application" : "applications"}:\n` +
        linked.slice(0, 8).map(job => `• ${job.position_title} at ${job.company_name}`).join("\n") +
        (linked.length > 8 ? `\n• ${linked.length - 8} more` : "")
      : "";
    const confirm = linked.length ? "Delete jobs and applications" : "Delete permanently";
    if (!await window.UI.ask(selection + applications + "\n\nThis cannot be undone.",
      {confirm, danger: true, title: count === 1 ? "Delete job" : "Delete jobs"})) return null;
    return jobs.batch({action: "delete", job_ids: ids, confirmed_application_ids: linked.map(job => job.application_id)});
  };

  window.FistBumpAPI.cost = wrap("cost", ["analyze", "compare"]);
  window.FistBumpAPI.adjacent = wrap("adjacent", ["list", "mute"]);
  window.FistBumpAPI.market = wrap("market", ["pack", "occupation", "signals", "refresh"]);
  window.FistBumpAPI.digest = wrap("digest", ["list", "get", "generate"]); //item 97: the weekly review
  window.FistBumpAPI.savedSearches = wrap("savedSearches", ["list", "create", "markSeen", "delete"]);
  window.FistBumpAPI.answers = wrap("answers", ["list", "get", "create", "update", "delete", "match"]);
  window.FistBumpAPI.bullets = wrap("bullets", ["list", "create", "update", "delete", "suggest", "skills", "insert"]);
  window.FistBumpAPI.draftBlocks = wrap("draftBlocks", ["list", "create", "update", "delete", "assemble"]);
  window.FistBumpAPI.sheets = wrap("sheets", ["import"]);
  window.FistBumpAPI.interviews = wrap("interviews", ["create", "list", "next"]);
  window.FistBumpAPI.optimizer = wrap("optimizer", ["suggest"]);
  // Round 5: instant search over the person's own saved jobs and applications (local FTS5).
  // Deliberately its own name: FistBumpAPI.search is the semantic board search (the opt-in
  // downloaded model), and a wrap namespace under that name broke Find and the Home prewarm.
  window.FistBumpAPI.localSearch = (q, limit) => window.FistBumpAPI.request(() => window.api.search.local(q, limit));
  window.FistBumpAPI.demo = wrap("demo", ["seed", "clear"]);
  window.FistBumpAPI.batchQueue = wrap("batchQueue", ["create", "list", "decide"]);
  window.FistBumpAPI.backup = wrap("backup", ["sync"]);
  window.FistBumpAPI.conceptTracks = wrap("conceptTracks", ["list", "create", "update", "delete"]);
  window.FistBumpAPI.resumeLayouts = wrap("resumeLayouts", ["list", "create", "delete"]);
  window.FistBumpAPI.drafts = wrap("drafts", ["list", "create", "update", "delete", "decide"]);
  window.FistBumpAPI.companies = wrap("companies", ["overview"]);
  window.FistBumpAPI.linkedin = wrap("linkedin", ["preview", "apply"]);
  window.FistBumpAPI.achievements = wrap("achievements", ["list"]);
  //a change that can earn something has Achievements look once, a moment later (one toast at most, never a burst)
  for (const [group, names] of Object.entries({savedSearches: ["create"], tailored: ["create", "createBlank"], drafts: ["create"], applications: ["update", "bulkStatus", "importCSV"]})) {
    for (const name of names) {
      const plain = window.api?.[group]?.[name];
      if (typeof plain !== "function") continue;
      window.api[group][name] = async (...args) => {
        const out = await plain(...args);
        window.Achievements?.soon?.();
        return out;
      };
    }
  }

  //phase 7: the application tracker
  window.FistBumpAPI.applications = wrap("applications", ["list", "stats", "goal", "create", "get", "update", "delete",
    "bulkStatus", "archive", "unarchive", "bulkArchive", "recordPacket", "submittedPacket", "exportKit", "prep", "events", "journey", "importCSV", "emailSuggestion", "emailStage"]);
  //moving an application to Applied or Offered is a milestone; a cue plays if sound cues are on
  for (const name of ["create", "update"]) {
    const plain = window.FistBumpAPI.applications[name];
    window.FistBumpAPI.applications[name] = async (...args) => {
      const app = await plain(...args);
      if (args.some(a => a && typeof a === "object" && "status" in a)) {
        window.Sound?.cue(app?.status === "Offered" ? "offer" : app?.status === "Applied" ? "sent" : "");
        window.Achievements?.soon?.(); //Applied, Interviewing and Offered are achievements (js/achievements.js)
      }
      return app;
    };
  }

  //phase 5
  window.FistBumpAPI.revisions = wrap("revisions", ["create", "queue", "list", "get", "cancel", "delete"]);
  window.FistBumpAPI.suggestions = wrap("suggestions", ["accept", "reject", "edit"]);
  //small actions get the quieter tick when "Sounds for small actions" is on
  for (const [name, cue] of [["accept", "tick"], ["reject", "rejected"]]) {
    const plain = window.FistBumpAPI.suggestions[name];
    window.FistBumpAPI.suggestions[name] = async (...args) => { const out = await plain(...args); window.Sound?.cue(cue); return out; };
  }
  {
    const plain = window.FistBumpAPI.jobs.create;
    window.FistBumpAPI.jobs.create = async (...args) => { const out = await plain(...args); window.Sound?.cue("saved"); return out; };
  }
  window.FistBumpAPI.tracks = wrap("tracks", ["list", "create", "rename", "delete"]);
  window.FistBumpAPI.tailored = wrap("tailored", ["create", "createBlank", "list", "library", "get", "update", "diff", "delete", "export", "exportPacket", "previewPdf"]);
  window.FistBumpAPI.sources = wrap("sources", ["status", "test", "setKeys"]);
  window.FistBumpAPI.ai = wrap("ai", ["status", "setMode", "setRemote", "clearRemote", "test"]);
  //phase 8: the local model catalog
  window.FistBumpAPI.modelRouting = wrap("modelRouting", ["get"]);
  window.FistBumpAPI.models = wrap("models", ["list", "get", "download", "downloadStatus", "cancelDownload", "delete"]);

  //phase 6: show an exported file in its folder
  window.FistBumpAPI.shell = wrap("shell", ["showItem"]);

  //the community relay: issue reports and shared job boards, only when the person asks (src-tauri/src/relay.rs)
  window.FistBumpAPI.settings = wrap("settings", ["get", "put"]);
  //item 70: the database integrity check and guided repair (Settings > Data and privacy)
  window.FistBumpAPI.integrity = wrap("integrity", ["status", "check", "repair"]);
  //the calendar: plans kept by the backend, and the person's own calendars for busy times (src-tauri/src/calendar.rs)
  window.FistBumpAPI.events = wrap("events", ["list", "create", "update", "delete", "previewIcs", "applyIcs"]);
  //item 49: a note after each interview
  window.FistBumpAPI.reflections = wrap("reflections", ["list", "create", "update", "delete"]);
  window.FistBumpAPI.journal = wrap("journal", ["list", "create", "update", "delete"]);
  window.FistBumpAPI.pipelineTemplates = wrap("pipelineTemplates", ["list", "create", "update", "delete", "apply"]);
  window.FistBumpAPI.watchlist = wrap("watchlist", ["quiet"]);
  window.FistBumpAPI.references = wrap("references", ["list", "create", "update", "delete"]);
  window.FistBumpAPI.offers = wrap("offers", ["list", "setDeadline", "negotiationSheet"]);
  window.FistBumpAPI.calendar = wrap("calendar", ["feeds", "addFeed", "clearFeeds", "busy", "openIcs"]);
  window.FistBumpAPI.community = wrap("community", ["similar", "report", "shareBoards", "boards", "shareListing", "listings"]);

  // The backend is back after a crash, so the notice at the bottom of the window goes away.
  window.api?.onBackendRestarted?.(() => document.getElementById("backend-notice")?.remove());

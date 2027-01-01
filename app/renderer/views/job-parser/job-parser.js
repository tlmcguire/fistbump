window.JobParser = {
    mount() {
      const $ = id => document.getElementById(id);
      const main = $("main");
      const searchForm = $("search-form");
      const searchButton = searchForm.querySelector('button[type="submit"]');

      const tabs = {find: $("tab-find"), paste: $("tab-paste"), saved: $("tab-saved"), settings: $("tab-settings")};
      const forms = {find: searchForm, paste: $("paste-title"), saved: $("saved-form"), settings: $("settings-title")};

      // The link helpers live in link-shapes.js ; the call sites are unchanged.
      const { isDirectATSLink, looksLikeJobLink, normalizeJobLink, siteNameFromURL } = window.JobLinkShapes;
      const syncSearchButton = () => {
        const val = $("search-keywords").value;
        searchButton.textContent = looksLikeJobLink(val) ? (isDirectATSLink(val) ? "Open link" : "Paste a job") : "Search";
      };

      //The results pane and the detail pane each show one state at a time.
      const RESULT_STATES = ["state-initial", "state-loading", "state-results", "state-error"];
      const DETAIL_STATES = ["detail-empty", "detail-loading", "state-success", "detail-error"];

      let posting = null;        //the listing in the detail pane
      let selectedKey = "";      //its board/id, to highlight it in the result list
      const comparison = new Map();
      let fromResults = false;   //true while the open listing came from the result list
      let searchRetry = null;    //what Try again does in the results pane
      let detailRetry = null;    //and in the detail pane
      let detailSeq = 0;         //counts what the detail pane was given, so a slow load cannot land over a newer one
      let activeTab = "find";
      let trackedApp = null; //the open saved job's application, or null (phase 7)
      let lifecycleSeq = 0;
      let lastJobsTab = "find"; //the last of Find jobs and Open a link that was shown
      let results = null;
      let searchedQuery = {};
      const MAX_OFFSET = 5000; //the backend's offset limit
      //results a page: the setting at the time of the search, so changing it does not break paging
      const pageSize = () => searchedQuery.limit || window.Prefs.get("pageSize");
      let pages = new Map(); //page number -> the backend's response for it
      let currentPage = 1;

      let checkedAt = 0, drawChecked = () => {}; //the "Checked 4 minutes ago" line; drawn once the results code below has set it up
      const showState = state => {
        RESULT_STATES.forEach(id => { $(id).hidden = id !== state; });
        poseDetailMascot();
        drawChecked();
      };

      //The mascot in the empty detail pane: it holds out a job card beside a list of results.
      const poseDetailMascot = () => {
        const pose = !$("state-results").hidden && results?.postings.length ? "07-results-found" : "";
        $("detail-mascot").hidden = !pose;
        if (pose) $("detail-mascot").src = `views/graphics/mascots/${pose}.png`;
      };
      const showDetail = state => DETAIL_STATES.forEach(id => { $(id).hidden = id !== state; });

      //shows the results pane's loading message
      const showLoading = (message, cancelable = false) => {
        $("loading-message").textContent = message;
        $("cancel-search").hidden = !cancelable;
        clearProgress();
        showState("state-loading");
      };

      //While the boards are read, how many are done and how many postings fit so far. Asking the backend for this reads
      //its memory, so it never costs a board request. Stops when the search ends (stopProgress).
      let progressTimer = null;
      const clearProgress = () => { $("loading-progress").hidden = true; $("loading-count").hidden = true; $("loading-live").textContent = ""; };
      const stopProgress = () => { clearInterval(progressTimer); progressTimer = null; clearProgress(); };
      const watchProgress = mine => {
        stopProgress();
        const bar = $("loading-progress"), count = $("loading-count");
        let saidAt = 0; //a screen reader hears the count every few seconds, not at every update
        const tick = async () => {
          const p = await window.FistBumpAPI.progress();
          if (mine !== searchSeq) return stopProgress(); //a newer search owns the page
          if (!p?.active || !p.boards_total) return;
          bar.max = p.boards_total;
          bar.value = p.boards_done;
          const matches = p.matches ? ` · ${p.matches.toLocaleString()} ${p.matches === 1 ? "match" : "matches"} so far` : "";
          count.textContent = `Read ${p.boards_done.toLocaleString()} of ${p.boards_total.toLocaleString()} boards${matches}`;
          bar.hidden = count.hidden = false;
          if (Date.now() - saidAt > 6000) { saidAt = Date.now(); $("loading-live").textContent = count.textContent; }
        };
        progressTimer = setInterval(tick, 700);
      };

      //The mascot sets out to search, or puts the magnifier down when a search was canceled.
      const showInitial = (message, pose = "05-searching-wide") => {
        $("initial-message").textContent = message;
        $("initial-mascot").src = `views/graphics/mascots/${pose}.png`;
        showState("state-initial");
      };

      //the placeholder in the detail pane, worded for the view it is in
      const showDetailEmpty = () => {
        $("detail-empty-message").textContent = "Choose a job from the list, or paste a Greenhouse, Lever, or Ashby job link into the search bar.";
        detailSeq++;
        posting = null;
        selectedKey = "";
        markSelected();
        main.classList.remove("has-detail");
        poseDetailMascot();
        showDetail("detail-empty");
      };

      const setSearchBusy = busy => { searchButton.disabled = busy; searchButton.setAttribute("aria-busy", String(busy)); window.JobParser.searching = busy; };

      //The listing each of Find jobs and Open a link had open, and how far each tab's panes were
      //scrolled, so switching back shows them as they were.
      const openListings = {};
      const scrolls = {};
      const listPane = main.querySelector(".results-pane");
      const detailPane = $("detail-pane");

      //switches between Find jobs and Open a link. Each keeps its own results and listing on screen.
      const selectTab = name => {
        //The Settings script loads on first use; its controls bind when it lands.
        if (name === "settings") window.App?.ensureSettings?.();
        if (name !== activeTab && !main.hidden) window.UI.play(main, "view-enter", 320); //same arrival as a page change
        //Find jobs and Open a link each show their own listing; Settings leaves the open one as it was.
        if (activeTab !== "settings") scrolls[activeTab] = {list: listPane.scrollTop, detail: detailPane.scrollTop};
        activeTab = name;
        if (name !== "settings" && name !== lastJobsTab) {
          openListings[lastJobsTab] = posting && !$("state-success").hidden
            ? {posting, fromResults, shown: main.classList.contains("has-detail")}
            : null;
          lastJobsTab = name;
          const saved = openListings[name];
          if (saved) {
            displayPosting(saved.posting, saved.fromResults);
            main.classList.toggle("has-detail", saved.shown);
          } else {
            showDetailEmpty();
          }
        }
        for (const key in tabs) {
          tabs[key].setAttribute("aria-selected", String(key === name));
          forms[key].hidden = key !== name;
        }

        main.classList.toggle("view-find", name === "find" || name === "saved");
        main.classList.toggle("view-saved", name === "saved"); //v3: saved jobs open on the Job page, so the list takes the width
        main.classList.toggle("view-paste", name === "paste");
        main.classList.toggle("view-settings", name === "settings");
        $("settings-pane").hidden = name !== "settings";
        $("paste-pane").hidden = name !== "paste";
        $("results-pane").hidden = name === "saved";
        $("saved-pane").hidden = name !== "saved";
        setFiltersOpen(false);
        setHistoryOpen(false);

        //The panes can only be scrolled once they are showing again.
        if (scrolls[name]) {
          listPane.scrollTop = scrolls[name].list;
          detailPane.scrollTop = scrolls[name].detail;
        }
        if (name === "settings") {
          window.Settings?.refresh();
          return;
        }

        if (name === "saved") loadSaved();

        if (name === "find" && !results && $("state-results").hidden && $("state-loading").hidden) {
          showInitial("Search by job title, location, company or industry, or paste a Greenhouse, Lever or Ashby job link into the search bar.");
        }
        ({find: $("search-keywords"), paste: $("paste-text"), saved: $("saved-q")})[name]?.focus();
      };

      //Puts a search error in the results pane.
      const showError = error => {
        $("error-message").textContent = error.message || "An unknown error has occurred";
        showState("state-error");
      };

      //Puts a listing error in the detail pane.
      let failedLinkUrl = "";
      const showDetailError = (error, linkUrl = "") => {
        failedLinkUrl = linkUrl || "";
        $("detail-error-message").textContent = error.message || "An unknown error has occurred";
        const pasteBtn = $("detail-paste-instead");
        if (pasteBtn) pasteBtn.hidden = !failedLinkUrl;
        main.classList.add("has-detail");
        showDetail("detail-error");
      };

      const listingKey = job => `${job.board === "catalog" ? "catalog" : job.source || "greenhouse"}/${job.board}/${job.external_id}`;
      const keyOf = result => result._community ? `community/${result.community_id}` : result.id ? `job/${result.id}` : listingKey(result);
      const discoveryKey = result => result.identity ? `discovery/${result.identity}` : keyOf(result);
      const versionKey = result => {
        const facts = [result.position_title, result.company_name, result.location, result.work_mode,
          result.pay_min, result.pay_max, result.close_date, result.clearance];
        return `${discoveryKey(result)}::facts::${JSON.stringify(facts)}`;
      };
      const seenEntries = result => [discoveryKey(result), versionKey(result)];
      const boundedSeen = keys => {
        const encoder = new TextEncoder();
        const kept = [];
        let bytes = 0;
        for (const key of [...keys].reverse()) {
          bytes += encoder.encode(JSON.stringify(key)).length + 1;
          if (bytes > 48 * 1024) break;
          kept.push(key);
        }
        return kept.reverse();
      };
      const pinnedChange = result => {
        if (!activePinnedSeen) return "";
        const key = discoveryKey(result);
        if (!activePinnedSeen.has(key) && !activePinnedSeen.has(keyOf(result)) &&
            !activePinnedSeen.has(`${result.board}/${result.external_id}`)) return "New";
        if (activePinnedVersions.has(key) && !activePinnedSeen.has(versionKey(result))) return "Updated";
        return "";
      };

      //Saved jobs by their Greenhouse listing, so a listing shown again still reads as saved. Kept for every
      //saved job, archived ones included, and read when the view starts so search results know from the first
      //search which listings are already saved.
      const savedByListing = new Map();
      const savedJobs = new Map(); //the same listings, with the saved job itself, to say what changed since it was saved
      const loadSavedIndex = async () => {
        try {
          const jobs = await window.FistBumpAPI.jobs.list("", {archived: "include"});
          savedByListing.clear();
          savedJobs.clear();
          for (const job of jobs) if (job.board && job.external_id) { savedByListing.set(listingKey(job), job.id); savedJobs.set(listingKey(job), job); }
        } catch {
          return; //the lists still work; a listing just reads as unsaved until the next try
        }
        markSavedRows();
        //the listing on screen may have been saved before the index arrived
        const open = posting;
        const id = open && !open.id && open.board && savedByListing.get(listingKey(open));
        if (id) displayPosting({...open, id}, fromResults);
      };

      // the saved job a result row stands for, from this session's saves or the backend's match on key or link
      const savedJobIdFor = key => savedByListing.get(key) || results?.postings?.find(r => keyOf(r) === key)?.saved_job_id || 0;
      //the "Saved" tag opens the job it stands for
      const linkSavedChip = (chip, id) => {
        if (!chip || !id || chip.dataset.jobId === String(id)) return;
        chip.dataset.jobId = String(id);
        chip.setAttribute("role", "link");
        chip.tabIndex = 0;
        chip.title = "Open the saved job";
        const open = event => {
          event.stopPropagation(); //the row would open the listing instead
          event.preventDefault();
          window.JobParser.openJob(id);
        };
        chip.addEventListener("click", open);
        chip.addEventListener("keydown", event => { if (event.key === "Enter" || event.key === " ") open(event); });
      };
      // "N hidden · Show them" beside the count, when hide_saved or hide_seen left postings out
      const renderHiddenNote = data => {
        const saved = data.hidden_saved || 0;
        const seen = data.hidden_seen || 0;
        const host = $("result-hidden");
        host.hidden = saved + seen === 0;
        if (host.hidden) return;
        host.querySelector("span").textContent = window.I18n.t("{0} hidden", (saved + seen).toLocaleString());
        host.querySelector("span").title = [saved && window.I18n.t("{0} already saved", saved), seen && window.I18n.t("{0} already seen", seen)].filter(Boolean).join(" · ");
      };
      //reruns the search with the hiding that left postings out switched off
      const showHidden = () => {
        if (results?.hidden_saved) $("search-hide-saved").checked = false;
        if (results?.hidden_seen) $("search-hide-seen").checked = false;
        saveForm();
        searchForm.requestSubmit();
      };

      //a small "Saved" tag on the result rows that are already saved jobs
      const markSavedRows = () => {
        for (const row of document.querySelectorAll("#result-list .result")) {
          const body = row.querySelector(".result-body");
          const saved = savedByListing.has(row.dataset.key) || Boolean(savedJobIdFor(row.dataset.key));
          const tag = body.querySelector(".result-saved");
          if (saved && !tag) {
            const small = document.createElement("small");
            small.className = "result-state result-saved";
            small.textContent = "Saved";
            body.append(small);
          } else if (!saved && tag) {
            tag.remove();
          }
          linkSavedChip(body.querySelector(".result-saved"), savedJobIdFor(row.dataset.key));
          //a saved listing whose title, place or pay differs from what was saved says so
          const posting = results?.postings?.find(r => keyOf(r) === row.dataset.key);
          const diff = saved && posting ? window.Hints.changes(savedJobs.get(row.dataset.key), posting) : [];
          const flag = body.querySelector(".result-changed");
          if (diff.length && !flag) {
            const small = document.createElement("small");
            small.className = "result-state result-changed";
            small.textContent = "Changed";
            small.title = `Since you saved it: ${diff.join("; ")}`;
            body.append(small);
          } else if (!diff.length && flag) flag.remove();
        }
      };

      //a quiet "Viewed" on the rows already opened, so what is new in a long list stands out
      const markSeenRows = () => {
        for (const row of document.querySelectorAll("#result-list .result")) {
          const seen = window.SearchState.seen(row.dataset.key);
          const tag = row.querySelector(".result-viewed");
          if (seen && !tag) {
            const small = el("small", "Viewed");
            small.className = "result-state result-viewed";
            row.querySelector(".result-body").append(small);
          }
        }
      };
      let newKeys = new Set(); //listings that the last check found and the list on screen did not have

      //highlights the open listing in the result list, if it is on this page
      const markSelected = () => {
        for (const row of document.querySelectorAll(".result")) {
          const selected = row.dataset.key === selectedKey;
          row.classList.toggle("selected", selected);
          row.querySelector(".result-open")?.setAttribute("aria-current", selected ? "true" : "false");
        }
      };

      //only allows https links
      const safeURL = value => {
        try {
          const url = new URL(value);
          return url.protocol === "https:" ? url.href : null;
        } catch {
          return null;
        }
      };
  
      //Sets a link. Without a usable address it is hidden, or with dim it stays in place, dimmed and unclickable.
      const setLink = (id, value, {dim = false} = {}) => {
        const element = document.getElementById(id);
        const url = value ? safeURL(value) : null;
        element.hidden = !url && !dim;
        element.toggleAttribute("aria-disabled", !url);
        element.tabIndex = url ? 0 : -1;

        if (url) {
          element.href = url;
        } else {
          element.removeAttribute("href");
        }
      };
  
      const SOURCE_NAMES = {discovery: "Native and imported jobs",greenhouse: "Greenhouse", lever: "Lever", ashby: "Ashby", community: "Community", catalog: "Imported listing", pasted: "Pasted", manual: "Manual",
        smartrecruiters: "SmartRecruiters", recruitee: "Recruitee", workable: "Workable", personio: "Personio", bamboohr: "BambooHR", icims: "iCIMS", teamtailor: "Teamtailor", pinpoint: "Pinpoint",
        remotive: "Remotive", arbeitnow: "Arbeitnow", himalayas: "Himalayas", usajobs: "USAJOBS", adzuna: "Adzuna", brave_web: "Public web"};
      //feeds are lists of jobs, not company boards: their results are read again from the feed, never from a board address
      const FEEDS = new Set(["remotive", "arbeitnow", "himalayas", "usajobs", "adzuna"]);
      const sourceLabel = data => {
        const key = String(data?.source || "").toLowerCase();
        const url = String(data?.listing_url || "").toLowerCase();
        if (data?.catalog_id || data?.board === "catalog") {
          const site = siteNameFromURL(data.listing_url);
          return site ? `Imported listing · ${site}` : "Imported listing";
        }
        if (data?._community) {
          const site = siteNameFromURL(data?.listing_url) || (data?.source && key !== "community" ? data.source : "");
          return site ? `Community \u00b7 ${site}` : "Community";
        }
        if (url.includes("greenhouse.io") || url.includes("grnh.se")) return "Greenhouse";
        if (url.includes("lever.co")) return "Lever";
        if (url.includes("ashbyhq.com")) return "Ashby";
        if (key === "pasted" || key === "manual" || !key) {
          const site = siteNameFromURL(data?.listing_url);
          if (site) return site;
        }
        if (SOURCE_NAMES[key]) return SOURCE_NAMES[key];
        return data?.board ? "Greenhouse" : "";
      };

      //The one primary button: "Save job" until the listing is saved, then "Tailor resume".
      const setSaveMode = mode => {
        const button = $("save-listing");
        button.dataset.mode = mode;
        button.textContent = mode === "tailor" ? "Tailor resume" : "Save job";
        button.disabled = false;
      };

      //fills the detail pane with a listing.
      //quiet: the same listing drawn again after saving it. It stays where it is scrolled and keeps the panels already
      //drawn, so the button that was clicked is the only thing that changes.
      const displayPosting = (data, opened = false, {quiet = false} = {}) => {
        if (!quiet) window.UI.play(detailPane, "enter", 360);
        //A listing opened from results or reloaded has no id, but it may already be saved.
        const savedId = !data.id && data.board && savedByListing.get(listingKey(data));
        if (savedId) data = {...data, id: savedId};
        detailSeq++;
        posting = data;
        fromResults = opened;
        if (!quiet) selectedKey = opened ? keyOf(data) : "";
        if (opened && !quiet) window.SearchState.markSeen(selectedKey);
        markSelected();
        markSeenRows();

        $("job-title").textContent = data.position_title || "Unknown position";
        $("job-company").textContent = data.company_name || "Unknown company";
        const src = sourceLabel(data);
        if ($("job-source")) {
          $("job-source").textContent = src ? `Source: ${src}` : "";
          $("job-source").hidden = !src;
        }
        if (!quiet) {
          $("job-glance").replaceChildren(window.Listing.glance(data));
          const title = String(data.position_title || "").toLowerCase();
          const matchedTitles = [...(searchedQuery.keywords || []), ...(results?.expanded_titles || [])]
            .filter(words => words.trim() && title.includes(words.toLowerCase()));
          const why = $("job-search-match");
          const eligibility = data.eligibility;
          const evidence = [
            matchedTitles.length && `Title matches ${[...new Set(matchedTitles)].join(", ")}`,
            eligibility?.remote_evidence,
            eligibility?.sponsor_evidence,
            eligibility?.experience_evidence,
            eligibility?.uncertain && "Some eligibility criteria are unclear"
          ].filter(Boolean);
          why.hidden = !opened || activeTab !== "find" || !evidence.length;
          why.textContent = why.hidden ? "" : evidence.join(" · ");
          window.Listing.posting($("job-description"), {full: data.raw_text || ""});
        }

        fillLogo($("job-logo"), data.company_name, data.company_url, data.board === "catalog" ? "" : data.board);
        setLink("job-employer-apply", data.apply_url && data.apply_url !== data.listing_url ? data.apply_url : "");
        setLink("job-link", data.listing_url); //a pasted job has no listing, so the button is not shown
        setLink("company-link", data.company_url);
        const watch = $("job-watch-employer");
        const boardSource = data.source || (data.board ? "greenhouse" : "");
        watch.hidden = !data.board || !["greenhouse", "lever", "ashby", "recruitee", "workable", "smartrecruiters", "personio", "bamboohr", "teamtailor", "pinpoint"].includes(boardSource) ||
          !window.api?.connectors?.watchBoard;
        watch.disabled = false;
        watch.textContent = "Watch employer";
        watch.onclick = async () => {
          watch.disabled = true;
          try {
            await window.FistBumpAPI.request(() => window.api.connectors.watchBoard({source: boardSource, board: data.board}));
            if (posting === data) watch.textContent = "Watching employer";
            window.dispatchEvent(new Event("fistbump:watchlist"));
          } catch (error) {
            if (posting === data) watch.disabled = false;
            window.UI.alert(error.message);
          }
        };

        main.classList.add("has-detail");
        showDetail("state-success");
        if (!quiet) $("detail-pane").scrollTop = 0;
        rememberListing(data);

        const saved = Boolean(data.id);
        $("compare-listing").hidden = !(opened && activeTab === "find");
        syncComparison();
        const dismissButton = $("dismiss-listing");
        dismissButton.hidden = !(opened && activeTab === "find" && !saved);
        if (!dismissButton.hidden) {
          dismissButton.textContent = window.SearchState.dismissal(data, window.SearchState.dismissed()) ? "Restore to results" : "Dismiss";
        }
        //A job that is already saved is never offered for saving again. From search, a link, or Community it offers to open the
        //saved copy; the archive, trash and delete controls belong to the Saved tab.
        const viewSaved = saved && activeTab !== "saved";
        //Save becomes Tailor in the same place once the job is saved, so the next step is where the pointer already is.
        setSaveMode(viewSaved ? "tailor" : "save");
        $("save-listing").hidden = !viewSaved && (saved || (!data.board && !data._community));
        $("view-saved").hidden = !viewSaved;
        $("delete-job").hidden = !saved || viewSaved;
        drawLifecycle(saved && !viewSaved ? data : null);
        if (viewSaved) $("tailor-job").hidden = true; //the Save button, now Tailor, is the one to press
        $("tailor-job").classList.toggle("primary", !viewSaved);

        $("reload-listing").hidden = saved || !data.board || data.board === "catalog";
        $("back-to-results").hidden = !(opened && (results || activeTab === "saved"));
        if (!quiet) {
          renderAnalysis(saved ? data.id : null, saved ? "" : (data.raw_text || ""), data);
          renderCost(data);
        }

      };

      //The last listing opened, for Home's "Keep reading". Everything the detail pane shows is kept, so it
      //opens again as it was without asking Greenhouse; Reload fetches it fresh.
      const LISTING_KEY = "fistbump.last-listing";
      function rememberListing(data) {
        if (!data.board || !data.external_id || data.archived_at || data.trashed_at) return;
        try {
          const {id, catalog_id, source, board, external_id, position_title, company_name, location, work_mode, updated_at, raw_text, company_url, listing_url, apply_url, discovery_source} = data;
          localStorage.setItem(LISTING_KEY, JSON.stringify({id, catalog_id, source, board, external_id, position_title, company_name, location, work_mode,
            updated_at, raw_text, company_url, listing_url, apply_url, discovery_source, at: new Date().toISOString()}));
        } catch {
          //Home just won't offer it
        }
      }
      function forgetListingIfMatching(removedJobs) {
        try {
          const kept = JSON.parse(localStorage.getItem(LISTING_KEY) || "null");
          if (!kept) return;
          const list = Array.isArray(removedJobs) ? removedJobs : [removedJobs];
          const matches = list.some(j => j && (
            (j.id && kept.id === j.id) ||
            (j.board && j.external_id && kept.board === j.board && kept.external_id === j.external_id)
          ));
          if (matches) localStorage.removeItem(LISTING_KEY);
        } catch {
          // ignore storage errors
        }
      }
      const notifyJobsChanged = (detail = {}) => {
        window.dispatchEvent(new CustomEvent("fistbump:jobs", {detail}));
      };

      //Opens a remembered listing in Find jobs as it was kept, without asking Greenhouse.
      const openSaved = async saved => {
        let data = saved;
        if (saved.id) {
          try {
            data = await jobsApi.get(saved.id); //still saved: show it with its saved state
          } catch {
            data = {...saved, id: undefined}; //deleted since
          }
        }
        displayPosting(data, Boolean(results?.postings.some(p => keyOf(p) === keyOf(saved))));
      };

      const showDetailLoading = message => {
        detailSeq++;
        $("detail-loading-message").textContent = message;
        main.classList.add("has-detail");
        showDetail("detail-loading");
      };

      const DEFAULT_PASTE_HINT = "Paste the posting to preview its details before saving.";
      const openPasteWithLink = (url = "") => {
        selectTab("paste");
        if (!url) return; // returning to Paste keeps the draft and its preview
        const normalized = normalizeJobLink(url);
        const urlInput = $("paste-url");
        urlInput.value = normalized;
        invalidatePastePreview();
        syncPasteMode();
        $("paste-text").focus();
      };

      //opens a pasted job link directly from the search bar
      const loadPosting = async url => {
        const normalized = normalizeJobLink(url);
        if (!isDirectATSLink(normalized)) {
          openPasteWithLink(normalized);
          return;
        }
        detailRetry = () => loadPosting(normalized);
        setSearchBusy(true);
        showDetailLoading("Opening the listing\u2026");
        const mine = detailSeq;
        try {
          const data = await window.FistBumpAPI.link(normalized);
          if (mine === detailSeq) displayPosting(data);
        } catch (error) {
          if (mine === detailSeq) showDetailError(error, normalized);
        } finally {
          setSearchBusy(false);
        }
      };

      //refreshes the open listing from Greenhouse
      const reloadPosting = async () => {
        if (!posting) return;
        const current = posting;
        const opened = fromResults;
        detailRetry = reloadPosting;
        $("reload-listing").disabled = true;
        showDetailLoading("Reloading the listing\u2026");
        const mine = detailSeq;
        try {
          const other = current.source && current.source !== "greenhouse" && !FEEDS.has(current.source);
          //a feed's posting is not on a board to be read again, so it stays as it is; another ATS is opened from its own link
          const data = FEEDS.has(current.source) ? current
            : other && current.listing_url ? await window.FistBumpAPI.link(current.listing_url)
            : await window.FistBumpAPI.posting(current.board, current.external_id);
          if (mine === detailSeq) displayPosting(data, opened);
        } catch (error) {
          if (mine !== detailSeq) return;
          posting = current; //keep it, so Try again can reload the same listing
          showDetailError(error);
        } finally {
          $("reload-listing").disabled = false;
        }
      };

      //to create a text element
      const el = (tag, text) => {
        const node = document.createElement(tag);
        node.textContent = text;
        return node;
      };

      //a yearly range such as "$120k-$150k"; a posting paying in another currency shows its
      //figures as listed with the USD conversion, or "" when the posting lists none
      const payText = result => {
        const raw = result.pay_raw_min || result.pay_raw_max ? `${result.pay_raw_min || "?"}-${result.pay_raw_max || "?"}` : "";
        if (result.pay_unknown) return raw ? `${raw} (currency unknown)` : searchedQuery.pay_min || searchedQuery.pay_max ? "Pay not listed" : "";
        if (!result.pay_max) return searchedQuery.pay_min || searchedQuery.pay_max ? "Pay not listed" : "";
        const k = value => `$${Math.round(value / 1000)}k`;
        const usd = result.pay_min && result.pay_min !== result.pay_max ? `${k(result.pay_min)}-${k(result.pay_max)}` : k(result.pay_max);
        if (!result.pay_currency) return usd;
        return raw ? `${raw} ≈ ${usd}` : `${result.pay_currency} ≈ ${usd}`;
      };
      //why the pay reads the way it does: the conversion rate's date, or the unknown currency
      const payTitle = result => {
        if (result.pay_unknown) return "The posting lists pay in a currency that could not be determined, so it is shown as listed and left out of pay filters.";
        if (result.pay_currency && result.pay_rate_date) return `Converted to US dollars at the bundled offline rates of ${result.pay_rate_date}.`;
        return "";
      };

      //"today", "3 days ago", "2 weeks ago"; an unreadable date gives ""
      const ago = iso => {
        const then = new Date(iso);
        if (!iso || isNaN(then)) return "";
        const days = Math.max(0, Math.floor((Date.now() - then.getTime()) / 86400000));
        if (days === 0) return "Updated today";
        if (days === 1) return "Updated yesterday";
        if (days < 14) return `Updated ${days} days ago`;
        if (days < 60) return `Updated ${Math.floor(days / 7)} weeks ago`;
        return `Updated ${Math.floor(days / 30)} months ago`;
      };

      //the first couple of lines of a description, on one line
      const snippet = text => {
        const flat = (text || "").replace(/\s+/g, " ").replace(/^[-\u2022*\s]+/, "").trim();
        if (flat.length <= 200) return flat;
        return flat.slice(0, 200).replace(/\s+\S*$/, "") + "\u2026";
      };

      //Logos come from each company's own site through the backend. Each company is asked for once, six at a
      //time. A finished logo is kept decoded in memory, so a tile can be painted at once with no flicker.
      const logos = new Map(); //key -> {promise, done, image}; image is null when the company has no logo
      let logoActive = 0;
      const logoWaiting = [];
      const nextLogo = () => {
        while (logoActive < 6 && logoWaiting.length) {
          const job = logoWaiting.shift();
          logoActive++;
          job().finally(() => { logoActive--; nextLogo(); });
        }
      };

      //one entry per company site, or per board when the posting names no site
      const logoEntry = (url, board) => {
        const key = url || `board:${board}`;
        if (!logos.has(key)) {
          const entry = {done: false, image: null};
          entry.promise = new Promise(resolve => {
            logoWaiting.push(async () => {
              const dataUrl = await window.FistBumpAPI.logo(url, board);
              if (dataUrl) {
                //decode before anyone shows it, so it appears whole instead of painting in
                const image = new Image();
                image.alt = "";
                image.src = dataUrl; //a data URL from the backend
                try {
                  await image.decode();
                  entry.image = image;
                } catch {
                  //an image that will not decode counts as no logo
                }
              }
              entry.done = true;
              resolve(entry);
            });
            nextLogo();
          });
          logos.set(key, entry);
        }
        return logos.get(key);
      };

      //Paints a tile: the logo when it is ready, else a plain tile that fades to the logo, or to the company's
      //first letter if there is none. A tile whose answer is already known is painted with no animation.
      const fillLogo = (tile, name, companyUrl, board) => {
        const paint = entry => {
          tile.classList.remove("pending");
          if (entry?.image) {
            tile.style.backgroundColor = "white";
            tile.replaceChildren(entry.image.cloneNode());
          } else {
            let hue = 0;
            for (const ch of name || "") hue = (hue * 31 + ch.charCodeAt(0)) % 360;
            tile.style.backgroundColor = `hsl(${hue} 45% 40%)`;
            tile.replaceChildren(document.createTextNode((name || "?").trim().charAt(0).toUpperCase() || "?"));
          }
        };
        const url = safeURL(companyUrl);
        if ((!url && !board) || !window.Prefs.get("showLogos")) return paint(null);
        const entry = logoEntry(url || "", board);
        if (entry.done) return paint(entry);
        tile.classList.add("pending"); //blank until the answer arrives
        entry.promise.then(done => {
          if (!tile.isConnected) return;
          paint(done);
          tile.classList.add("reveal");
        });
      };

      //What shows under each result is the user's choice: boxes in the filters panel, kept on this computer, and
      //applied at once to the results already on screen. The defaults are the quiet set; the rest are opt-in.
      const SHOW_KEY = "fistbump.result-show";
      const SHOW_DEFAULTS = {fit: true, missing: true, pay_range: true, ratings: true,
        benefits_list: false, left_over: false, preview: false, posted: true, locations: true, company_site: true, source: true};
      const readShow = () => {
        try {
          const kept = JSON.parse(localStorage.getItem(SHOW_KEY) || "{}");
          return {...SHOW_DEFAULTS, ...Object.fromEntries(Object.entries(kept).filter(([k, v]) => k in SHOW_DEFAULTS && typeof v === "boolean"))};
        } catch {
          return {...SHOW_DEFAULTS};
        }
      };
      let show = readShow();
      const syncShowBoxes = () => {
        for (const box of document.querySelectorAll("input[data-show]")) box.checked = show[box.dataset.show];
      };

      //One quiet line of signals under each result: how well the resume fits, then good, fair or bad for pay,
      //benefits and cost of living. The search sends the ratings with each result; a saved job, which the
      //search did not rate, asks the same analysis for them. A part that cannot be judged is left out.
      const RATING = {
        pay: {well_above: "good", above: "good", in_line: "fair", below: "bad", well_below: "bad"},
        benefits: {strong: "good", decent: "fair", basic: "bad"},
        living: {comfortable: "good", okay: "fair", tight: "bad", short: "bad"},
      };
      const RATING_WORD = {good: "Good", fair: "Fair", bad: "Bad"};
      const RATING_LABEL = {pay: "Pay", benefits: "Benefits", living: "Living"};
      const RATING_TITLE = {pay: "Pay for the role", benefits: "Benefits", living: "Cost of living"};
      let fitAvailable = false; //some result in this search has a fit, so the resume is in play
      const ratingCache = new Map();
      const ratingsFor = result => {
        const key = [result.id, result.pay_min, result.pay_max, (result.raw_text || "").length].join("|");
        if (!ratingCache.has(key)) {
          ratingCache.set(key, window.FistBumpAPI.cost.analyze({
            title: result.position_title || "", location: result.location || "", work_mode: result.work_mode || "",
            pay_min: result.pay_min || 0, pay_max: result.pay_max || 0, text: result.raw_text || "",
          }).then(c => c.supported ? {
            pay: RATING.pay[c.pay?.verdict], benefits: RATING.benefits[c.benefits?.rating], living: RATING.living[c.lifestyle?.verdict],
            tips: {pay: c.pay?.headline, benefits: c.benefits?.headline, living: c.lifestyle?.headline},
            benefits_found: c.benefits?.found, left_monthly: c.lifestyle?.left_monthly,
          } : null).catch(() => null));
        }
        return ratingCache.get(key);
      };

      const pill = (kind, level, label, value, tip) => {
        const badge = document.createElement("span");
        badge.className = "signal";
        badge.dataset.kind = kind;
        badge.dataset.level = level;
        if (tip) badge.title = tip;
        if (label) {
          const name = document.createElement("span");
          name.className = "signal-label";
          name.textContent = label;
          badge.append(name, " ");
        }
        badge.append(value);
        return badge;
      };
      const ratingPills = (ratings, tips = {}) => show.ratings ? ["pay", "benefits", "living"]
        .filter(kind => ratings[kind])
        .map(kind => pill(kind, ratings[kind], RATING_LABEL[kind], RATING_WORD[ratings[kind]], `${RATING_TITLE[kind]}: ${tips[kind] || RATING_WORD[ratings[kind]]}`)) : [];

      //Fit with the resume, as one pill. A posting that lists no required skills gets a plain "No skill list", so a
      //missing fit reads as a fact about the posting and not as something that failed to load.
      const fitTip = fit => `${fit.matched} of ${fit.required} required skills are on your resume` +
        ((fit.likely || []).length ? `; ${fit.likely.length} more look likely from related skills (${fit.likely.join(", ")})` : "") +
        "." + (fit.corrected ? " Includes your corrections." : "");
      const fitLevel = percent => percent >= 70 ? "high" : percent >= 40 ? "mid" : "low";
      const fitPill = (fit, result) => {
        const shown = window.Fit.adjustFit(fit, window.Fit.get(window.Fit.keyFor(result)));
        return pill("fit", fitLevel(shown.percent), "", `${shown.percent}% fit`, fitTip(shown));
      };
      //Semantic similarity between the posting and the search query, as one pill when the
      //semantic ranking boost is on. The tip names the query words found in the title: the
      //visible evidence behind the score. Deterministic signals stand on their own next to it.
      const semanticPill = result => {
        if (!(result.semantic_score > 0)) return null;
        const pct = Math.round(result.semantic_score * 100);
        const why = (result.semantic_why || []).length ? ` Matched words: ${result.semantic_why.join(", ")}.` : "";
        return pill("semantic", pct >= 70 ? "high" : pct >= 40 ? "mid" : "low", "", `${pct}% similar`,
          `How closely this posting matches your search, computed on this computer.${why}`);
      };
      //The required skills a posting names, when the search asked for skills. The count is the
      //visible evidence behind the ranking: postings naming more of the listed skills rank higher.
      const skillsPill = result => {
        const total = (searchedQuery.skills || []).length;
        if (!total || !(result.skills_named > 0)) return null;
        const named = Math.min(result.skills_named, total);
        const all = named === total;
        const tip = `This posting names ${named} of the ${total} skills you required.` +
          (searchedQuery.skills_scope === "any" ? " Naming any one of them was enough." : "");
        return pill("skills", all ? "high" : "mid", "", all ? "All skills named" : `${named} of ${total} skills`, tip);
      };
      // why this result matched the search, as chips from the backend's deterministic
      //match facts — the title words, the required skills the text names, the queried place and
      //pay in the queried range. The same fields the search already computed, so the chips never
      //contradict the ranking. No model call and nothing leaves the machine. The skills chip is
      //left out when the skills pill already says the same count, so a row never repeats itself.
      const matchPills = result => {
        const m = result.match;
        if (!m) return [];
        const pills = [];
        const terms = (m.title_terms || []).slice(0, 2);
        if (terms.length) {
          pills.push(pill("match", "none", "Title", terms.join(", "),
            `The search words ${terms.map(t => `"${t}"`).join(", ")} appear in the title.`));
        }
        const total = m.skills_total || 0;
        const named = (m.skills || []).length;
        const pillCoversSkills = (searchedQuery.skills || []).length > 0 && result.skills_named > 0;
        if (total && named && !pillCoversSkills) {
          pills.push(pill("match", "none", "Skills", `${named} of ${total} named`,
            `This posting names ${named} of the ${total} skills you required.`));
        }
        if (m.location) {
          pills.push(pill("match", "none", "Place", m.location, "The posting is in the place you searched for."));
        }
        if (m.pay_in_range) {
          pills.push(pill("match", "none", "Pay", "In your range", "The listed pay reaches the range you searched for."));
        }
        return pills;
      };
      //A correction made in the listing changes the pill on its row too, so the two never disagree.
      const refreshFitPill = (data, adj) => {
        if (!data || !adj?.total) return;
        const row = [...document.querySelectorAll("#result-list .result")].find(r => r.dataset.key === selectedKey || r.dataset.key === keyOf(data));
        const node = row?.querySelector('.signal[data-kind="fit"]');
        if (!node) return;
        node.dataset.level = fitLevel(adj.percent);
        node.textContent = `${adj.percent}% fit`;
        node.title = `${adj.required.have.length} of ${adj.total} required skills are on your resume.` + (adj.corrected ? " Includes your corrections." : "");
      };

      const signalLine = result => {
        const line = document.createElement("div");
        line.className = "signals";
        line.append(...matchPills(result));
        if (result.fit && show.fit) line.append(fitPill(result.fit, result));
        else if (!result.fit && show.fit && fitAvailable && result.raw_text) {
          line.append(pill("fit", "none", "", "No skill list", "This posting lists no required skills, so there is nothing to compare with your resume."));
        }
        const skills = skillsPill(result);
        if (skills) line.append(skills);
        const sem = semanticPill(result);
        if (sem) line.append(sem);
        if (result.ratings) line.append(...ratingPills(result.ratings));
        else if (result.id && result.raw_text) {
          ratingsFor(result).then(ratings => {
            if (ratings && line.isConnected) line.append(...ratingPills(ratings, ratings.tips));
            line.hidden = !line.children.length;
          });
        }
        line.hidden = !line.children.length && !(result.id && result.raw_text);
        return line;
      };

      // the quiet relevance vote. "More like this" tells Fistbump to lean toward this
      //kind of listing, "Fewer like this" to lean away; pressing the same one again undoes the
      //vote. Votes live on this computer and are applied to the next run of the relevance
      //search — they never hide a listing, only move it. Only search results carry a vote key.
      const voteControl = result => {
        if (!result.vote_key) return null;
        const wrap = document.createElement("div");
        wrap.className = "result-votes";
        const buttons = {};
        const paint = () => {
          for (const [polarity, button] of Object.entries(buttons)) {
            const on = Number(result.vote || 0) === Number(polarity);
            button.classList.toggle("on", on);
            button.setAttribute("aria-pressed", on ? "true" : "false");
          }
        };
        const add = (polarity, label) => {
          const button = document.createElement("button");
          button.type = "button";
          button.className = "result-vote";
          button.dataset.polarity = polarity > 0 ? "up" : "down";
          button.title = `${label} — applied on your next search`;
          button.setAttribute("aria-label", label);
          button.append(window.UI.icon(polarity > 0 ? "thumbs-up" : "thumbs-down"));
          button.addEventListener("click", async event => {
            event.stopPropagation(); //the row's own click opens the listing; a vote does not
            const next = Number(result.vote || 0) === polarity ? 0 : polarity; //the same vote again clears it
            button.disabled = true;
            try {
              await window.FistBumpAPI.searchFeedback({key: result.vote_key, polarity: next});
              result.vote = next;
              paint();
              button.title = next === 0
                ? "Vote cleared — the listing is back in its natural place"
                : `${label} — applied on your next search`;
            } catch (err) {
              button.title = err.message;
            } finally {
              button.disabled = false;
            }
          });
          buttons[polarity] = button;
          wrap.append(button);
        };
        add(1, "More like this");
        add(-1, "Fewer like this");
        paint();
        return wrap;
      };

      //Two optional lines of detail, from the same ratings: the benefits the posting names, and the money left over
      //each month. They are written into a holder that a saved job fills when its ratings come back.
      const detailLines = result => {
        const holder = document.createElement("div");
        holder.className = "result-lines";
        const fillLines = ratings => {
          if (!ratings) return;
          const add = (label, text) => {
            const line = document.createElement("p");
            line.className = "detail-line";
            const name = document.createElement("span");
            name.className = "signal-label";
            name.textContent = label;
            line.append(name, ` ${text}`);
            holder.append(line);
          };
          if (show.benefits_list && ratings.benefits_found?.length) {
            const found = ratings.benefits_found;
            add("Benefits", found.slice(0, 4).join(", ").toLowerCase().replace(/^./, c => c.toUpperCase()) + (found.length > 4 ? ` +${found.length - 4}` : ""));
          }
          if (show.left_over && Number.isFinite(ratings.left_monthly)) {
            const amount = `$${Math.abs(Math.round(ratings.left_monthly / 10) * 10).toLocaleString()}`;
            add("Left over", ratings.left_monthly >= 0 ? `about ${amount} a month after living costs` : `short by about ${amount} a month after living costs`);
          }
        };
        if (!show.benefits_list && !show.left_over) return holder;
        if (result.ratings) fillLines(result.ratings);
        else if (result.id && result.raw_text) ratingsFor(result).then(ratings => { if (holder.isConnected) fillLines(ratings); });
        return holder;
      };

      //What is missing, on one line: the real gaps first, and the count of the rest.
      const gapLine = fit => {
        if (!fit?.missing?.length) return null;
        const line = document.createElement("p");
        line.className = "gap-line";
        const label = document.createElement("span");
        label.className = "signal-label";
        label.textContent = "Missing";
        line.append(label, ` ${fit.missing.slice(0, 3).join(", ")}${fit.missing.length > 3 ? ` +${fit.missing.length - 3}` : ""}`);
        line.title = "Required skills that are not on your resume, and nothing related is";
        return line;
      };

      //get one row of the search results and define it's html
      const resultItem = (result, onOpen = r => displayPosting(r, true), dismissalReason = "") => {
        const item = document.createElement("li");
        item.className = "result";
        item.dataset.key = keyOf(result);
        const tile = document.createElement("div");
        tile.className = "logo-tile";
        tile.setAttribute("aria-hidden", "true");
        //a logo is looked up from a company's own site or its Greenhouse board; other sources' board names are not Greenhouse boards
        fillLogo(tile, result.company_name, result.company_url, !result.source || result.source === "greenhouse" ? result.board : "");
        const body = document.createElement("div");
        body.className = "result-body";
        item.append(tile, body);
        const open = document.createElement("button");
          open.type = "button";
          open.className = "result-open";
          //the meta line, with the pay as its own span so its conversion note can hang off it
          const meta = el("span", "");
          const addMeta = text => {
            if (!text) return;
            if (meta.textContent) meta.append(" \u00b7 ");
            meta.append(text);
          };
          addMeta(window.CompanyDrawer?.companyName(result.company_name) || result.company_name || "");
          addMeta(window.Places.summary(result.location).short);
          //the work mode, unless the location already says it ("Remote", "Hybrid - Boston")
          addMeta(!String(result.location || "").toLowerCase().includes(String(result.work_mode || "").toLowerCase()) && result.work_mode);
          const pay = show.pay_range && payText(result);
          if (pay) {
            if (meta.textContent) meta.append(" \u00b7 ");
            const paySpan = el("span", pay);
            const title = payTitle(result);
            if (title) paySpan.title = title;
            meta.append(paySpan);
          }
          addMeta(show.posted && ago(result.updated_at));
          open.append(el("strong", result.position_title || "Unknown position"), meta);

          open.addEventListener("click", () => onOpen(result));
          body.append(open);

          // Subtle ATS / Community source badge and "New" / "Pending review" pills.
          const srcLabel = show.source ? sourceLabel(result) : "";
          if (srcLabel) {
            const badge = el("small", srcLabel);
            badge.className = "result-state result-source";
            body.append(badge);
          }
          if (result.clearance && result.clearance !== "unknown") {
            const value = $("search-clearance").querySelector(`option[value="${CSS.escape(result.clearance)}"]`)?.textContent;
            if (value) {
              const badge = el("small", `Clearance · ${value}`);
              badge.className = "result-state";
              body.append(badge);
            }
          }
          const flagChip = window.Listing?.flagChip?.(result.red_flags);
          if (flagChip) body.append(flagChip);
          const oldNote = window.Hints?.stale(result);
          if (oldNote) {
            const old = el("small", "Old listing");
            old.className = "result-state result-old";
            old.title = `${oldNote}. It may already be filled.`;
            body.append(old);
          }
          if (result._pending) {
            const pend = el("small", "Pending review");
            pend.className = "result-state result-pending";
            body.append(pend);
          }
          if (dismissalReason) {
            const badge = el("small", `Dismissed · ${dismissalReason}`);
            badge.className = "result-state";
            body.append(badge);
          }
          const change = pinnedChange(result);
          if (change || newKeys.has(keyOf(result))) {
            const fresh = el("small", change || "New");
            fresh.className = "result-state result-new";
            body.append(fresh);
          }
          // cross-search dedupe awareness — other saved searches have seen this posting.
          if (result.seen_in_searches) {
            const seen = el("small", `Seen in ${result.seen_in_searches} search${result.seen_in_searches === 1 ? "" : "es"}`);
            seen.className = "result-state result-seen";
            const bits = [];
            const names = (result.seen_in_search_names || []).filter(Boolean);
            if (names.length) bits.push(`Also in: ${names.join(", ")}`);
            if (result.first_seen_at) bits.push(`first spotted ${String(result.first_seen_at).slice(0, 10)}`);
            if (bits.length) seen.title = bits.join(" · ");
            body.append(seen);
          }
          // what the posting has been doing over time — reposted, live a long time, requirements changed, gone.
          for (const signal of window.Hints?.lifecycle(result.lifecycle) || []) {
            const chip = el("small", signal.text);
            chip.className = `result-state result-lifecycle result-lifecycle-${signal.kind}`;
            chip.title = signal.detail;
            body.append(chip);
          }

          //says what state the job is in, so an archived job and a trashed job do not look alike
          if (result.trashed_at || result.archived_at) {
            const state = el("small", result.trashed_at ? "In the Trash" : "Archived");
            state.className = "result-state";
            body.append(state);
          }

          //the logo, preview and padding open the listing too; the button stays for the keyboard
          item.addEventListener("click", event => {
            if (event.target.closest("button, a")) return; //they handle their own clicks
            const selection = window.getSelection();
            if (!selection.isCollapsed && item.contains(selection.anchorNode)) return; //a drag to select text is not a click to open
            onOpen(result);
          });

          body.append(signalLine(result));
          // the relevance vote, only on search results (they are the only ones with a vote key).
          const votes = voteControl(result);
          if (votes) body.append(votes);
          const gaps = show.missing ? gapLine(result.fit) : null;
          if (gaps) body.append(gaps);
          body.append(detailLines(result));
          if (show.preview) {
            const preview = snippet(result.raw_text);
            if (preview) {
              const p = el("p", preview);
              p.className = "result-snippet";
              body.append(p);
            }
          }

          //quiet extras share one line: other places it is posted, and the company's site
          const extras = document.createElement("div");
          extras.className = "result-extras";
          if (result.duplicates && show.locations) {
            extras.append(el("small", `Also in ${result.duplicates} other ${result.duplicates === 1 ? "location" : "locations"}`));
          }
          const url = show.company_site && safeURL(result.company_url);
          if (url) {
            const link = el("a", "Company site");
            link.className = "result-link";
            link.href = url;
            link.target = "_blank";
            link.rel = "noopener noreferrer";
            extras.append(link);
          }
          if (extras.children.length) body.append(extras);
          // similar saved jobs for this posting, deterministic and local.
          const moreHost = document.createElement("div");
          const moreBtn = el("button", "More like this");
          moreBtn.type = "button"; moreBtn.className = "result-link";
          moreBtn.addEventListener("click", async () => {
            try {
              const res = await window.FistBumpAPI.jobs.moreLike({position_title: result.position_title, company_name: result.company_name});
              moreHost.textContent = (res.similar || []).length
                ? "Similar saved jobs: " + res.similar.map(s => `${s.position_title} at ${s.company_name} (${Math.round(s.similarity * 100)}% similar)`).join("; ")
                : "No similar saved jobs yet.";
            } catch (error) { moreHost.textContent = error.message; }
          });
          body.append(moreBtn, moreHost);
          return item;
      };

      //explains what the search could and could not find, so a filter that did not apply is never silent.
      //Postings outside the requested place only get through as remote, so matched - location_matched is the remote count.
      const describeSearch = (data, query) => {
        const place = query.radius_miles ? "" : query.location;
        const mode = query.work_mode;
        //an older backend build does not send location_matched; skip the location notes rather than guess
        const located = Number.isInteger(data.location_matched);
        const noun = count => count === 1 ? "posting" : "postings";
        const notes = [];
        let empty = "No postings matched. Check the keywords and try again.";

        if ((query.source === "lever" || query.source === "ashby") && data.boards_total === 0) {
          const label = SOURCE_NAMES[query.source] || query.source;
          return {
            note: "",
            empty: `No ${label} boards on your watchlist yet. Add a ${label} board (for example ${query.source}:company) in Settings, or enter a company name to search it directly.`
          };
        }
        const company = query.company;
        if (company && !(data.companies || []).length) {
          //nothing to search: say so plainly instead of showing an empty list
          return {
            note: "",
            empty: `No listings for "${company}". Fistbump searches Greenhouse, Lever, and Ashby boards (plus any boards on your watchlist in Settings), and this company was not found. Check the spelling, add its board in Settings, or search by keywords or industry instead.`
          };
        }
        if (company) {
          const names = data.companies.slice(0, 3).join(", ") + (data.companies.length > 3 ? ` and ${data.companies.length - 3} more` : "");
          notes.push(`Searched ${names}.`);
          if (data.matched === 0) {
            empty = `${names} ${data.companies.length === 1 ? "has" : "have"} no postings that match your search. Try removing a keyword or filter.`;
          }
        }
        //tell the user when the titles are not what they typed, e.g. senior roles for "junior software engineer"
        if (query.keywords.length && data.matched > 0 && Number.isInteger(data.exact_matched)) {
          const typed = query.keywords.join(", ");
          const level = {Intern: "internship", Entry: "entry-level", Senior: "senior", Lead: "lead or management"}[data.level_wanted];
          if (data.exact_matched === 0) {
            notes.push(level
              ? `No exact match for "${typed}": there are no ${level} postings, so these are other levels of similar roles.`
              : `No exact match for "${typed}". These are the closest titles.`);
          } else if (data.exact_matched < data.matched) {
            const exact = data.exact_matched.toLocaleString();
            notes.push(`${exact} exact ${data.exact_matched === 1 ? "match" : "matches"} for "${typed}" ${data.exact_matched === 1 ? "comes" : "come"} first, followed by close matches${level ? " at other levels" : ""}.`);
          }
        }
        if (query.pay_min || query.pay_max) {
          const unlisted = data.postings.filter(posting => !posting.pay_max).length;
          if (unlisted > 0 && !query.require_pay) {
            notes.push(`Pay is not listed for ${unlisted} of the ${data.postings.length} shown on this page, so the pay range could not be checked for them. Tick "Hide postings that do not list pay" to remove them.`);
          }
        }

        if (query.radius_miles && data.matched === 0) {
          empty = `No postings with a recognized location matched within ${query.radius_miles} miles. Try a larger radius or clear it.`;
        }
        if (place && mode === "Remote") {
          notes.push(`Showing remote postings only. Remote jobs are not tied to ${place}, so the location was not used.`);
        } else if (place && !located) {
          //nothing to say about the location
        } else if (place && data.matched === 0) {
          empty = mode === "Any"
            ? `No postings matched in ${place}, and no remote postings matched either. Try different keywords, a nearby city or a state.`
            : `No ${mode.toLowerCase()} postings matched in ${place}. Try Any or Remote, a nearby city or a state.`;
        } else if (place && data.location_matched === 0) {
          const remote = data.matched.toLocaleString();
          notes.push(mode === "Any"
            ? `No postings were found in ${place}. These ${remote} ${noun(data.matched)} are remote, so they may be open to people there, but none are listed for ${place}.`
            : `No ${mode.toLowerCase()} postings were found in ${place}. Only remote postings were found, and they are shown below.`);
        } else if (place) {
          const local = data.location_matched.toLocaleString();
          const remote = data.matched - data.location_matched;
          notes.push(`${local} ${noun(data.location_matched)} in ${place}` +
            (remote > 0 ? `, plus ${remote.toLocaleString()} remote.` : "."));
        }

        if (data.partial) {
          notes.push("Filtering or sorting by pay, fit or ratings needs each description, so only the top matches by relevance were read. Narrow the search to see more.");
        }
        if (data.semantic_note) {
          notes.push(data.semantic_note);
        }
        if (data.rate_limited && data.postings.length > 0) {
          notes.push("Job boards are limiting how many requests they answer right now, so some boards or descriptions were skipped. Try again in a minute or two for the full list.");
        }
        if (data.boards_searched < data.boards_total) {
          const missed = data.boards_total - data.boards_searched;
          notes.push(`${missed.toLocaleString()} of ${data.boards_total.toLocaleString()} boards could not be searched, so some postings may be missing.`);
        }
        if (data.postings.length === 0 && data.matched > 0) {
          empty = data.rate_limited || data.errors.some(failed => /limiting requests/i.test(failed.message || ""))
            ? "Matches were found, but the job boards are limiting how many requests they answer right now, so their descriptions could not be loaded. Wait a minute, then try again."
            : "Matches were found, but their descriptions could not be loaded. Try again.";
        }
        return {note: notes.join(" "), empty};
      };

      //The filters a search ran with, as a row of chips under its count. Each says what it did, and its x takes that
      //one filter off and searches again, so nothing a search hides is a mystery.
      const RATING_WORDS = {fair: "fair or better", good: "good only"};
      const activeFilters = q => {
        const out = [];
        const add = (text, ids) => out.push({text, ids});
        const optionName = (id, value) => ($(id).querySelector(`option[value="${CSS.escape(String(value))}"]`)?.textContent || "").replace(/\s*\(\d+\)$/, "").trim();
        if (q.radius_miles) add(`Within ${q.radius_miles} miles of ${q.location || "your resume location"}`, ["search-radius"]);
        else if (q.location) add(`In ${q.location}`, ["search-location"]);
        if (q.company) add(`At ${q.company}`, ["search-company"]);
        if (q.collection_id) add(optionName("search-source", `catalog:${q.collection_id}`) || "Imported collection", ["search-source"]);
        else if (q.source) add(`Source: ${SOURCE_NAMES[q.source] || q.source}`, ["search-source"]);
        if (q.include_community && (!q.source || q.source === "discovery")) add("Including community listings", ["search-include-community"]);
        if (q.discovery_feeds?.length) {
          add(q.discovery_feeds.map(feed => SOURCE_NAMES[feed]).join(", "), q.discovery_feeds.map(feedField));
        }
        if (q.categories?.length) add(optionName("search-industry", q.categories[0]) || q.categories[0], ["search-industry"]);
        if (q.employment_type) add(optionName("search-employment-type", q.employment_type), ["search-employment-type"]);
        if (q.expand_titles) add("Related titles", ["search-expand-titles"]);
        if (q.clearance) add(`Clearance: ${optionName("search-clearance", q.clearance)}`, ["search-clearance"]);
        if (q.work_mode && q.work_mode !== "Any") add(`${q.work_mode} only`, ["search-work-mode"]);
        if (q.title_expression) add(`Title matches ${q.title_expression}`, ["search-title-expression"]);
        if (q.remote_country) add(`Remote in ${optionName("search-remote-country", q.remote_country)}`, ["search-remote-country"]);
        if (q.sponsorship) add(`Sponsorship ${optionName("search-sponsorship", q.sponsorship).toLowerCase()}`, ["search-sponsorship"]);
        if (q.max_required_years != null) add(`Up to ${q.max_required_years} years required`, ["search-max-required-years"]);
        if (q.posted_within) add(optionName("search-posted", q.posted_within).replace(/^Last/, "Posted in the last") || `Posted within ${q.posted_within} days`, ["search-posted"]);
        if (q.pay_min && q.pay_max) add(`Pay ${payLabel(q.pay_min)} to ${payLabel(q.pay_max)} (converted)`, ["search-pay-min", "search-pay-max"]);
        else if (q.pay_min) add(`Pay at least ${payLabel(q.pay_min)} (converted)`, ["search-pay-min"]);
        else if (q.pay_max) add(`Pay up to ${payLabel(q.pay_max)} (converted)`, ["search-pay-max"]);
        if (q.require_pay) add("Pay must be listed", ["search-require-pay"]);
        if (q.hide_saved) add("Hiding saved jobs", ["search-hide-saved"]);
        if (q.hide_seen) add("Hiding seen jobs", ["search-hide-seen"]);
        if (q.exclude?.length) add(`Without ${q.exclude.join(", ")}`, ["search-exclude"]);
        if (q.skills?.length) add(`Requires ${q.skills.join(", ")}`, ["search-skills", "search-skills-scope"]);
        if (q.use_resume === false) add("Resume not used", ["search-use-resume"]);
        else {
          if (q.min_fit) add(`Fit ${q.min_fit}%+`, ["search-min-fit"]);
          if (q.max_missing !== null && q.max_missing !== undefined) add(q.max_missing === 0 ? "No missing skills" : `At most ${q.max_missing} missing`, ["search-max-missing"]);
        }
        if (q.use_ratings === false) add("Ratings off", ["search-use-ratings"]);
        else {
          if (q.min_pay_rating) add(`Pay: ${RATING_WORDS[q.min_pay_rating]}`, ["search-min-pay-rating"]);
          if (q.min_benefits) add(`Benefits: ${RATING_WORDS[q.min_benefits]}`, ["search-min-benefits"]);
          if (q.min_living) add(`Cost of living: ${RATING_WORDS[q.min_living]}`, ["search-min-living"]);
        }
        return out;
      };
      const FILTER_DEFAULTS = {"search-use-resume": true, "search-use-ratings": true};
      //takes one filter off the form and searches again
      const removeFilter = filter => {
        for (const id of filter.ids) {
          const field = $(id);
          if (field.type === "checkbox") field.checked = id in FILTER_DEFAULTS ? FILTER_DEFAULTS[id] : false;
          else if (field.tagName === "SELECT") field.value = field.options[0].value;
          else field.value = "";
        }
        applyResumeSwitch();
        applyRatingsSwitch();
        saveForm();
        searchForm.requestSubmit();
      };
      const renderActiveFilters = q => {
        const host = $("result-filters");
        const filters = activeFilters(q);
        //no filters, no row: the space goes to the results
        host.hidden = !filters.length;
        const label = document.createElement("span");
        label.className = "filter-chips-label";
        label.textContent = "Filters";
        host.replaceChildren(label, ...filters.map(filter => {
          const chip = document.createElement("span");
          chip.className = "filter-chip";
          chip.append(filter.text);
          const remove = document.createElement("button");
          remove.type = "button";
          remove.className = "filter-chip-x";
          remove.append(window.UI.icon("x"));
          remove.setAttribute("aria-label", `Remove filter: ${filter.text}`);
          remove.addEventListener("click", () => removeFilter(filter));
          chip.append(remove);
          return chip;
        }));
      };

      //"Checked 4 minutes ago" and a Refresh button, so a list from the kept answer never looks fresher than it is
      drawChecked = () => {
        const host = $("result-checked");
        host.hidden = !checkedAt || !searchedQuery || searchedQuery.source === "community" || $("state-results").hidden;
        if (!host.hidden) $("result-checked-text").textContent = `Checked ${window.SearchState.age(checkedAt)}.`;
      };
      const setChecked = at => { checkedAt = at; drawChecked(); };
      setInterval(() => { if (!document.hidden) drawChecked(); }, 60000);
      $("result-refresh").addEventListener("click", () => {
        if (searchButton.disabled || !searchedQuery) return;
        runSearch(searchedQuery, {background: true});
        showFresh("Checking for new listings…", {busy: true});
      });

      //Group by company: a company with several openings reads as one block under its name.
      let groupOn = false;
      try { groupOn = localStorage.getItem("fistbump.group-by-company") === "1"; } catch { /* off */ }
      $("group-by-company").checked = groupOn;
      const groupHeader = (company, n) => {
        const head = document.createElement("li");
        head.className = "result-group";
        head.append(el("b", company), el("small", ` ${n} openings`));
        return head;
      };
      const comparisonKey = posting => posting.identity || listingKey(posting);
      const syncComparison = () => {
        const size = comparison.size;
        const active = posting && comparison.has(comparisonKey(posting));
        const toggle = $("compare-listing");
        toggle.setAttribute("aria-pressed", String(Boolean(active)));
        toggle.textContent = active ? "Remove from comparison" : "Add to comparison";
        $("result-compare-actions").hidden = size === 0;
        $("compare-results").disabled = size < 2;
        $("compare-results").textContent = size ? `Compare jobs (${size})` : "Compare jobs";
      };

      $("compare-listing").addEventListener("click", () => {
        if (!posting) return;
        const key = comparisonKey(posting);
        if (comparison.has(key)) comparison.delete(key);
        else if (comparison.size < 4) comparison.set(key, posting);
        else {
          window.UI.alert("Compare up to four jobs at a time. Remove a job before adding another.");
          return;
        }
        syncComparison();
      });
      $("clear-result-comparison").addEventListener("click", () => {
        comparison.clear();
        syncComparison();
        ($("result-list").querySelector(".result-open") || $("search-keywords")).focus();
      });
      $("compare-results").addEventListener("click", () => {
        if (comparison.size < 2) return;
        const {el: node} = window.ResumeBuilder;
        const jobs = [...comparison.values()];
        const table = node("table", {class: "job-compare-table"},
          node("thead", {}, node("tr", {}, node("th", {scope: "col", text: "Job facts"}), jobs.map(job => {
            const href = safeURL(job.apply_url) || safeURL(job.listing_url);
            return node("th", {scope: "col"}, href ? node("a", {href, target: "_blank", rel: "noopener noreferrer",
              text: job.position_title}) : job.position_title, node("small", {text: job.company_name}));
          }))));
        const facts = [
          ["Location", job => window.Places.summary(job.location).full],
          ["Work arrangement", job => job.work_mode],
          ["Advertised pay", job => window.Listing.payLine(job)],
          ["Employment type", job => job.employment_type],
          ["Clearance", job => $("search-clearance").querySelector(`option[value="${CSS.escape(job.clearance || "unknown")}"]`)?.textContent],
          ["Closing date", job => job.close_date],
          ["Resume fit", job => job.fit ? `${job.fit.percent}% · ${job.fit.matched} of ${job.fit.required} required skills` : ""],
          ["Missing skills", job => job.fit?.missing?.join(", ") || (job.fit?.required > 0 ? "None identified" : "")],
          ["Source", sourceLabel],
        ];
        table.append(node("tbody", {}, facts.map(([label, value]) => node("tr", {},
          node("th", {scope: "row", text: label}), jobs.map(job => node("td", {text: value(job) || "Unavailable"}))))));
        const close = node("button", {type: "button", autofocus: true, onclick: () => dialog.close()}, "Close");
        const dialog = node("dialog", {class: "ask job-compare-dialog", "aria-labelledby": "job-compare-title"},
          node("h2", {id: "job-compare-title", text: "Compare jobs"}),
          node("div", {class: "job-compare-scroll", tabindex: 0, role: "region", "aria-label": "Job comparison table"}, table),
          node("div", {class: "ask-actions"}, close));
        dialog.addEventListener("close", () => dialog.remove(), {once: true});
        document.body.append(dialog);
        dialog.showModal();
      });

      $("result-show-dismissed").addEventListener("change", () => {
        if (results) renderResults(results, {animate: false});
      });
      $("dismiss-listing").addEventListener("click", () => {
        const current = posting;
        if (!results || !current) return;
        const {el: node} = window.ResumeBuilder;
        const apply = reason => {
          window.SearchState.setDismissal(current, reason);
          const at = [...$("result-list").querySelectorAll(".result")].findIndex(row => row.dataset.key === selectedKey);
          renderResults(results, {animate: false});
          if (reason && !$("result-show-dismissed").checked) {
            showDetailEmpty();
            const rows = $("result-list").querySelectorAll(".result-open");
            (rows[Math.min(Math.max(0, at), rows.length - 1)] || $("result-show-dismissed")).focus();
          } else {
            $("dismiss-listing").textContent = reason ? "Restore to results" : "Dismiss";
          }
        };
        if (window.SearchState.dismissal(current, window.SearchState.dismissed())) {
          try { apply(""); } catch (error) { window.UI.alert(error.message); }
          return;
        }
        const dialog = node("dialog", {class: "ask", "aria-label": "Dismiss this job"});
        const reason = node("select", {"aria-label": "Reason for dismissing"},
          ["Pass for now", "Too senior", "Commute", "Salary", "Work arrangement", "Other"].map(text => node("option", {text})));
        const status = node("p", {role: "status"});
        const cancel = node("button", {type: "button", onclick: () => dialog.close()}, "Cancel");
        const confirm = node("button", {type: "button", class: "primary", onclick: () => {
          try {
            dialog.close();
            apply(reason.value);
            window.UI.undoable("Job dismissed", {undo: () => {
              window.SearchState.setDismissal(current, "");
              if (results) renderResults(results, {animate: false});
              if (posting === current) $("dismiss-listing").textContent = "Dismiss";
            }});
          } catch (error) {
            if (dialog.open) status.textContent = error.message;
            else window.UI.alert(error.message);
          }
        }}, "Dismiss job");
        dialog.append(node("h2", {text: current.position_title}), reason, status, node("div", {class: "ask-actions"}, cancel, confirm));
        dialog.addEventListener("close", () => dialog.remove(), {once: true});
        document.body.append(dialog);
        dialog.showModal();
      });

      const resultNodes = (postings, dismissals) => {
        const row = posting => resultItem(posting, undefined, window.SearchState.dismissal(posting, dismissals));
        if (!groupOn) return postings.map(row);
        return window.SearchState.groupByCompany(postings).flatMap(({company, items}) => items.length < 2 ? items.map(row)
          : [groupHeader(company, items.length), ...items.map(row)]);
      };

      $("group-by-company").addEventListener("change", event => {
        groupOn = event.target.checked;
        try { localStorage.setItem("fistbump.group-by-company", groupOn ? "1" : "0"); } catch { /* it just will not be kept */ }
        if (results) keepPlace(() => renderResults(results, {animate: false}));
      });

      $("result-new-only").addEventListener("change", () => {
        if (results) renderResults(results, {animate: false});
      });
      const coverageLabels = {...SOURCE_NAMES, native: "Native boards", catalog: "Private catalog", community: "Community"};
      const normalizeDiscoveryResults = result => ({
        ...result, postings: (result.postings || []).map(p => p.source === "community"
          ? {...p, _community: true, community_id: p.external_id} : p),
      });

      //fill all results
      const renderResults = (data, {rows = true, animate = true} = {}) => {
        const count = (n, one, many) => `${n.toLocaleString()} ${n === 1 ? one : many}`;
        //one short line; the postings scanned are in the tooltip, so the count never wraps beside the sort
        if (!window.__optimizerBtn) {
          window.__optimizerBtn = document.createElement("button");
          window.__optimizerBtn.type = "button";
          window.__optimizerBtn.textContent = "Query optimizer";
          window.__optimizerBtn.addEventListener("click", async () => {
            try {
              const res = await window.FistBumpAPI.optimizer.suggest();
              window.__optimizerOut.textContent = (res.suggestions || []).length
                ? res.suggestions.map(s => `${s.name}: try ${s.variants.join(" | ")}`).join("\n")
                : "Save a search first; the optimizer suggests wider variants from its keywords.";
            } catch (error) { window.__optimizerOut.textContent = error.message; }
          });
          window.__optimizerOut = document.createElement("div");
          window.__optimizerOut.className = "optimizer-out";
          $("result-counts").parentNode.insertBefore(window.__optimizerBtn, $("result-counts").nextSibling);
          window.__optimizerBtn.after(window.__optimizerOut);
        }
        $("result-counts").textContent = `${data.matched.toLocaleString()}${data.partial ? "+" : ""} ${data.matched === 1 && !data.partial ? "match" : "matches"}` +
          ` \u00b7 ${count(data.boards_searched, "board", "boards")}`;
        $("result-counts").title = `${count(data.postings_scanned, "posting", "postings")} read on ${count(data.boards_searched, "board", "boards")}`;
        renderHiddenNote(data);
        const {note, empty} = describeSearch(data, searchedQuery);
        const titleNote = data.expanded_titles?.length ? `Related titles searched: ${data.expanded_titles.join(", ")}.` : "";
        const offline = window.OfflineBanner.mount($("result-offline"), data, {onRetry: () => searchRetry?.()});
        $("result-note").hidden = !note && !titleNote;
        $("result-note").textContent = [note, titleNote].filter(Boolean).join(" ");
        const filtered = activePinnedSeen && $("result-new-only").checked;
        const candidates = filtered ? data.postings.filter(pinnedChange) : data.postings;
        const dismissals = window.SearchState.dismissed();
        const hidden = candidates.filter(posting => window.SearchState.dismissal(posting, dismissals)).length;
        const visible = $("result-show-dismissed").checked ? candidates : candidates.filter(posting => !window.SearchState.dismissal(posting, dismissals));
        $("result-dismissed-control").hidden = hidden === 0 && !$("result-show-dismissed").checked;
        $("result-new-only-control").hidden = !activePinnedSeen;
        $("result-empty-message").textContent = hidden && !visible.length ? "The listings on this page were dismissed."
          : filtered ? "No new or updated listings on this page." : empty;
        $("result-empty").hidden = visible.length > 0 || (offline && !data.postings.length); //the banner says why
        const coverage = data.coverage || [];
        $("result-coverage").hidden = coverage.length === 0;
        $("result-coverage").textContent = coverage.map(source =>
          [coverageLabels[source.source] || source.source, source.status === "complete" ? `${source.matched} matches` : source.status,
            source.note].filter(Boolean).join(" · ")
        ).join("  |  ");
        //not map(resultItem): map's index argument would land in onOpen
        renderActiveFilters(searchedQuery);
        fitAvailable = searchedQuery.use_resume !== false && data.postings.some(result => result.fit);
        if (rows) {
          const list = $("result-list");
          //A background refresh or filter update must not inherit an entrance still playing on
          //the previous rows; otherwise every replacement row starts together at delay zero.
          if (!animate) list.classList.remove("stagger");
          list.replaceChildren(...resultNodes(visible, dismissals));
          if (animate) window.UI.stagger(list, 22, 10);
          markSelected();
          markSavedRows();
          markSeenRows();
        }

        renderPager();
        offerRelaxation(data, searchedQuery);
        drawChecked();

        $("result-errors").hidden = data.errors.length === 0;
        $("result-errors-list").replaceChildren(
          ...data.errors.map(failed => el("li", `${failed.board}: ${failed.message}`))
        );
      };

      let searchSeq = 0; //counts searches, so an older one that finishes late is ignored
      let pageSeq = 0; //counts page changes and searches, so a slow page cannot land after either

      // Filters crowdsourced community listings (published + local pending) using the active search criteria.
      const searchCommunityListings = async query => {
        if (!window.Community?.loadResources) return {postings: [], scanned: 0};
        const res = await window.Community.loadResources(false).catch(() => ({listings: [], pending: []}));
        const all = [
          ...(res.pending || []).map(x => ({...x, _community: true, community_id: x.id, id: undefined, _pending: true, updated_at: x.added})),
          ...(res.listings || []).map(x => ({...x, _community: true, community_id: x.id, id: undefined, _pending: false, updated_at: x.added})),
        ];
        const kws = (query.keywords || []).map(k => k.toLowerCase()).filter(Boolean);
        const exs = (query.exclude || []).map(e => e.toLowerCase()).filter(Boolean);
        const co = String(query.company || "").trim().toLowerCase();
        const loc = query.radius_miles ? "" : String(query.location || "").trim().toLowerCase();
        const mode = query.work_mode && query.work_mode !== "Any" ? query.work_mode.toLowerCase() : "";
        const cutoff = query.posted_within > 0 ? Date.now() - query.posted_within * 86400000 : 0;
        const matched = all.filter(item => {
          const title = String(item.position_title || "").toLowerCase();
          const company = String(item.company_name || "").toLowerCase();
          const text = String(item.raw_text || "").toLowerCase();
          const place = String(item.location || "").toLowerCase();
          const itemMode = String(item.work_mode || "").toLowerCase();
          if (co && !company.includes(co)) return false;
          if (mode && itemMode !== mode) return false;
          if (loc && !place.includes(loc) && itemMode !== "remote") return false;
          if (cutoff && item.updated_at) {
            const ts = Date.parse(item.updated_at);
            if (!Number.isNaN(ts) && ts < cutoff) return false;
          }
          if (exs.some(e => title.includes(e))) return false;
          if (kws.length && !kws.some(k => title.includes(k) || company.includes(k) || text.includes(k) || String(item.source || "").toLowerCase().includes(k))) return false;
          return true;
        });
        if (!query.radius_miles) return {postings: matched, scanned: all.length};
        const locations = [...new Set(matched.map(item => String(item.location || "")))];
        const nearby = new Set();
        // Validate the origin even when none of the listings match the other filters.
        for (let offset = 0; offset < Math.max(1, locations.length); offset += 500) {
          const batch = locations.slice(offset, offset + 500);
          const {matches} = await window.FistBumpAPI.request(() => window.api.connectors.locationRadius({
            location: query.location, radius_miles: query.radius_miles, locations: batch,
          }));
          batch.forEach((place, i) => { if (matches[i]) nearby.add(place); });
        }
        return {postings: matched.filter(item => nearby.has(String(item.location || ""))), scanned: all.length};
      };

      // ---- Results that arrive sooner and then stay put ----
      //A search whose answer was kept shows that answer at once and asks the boards again in the background. The
      //fresh list never moves what is on screen: if the reader has scrolled or opened a listing, new rows wait behind a
      //"Show" button, and showing them keeps the open listing and its place in the list where they were.
      const freshBar = $("result-fresh");
      let pendingFresh = null; //a newer list held back, so the rows on screen do not move
      let freshTimer = null;
      const hideFresh = () => {
        clearTimeout(freshTimer);
        freshBar.hidden = true;
        freshBar.classList.remove("busy", "fading");
        freshBar.replaceChildren();
      };
      const dropFresh = () => { pendingFresh = null; hideFresh(); };
      const showFresh = (text, {button = null, busy = false, fadeAfter = 0} = {}) => {
        clearTimeout(freshTimer);
        freshBar.hidden = false;
        freshBar.classList.toggle("busy", busy);
        freshBar.classList.remove("fading");
        freshBar.replaceChildren(...[el("span", text), button].filter(Boolean));
        if (fadeAfter) {
          freshTimer = setTimeout(() => {
            freshBar.classList.add("fading");
            freshTimer = setTimeout(hideFresh, 240);
          }, fadeAfter);
        }
      };

      //Runs update() and puts the list back where it was: the open listing stays at the same height, or the first row in view does.
      const keepPlace = update => {
        const rows = () => [...document.querySelectorAll("#result-list .result")];
        const top = listPane.getBoundingClientRect().top;
        const anchor = rows().find(row => row.dataset.key === selectedKey) || rows().find(row => row.getBoundingClientRect().bottom > top);
        const key = anchor?.dataset.key;
        const before = anchor ? anchor.getBoundingClientRect().top : 0;
        update();
        const again = key && rows().find(row => row.dataset.key === key);
        if (again) listPane.scrollTop += again.getBoundingClientRect().top - before;
      };

      const commitFresh = () => {
        if (!pendingFresh) return;
        const data = pendingFresh;
        pendingFresh = null;
        keepPlace(() => {
          pages = new Map([[1, data]]);
          currentPage = 1;
          results = data;
          renderResults(data, {animate: false});
          //inside the update: the line above the list changes height (a button goes, a sentence comes), and the place is kept after it
          showFresh("Showing the newest results", {fadeAfter: 1600});
        });
        syncPinnedSeen(data);
      };

      //What the answer from the boards does to what is on screen.
      const applyFresh = (data, query) => {
        if (currentPage !== 1) { //reading another page: page 1 is simply newer when they come back to it
          pages.set(1, data);
          hideFresh();
          return;
        }
        const change = window.SearchState.diff(results?.postings || [], data.postings || [], keyOf);
        newKeys = new Set(change.added.map(keyOf));
        const untouched = listPane.scrollTop < 8 && !selectedKey; //nothing has been read yet, so nothing can move under the reader
        if (change.same || untouched) {
          pages = new Map([[1, data]]);
          results = data;
          renderResults(data, {rows: !change.same, animate: false});
          syncPinnedSeen(data);
          showFresh("Up to date", {fadeAfter: 1800});
          return;
        }
        pendingFresh = data;
        const added = change.added.length;
        const show = el("button", "Show");
        show.type = "button";
        show.className = "quiet fresh-show";
        show.addEventListener("click", commitFresh);
        showFresh(added ? `${added.toLocaleString()} new ${added === 1 ? "match" : "matches"}` : "The list has changed", {button: show});
      };

      //Paints what was kept for this search, then lets runSearch(query, {background: true}) check it.
      //Shows the loading skeletons briefly first so the entrance animation reads even when the
      //cached answer is instant — the wait is what makes the card-feed animation satisfying.
      const showCached = async (query, cached) => {
        const mine = ++searchSeq;
        pageSeq++; //a newer search or page owns the pane as soon as this wait begins
        $("results-pane").classList.remove("page-loading");
        dropFresh();
        newKeys = new Set();
        main.classList.remove("has-detail");
        searchedQuery = query;
        setSearchBusy(true);
        showLoading("Showing your recent results…", false);
        await new Promise(resolve => setTimeout(resolve, 520));
        if (mine !== searchSeq) return false; //a newer search owns the pane while the skeleton waits
        results = cached.data;
        pages = new Map([[1, cached.data]]);
        currentPage = 1;
        $("result-sort").value = query.sort || "relevance";
        setSearchBusy(false);
        //Reveal the pane before starting the row animations. WebKit can skip CSS animations whose
        //class is added inside a hidden subtree, even when the subtree becomes visible in the same task.
        showState("state-results");
        renderResults(cached.data);

        listPane.scrollTop = 0;
        setChecked(cached.at);
        showFresh(`Showing results from ${window.SearchState.age(cached.at)}. Checking for new listings…`, {busy: true});
        return true;
      };

      //With few matches, the one filter that, taken off, would bring back the most. Each filter is tried on the
      //Home search channel, one at a time, so it never interrupts the search on screen.
      const suggestBox = $("result-suggest");
      let suggestSeq = 0;
      const FEW_MATCHES = 5;
      const offerRelaxation = async (data, query) => {
        const mine = ++suggestSeq;
        suggestBox.hidden = true;
        suggestBox.replaceChildren();
        if (!data || data.matched >= FEW_MATCHES || query.source === "community") return;
        const filters = activeFilters(query);
        if (!filters.some(filter => window.SearchState.canRelax(filter.ids))) return;
        const best = await window.SearchState.bestRelaxation(query, filters, data.matched, async relaxed => {
          const {include_community, ...backendQuery} = relaxed;
          return (await window.FistBumpAPI.suggest({...backendQuery, limit: 1, offset: 0}))?.matched || 0;
        }, {isStale: () => mine !== suggestSeq});
        if (!best || mine !== suggestSeq) return;
        const now = data.matched;
        const apply = el("button", `Remove “${best.filter.text}”`);
        apply.type = "button";
        apply.className = "primary";
        apply.addEventListener("click", () => removeFilter(best.filter));
        suggestBox.replaceChildren(
          el("p", `${now === 0 ? "Nothing matched" : `Only ${now} ${now === 1 ? "match" : "matches"}`}. Without “${best.filter.text}”, about ${best.count.toLocaleString()} would.`),
          apply);
        suggestBox.hidden = false;
        window.UI.play(suggestBox, "settle-in", 220);
      };

      //A search asked before shows its kept answer now, and the boards are asked again behind it.
      const startSearch = async query => {
        const kept = window.SearchState.get(query);
        if (kept) {
          const shown = await showCached(query, kept);
          if (!shown) return; //a newer search superseded the cached wait
        }
        return runSearch(query, {background: Boolean(kept)});
      };

      const serverCommunityFilters = q => Boolean(q.clearance || q.employment_type || q.expand_titles ||
        q.title_expression || q.remote_country || q.sponsorship || q.max_required_years != null);

      //main function to run the search. In the background it only refreshes what is already on screen.
      const MIN_LOADING_MS = 450; //keep the loading state visible long enough for the skeleton and entrance animations to read
      const runSearch = async (query, {background = false} = {}) => {
        searchRetry = () => runSearch(query);
        const previous = {pages, currentPage, results, searchedQuery};
        const mine = ++searchSeq;
        pageSeq++; //a page of the old search must not land on this one
        $("results-pane").classList.remove("page-loading");
        const loadingStartedAt = Date.now();
        if (!background) {
          dropFresh();
          main.classList.remove("has-detail"); //a narrow window goes back to the list
          searchedQuery = query;
          results = null;
          setSearchBusy(true);
        }
        const {include_community, ...backendQuery} = query;
        if (!query.source && include_community && serverCommunityFilters(query)) {
          backendQuery.source = "discovery";
          backendQuery.include_community = true;
        }
        const wide = !query.company && !query.categories.length && boardTotal;
        if (!background) showLoading(query.source === "community"
          ? "Searching community listings…"
          : query.source === "catalog" ? "Searching imported listings…"
          : wide
            ? `Searching ${boardTotal.toLocaleString()} boards… Boards read in the last 6 hours load from this computer; the rest are fetched from Greenhouse, Lever, and Ashby, which takes longer.`
            : "Searching Greenhouse, Lever, and Ashby boards… Boards read in the last 6 hours load from this computer.", true);
        if (!background && !["community", "catalog"].includes(query.source)) watchProgress(mine);

        try {
          let data;
          if (query.source === "discovery" || (query.source === "community" && serverCommunityFilters(query))) {
            data = normalizeDiscoveryResults(await window.FistBumpAPI.search({...backendQuery, include_community, offset: 0}));
          } else if (query.source === "community") {
            const c = await searchCommunityListings(query);
            data = {
              postings: c.postings,
              matched: c.postings.length,
              boards_searched: 1,
              boards_total: 1,
              postings_scanned: c.scanned,
              errors: [],
            };
          } else {
            const [atsData, commData] = await Promise.all([
              window.FistBumpAPI.search({...backendQuery, offset: 0}),
              !query.source && include_community && !serverCommunityFilters(query) ? searchCommunityListings(query) : Promise.resolve(null),
            ]);
            data = backendQuery.source === "discovery" ? normalizeDiscoveryResults(atsData) : atsData;
            if (commData?.postings?.length) {
              data = {
                ...atsData,
                postings: [...commData.postings.slice(0, 10), ...(atsData.postings || [])],
                matched: (atsData.matched || 0) + commData.postings.length,
                postings_scanned: (atsData.postings_scanned || 0) + commData.scanned,
              };
            }
          }
          if (mine !== searchSeq) return; //a newer search owns the page now
          window.SearchState.put(query, data);
          if (query.source !== "community") setChecked(Date.now());
          if (background) {
            applyFresh(data, query);
            return data;
          }
          pages = new Map([[1, data]]);
          currentPage = 1;
          results = data;
          $("result-sort").value = query.sort || "relevance";
          //Keep the loading state visible long enough for the skeleton and entrance animations to read,
          //even when the backend answers from cache in a few milliseconds.
          const elapsed = Date.now() - loadingStartedAt;
          if (elapsed < MIN_LOADING_MS) {
            await new Promise(resolve => setTimeout(resolve, MIN_LOADING_MS - elapsed));
            if (mine !== searchSeq) return; //a newer search owns the page while we waited
          }
          //The rows must be visible when the stagger class is added; otherwise WebKit can skip it.
          showState("state-results");
          renderResults(data);
          syncPinnedSeen(data);
          $("results-pane").scrollTop = 0;
          return data;
        } catch (error) {
          if (mine !== searchSeq) return;
          if (background) {
            //the earlier results stay; say the check did not finish, and let it be tried again
            if (error.message === "Search canceled") { hideFresh(); return; }
            const retry = el("button", "Try again");
            retry.type = "button";
            retry.className = "quiet fresh-show";
            retry.addEventListener("click", () => { searchRetry = null; runSearch(query, {background: true}); showFresh("Checking for new listings…", {busy: true}); });
            showFresh("Could not check for new listings. These are the earlier results.", {button: retry});
            return;
          }
          if (error.message === "Search canceled") {
            //put back what was on screen before this search
            ({pages, currentPage, results, searchedQuery} = previous);
            $("result-sort").value = searchedQuery.sort || "relevance";
            if (results) {
              renderResults(results, {animate: false});
              showState("state-results");
            } else {
              showInitial("Search canceled.", "09-search-stopped");
            }
            return;
          }
          showError(error);
        } finally {
          if (mine === searchSeq && !background) { setSearchBusy(false); stopProgress(); }
        }
      };

      //Pages are numbered from 1. A page is fetched once, then kept until the next search.
      const pageCount = () => Math.min(Math.ceil((results?.matched || 0) / pageSize()), Math.floor(MAX_OFFSET / pageSize()) + 1);

      //page numbers to show: the first, the last and the ones around the current page, with gaps as null
      const pageWindow = (current, total) => {
        const wanted = new Set([1, total]);
        for (let n = current - 2; n <= current + 2; n++) {
          if (n >= 1 && n <= total) wanted.add(n);
        }
        const sorted = [...wanted].sort((a, b) => a - b);
        return sorted.flatMap((n, i) => i > 0 && n - sorted[i - 1] > 1 ? [null, n] : [n]);
      };

      const renderPager = () => {
        const total = pageCount();
        const pager = $("pager");
        pager.removeAttribute("aria-busy");
        pager.hidden = total < 2;
        if (total < 2) return;

        const button = (label, page, {current = false, disabled = false} = {}) => {
          const node = el("button", label);
          node.type = "button";
          node.disabled = disabled;
          if (current) node.setAttribute("aria-current", "page");
          node.addEventListener("click", event => goToPage(page, event.currentTarget));
          return node;
        };
        pager.replaceChildren(
          button("Previous", currentPage - 1, {disabled: currentPage === 1}),
          ...pageWindow(currentPage, total).map(n =>
            n === null ? el("span", "\u2026") : button(String(n), n, {current: n === currentPage})),
          button("Next", currentPage + 1, {disabled: currentPage === total})
        );
      };

      //shows a page of results, asking the backend only if the page is not kept yet
      const PAGE_FEEDBACK_MS = 180;
      const goToPage = async (page, clickedEl) => {
        if (page < 1 || page > pageCount()) return;
        const mine = ++pageSeq;
        searchRetry = () => goToPage(page);
        dropFresh();
        const loadingStartedAt = Date.now();
        let data = pages.get(page);
        let failed = false;

        //Every page click gets immediate feedback, including a kept page or a backend that answers
        //in the same frame. The clicked page lights up at once (the progress bar sits at the top of
        //the pane, out of sight from the pager at the bottom), then breathes until its rows land.
        //The old rows stay put meanwhile; renderPager redraws the true state when they do.
        const pager = $("pager");
        pager.setAttribute("aria-busy", "true");
        const pendingButton = [...pager.querySelectorAll("button")].find(node => node.textContent === String(page)) || clickedEl;
        pager.querySelectorAll("[aria-current]").forEach(node => node.removeAttribute("aria-current"));
        pendingButton?.setAttribute("aria-current", "page");
        pendingButton?.classList.add("page-pending");
        setSearchBusy(true);
        $("pager").querySelectorAll("button").forEach(node => { node.disabled = true; });
        $("results-pane").classList.add("page-loading");
        try {
          if (!data) {
            const {include_community, ...backendQuery} = searchedQuery;
            if (!searchedQuery.source && include_community && serverCommunityFilters(searchedQuery)) {
              backendQuery.source = "discovery";
            }
            if (backendQuery.source === "discovery") {
              backendQuery.include_community = include_community;
              const first = pages.get(1);
              if (first?.discovery_token) backendQuery.discovery_token = first.discovery_token;
            }
            data = await window.FistBumpAPI.search({...backendQuery, offset: (page - 1) * pageSize()});
            if (["discovery", "community"].includes(backendQuery.source)) data = normalizeDiscoveryResults(data);
          }
          if (mine !== pageSeq) return;
          //A short, bounded beat makes cached and very fast pages perceptible without making a
          //real network wait any longer. It is the same feedback budget used for routine state changes.
          const remaining = PAGE_FEEDBACK_MS - (Date.now() - loadingStartedAt);
          if (remaining > 0) {
            await new Promise(resolve => setTimeout(resolve, remaining));
            if (mine !== pageSeq) return;
          }
          pages.set(page, data);
          //a posting is on one page only, since the backend's order is fixed; drop a repeat if the data moved between requests
          const shown = new Set();
          for (const [number, other] of pages) {
            if (number < page) other.postings.forEach(p => shown.add(discoveryKey(p)));
          }
          currentPage = page;
          results = {...data, postings: data.postings.filter(p => !shown.has(discoveryKey(p)))};
          //Reveal before adding the stagger class so WebKit does not skip the entrance animation.
          showState("state-results");
          renderResults(results, {animate: true});
          syncPinnedSeen(results);
          $("results-pane").scrollTop = 0;
        } catch (error) {
          if (mine !== pageSeq) return;
          failed = true;
          if (error.message === "Search canceled") renderPager(); //re-enable the page buttons
          else showError(error);
        } finally {
          if (mine === pageSeq) {
            setSearchBusy(false); //a newer search keeps the button locked
            $("results-pane").classList.remove("page-loading");
            if (failed) renderPager(); //put the highlight back where the results still are
          }
        }
      };

      //rest of script is state handling and button events
      tabs.find.addEventListener("click", () => {
        selectTab("find");
        refreshCollections();
      });
      tabs.paste.addEventListener("click", () => selectTab("paste"));
      tabs.saved.addEventListener("click", () => selectTab("saved"));

      $("search-keywords").addEventListener("input", syncSearchButton);

      searchForm.addEventListener("submit", event => {
        event.preventDefault();

        const rawKeywords = $("search-keywords").value.trim();
        if (looksLikeJobLink(rawKeywords)) {
          loadPosting(rawKeywords);
          return;
        }

        //operators typed in the search box move into the filters that do that work
        const read = window.SearchOperators.parse(rawKeywords, [...$("search-source").options].map(o => o.value).filter(Boolean));
        const note = $("search-operators-note");
        note.hidden = !read;
        if (read) {
          $("search-keywords").value = read.keywords.join(", ");
          $("search-title-expression").value = read.title_expression;
          if (read.skills.length) $("search-skills").value = read.skills.join(", ");
          if (read.source) $("search-source").value = read.source;
          if (read.company) $("search-company").value = read.company;
          note.textContent = `Read as ${window.SearchOperators.describe(read)}`;
        }

        const words = id => $(id).value.split(",").map(word => word.trim()).filter(Boolean);
        const number = id => Math.max(0, parseInt($(id).value, 10) || 0);
        const pay = id => parsePay($(id).value);
        const radiusMiles = number("search-radius");
        const source = $("search-source").value;
        const collection = /^catalog:([1-9]\d*)$/.exec(source);
        //"data analyst, " is "data analyst": stray commas and spaces are tidied in the box as well
        $("search-keywords").value = words("search-keywords").join(", ");
        const skills = words("search-skills");
        $("search-skills").value = skills.join(", ");
        const locationText = $("search-location").value.trim();
        const locations = parseLocations(locationText);
        const query = {
          source: collection ? "catalog" : source,
          ...(collection ? {collection_id: Number(collection[1])} : {}),
          include_community: Boolean($("search-include-community")?.checked),
          ...(source === "discovery" ? {discovery_feeds: DISCOVERY_FEEDS.filter(feed => $(feedField(feed)).checked), discovery_depth: Number($("search-discovery-depth").value) || 100} : {}),
          keywords: words("search-keywords"),
          title_expression: $("search-title-expression").value.trim(),
          location: locationText,
          ...(locations.length && !radiusMiles ? {locations} : {}),
          ...(radiusMiles ? {radius_miles: radiusMiles} : {}),
          ...($("search-max-commute").value !== "" ? {max_commute_miles: number("search-max-commute")} : {}),
          ...($("search-max-hybrid-days").value !== "" ? {max_hybrid_days: number("search-max-hybrid-days")} : {}),
          work_mode: $("search-work-mode").value,
          remote_country: $("search-remote-country").value,
          sponsorship: $("search-sponsorship").value,
          ...($("search-max-required-years").value !== "" ? {max_required_years: number("search-max-required-years")} : {}),
          unknown_eligibility: $("search-unknown-eligibility").value,
          ...($("search-clearance").value ? {clearance: $("search-clearance").value} : {}),
          ...($("search-employment-type").value ? {employment_type: $("search-employment-type").value} : {}),
          ...($("search-expand-titles").checked ? {expand_titles: true} : {}),
          company: $("search-company").value.trim(),
          categories: $("search-industry").value ? [$("search-industry").value] : [],
          posted_within: number("search-posted"),
          exclude: words("search-exclude"),
          ...(skills.length ? {skills, skills_scope: $("search-skills-scope").value} : {}),
          pay_min: pay("search-pay-min"),
          pay_max: pay("search-pay-max"),
          require_pay: $("search-require-pay").checked,
          ...($("search-hide-saved").checked ? {hide_saved: true} : {}),
          ...($("search-hide-seen").checked ? {hide_seen: true} : {}),
          use_resume: $("search-use-resume").checked,
          min_fit: $("search-use-resume").checked ? number("search-min-fit") : 0,
          max_missing: !$("search-use-resume").checked || $("search-max-missing").value === "" ? null : number("search-max-missing"),
          use_ratings: $("search-use-ratings").checked,
          min_pay_rating: $("search-use-ratings").checked ? $("search-min-pay-rating").value : "",
          min_benefits: $("search-use-ratings").checked ? $("search-min-benefits").value : "",
          min_living: $("search-use-ratings").checked ? $("search-min-living").value : "",
          sort: $("result-sort").value,
          limit: window.Prefs.get("pageSize")
        };
        for (const id of ["search-pay-min", "search-pay-max"]) {
          if ($(id).value.trim() && !pay(id)) {
            showInitial("Enter pay as a yearly amount, such as 90000 or 90k.");
            setFiltersOpen(true);
            $(id).focus();
            return;
          }
        }
        if (!query.keywords.length && !query.title_expression && !query.location && !query.radius_miles && !query.categories.length && !query.company && !query.source && !query.skills?.length) {
          showInitial("Enter keywords, a location, a company, an industry, required skills, or paste a Greenhouse, Lever, or Ashby job link.");
          $("search-keywords").focus();
          return;
        }
        saveForm();
        const searchFields = readFields();
        const pinned = findSavedSearch(searchFields);
        activePinnedId = pinned?.id ?? null;
        if (query.hide_seen && pinned) query.search_id = pinned.id; // a saved search's own results never count as seen
        activePinnedSeen = pinned ? new Set(pinned.seen_keys || []) : null;
        activePinnedVersions = new Set((pinned?.seen_keys || []).filter(key => key.includes("::facts::")).map(key => key.split("::facts::")[0]));
        $("result-new-only").checked = false;
        lastCompletedSearch = null;
        syncSaveSearchButton();
        //A search asked before shows its kept answer now, and the boards are asked again behind it.
        //only a search that worked goes into the history and the suggestions
        startSearch(query).then(done => {
          if (!done) return;
          lastCompletedSearch = {fields: searchFields, seenKeys: boundedSeen((done.postings || []).flatMap(seenEntries))};
          window.SearchState.remember(query);
          syncSaveSearchButton();
          recordSearch(searchFields);
          window.Suggest.remember("keywords", query.keywords);
          window.Suggest.remember("location", [query.location]);
          window.Suggest.remember("company", [query.company]);
        });
      });

      $("result-hidden").querySelector("button").addEventListener("click", showHidden);
      $("back-to-results").addEventListener("click", () => main.classList.remove("has-detail"));
      $("reload-listing").addEventListener("click", reloadPosting);
      $("try-again").addEventListener("click", () => searchRetry ? searchRetry() : selectTab("find"));
      $("detail-try-again").addEventListener("click", () => detailRetry ? detailRetry() : showDetailEmpty());
      $("detail-paste-instead")?.addEventListener("click", () => openPasteWithLink(failedLinkUrl));
      $("open-paste")?.addEventListener("click", () => openPasteWithLink(""));
      $("paste-back").addEventListener("click", () => selectTab("find"));

      const jobsApi = window.FistBumpAPI.jobs;

      // ---- Save from ATS search or Community resources (both go through displayPosting) ----
      //The first job ever saved is the one time Pico says so; after that, saving is just the small note where you clicked.
      const celebrateFirstImport = () => window.UI.milestone("first-import", {
        pose: "07-results-found.png",
        title: "Your first saved job",
        text: "Pico filed it. Tailor your resume to it next, or keep searching.",
        action: "Tailor resume",
        onAction: () => tailorFromHere(),
      });

      //Hands the open job on to Tailor, with the way back: the same listing, results and scroll position.
      //Tailor's scripts load on demand, so make sure they are ready before opening it.
      const tailorFromHere = () => {
        const id = posting?.id;
        if (!id) return;
        const label = posting.position_title || "the listing";
        window.App.ensure("tailor").then(() => window.Tailor.open(id, {back: {label, route: "jobs", go: () => window.App.go("jobs")}}));
      };

      $("save-listing").addEventListener("click", async event => {
        const btn = $("save-listing");
        if (btn.dataset.mode === "tailor") {
          tailorFromHere();
          return;
        }
        const current = posting;
        const answer = window.UI.answerAt(event, btn); //the small answer comes before the save has finished
        btn.disabled = true;
        const saved = job => {
          answer.done("Saved");
          if (posting === current) {
            displayPosting({...current, ...job}, fromResults, {quiet: true});
            window.UI.play($("save-listing"), "pop", 380); //the same button, now saying what comes next
          }
          loadSaved();
          notifyJobsChanged();
          celebrateFirstImport();
        };
        try {
          if (current.catalog_id) {
            const job = await window.FistBumpAPI.request(() => window.api.catalog.save(current.catalog_id));
            savedByListing.set(listingKey(current), job.id);
            saved(job);
            return;
          }
          if (current._community) {
            const payload = {
              company_name: current.company_name,
              position_title: current.position_title,
              source: current.raw_text ? "pasted" : "manual",
              raw_text: current.raw_text || undefined,
            };
            if (current.location) payload.location = current.location;
            if (current.work_mode) payload.work_mode = current.work_mode;
            if (current.listing_url) payload.listing_url = current.listing_url;
            if (current.company_url) payload.company_url = current.company_url;
            const job = await jobsApi.create(payload);
            if (job) {
              savedByListing.set(`community/${current.community_id}`, job.id);
              saved(job);
            } else {
              answer.cancel();
              btn.disabled = false;
            }
            return;
          }
          const {imported, refreshed} = await window.FistBumpAPI.importJobs([{source: current.source || "greenhouse", board: current.board, external_id: current.external_id}]);
          const job = imported[0] || refreshed[0];
          if (job) {
            savedByListing.set(listingKey(job), job.id);
            markSavedRows();
            saved(job);
          } else {
            answer.cancel();
            btn.disabled = false;
          }
        } catch (error) {
          answer.cancel();
          btn.disabled = false;
          window.UI.alert(error.message); // for example, the posting has closed (404)
        }
      });



      //A job already saved opens in Saved jobs, where it can be tailored, tracked or archived.
      $("view-saved").addEventListener("click", () => {
        const id = posting?.id;
        if (id) window.JobPage.open(id);
      });

      // ---- Saved tab ----
      //Active, Archived or Trash
      const savedScope = () => ({archived: {archived: "only"}, trash: {trashed: "only"}})[$("saved-scope").value] || {};

      //How long a job stays in the Trash before the app deletes it for good. The wording names the
      //real number, so the Trash and the archive never sound like the same thing.
      let trashDays = 7;
      const applyTrashDays = () => {
        const option = [...$("saved-scope").options].find(o => o.value === "trash");
        if (option) option.textContent = `Trash (deleted in ${trashDays} days)`;
        const trashScopeBtn = document.querySelector('#saved-scope-toggle button[data-scope="trash"]');
        if (trashScopeBtn) trashScopeBtn.title = `Trash (deleted in ${trashDays} days)`;
        $("trash-job").title = `Take this job out of Saved jobs. It is deleted for good after ${trashDays} days unless you restore it first.`;
      };
      const loadTrashDays = async () => {
        try {
          const values = await window.api.settings.get();
          const days = Number(values?.["jobs.trash_days"]);
          if (Number.isFinite(days) && days > 0) trashDays = days;
        } catch {
          //the settings are not there, so the default of a week stands
        }
        applyTrashDays();
      };
      loadTrashDays();
      let savedRows = [];
      const selectedSaved = new Set();

      const syncSavedBulk = () => {
        const bar = $("saved-bulk");
        const selectAll = $("saved-select-all");
        const countEl = $("saved-selected-count");
        const actions = $("saved-bulk-actions");
        const trashBtn = $("saved-bulk-trash");
        if (!bar) return;
        bar.hidden = savedRows.length === 0;
        const shownIds = savedRows.map(j => j.id);
        const picked = shownIds.filter(id => selectedSaved.has(id)).length;
        selectAll.checked = savedRows.length > 0 && picked === savedRows.length;
        selectAll.indeterminate = picked > 0 && picked < savedRows.length;
        countEl.textContent = picked ? `${picked} selected` : "";
        actions.hidden = picked === 0;
        const active = $("saved-scope").value === "";
        if (trashBtn) trashBtn.hidden = !active;
        $("saved-bulk-archive").hidden = !active;
        $("saved-bulk-restore").hidden = active;
      };

      const savedRowItem = job => {
        const item = resultItem(job, row => window.JobPage.open(row.id)); //v3: a saved job opens on its own page
        const check = document.createElement("input");
        check.type = "checkbox";
        check.className = "saved-check";
        check.checked = selectedSaved.has(job.id);
        check.setAttribute("aria-label", `Select ${job.position_title || "job"} at ${job.company_name || "company"}`);
        if (check.checked) item.classList.add("selected-bulk");
        check.addEventListener("click", event => event.stopPropagation());
        check.addEventListener("change", () => {
          if (check.checked) selectedSaved.add(job.id);
          else selectedSaved.delete(job.id);
          item.classList.toggle("selected-bulk", check.checked);
          syncSavedBulk();
        });
        item.prepend(check);
        return item;
      };

      const loadSaved = async () => {
        try {
          const jobs = await jobsApi.list($("saved-q").value.trim(), savedScope());
          savedRows = jobs;
          const validIds = new Set(jobs.map(j => j.id));
          for (const id of [...selectedSaved]) if (!validIds.has(id)) selectedSaved.delete(id);
          loadSavedIndex(); //deleted, trashed and newly saved jobs change which listings read as saved
          $("saved-list").replaceChildren(...jobs.map(savedRowItem));
          $("saved-empty-message").textContent = ({
            archived: "No archived jobs. Archived jobs are hidden from Saved jobs, but nothing is deleted, and you can bring them back any time.",
            trash: `The Trash is empty. A job you move to the Trash is deleted for good after ${trashDays} days, unless you restore it before then.`,
          })[$("saved-scope").value] || "No saved jobs yet. Save one from Find jobs or Paste a job.";
          $("saved-empty").hidden = jobs.length > 0;
          syncSavedBulk();
          markSelected();
        } catch (error) {
          $("saved-empty-message").textContent = error.message;
          $("saved-empty").hidden = false;
        }
      };

      $("saved-select-all")?.addEventListener("change", event => {
        const checked = event.target.checked;
        if (checked) savedRows.forEach(j => selectedSaved.add(j.id));
        else selectedSaved.clear();
        for (const row of $("saved-list").querySelectorAll(".result")) {
          const box = row.querySelector(".saved-check");
          if (box) box.checked = checked;
          row.classList.toggle("selected-bulk", checked);
        }
        syncSavedBulk();
      });

      $("saved-bulk-clear")?.addEventListener("click", () => {
        selectedSaved.clear();
        for (const row of $("saved-list").querySelectorAll(".result")) {
          const box = row.querySelector(".saved-check");
          if (box) box.checked = false;
          row.classList.remove("selected-bulk");
        }
        syncSavedBulk();
      });

      const savedBatchChanged = () => {
        notifyJobsChanged();
        window.dispatchEvent(new CustomEvent("fistbump:applications", {detail: {}}));
        return loadSaved();
      };
      const runSavedBulk = async action => {
        const selection = savedRows.filter(j => selectedSaved.has(j.id));
        const ids = selection.map(j => j.id);
        if (!ids.length) return;
        try {
          const result = action === "delete"
            ? await window.FistBumpAPI.confirmJobDeletion(ids)
            : await jobsApi.batch({action, job_ids: ids});
          if (!result) return;
          const removed = [...result.archived, ...result.trashed, ...result.deleted];
          forgetListingIfMatching(selection.filter(job => removed.includes(job.id)));
          if (removed.includes(posting?.id)) showDetailEmpty();
          selectedSaved.clear();
          await savedBatchChanged();
          const reversible = [...result.archived, ...result.trashed];
          if (!reversible.length) return;
          const summary = [
            result.archived.length ? `Archived ${result.archived.length}` : "",
            result.trashed.length ? `Moved ${result.trashed.length} to Trash` : "",
          ].filter(Boolean).join(" · ");
          window.UI.undoable(summary, {undo: async () => {
            await jobsApi.batch({action: "restore", job_ids: reversible});
            await savedBatchChanged();
          }});
        } catch (error) {
          window.UI.alert(error.message);
        }
      };

      $("saved-bulk-archive")?.addEventListener("click", () => runSavedBulk("archive"));
      $("saved-bulk-trash")?.addEventListener("click", () => runSavedBulk("remove"));
      $("saved-bulk-restore")?.addEventListener("click", () => runSavedBulk("restore"));
      $("saved-bulk-delete")?.addEventListener("click", () => runSavedBulk("delete"));

      $("saved-q").addEventListener("input", loadSaved);
      const syncSavedScopeToggle = () => {
        const cur = $("saved-scope").value;
        document.querySelectorAll("#saved-scope-toggle button[data-scope]").forEach(btn => {
          btn.setAttribute("aria-pressed", String(btn.dataset.scope === cur));
        });
      };
      document.querySelectorAll("#saved-scope-toggle button[data-scope]").forEach(btn => {
        btn.addEventListener("click", () => {
          if ($("saved-scope").value === btn.dataset.scope) return;
          $("saved-scope").value = btn.dataset.scope;
          syncSavedScopeToggle();
          selectedSaved.clear();
          loadSaved();
        });
      });
      $("saved-scope").addEventListener("change", () => { syncSavedScopeToggle(); selectedSaved.clear(); loadSaved(); });
      $("saved-form").addEventListener("submit", event => event.preventDefault());

      // Same shape as loadPosting
      const openSavedJob = async row => {
        detailRetry = () => openSavedJob(row);
        showDetailLoading("Opening the job\u2026");
        const mine = detailSeq;
        try {
          const job = await jobsApi.get(row.id);
          if (mine === detailSeq) displayPosting(job, true);
        } catch (error) {
          if (mine === detailSeq) showDetailError(error);
        }
      };

      // ---- Track, archive and trash (phase 7) ----
      const appsApi = window.FistBumpAPI.applications;

      //the application for a job, archived ones included
      async function applicationFor(jobId) {
        return (await window.FistBumpAPI.applications.list({archived: "include"})).find(a => a.job_id === jobId) || null;
      }

      //says what the open job's own state means: archived is kept, trashed is on its way out
      const stateNote = job => {
        const note = $("job-state");
        note.dataset.state = "";
        if (job?.trashed_at) {
          note.dataset.state = "trash";
          note.textContent = `This job is in the Trash. It is deleted for good after ${trashDays} days, unless you restore it before then.`;
        } else if (job?.archived_at) {
          note.dataset.state = "archive";
          note.textContent = "This job is archived. It is hidden from Saved jobs, but nothing is deleted. Unarchive it to bring it back.";
        } else {
          note.textContent = "";
          note.hidden = true;
          return;
        }
        note.hidden = false;
      };

      //shows the buttons that fit the open saved job: trashed jobs only offer Restore
      async function drawLifecycle(job) {
        const mine = ++lifecycleSeq;
        trackedApp = null;
        const trashed = Boolean(job?.trashed_at);
        const archived = Boolean(job?.archived_at);
        stateNote(job);
        $("track-job").hidden = !job || trashed;
        $("track-job").textContent = "Track";
        $("archive-job").hidden = !job || trashed || archived;
        $("archive-app-option").hidden = true;
        $("unarchive-job").hidden = !job || trashed || !archived;
        $("trash-job").hidden = !job || trashed;
        $("restore-job").hidden = !trashed;
        $("tailor-job").hidden = !job || trashed;
        if (!job || trashed) return;
        try {
          const app = await applicationFor(job.id);
          if (mine !== lifecycleSeq) return;
          trackedApp = app;
          $("track-job").textContent = app ? "Open in tracker" : "Track";
          $("archive-app-option").hidden = !app || archived;
          $("archive-app").checked = true;
        } catch {
          //Track still works; it reports any error itself
        }
      }

      //after a change, the open job and the Saved list are read again
      const refreshJob = async () => {
        const job = await jobsApi.get(posting.id);
        displayPosting(job, fromResults);
        loadSaved();
      };

      $("track-job").addEventListener("click", async () => {
        if (!posting?.id) return;
        try {
          const existing = trackedApp || await applicationFor(posting.id);
          if (existing) return window.App.ensure("tracker").then(() => window.Tracker.open(existing.id));
          const created = await appsApi.create({job_id: posting.id});
          trackedApp = created;
          $("track-job").textContent = "Open in tracker";
          $("archive-app-option").hidden = Boolean(posting.archived_at);
        } catch (error) {
          //409: tracked already, for example from another window; open that row
          const id = error.details?.application_id;
          if (id) return window.App.ensure("tracker").then(() => window.Tracker.open(id));
          window.UI.alert(error.message);
        }
      });

      const archiveJob = async () => {
        const target = posting;
        await jobsApi.archive(target.id, {archive_application: Boolean(trackedApp) && $("archive-app").checked});
        forgetListingIfMatching(target);
        notifyJobsChanged();
        await refreshJob();
      };

      $("archive-job").addEventListener("click", async () => {
        if (!posting?.id) return;
        try {
          await archiveJob();
        } catch (error) {
          window.UI.alert(error.message);
        }
      });

      $("unarchive-job").addEventListener("click", async () => {
        if (!posting?.id) return;
        try {
          await jobsApi.unarchive(posting.id);
          notifyJobsChanged();
          await refreshJob();
        } catch (error) {
          window.UI.alert(error.message);
        }
      });

      //A job with an application cannot go to the Trash, so the archive is offered instead.
      const archiveInstead = async () => {
        if (!await window.UI.ask("This job has an application in the Tracker, so it cannot go to the Trash.\n\nArchive keeps the job hidden without deleting it, and can be undone. Archive it instead?",
          {confirm: "Archive it", title: "Can't trash this job: it has an application"})) return;
        try {
          await archiveJob();
        } catch (archiveError) {
          window.UI.alert(archiveError.message);
        }
      };

      $("trash-job").addEventListener("click", async () => {
        if (!posting?.id) return;
        if (trackedApp) return archiveInstead();
        try {
          const target = posting;
          await jobsApi.trash(target.id);
          forgetListingIfMatching(target);
          notifyJobsChanged();
          showDetailEmpty();
          loadSaved();
          window.UI.undoable(`Moved “${target.position_title}” to the Trash`, {undo: async () => {
            await jobsApi.restore(target.id);
            notifyJobsChanged();
            loadSaved();
          }});
        } catch (error) {
          //409: the job has an application, so it can be archived instead
          if (error.code !== "conflict") return window.UI.alert(error.message);
          await archiveInstead();
        }
      });

      $("restore-job").addEventListener("click", async () => {
        if (!posting?.id) return;
        try {
          await jobsApi.restore(posting.id);
          notifyJobsChanged();
          await refreshJob();
        } catch (error) {
          window.UI.alert(error.message);
        }
      });

      //the tracker opens a job here: show it in the Saved tab
      window.JobParser.openJob = id => window.JobPage.open(id);

      // ---- Tailor: open the saved job in the Tailor view ----
      $("tailor-job").addEventListener("click", () => tailorFromHere());

      // ---- Delete ----
      $("delete-job").addEventListener("click", async () => {
        if (!posting?.id) return;
        const target = posting;
        try {
          if (!await window.FistBumpAPI.confirmJobDeletion([target.id])) return;
          forgetListingIfMatching(target);
          notifyJobsChanged();
          window.dispatchEvent(new CustomEvent("fistbump:applications", {detail: {}}));
          showDetailEmpty();
          loadSaved();
        } catch (error) {
          window.UI.alert(error.message); // the 409 message when an application uses this job
        }
      });

      // ---- Resume fit: runs for every listing that opens, saved or not ----
      let analysisSeq = 0;
      const renderAnalysis = async (id, text = "", data = null) => {
        const box = $("analysis");
        const mine = ++analysisSeq;
        const reqs = () => $("job-glance").querySelector(".glance-reqs");
        box.hidden = !id && !text;
        box.replaceChildren();
        if (!id && !text) return;
        try {
          const [a, master] = await Promise.all([(id ? jobsApi.analyze(id) : jobsApi.analyzeText(text)), window.FistBumpAPI.resume.get()]);
          if (mine !== analysisSeq) return; // a newer job opened meanwhile
          window.FitPanel.render(box, {
            analysis: a, master, key: window.Fit.keyFor(data),
            //the glance at the top and the result row follow each correction
            onChange: adj => {
              window.Listing.fillRequirements(reqs(), adj, {onMore: () => box.scrollIntoView({block: "start", behavior: window.UI.fullMotion() ? "smooth" : "auto"})});
              refreshFitPill(data, adj);
            },
          });
        } catch (error) {
          // includes the 409 "create a profile first"
          if (mine === analysisSeq) box.replaceChildren(window.UI.make("p", {class: "note", text: error.message}));
        }
      };

      // ---- Pay, benefits and cost of living: runs for any posting, saved or not ----
      let costSeq = 0;
      const money = n => `${n < 0 ? "−" : ""}$${Math.abs(Math.round(n)).toLocaleString()}`;
      const PILL = {
        pay: {well_above: "Well above market", above: "Above market", in_line: "At market", below: "Below market", well_below: "Well below market", unknown: "Not compared"},
        benefits: {strong: "Strong", decent: "Decent", basic: "Limited", unclear: "Unclear", unlisted: "Not listed"},
        life: {comfortable: "Comfortable", okay: "Workable", tight: "Tight", short: "Short"},
      };
      const TONE = {well_above: "good", above: "good", in_line: "warn", below: "bad", well_below: "bad", unknown: "ok",
        comfortable: "good", okay: "warn", tight: "bad", short: "bad", strong: "good", decent: "warn", basic: "bad", unclear: "ok", unlisted: "ok"};
      const renderCost = async data => {
        const {el, fill, chips} = window.ResumeBuilder;
        const box = $("cost");
        const mine = ++costSeq;
        box.hidden = true;
        box.replaceChildren();
        if (!data?.raw_text && !data?.pay_min && !data?.position_title) return;
        try {
          const c = await window.FistBumpAPI.cost.analyze({
            title: data.position_title || "", location: data.location || "", work_mode: data.work_mode || "",
            pay_min: data.pay_min || 0, pay_max: data.pay_max || 0, pay_currency: data.pay_currency || "", text: data.raw_text || "",
          });
          if (mine !== costSeq) return; //a newer listing opened meanwhile
          const card = (title, kind, verdict, headline, ...more) => el("div", {class: "cost-card"},
            el("div", {class: "cost-card-head"}, el("h4", {text: title}),
              kind ? el("span", {class: `cost-pill ${TONE[verdict] || "ok"}`, text: PILL[kind][verdict] || verdict}) : null),
            el("p", {text: headline}), ...more);
          const parts = [el("h3", {class: "cost-title", text: "Pay and cost of living"}), window.Listing.marketChip(c), el("p", {class: "cost-summary", text: c.summary})].filter(Boolean);
          const numericCards = [];
          if (c.pay) {
            const range = c.pay.market_mid ? el("p", {class: "cost-meta", text: `Typical for this role here: ${money(c.pay.market_low)} to ${money(c.pay.market_high)}`
              + (c.pay.listed ? `. Posted: ${money(c.pay.min)}${c.pay.max !== c.pay.min ? ` to ${money(c.pay.max)}` : ""}.` : ".")}) : null;
            const desired = c.pay.meets_desired === null || c.pay.meets_desired === undefined ? null
              : el("p", {class: "cost-meta", text: c.pay.meets_desired ? "This meets your minimum desired pay." : "This tops out below your minimum desired pay."});
            parts.push(card("Is the pay competitive?", "pay", c.pay.verdict, c.pay.headline, range, desired));
          }
          const b = c.benefits;
          parts.push(card("Are the benefits good?", "benefits", b.rating, b.headline, b.found.length ? chips(b.found) : null));
          if (c.lifestyle) {
            const l = c.lifestyle;
            //the pay over each stretch of time, before and after tax
            const cell = (text, tag = "td") => el(tag, {text});
            const breakdown = el("table", {class: "cost-table cost-periods"},
              el("caption", {class: "visually-hidden", text: "Pay by period, before and after tax"}),
              el("thead", {}, el("tr", {}, cell("", "th"), cell("Before tax", "th"), cell("After tax", "th"))),
              el("tbody", {}, ...l.periods.map(x => el("tr", {}, cell(x.label), cell(money(x.gross)), cell(money(x.net))))));
            const basis = c.pay?.source === "posting" ? "the posted pay (midpoint of the range)" : "an estimated salary";
            numericCards.push(card("What does the pay come to?", null, null, `Based on ${basis}: ${money(l.gross)} a year. About ${l.tax_rate}% goes to tax (federal, state and local, Social Security and Medicare), leaving ${money(l.periods[0].net)}.`, breakdown));
            const row = (name, amount, cls = "") => el("tr", {class: cls}, el("td", {text: name}), el("td", {text: money(amount)}));
            const table = el("table", {class: "cost-table"},
              el("caption", {class: "visually-hidden", text: `Monthly budget in ${c.location.label}`}),
              el("tbody", {}, row("Pay per month, before tax", l.gross_monthly, "cost-gross"),
                row(`Expected taxes (${l.tax_rate}%)`, -l.tax_monthly),
                row("Take-home pay per month", l.net_monthly, "cost-net"),
                ...l.costs.map(x => row(x.label, -x.amount)),
                row(l.left_monthly >= 0 ? "Left over" : "Short by", Math.abs(l.left_monthly), "cost-left")));
            const taxes = el("p", {class: "cost-meta", text: `Yearly taxes: about ${money(l.federal)} federal, ${money(l.state)} state and local, and ${money(l.payroll)} Social Security and Medicare. Rent is about ${l.rent_share}% of gross pay.`});
            numericCards.push(card(`Can you live well in ${c.location.label}?`, "life", l.verdict, l.headline, table, taxes));
          }
          // the numbers above can be swapped for a diagram drawn from the very
          //same lifestyle figures, so the two views can never disagree
          if (numericCards.length) {
            const flow = window.Sankey?.costFlow(c.lifestyle);
            if (flow) {
              const numeric = el("div", {class: "cost-numeric"}, ...numericCards);
              const visual = el("div", {class: "cost-visual", hidden: true}, flow);
              let shown = false;
              const toggle = el("button", {type: "button", class: "cost-visual-toggle", "aria-pressed": "false", text: "Visual",
                onclick: () => {
                  shown = !shown;
                  numeric.hidden = shown;
                  visual.hidden = !shown;
                  toggle.setAttribute("aria-pressed", String(shown));
                  toggle.textContent = shown ? "Numeric" : "Visual";
                }});
              parts[0] = el("div", {class: "cost-head"}, parts[0], toggle);
              parts.push(numeric, visual);
            } else {
              parts.push(...numericCards);
            }
          }
          for (const note of c.notes) parts.push(el("p", {class: "note", text: note}));
          parts.push(el("p", {class: "cost-meta", text: "Estimates from average figures for one person with a modest budget, not live prices. Taxes are simplified. Use them to compare, then check the real numbers."}));
          const law = window.Listing.payTransparency(c, safeURL);
          if (law) parts.push(law);
          const sources = window.Listing.sources(c, safeURL);
          if (sources) parts.push(sources);
          fill(box, ...parts);
          box.hidden = false;
        } catch {
          //the rest of the listing is unaffected; the analysis is simply not shown
        }
      };

      const PASTE_SPEC = [
        {name: "company_name", label: "Company", required: true},
        {name: "position_title", label: "Title", required: true},
        {name: "location", label: "Location"},
        {name: "work_mode", label: "Work mode", type: "select",
         options: [["", "Not stated"], ["Remote", "Remote"], ["Hybrid", "Hybrid"], ["On-site", "On-site"]]},
        {name: "employment_type", label: "Employment type", placeholder: "e.g. Full-time"},
        {name: "close_date", label: "Application deadline", type: "date"},
        {name: "pay_min", label: "Minimum yearly pay (USD)", type: "number", step: "1", min: "0"},
        {name: "pay_max", label: "Maximum yearly pay (USD)", type: "number", step: "1", min: "0"},
        {name: "company_url", label: "Company website", type: "url", wide: true},
      ];

      const pastePreviewButton = $("paste-preview");
      const setPastePreviewBusy = busy => {
        pastePreviewButton.setAttribute("aria-busy", String(busy));
        pastePreviewButton.setAttribute("aria-disabled", String(busy));
        $("paste-preview-status").textContent = busy ? "Loading preview…" : "";
      };
      const manualPaste = window.ResumeBuilder.makeForm(PASTE_SPEC, {}, {idPrefix: "paste"});
      $("paste-manual").append(manualPaste.el);
      const pasteFields = () => {
        const posting = window.PostingInput.split($("paste-text").value);
        return {url: $("paste-url").value.trim() || posting.url, text: posting.text};
      };
      const syncPasteMode = () => {
        const {url: link, text} = pasteFields();
        const supported = isDirectATSLink(link);
        const site = siteNameFromURL(link);
        const hint = $("paste-hint");
        $("paste-manual").hidden = supported;
        hint.classList.toggle("site-note", Boolean(site));
        hint.textContent = supported
          ? "Fistbump can fetch this listing. Paste the posting text too if you want to use your own copy."
          : text ? "Preview the pasted posting and check its details before saving."
            : site ? `Paste the posting text from ${site} and check the listing details before saving.` : DEFAULT_PASTE_HINT;
      };
      let pastePreviewSeq = 0;
      const invalidatePastePreview = () => {
        pastePreviewSeq++;
        manualPaste.clearErrors();
        setPastePreviewBusy(false);
        $("paste-result").replaceChildren();
      };
      for (const id of ["paste-url", "paste-text"]) {
        $(id).addEventListener("input", () => {
          invalidatePastePreview();
          syncPasteMode();
        });
      }
      const putPostingPaste = (parsed, keepExistingLink = false) => {
        if (parsed.url) $("paste-url").value = parsed.url;
        else if (!keepExistingLink) $("paste-url").value = "";
        if (parsed.text) $("paste-text").value = parsed.text;
        invalidatePastePreview();
        syncPasteMode();
        $("paste-text").focus();
      };
      window.JobParser.pastePosting = value => {
        selectTab("paste");
        putPostingPaste(window.PostingInput.split(value), !$("paste-text").value.trim());
      };
      $("search-keywords").addEventListener("paste", event => {
        const text = event.clipboardData?.getData("text/plain") || "";
        if (!window.PostingInput.looksLikePosting(text)) return;
        event.preventDefault();
        window.JobParser.pastePosting(text);
      });
      for (const id of ["paste-url", "paste-text"]) {
        $(id).addEventListener("paste", event => {
          const value = event.clipboardData?.getData("text/plain") || "";
          const parsed = window.PostingInput.split(value);
          if (!parsed.url && (id === "paste-text" || !parsed.text)) return;
          event.preventDefault();
          putPostingPaste(parsed, true);
        });
      }
      syncPasteMode();

      pastePreviewButton.addEventListener("click", async () => {
        if (pastePreviewButton.getAttribute("aria-busy") === "true") return;
        const {el, fill, chips} = window.ResumeBuilder;
        const mine = ++pastePreviewSeq;
        const {url: rawLink, text: pasted} = pasteFields();
        const listingUrl = rawLink ? normalizeJobLink(rawLink) : "";
        setPastePreviewBusy(true);
        try {
          if (listingUrl) {
            let url;
            try { url = new URL(listingUrl); } catch {}
            if (!url?.hostname.includes(".") || url.username || url.password || !["http:", "https:"].includes(url.protocol)) {
              throw new Error("Enter a valid job listing link.");
            }
          }
          const supported = isDirectATSLink(listingUrl);
          let fetched;
          if (supported) {
            try {
              fetched = await window.FistBumpAPI.link(listingUrl);
            } catch (error) {
              if (!pasted) throw error;
            }
          }
          const text = pasted || fetched?.raw_text || "";
          if (!text.trim()) throw new Error("Paste the job description or enter a Greenhouse, Lever, or Ashby link.");
          const parsed = await jobsApi.parse(text);
          if (mine !== pastePreviewSeq) return;
          const initial = {...parsed.inferred};
          if (fetched) {
            for (const {name} of PASTE_SPEC) if (fetched[name]) initial[name] = fetched[name];
          }
          if (!supported) {
            for (const [name, input] of Object.entries(manualPaste.inputs)) {
              if (!input.value.trim() && initial[name]) input.value = initial[name];
            }
          }
          const postingDetails = () => {
            const details = supported ? initial : manualPaste.read();
            return Object.fromEntries(Object.entries({...details, listing_url: listingUrl || undefined})
              .filter(([, value]) => value != null && value !== ""));
          };
          const skills = (label, list) => list.length ? [el("p", {text: label}), chips(list)] : null;
          const keepLocal = el("input", {type: "checkbox", checked: true});
          const shareBox = el("input", {type: "checkbox"});
          const status = el("p", {class: "hint", role: "status"});
          let savedJob = null;
          let shared = false;
          let busy = false;
          const open = el("button", {type: "button", hidden: true, onclick: () => window.JobPage.open(savedJob.id)}, "Open saved job");
          const save = el("button", {class: "primary", type: "button"});
          const updateAction = () => {
            const keep = keepLocal.checked && !savedJob;
            const share = shareBox.checked && !shared;
            save.disabled = busy || (!keep && !share);
            save.textContent = keep && share ? "Save and share" : share ? "Share listing" : savedJob ? "Saved" : shared ? "Shared" : "Save job";
          };
          keepLocal.addEventListener("change", updateAction);
          shareBox.addEventListener("change", updateAction);
          save.addEventListener("click", async event => {
            if (busy) return;
            if (!supported && !Object.values(manualPaste.inputs).every(input => input.reportValidity())) return;
            const body = postingDetails();
            const answer = window.UI.answerAt(event, save);
            busy = true;
            manualPaste.clearErrors();
            updateAction();
            status.textContent = "";
            try {
              if (keepLocal.checked && !savedJob) {
                if (!pasted && fetched?.board && fetched?.external_id) {
                  const {imported, refreshed} = await window.FistBumpAPI.importJobs([{
                    board: fetched.board, external_id: fetched.external_id, source: fetched.source,
                  }]);
                  savedJob = imported?.[0] || refreshed?.[0];
                  if (!savedJob) throw new Error("The board did not return a saved job.");
                } else {
                  savedJob = await jobsApi.create({...body, source: "pasted", raw_text: text});
                }
                keepLocal.disabled = true;
                open.hidden = false;
                notifyJobsChanged();
                answer.done("Saved");
                celebrateFirstImport();
              }
              if (shareBox.checked && !shared) {
                const result = await window.Community.shareListing({...body, raw_text: text, closes_at: body.close_date});
                if (!["known", "queued"].includes(result?.status)) throw new Error("Sharing could not be confirmed.");
                shared = true;
                shareBox.disabled = true;
                status.textContent = result.status === "known" ? "This listing was already shared." : "Listing sent for community review.";
              }
              if (savedJob) status.textContent = `Saved to your jobs. ${status.textContent}`.trim();
              if (mine === pastePreviewSeq) {
                $("paste-url").value = "";
                $("paste-text").value = "";
                for (const input of Object.values(manualPaste.inputs)) input.value = "";
                syncPasteMode();
              }
            } catch (error) {
              if (savedJob) {
                keepLocal.disabled = true;
                open.hidden = false;
                notifyJobsChanged();
              } else {
                answer.cancel();
              }
              status.textContent = savedJob ? `Saved to your jobs. ${error.message}` : error.message;
              if (!savedJob && !supported) manualPaste.showError(error);
            } finally {
              busy = false;
              updateAction();
            }
          });
          updateAction();

          const review = el("h2", {tabindex: "-1"}, "Review posting");
          fill($("paste-result"),
            review,
            parsed.hidden_text && el("p", {class: "note", text: "Hidden text was removed from this posting."}),
            //the same glance a searched or saved listing opens with
            initial.position_title || initial.company_name
              ? el("div", {class: "paste-glance"},
                  el("p", {class: "paste-glance-title", text: [initial.position_title, initial.company_name].filter(Boolean).join(" at ")}),
                  window.Listing.glance(initial))
              : supported ? el("p", {text: "Review the pasted posting before saving."}) : null,
            skills("Required skills", [...parsed.req_tech_skills, ...parsed.req_soft_skills]),
            skills("Preferred skills", [...parsed.pref_tech_skills, ...parsed.pref_soft_skills]),
            el("fieldset", {class: "paste-share-row"},
              el("legend", {text: "Where should this posting go?"}),
              el("label", {}, keepLocal, "Save to my jobs"),
              el("label", {}, shareBox, "Share with the Fistbump community"),
              el("p", {class: "hint", text: "The listing details and scrubbed posting text go to community review before publication."})),
            el("div", {class: "job-actions paste-save-actions"}, save, open),
            status);
          if (activeTab === "paste" && !main.hidden) {
            review.focus({preventScroll: true});
            review.scrollIntoView({block: "nearest", inline: "nearest", behavior: "instant"});
          }
        } catch (error) {
          if (mine === pastePreviewSeq) fill($("paste-result"), el("p", {class: "note", role: "alert", text: error.message}));
        } finally {
          if (mine === pastePreviewSeq) setPastePreviewBusy(false);
        }
      });

      //The filters row opens from the toolbar. Its button counts the filters in use, so they are not forgotten.
      const DISCOVERY_FEEDS = ["remotive", "arbeitnow", "himalayas", "usajobs", "adzuna", "brave_web"];
      const feedField = source => `search-feed-${source}`;
      const syncDiscoveryFeeds = () => { $("search-discovery-feeds").hidden = $("search-source").value !== "discovery"; };
      $("search-source").addEventListener("change", syncDiscoveryFeeds);
      const ELIGIBILITY_FIELDS = ["search-remote-country", "search-sponsorship", "search-max-required-years"];
      const FILTER_IDS = [...ELIGIBILITY_FIELDS, "search-title-expression", ...DISCOVERY_FEEDS.map(feedField), "search-radius", "search-company", "search-source", "search-include-community", "search-industry", "search-work-mode", "search-clearance", "search-employment-type", "search-expand-titles", "search-posted",
        "search-pay-min", "search-pay-max", "search-exclude", "search-skills", "search-require-pay", "search-hide-saved", "search-hide-seen", "search-min-fit", "search-max-missing",
        "search-min-pay-rating", "search-min-benefits", "search-min-living"];
      const filterInUse = id => {
        const field = $(id);
        if (id.startsWith("search-feed-") && $("search-discovery-feeds").hidden) return false;
        //With the resume off, the fit filters do not apply, so they do not count as in use.
        if ((id === "search-min-fit" || id === "search-max-missing") && !$("search-use-resume").checked) return false;
        if (/^search-min-(pay-rating|benefits|living)$/.test(id) && !$("search-use-ratings").checked) return false;
        if (field.type === "checkbox") return field.checked;
        const value = field.value.trim();
        return value !== "" && value !== "Any" && (value !== "0" || id === "search-max-required-years");
      };
      let shownCount = 0;
      const updateFilterCount = () => {
        const count = FILTER_IDS.filter(filterInUse).length;
        if (count !== shownCount && count > 0) window.UI.play($("filters-count"), "pop", 420); //the badge answers each change
        shownCount = count;
        $("filters-count").hidden = count === 0;
        $("filters-count").textContent = String(count);
        $("filters-toggle").title = count ? (count === 1 ? "1 filter in use" : `${count} filters in use`) : "Show or hide search filters";
      };
      //The filters open as a drawer under the search bar; motion.css grows and shrinks it (see #filters there).
      const setFiltersOpen = open => {
        $("filters").hidden = !open;
        $("filters-toggle").setAttribute("aria-expanded", String(open));
      };
      $("filters-toggle").addEventListener("click", () => setFiltersOpen($("filters").hidden));
      document.addEventListener("pointerdown", event => {
        if ($("filters").hidden) return;
        const t = event.target;
        if ($("filters").contains(t) || $("filters-toggle").contains(t)) return;
        setFiltersOpen(false);
      });
      //an industry on its own is a complete search, so the empty page points straight at it
      $("browse-industry").addEventListener("click", () => {
        setFiltersOpen(true);
        $("search-industry").focus();
      });
      searchForm.addEventListener("input", updateFilterCount);
      searchForm.addEventListener("change", updateFilterCount);

      //industries come from the backend's curated lists; the form still works without them
      let boardTotal = 0; //how many boards an unfiltered search reads, from the categories route
      const companyNames = []; //filled with the curated company names for autocomplete
      window.FistBumpAPI.categories().then(data => {
        companyNames.push(...(data.companies || []));
        boardTotal = data.board_total || 0;
        for (const category of data.categories) {
          const option = el("option", `${category.parent ? "\u00a0\u00a0" : ""}${category.name} (${category.board_count})`);
          option.value = category.id;
          $("search-industry").append(option);
        }
        try {
          //the saved industry could not be chosen until its option existed
          const saved = JSON.parse(localStorage.getItem(FORM_KEY) || "{}")["search-industry"];
          if (saved) $("search-industry").value = saved;
          updateFilterCount();
        } catch {
          //nothing saved
        }
      }).catch(() => {});

      //the search form is kept between launches; pay and word boxes are text, the rest are selects and a checkbox
      const FORM_IDS = [...ELIGIBILITY_FIELDS, "search-title-expression", "search-unknown-eligibility", ...DISCOVERY_FEEDS.map(feedField), "search-discovery-depth", "search-keywords", "search-location", "search-radius", "search-company", "search-source", "search-include-community", "search-work-mode", "search-clearance", "search-employment-type", "search-expand-titles", "search-industry",
        "search-posted", "search-pay-min", "search-pay-max", "search-exclude", "search-skills", "search-skills-scope", "search-require-pay", "search-hide-saved", "search-hide-seen", "search-use-resume",
        "search-min-fit", "search-max-missing", "search-use-ratings", "search-min-pay-rating", "search-min-benefits", "search-min-living"];
      const FORM_KEY = "fistbump.search-form";

      const collectionOptions = $("search-catalog-collections");
      const sourceField = $("search-source");
      const selectSearchSource = value => {
        if (/^catalog:[1-9]\d*$/.test(value) && ![...sourceField.options].some(option => option.value === value)) {
          const option = document.createElement("option");
          option.value = value;
          option.textContent = "Unavailable collection";
          collectionOptions.append(option);
          collectionOptions.hidden = false;
        }
        sourceField.value = value;
        syncDiscoveryFeeds();
      };
      const refreshCollections = async () => {
        if (!window.api?.catalog?.collections) return;
        try {
          const rows = await window.FistBumpAPI.request(() => window.api.catalog.collections());
          const selected = sourceField.value;
          const {el} = window.ResumeBuilder;
          collectionOptions.replaceChildren(...rows.map(row =>
            el("option", {value: `catalog:${row.id}`, text: row.name})));
          collectionOptions.hidden = rows.length === 0;
          selectSearchSource(selected);
        } catch {
          // Other sources remain available.
        }
      };

      //the form as an object, and back
      const readFields = () => {
        const fields = {};
        for (const id of FORM_IDS) fields[id] = $(id).type === "checkbox" ? $(id).checked : $(id).value;
        return fields;
      };
      const fieldDefault = field => {
        if (field.type === "checkbox") return field.defaultChecked;
        if (field.options) return [...field.options].find(option => option.defaultSelected)?.value ?? field.options[0]?.value ?? "";
        return field.defaultValue;
      };
      const applyFields = fields => {
        for (const id of FORM_IDS) {
          const field = $(id);
          const value = fields[id] ?? fieldDefault(field);
          if (id === "search-source") selectSearchSource(String(value));
          else if (field.type === "checkbox") field.checked = value === true;
          else field.value = String(value);
        }
        applyResumeSwitch();
        applyRatingsSwitch();
        updateFilterCount();
      };

      //The resume switch turns the fit filters and the skill ranking off. The two boxes it holds
      //are greyed out then, and their values are not sent.
      const applyResumeSwitch = () => {
        const on = $("search-use-resume").checked;
        $("search-min-fit").disabled = !on;
        $("search-max-missing").disabled = !on;
        updateFilterCount();
      };
      $("search-use-resume").addEventListener("change", applyResumeSwitch);

      //The ratings switch does the same for the three rating filters. Sorting by a part that is switched off is
      //not possible, so those sort choices are greyed out and the sort goes back to Best match.
      const applyRatingsSwitch = () => {
        const on = $("search-use-ratings").checked;
        for (const id of ["search-min-pay-rating", "search-min-benefits", "search-min-living"]) $(id).disabled = !on;
        applySortChoices();
        updateFilterCount();
      };
      const applySortChoices = () => {
        const resume = $("search-use-resume").checked;
        const ratings = $("search-use-ratings").checked;
        for (const option of $("result-sort").options) {
          option.disabled = (option.value === "fit" && !resume) || (["pay", "benefits", "living", "overall"].includes(option.value) && !ratings);
        }
        if ($("result-sort").selectedOptions[0]?.disabled) $("result-sort").value = "relevance";
      };
      $("search-use-ratings").addEventListener("change", applyRatingsSwitch);
      $("search-use-resume").addEventListener("change", applySortChoices);
      applyResumeSwitch();
      applyRatingsSwitch();

      const saveForm = () => {
        try {
          localStorage.setItem(FORM_KEY, JSON.stringify(readFields()));
        } catch {
          //storage can be unavailable; the form just starts empty next time
        }
      };
      const restoreForm = () => {
        try {
          applyFields(JSON.parse(localStorage.getItem(FORM_KEY) || "{}"));
        } catch {
          //a damaged saved form is ignored
        }
      };

      //pay is typed as 90000, 90,000, $90k or 90K; a blank or unreadable box means no limit
      const parsePay = text => {
        const match = String(text).replace(/[$,\s]/g, "").match(/^(\d+(?:\.\d+)?)(k?)$/i);
        return match ? Math.round(parseFloat(match[1]) * (match[2] ? 1000 : 1)) : 0;
      };
      const payLabel = amount => amount >= 1000 ? `$${Math.round(amount / 1000)}k` : `$${amount}`;

      //The location box accepts several places separated by commas ("Boston, NYC, Remote"). A
      //two-letter part is a state code and stays with the city before it, so "Columbia, SC, Boston"
      //is Columbia (in South Carolina) and Boston rather than three places. Mirrors the backend.
      const parseLocations = text => {
        const out = [];
        for (const part of String(text ?? "").split(",").map(p => p.trim()).filter(Boolean)) {
          if (out.length && /^[a-zA-Z]{2}$/.test(part)) out[out.length - 1] += `, ${part}`;
          else out.push(part);
        }
        return out;
      };

      //Recent searches: the form fields of each search that ran, newest first, kept on this computer only.
      const HISTORY_KEY = "fistbump.search-history";
      const HISTORY_MAX = 15;
      const loadHistory = () => {
        try {
          const list = JSON.parse(localStorage.getItem(HISTORY_KEY) || "[]");
          return Array.isArray(list) ? list.filter(entry => entry && typeof entry.fields === "object" && entry.fields) : [];
        } catch {
          return [];
        }
      };
      const storeHistory = list => {
        try {
          if (list.length) localStorage.setItem(HISTORY_KEY, JSON.stringify(list));
          else localStorage.removeItem(HISTORY_KEY);
        } catch {
          //history is a convenience; losing it is fine
        }
      };

      //Describes a search in full: a title (what was searched for) and every option that narrowed it.
      //The industry's name is kept with the entry, since the select may not be filled when the list is drawn.
      //keywords as a clean, comma-separated line
      const tidy = value => String(value ?? "").split(",").map(w => w.trim()).filter(Boolean).join(", ");
      const describeFields = (fields, industryName = "") => {
        const text = id => id === "search-keywords" ? tidy(fields[id]) : String(fields[id] ?? "").trim();
        const optionText = (id, value) => ($(id).querySelector(`option[value="${CSS.escape(value)}"]`)?.textContent || "").trim();
        const industry = text("search-industry")
          ? (industryName || optionText("search-industry", text("search-industry")).replace(/\s*\(\d+\)$/, "")).trim()
          : "";
        const place = text("search-location");
        const company = text("search-company");

        const src = text("search-source");
        const srcName = src ? (SOURCE_NAMES[src] || src) : "";
        const title = text("search-keywords") || (company && `Jobs at ${company}`) || industry || (place && `Jobs in ${place}`) || (srcName && `${srcName} jobs`) || "All jobs";
        const details = [];
        if (text("search-radius")) details.push(`within ${text("search-radius")} miles of ${place || "your resume location"}`);
        else if (text("search-keywords") && place) details.push(`in ${place}`);
        else if (!text("search-keywords") && (company || industry) && place) details.push(`in ${place}`);
        if (text("search-keywords") && company) details.push(`at ${company}`);
        if (srcName && title !== `${srcName} jobs`) details.push(`on ${srcName}`);
        if (industry && title !== industry) details.push(industry);
        if (text("search-remote-country")) details.push(`Remote in ${text("search-remote-country")}`);
        if (text("search-sponsorship")) details.push(`Sponsorship ${text("search-sponsorship") === "available" ? "offered" : "unavailable"}`);
        if (text("search-max-required-years")) details.push(`Up to ${text("search-max-required-years")} years required`);
        if (text("search-work-mode") && text("search-work-mode") !== "Any") details.push(`${text("search-work-mode")} only`);
        if (text("search-posted") && text("search-posted") !== "0") {
          details.push(optionText("search-posted", text("search-posted")).toLowerCase());
        }
        const min = parsePay(text("search-pay-min"));
        const max = parsePay(text("search-pay-max"));
        if (min && max) details.push(`pay ${payLabel(min)} to ${payLabel(max)}`);
        else if (min) details.push(`pay at least ${payLabel(min)}`);
        else if (max) details.push(`pay up to ${payLabel(max)}`);
        if (fields["search-require-pay"] === true) details.push("only postings that list pay");
        const exclude = text("search-exclude");
        if (exclude) details.push(`leaving out ${exclude}`);
        //With the resume off, the fit is not part of the search, so it is not part of the summary.
        if ($("search-use-resume").checked) {
          if (text("search-min-fit") && text("search-min-fit") !== "0") details.push(`fit ${optionText("search-min-fit", text("search-min-fit")).toLowerCase()}`);
          if (text("search-max-missing") !== "" && text("search-max-missing") !== undefined) details.push(text("search-max-missing") === "0" ? "no missing skills" : `${optionText("search-max-missing", text("search-max-missing")).toLowerCase()} missing skills`);
        }
        if ($("search-use-ratings").checked) {
          for (const [id, label] of [["search-min-pay-rating", "pay"], ["search-min-benefits", "benefits"], ["search-min-living", "cost of living"]]) {
            if (text(id)) details.push(`${label} ${text(id) === "good" ? "good" : "fair or better"}`);
          }
        }
        return {title, details};
      };

      const sameSearch = (a, b) => FORM_IDS.every(id => {
        const fallback = fieldDefault($(id));
        return String(a[id] ?? fallback) === String(b[id] ?? fallback);
      });

      //the history menu opens over the page and closes when the user picks something or clicks elsewhere
      const setHistoryOpen = open => {
        $("history").hidden = !open;
        $("history-toggle").setAttribute("aria-expanded", String(open));
      };
      $("history-close").addEventListener("click", () => {
        setHistoryOpen(false);
        $("history-toggle").focus();
      });
      $("history-toggle").addEventListener("click", () => setHistoryOpen($("history").hidden));
      document.addEventListener("mousedown", event => {
        if (!$("history").hidden && !$("history").parentElement.contains(event.target)) setHistoryOpen(false);
      });
      document.addEventListener("keydown", event => {
        if (event.key === "Escape" && !$("history").hidden && !event.defaultPrevented) {
          event.preventDefault();
          setHistoryOpen(false);
          $("history-toggle").focus();
        }
      });

      const renderHistory = () => {
        const list = loadHistory();
        $("history-toggle").disabled = list.length === 0;
        $("history-toggle").title = list.length ? "Recent searches" : "No recent searches yet";
        if (list.length === 0) setHistoryOpen(false);
        $("history-list").replaceChildren(...list.map((entry, index) => {
          const item = document.createElement("li");
          const run = document.createElement("button");
          run.type = "button";
          run.className = "history-run";
          const {title, details} = describeFields(entry.fields, entry.industry);
          const label = document.createElement("span");
          label.className = "history-label";
          label.append(el("strong", title));
          if (details.length) label.append(el("small", details.join(" \u00b7 ")));
          run.append(label, el("span", ago(entry.at).replace("Updated ", "")));
          run.title = [title, ...details].join(", ");
          run.addEventListener("click", () => {
            if (searchButton.disabled) return;
            setHistoryOpen(false);
            applyFields(entry.fields);
            saveForm();
            searchForm.requestSubmit();
          });
          const remove = el("button", "Remove");
          remove.type = "button";
          remove.className = "history-remove";
          remove.setAttribute("aria-label", `Remove "${title}" from history`);
          remove.addEventListener("click", () => {
            storeHistory(loadHistory().filter((_, i) => i !== index));
            renderHistory();
          });
          item.append(run, remove);
          return item;
        }));
        window.dispatchEvent(new Event("fistbump:history"));
      };

      //called when a search starts; a search already in the list moves to the top
      const recordSearch = fields => {
        const list = loadHistory().filter(entry => !sameSearch(entry.fields, fields));
        const industry = fields["search-industry"]
          ? ($("search-industry").selectedOptions[0]?.textContent || "").replace(/\s*\(\d+\)$/, "").trim()
          : "";
        list.unshift({fields, industry, at: new Date().toISOString()});
        storeHistory(list.slice(0, HISTORY_MAX));
        renderHistory();
      };

      //Clear history also forgets the recent entries each box suggests
      $("clear-history").addEventListener("click", () => window.JobParser.clearHistory());

      // Saved searches are visible in the search bar. History only contains recent searches.
      const SAVED_SEARCH_INLINE_LIMIT = 5;
      let showAllSavedSearches = false;
      let savedSearches = [];
      let schedules = new Map();
      let activePinnedId = null;
      let activePinnedSeen = null;
      let activePinnedVersions = new Set();
      let lastCompletedSearch = null;
      let savingSearch = false;
      $("open-search-profiles").addEventListener("click", () => window.SearchProfiles.open(readFields(), fields => {
        applyFields(fields);
        saveForm();
        syncSaveSearchButton();
        setFiltersOpen(true);
        $("search-keywords").focus();
      }, describeFields));
      const saveSearchButton = $("pin-search");
      const saveSearchStatus = $("save-search-status");

      const savedFields = entry => {
        try { return JSON.parse(entry.query_json) || {}; }
        catch { return {}; }
      };
      const findSavedSearch = fields => savedSearches.find(entry => sameSearch(savedFields(entry), fields));
      const syncSaveSearchButton = () => {
        const finished = lastCompletedSearch && sameSearch(lastCompletedSearch.fields, readFields());
        const saved = finished && Boolean(findSavedSearch(lastCompletedSearch.fields));
        saveSearchButton.hidden = !finished;
        saveSearchButton.disabled = savingSearch || saved;
        saveSearchButton.dataset.saved = String(Boolean(saved));
        saveSearchButton.title = saved ? "Search saved" : "Save search";
        saveSearchButton.setAttribute("aria-label", saveSearchButton.title);
      };

      const savedSearchesMore = $("saved-searches-more");
      const renderSavedSearches = () => {
        $("saved-searches-section").hidden = savedSearches.length === 0;
        const list = $("saved-searches-list");
        const focused = document.activeElement?.dataset.savedSearchId;
        window.SearchTracks?.bar($("search-tracks"), savedSearches);
        const inTrack = window.SearchTracks?.visible(savedSearches) ?? savedSearches;
        const hasMore = inTrack.length > SAVED_SEARCH_INLINE_LIMIT;
        if (!hasMore) showAllSavedSearches = false;
        savedSearchesMore.hidden = !hasMore;
        savedSearchesMore.setAttribute("aria-expanded", String(showAllSavedSearches));
        savedSearchesMore.textContent = showAllSavedSearches ? "Show fewer" : `Show all (${inTrack.length})`;
        const visible = showAllSavedSearches ? inTrack : inTrack.slice(0, SAVED_SEARCH_INLINE_LIMIT);
        list.replaceChildren(...visible.map(entry => {
          const item = el("li");
          const run = el("button", entry.name);
          run.type = "button";
          run.className = "saved-search-run";
          run.dataset.savedSearchId = entry.id;
          run.title = [entry.name, ...describeFields(savedFields(entry)).details].join(" · ");
          run.addEventListener("click", () => window.JobParser.runSavedSearch(entry));

          const remove = el("button");
          remove.append(window.UI.icon("x"));
          remove.type = "button";
          remove.className = "saved-search-remove";
          remove.title = "Remove saved search";
          remove.setAttribute("aria-label", `Remove saved search "${entry.name}"`);
          remove.addEventListener("click", async () => {
            remove.disabled = true;
            try {
              await window.FistBumpAPI.savedSearches.delete(entry.id);
              savedSearches = savedSearches.filter(search => search.id !== entry.id);
              if (activePinnedId === entry.id) { activePinnedId = null; activePinnedSeen = null; }
              renderSavedSearches();
              (list.querySelector("button") || $("search-keywords")).focus();
              saveSearchStatus.textContent = "Saved search removed.";
            } catch (err) {
              remove.disabled = false;
              window.UI.alert(err.message);
            }
          });
          item.append(run);
          if (window.api?.savedSearches?.setSchedule) {
            const timer = el("button", schedules.has(entry.id) ? "Scheduled" : "Schedule");
            timer.type = "button";
            timer.className = "quiet";
            timer.setAttribute("aria-label", `Schedule "${entry.name}"`);
            timer.addEventListener("click", () => window.SearchChecks.open(entry, schedules.get(entry.id), loadSavedSearches));
            item.append(timer);
          }
          const track = window.SearchTracks?.picker(entry);
          if (track) item.append(track);
          item.append(remove);
          return item;
        }));
        if (focused) list.querySelector(`[data-saved-search-id="${CSS.escape(focused)}"]`)?.focus();
        syncSaveSearchButton();
      };

      savedSearchesMore.addEventListener("click", () => {
        showAllSavedSearches = !showAllSavedSearches;
        renderSavedSearches();
      });

      window.SearchTracks?.onChange(renderSavedSearches);
      const loadSavedSearches = async () => {
        if (!window.api?.savedSearches?.list) return;
        await window.SearchTracks?.load();
        try {
          const [searches, scheduled] = await Promise.all([
            window.FistBumpAPI.savedSearches.list(),
            window.api.savedSearches.schedules
              ? window.FistBumpAPI.request(() => window.api.savedSearches.schedules()).catch(() => [])
              : Promise.resolve([]),
          ]);
          savedSearches = searches;
          schedules = new Map(scheduled.map(entry => [entry.search_id, entry]));
          renderSavedSearches();
        } catch {
          // The rest of job search is available when saved searches cannot be read.
        }
      };

      saveSearchButton.addEventListener("click", async () => {
        const completed = lastCompletedSearch;
        if (!completed || !sameSearch(completed.fields, readFields()) || findSavedSearch(completed.fields) || savingSearch) return;
        const {title} = describeFields(completed.fields);
        // The API caps the UTF-8 name at 120 bytes.
        const encoder = new TextEncoder();
        let name = "";
        for (const char of title) {
          if (encoder.encode(name + char).length > 120) break;
          name += char;
        }
        savingSearch = true;
        syncSaveSearchButton();
        try {
          const saved = await window.FistBumpAPI.savedSearches.create({
            name, query_json: JSON.stringify(completed.fields), seen_keys: completed.seenKeys,
          });
          savedSearches.unshift(saved);
          renderSavedSearches();
          saveSearchStatus.textContent = `${name} saved.`;
        } catch (err) {
          window.UI.alert(err.message, "Could not save search");
        } finally {
          savingSearch = false;
          syncSaveSearchButton();
        }
      });

      const syncPinnedSeen = data => {
        const entry = savedSearches.find(search => search.id === activePinnedId);
        if (!entry || !window.api?.savedSearches?.markSeen) return;
        const current = new Set(data.postings.map(discoveryKey));
        const retained = (entry.seen_keys || []).filter(key => {
          const marker = key.indexOf("::facts::");
          return marker < 0 || !current.has(key.slice(0, marker));
        });
        const merged = new Set([...retained, ...data.postings.flatMap(seenEntries)]);
        window.FistBumpAPI.savedSearches.markSeen(entry.id, boundedSeen(merged)).then(updated => {
          const index = savedSearches.findIndex(search => search.id === entry.id);
          if (index >= 0) savedSearches[index] = updated;
        }).catch(() => {});
      };

      restoreForm();
      refreshCollections();
      renderHistory();
      loadSavedSearches();
      searchForm.addEventListener("change", () => { saveForm(); syncSaveSearchButton(); });
      searchForm.addEventListener("input", syncSaveSearchButton);

      //The "show under each result" boxes act at once, on the results already on screen.
      syncShowBoxes();
      document.addEventListener("change", event => {
        const box = event.target.closest?.("input[data-show]");
        if (!box) return;
        show = {...show, [box.dataset.show]: box.checked};
        try { localStorage.setItem(SHOW_KEY, JSON.stringify(show)); } catch { /* the choice lasts until the app closes */ }
        if (results) renderResults(results, {animate: false});
        if (activeTab === "saved") loadSaved();
      });

      $("clear-search").addEventListener("click", () => {
        searchForm.reset();
        syncDiscoveryFeeds();
        syncShowBoxes(); //reset clears every box in the form; the display choices are not part of the search
        try { localStorage.removeItem(FORM_KEY); } catch { /* nothing saved to remove */ }
        applyResumeSwitch();
        applyRatingsSwitch();
        syncSaveSearchButton();
        $("search-keywords").focus();
      });

      $("cancel-search").addEventListener("click", () => window.FistBumpAPI.cancelSearch());

      $("result-sort").addEventListener("change", () => {
        if (results) startSearch({...searchedQuery, sort: $("result-sort").value});
      });

      window.Suggest.attach($("search-company"), {key: "company", fixed: companyNames});
      window.Suggest.attach($("search-keywords"), {key: "keywords", fixed: window.Suggest.TITLES, list: true});
      window.Suggest.attach($("search-location"), {key: "location", fixed: window.Suggest.PLACES});

      //In the results: J and K open the next and previous listing. D dismisses it, S saves it, and T tailors a resume to it.
      document.addEventListener("keydown", event => {
        if (event.defaultPrevented || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return;
        if (main.hidden || activeTab !== "find" || $("state-results").hidden || document.querySelector("dialog[open]")) return;
        const target = event.target;
        if (target?.closest?.("input, textarea, select, [contenteditable]")) return;
        const key = event.key.toLowerCase();
        if (key === "j" || key === "k") {
          const rows = [...document.querySelectorAll("#result-list .result")];
          if (!rows.length) return;
          const at = rows.findIndex(row => row.dataset.key === selectedKey);
          const next = key === "j" ? Math.min(rows.length - 1, at + 1) : Math.max(0, at < 0 ? 0 : at - 1);
          const open = rows[next].querySelector(".result-open");
          event.preventDefault();
          open.click();
          open.focus({preventScroll: true});
          rows[next].scrollIntoView({block: "nearest"});
        } else if (key === "d" && posting && !$("dismiss-listing").hidden) {
          event.preventDefault();
          $("dismiss-listing").click();
        } else if ((key === "s" || key === "t") && posting) {
          const button = $("save-listing");
          if (button.disabled || button.hidden || (button.dataset.mode === "tailor") !== (key === "t")) return;
          event.preventDefault();
          button.click();
        }
      });

      //Cmd/Ctrl+F focuses this view's search. Escape closes filters or returns from Paste.
      document.addEventListener("keydown", event => {
        if (event.defaultPrevented || main.hidden || document.querySelector("dialog[open]")) return;
        const mod = window.api?.platform === "darwin" ? event.metaKey : event.ctrlKey;
        if (mod && !event.shiftKey && !event.altKey && event.key === "f") {
          event.preventDefault();
          const box = activeTab === "settings" ? $("settings-search") : $("search-keywords");
          box.focus();
          box.select();
        } else if (event.key === "Escape") {
          if (activeTab === "paste") {
            event.preventDefault();
            selectTab("find");
          } else if (!$("filters").hidden) {
            setFiltersOpen(false);
            $("filters-toggle").focus();
          }
        }
      });

      //What the settings page needs from this view.
      window.JobParser.selectTab = selectTab;
      window.JobParser.historyCount = () => loadHistory().length;
      window.JobParser.clearHistory = () => {
        storeHistory([]);
        window.Suggest.clearRecent();
        try { localStorage.removeItem(LISTING_KEY); } catch { /* nothing saved to remove */ }
        renderHistory();
      };

      //What Home needs: run a recent search again, or reopen the last listing.
      window.JobParser.runSearch = fields => {
        selectTab("find");
        if (searchButton.disabled) return;
        applyFields(fields);
        saveForm();
        searchForm.requestSubmit();
      };
      window.JobParser.openRadiusFilter = () => {
        setFiltersOpen(true);
        $("search-radius").focus();
      };
      window.JobParser.applyPluginPreset = preset => {
        applyFields({
          "search-keywords": (preset.keywords || []).join(", "),
          "search-exclude": (preset.exclude || []).join(", "),
          "search-location": preset.location,
          "search-work-mode": preset.work_mode,
          "search-source": preset.source,
          "search-clearance": preset.clearance,
          "search-employment-type": preset.employment_type,
          "search-require-pay": Boolean(preset.require_pay),
          "search-radius": preset.radius_miles ? String(preset.radius_miles) : "",
        });
        saveForm();
        syncSaveSearchButton();
        setFiltersOpen(true);
        $("search-keywords").focus();
      };
      window.JobParser.runSavedSearch = entry => {
        if (searchButton.disabled) return;
        applyFields(savedFields(entry));
        searchForm.requestSubmit();
      };
      window.JobParser.openListing = saved => {
        selectTab("find");
        openSaved(saved);
      };
      window.JobParser.resetForm = () => $("clear-search").click();

      //A new page size or sort applies from the next search; the sort select starts at the saved default.
      $("result-sort").value = window.Prefs.get("defaultSort");
      window.Prefs.onChange(key => {
        if (key === "defaultSort" && !results) $("result-sort").value = window.Prefs.get("defaultSort");
        if (key === "showLogos" && results) renderResults(results, {animate: false});
      });

      showDetailEmpty();
      selectTab("find");
      loadSavedIndex();
      //jobs saved, trashed or removed elsewhere change which listings read as saved
      window.addEventListener("fistbump:jobs", () => loadSavedIndex());
      window.addEventListener("focus", () => {
        if (!main.hidden) {
          loadSavedSearches();
          refreshCollections();
        }
      });
    }
  };

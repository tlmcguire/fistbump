//the tailor view. pick a saved job, generate suggestions, decide on each one, build the tailored resume,
//and see it as changes or as the PDF it will export
(() => {
  window.Tailor = {
    jobId: null,
    back: null,           //{label, go}: the page the person came from, so Back returns to the same listing
    baseResumeId: undefined, //a resume version chosen before arriving; undefined keeps whatever was picked last

    //Find jobs, the Job page and Home call this from "Tailor resume". opts.back says where Back goes ({label, go}), and
    //opts.baseResumeId carries the resume version chosen there (null is the master resume).
    open(id, opts = {}) {
      this.jobId = id;
      this.back = opts.back || null;
      this.baseResumeId = opts.baseResumeId;
      window.App.go("tailor");
    },

    mount(container) {
      const {el, fill, exportFile, savedNote} = window.ResumeBuilder;
      const {icon, pico, ask, confirmFirst, motion, play, stagger, countTo} = window.UI;
      const api = window.FistBumpAPI;
      // what a screen reader is told. Sentences go through I18n.t, once per event (never per token or tick).
      const T = (text, ...args) => window.I18n ? window.I18n.t(text, ...args) : text.replace(/\{(\d)\}/g, (_, n) => args[n] ?? "");
      const TR = text => window.I18n ? window.I18n.translate(text) : text;
      const speak = (text, assertive = false) => window.UI.announce(text, {assertive});
      const speech = window.StreamSpeech?.create({say: speak});
      const SECTION = {header: "Header", summary: "Summary", experience: "Experience", education: "Education", skills: "Skills"};
      const CHANGE = {changed: "Changed", added: "Added", removed: "Removed"};
      const STATUS = {queued: "Starting", running: "Writing", done: "Ready", failed: "Failed", canceled: "Canceled"};
      const ENGINE = {local: "Local model", remote: "Remote provider", rules: "Built-in rules"};
      const STATE = {
        pending: {label: "To review", icon: "clock"},
        accepted: {label: "Accepted", icon: "check"},
        rejected: {label: "Rejected", icon: "x"},
        edited: {label: "Edited by you", icon: "pencil"},
      };

      let jobId = window.Tailor.jobId;
      let revId = null;       //the round being reviewed
      let tailoredId = null;  //set while a tailored resume is open
      let showDrafts = false; //true while viewing Answers & Cover Letter for the chosen job
      const warned = new Map(); //warnings from building a tailored resume, by its id
      let rounds = [];        //newest first, each with its number n
      let tailored = [];
      let savedJobs = [];     //the saved jobs, so the empty page can offer one to start from
      const DISMISSED_KEY = "fistbump.tailor-dismissed-jobs";
      const loadDismissed = () => {
        try {
          const raw = JSON.parse(localStorage.getItem(DISMISSED_KEY) || "[]");
          return new Set(Array.isArray(raw) ? raw.map(Number).filter(Number.isFinite) : []);
        } catch { return new Set(); }
      };
      const dismissedJobs = loadDismissed();
      const saveDismissed = () => {
        try { localStorage.setItem(DISMISSED_KEY, JSON.stringify([...dismissedJobs])); } catch {}
      };
      const DRAFT_MODE_KEY = "fistbump.draft-gen-mode";
      let draftGenMode = (() => {
        try { return localStorage.getItem(DRAFT_MODE_KEY) === "ai" ? "ai" : "deterministic"; } catch { return "deterministic"; }
      })();
      const setDraftGenMode = m => {
        draftGenMode = m === "ai" ? "ai" : "deterministic";
        try { localStorage.setItem(DRAFT_MODE_KEY, draftGenMode); } catch {}
      };
      // Tone for the short-email drafts (thank-you, follow-up, withdrawal): brief, warm, formal.
      const DRAFT_TONE_KEY = "fistbump.draft-tone";
      let draftTone = (() => {
        try { const t = localStorage.getItem(DRAFT_TONE_KEY); return t === "warm" || t === "formal" ? t : "brief"; } catch { return "brief"; }
      })();
      const setDraftTone = t => {
        draftTone = t === "warm" || t === "formal" ? t : "brief";
        try { localStorage.setItem(DRAFT_TONE_KEY, draftTone); } catch {}
      };
      let lastBridgeSnapshot = null; // {jobId, targetId, previousContent, createdNew}
      let syncBridgeUndo = null;     // refreshes the sidebar keyword-bridge Undo/Remove button
      let problem = null;     //what went wrong, when a round could not be written
      let poll = null;
      let nextTab = "changes"; //the tab a tailored resume opens on: the editor, when it was just started by hand
      let gaps = [];          //skills the job asks for that the master resume lacks
      let experienceTitles = {}; //experience id -> "Title, Company" for clear card headings
      let masterData = null;  //the master resume, so the review can show each change in place on the page
      let reqStats = null;    //{have, total, missing:Set} for required technical skills, for the fit meter
      let cards = [];         //the cards on screen, for the keyboard
      let current = 0;
      //The shortcuts popover: ? opens it, ? or Esc closes it. The rows
      //live in review-keys.js so the help and the keys never drift apart.
      let helpOpen = false;
      let helpReturn = null; //where focus goes back to when the list closes
      const setHelp = open => {
        if (open === helpOpen) return;
        helpOpen = open;
        helpPanel.hidden = !open;
        helpBtn?.setAttribute("aria-expanded", String(open));
        if (open) {
          helpReturn = document.activeElement;
          helpPanel.focus({preventScroll: true}); //into the list, so a screen reader reads it
        } else if (helpReturn?.isConnected) {
          helpReturn.focus({preventScroll: true});
          helpReturn = null;
        } else cards[current]?.node.focus?.({preventScroll: true});
      };
      let helpBtn = null;
      const helpPanel = el("div", {class: "t3-help", role: "dialog", tabindex: "-1", "aria-label": "Review keyboard shortcuts", hidden: true},
        el("h3", {text: "Review keys"}),
        el("ul", {}, (window.ReviewKeys?.SHORTCUTS || []).map(([key, text]) =>
          el("li", {}, el("kbd", {text: key}), el("span", {text})))),
        el("button", {type: "button", class: "btn btn-text", onclick: () => setHelp(false)}, "Close"));
      let pdf = null;         //the open PDF preview, so its blob is let go

      // ---------- shell ----------
      const status = el("p", {class: "resume-status", role: "status"});
      const say = (message, isError = false) => {
        status.textContent = message;
        status.classList.toggle("error", isError);
      };
      //runs fn. a failure goes to the status line and gives null, success gives {value}.
      //onError, when it is given, takes the error instead of the status line.
      const attempt = async (fn, onError) => {
        try {
          return {value: await fn()};
        } catch (error) {
          if (onError) onError(error);
          else say(error.message, true);
          return null;
        }
      };

      const jobSelect = el("select", {id: "tailor-job-select"});
      const baseSelect = el("select", {id: "tailor-base"});
      const generate = el("button", {type: "button", class: "primary btn btn-mark", title: "Write a new round of suggestions for the chosen job", onclick: () => { showDrafts = false; startRound(); }}, window.UI.icon("wand"), "Generate suggestions");
      const ownEdit = el("button", {type: "button", title: "Start from your resume and edit it yourself, with no suggestions", onclick: () => { showDrafts = false; startOwnEdit(); }}, "Edit it myself");
      const draftsBtn = el("button", {type: "button", title: "Write a cover letter or application Q&A answers for this job", onclick: () => { showDrafts = !showDrafts; drawBody(); }}, "Cover letter & Q&A");
      const engineChip = el("button", {type: "button", class: "engine-chip", onclick: () => window.App.openTab("tab-settings")});
      const BASE_KEY = "fistbump.tailor-base";
      baseSelect.addEventListener("change", () => { try { localStorage.setItem(BASE_KEY, baseSelect.value); } catch {} });
      //Back to where Tailor was opened from. The page it returns to is still as it was left.
      const backLink = el("button", {type: "button", class: "btn btn-text tailor-back", hidden: true, onclick: () => {
        const back = window.Tailor.back;
        window.Tailor.back = null;
        back?.go?.();
      }});
      const drawBack = () => {
        const back = window.Tailor.back;
        backLink.hidden = !back;
        if (back) fill(backLink, "\u2190 ", el("span", {text: `Back to ${back.label}`}));
      };
      const field = (id, label, select) => el("div", {class: "picker"}, el("label", {for: id, text: label}), select);

      const toolbar = el("header", {class: "toolbar drag", "data-tauri-drag-region": ""},
        el("div", {class: "toolbar-form tailor-toolbar"},
          backLink,
          el("h1", {class: "view-title display-xl"}, el("span", {class: "underlined"}, "Tailor", (() => {
            const ns = "http://www.w3.org/2000/svg";
            const svg = document.createElementNS(ns, "svg");
            svg.setAttribute("class", "ink ink-underline");
            svg.setAttribute("aria-hidden", "true");
            svg.setAttribute("preserveAspectRatio", "none");
            const use = document.createElementNS(ns, "use");
            use.setAttribute("href", "#ink-underline");
            svg.append(use);
            return svg;
          })())),
          engineChip,
          status,
          el("div", {class: "toolbar-actions"},
            field("tailor-job-select", "Job", jobSelect),
            field("tailor-base", "Based on", baseSelect),
            draftsBtn,
            ownEdit,
            generate)));

      const roundsBar = el("div", {class: "tailor-rounds", role: "group", "aria-label": "Rounds", title: "Each round is one set of suggestions. Start another to compare them."});
      const stage = el("div", {class: "tailor-stage"});
      //Drafts, the tailored resume and problems sit on a paper sheet; the proof desk and the empty page bring their own.
      const onPaper = on => { stage.classList.toggle("paper", on); stage.classList.toggle("paper-adapt", on); };
      const mainPane = el("div", {class: "pane tailor-main"}, roundsBar, stage);
      const aside = el("aside", {class: "pane tailor-aside paper paper-adapt", "aria-label": "About this job"});
      container.classList.add("v3", "tl3");
      fill(container, toolbar, el("div", {class: "content tailor-content"}, mainPane, aside));

      //Picks the job to tailor for: the one in the toolbar, or one of the saved jobs on the empty page.
      const chooseJob = async id => {
        jobId = id || null;
        window.Tailor.jobId = jobId;
        revId = null;
        tailoredId = null;
        lastBridgeSnapshot = null;
        problem = null;
        say("");
        jobSelect.value = jobId ? String(jobId) : "";
        await swapJob();
      };

      //Changing the job: the old job's page goes at once, so it is never seen beside the new one, then the
      //rounds, the review and the sidebar are loaded together and drawn in one go.
      let swaps = 0;          //how often the page was swapped, so the first draw can tell it has been overtaken
      const swapJob = async () => {
        swaps++;
        stopPolling();
        releasePdf();
        cards = [];
        stage.replaceChildren();
        roundsBar.replaceChildren();
        await Promise.all([loadRounds(false), drawAside()]);
        await drawBody();
      };

      jobSelect.addEventListener("change", () => chooseJob(jobSelect.value ? Number(jobSelect.value) : null));

      // ---------- which engine will write ----------
      const drawEngine = s => {
        const mode = s?.mode || "auto";
        const engine = s?.active_engine || (mode === "rules" ? "rules" : "");
        const text = engine === "local" ? "On this computer"
          : engine === "remote" ? "Remote: your provider"
          : engine === "rules" ? "Built-in rules, no AI"
          : "No engine ready";
        const note = engine === "remote" ? "Your resume text goes to the provider you set up." : "Nothing leaves this computer.";
        engineChip.dataset.engine = engine || "none";
        engineChip.title = `${note} Click to change.`; //"{0} Click to change." in the language files
        engineChip.setAttribute("aria-label", `Suggestions written by: ${text}. ${note} Open settings.`);
        fill(engineChip, icon(engine === "remote" ? "cloud" : "shield"), el("span", {text}));
      };
      const loadEngine = async () => {
        try {
          drawEngine(await api.ai.status());
        } catch {
          drawEngine(null);
        }
      };
      window.addEventListener("fistbump:ai", event => drawEngine(event.detail));

      // ---------- data ----------
      const loadPickers = async () => {
        const [jobs, versions] = await Promise.all([attempt(() => api.jobs.list("")), attempt(async () => api.resumes.list(await window.Tracks?.filterId()))]);
        savedJobs = jobs?.value || [];
        fill(jobSelect,
          el("option", {value: ""}, "Choose a saved job"),
          (jobs?.value || []).map(j => el("option", {value: j.id}, `${j.position_title} at ${j.company_name}`)));
        //the resume carried from where Tailor was opened, else the one already picked here, else the one used last time
        const carried = window.Tailor.baseResumeId;
        window.Tailor.baseResumeId = undefined;
        let remembered = "";
        try { remembered = localStorage.getItem(BASE_KEY) || ""; } catch {}
        const want = carried !== undefined ? String(carried ?? "") : baseSelect.value || remembered;
        fill(baseSelect,
          el("option", {value: ""}, "Master resume"),
          (versions?.value || []).map(v => el("option", {value: v.id}, v.version_label)));
        //inside a career track the default base is that track's latest version, not the master
        const fallback = (await window.Tracks?.filterId()) && versions?.value?.[0] ? String(versions.value[0].id) : "";
        baseSelect.value = [...baseSelect.options].some(o => o.value === want) && (want !== "" || carried !== undefined) ? want : fallback;
        jobSelect.value = jobId ? String(jobId) : "";
      };

      const loadRounds = async (draw = true) => {
        generate.disabled = !jobId;
        ownEdit.disabled = !jobId;
        draftsBtn.disabled = !jobId;
        if (!jobId) showDrafts = false;
        if (!jobId) {
          rounds = [];
          tailored = [];
        } else {
          const [revs, tl] = await Promise.all([attempt(() => api.revisions.list(jobId)), attempt(() => api.tailored.list(jobId))]);
          rounds = (revs?.value || []).map((r, i, all) => ({...r, n: all.length - i})); //the API lists newest first
          tailored = tl?.value || [];
        }
        if (!rounds.some(r => r.id === revId)) revId = rounds[0]?.id ?? null;
        if (draw) drawRounds();
      };

      //Why a round failed, in words someone can act on. The backend's own words stay as the reason.
      const explain = reason => {
        const text = String(reason || "").trim();
        const low = text.toLowerCase();
        const known = [
          [/profile/, "Your master resume is not ready", ["Save your master resume first, then try again."], false, false],
          [/all engines failed/, "Every suggestion engine failed", ["The reason is below. Try again, or use the built-in rules from Settings."], true, true],
          [/unavailable|not available|no engine/, "No engine is ready to write suggestions", ["Set up the local model or a remote provider in Settings, or use the built-in rules."], true, false],
          [/interrupted/, "The round was interrupted", ["The app closed while the suggestions were being written. Try again."], true, true],
          [/empty reply/, "The model sent an empty reply", ["Try again, or use the built-in rules from Settings."], true, true],
          [/provider|api key|unauthorized|forbidden/, "Your remote provider refused the request", ["Check the address, the model name and the key in Settings."], true, true],
          [/llama-server|local model/, "The local model could not be started", ["Check that the model is downloaded, then try again."], true, true],
          //a database or backend fault: the suggestions were written but could not be saved or read
          [/sql|database|no such (table|column)|no column named|went wrong inside/, "FistBump could not save the suggestions", ["Restart FistBump and try again.", "If it keeps failing, install the latest version. It repairs the database when it opens."], false, true],
        ];
        for (const [re, title, steps, settings, retry] of known) {
          if (re.test(low)) return {title, steps, settings, retry, reason: text};
        }
        return {title: "Suggestions could not be written", steps: ["Try again. If it keeps failing, use the built-in rules from Settings."], settings: true, retry: true, reason: text};
      };

      //The panel that says what went wrong and offers the next step.
      const problemPanel = p => el("div", {class: "stage-problem", role: "alert"},
        pico("29-something-went-wrong.png"),
        el("h2", {text: p.title}),
        p.reason ? el("p", {class: "problem-reason", text: p.reason}) : null,
        el("ul", {class: "problem-steps"}, p.steps.map(step => el("li", {text: step}))),
        el("div", {class: "round-actions"},
          p.retry ? el("button", {type: "button", class: "primary", onclick: () => startRound()}, "Try again") : null,
          p.settings ? el("button", {type: "button", onclick: () => window.App.openTab("tab-settings")}, "Open settings") : null,
          el("button", {type: "button", class: "quiet", onclick: () => window.Report?.open({kind: "bug", title: p.title, details: p.reason ? `Tailor said: ${p.reason}` : ""})}, "Report it")));

      //a copy of the resume for this job that is edited by hand, with no suggestions behind it
      const startOwnEdit = async () => {
        const created = await attempt(() => api.tailored.createBlank(jobId, baseSelect.value ? Number(baseSelect.value) : null));
        if (!created) return;
        say("");
        tailoredId = created.value.id;
        nextTab = "edit";
        await loadRounds(false);
        drawBody();
      };

      const startRound = async () => {
        const request = {job_id: jobId, engine: "auto", language: window.I18n?.locale() || "en"};
        if (baseSelect.value) request.base_resume_id = Number(baseSelect.value);
        problem = null;
        const created = await attempt(() => api.revisions.create(request), err => { problem = explain(err.message); });
        if (!created) {
          drawBody();
          return;
        }
        say("");
        revId = created.value.id;
        tailoredId = null;
        await loadRounds();
        drawBody();
      };

      //On the empty page for a chosen job: the one thing that most holds the fit back, so the first press has a point.
      //Filled from the sidebar's comparison, so it appears as soon as that arrives and follows a correction made there.
      const gapLine = el("p", {class: "stage-gap", hidden: true});
      const drawGapLine = () => {
        const top = jobId && reqStats?.total ? [...(reqStats.missing || [])][0] : null;
        if (!jobId || !reqStats?.total) { gapLine.hidden = true; return; }
        const covered = `${reqStats.have} of ${reqStats.total} required skills are on your resume. `;
        gapLine.replaceChildren(covered,
          ...(top ? ["Biggest gap: ", el("b", {translate: "no", text: window.Fit.display(top)}),
            ". Suggestions only reword what is already true, so this stays missing unless you add it yourself."]
            : ["Nothing required is missing, so suggestions can focus on wording."]));
        gapLine.hidden = false;
      };

      // ---------- the job beside the suggestions ----------
      let asideSeq = 0;
      let asideJob = null; //the job the sidebar last arrived for
      const drawAside = async () => {
        const mine = ++asideSeq;
        gaps = [];
        if (asideJob !== jobId) { reqStats = null; drawGapLine(); } //another job's numbers must not linger
        if (!jobId) {
          asideJob = null;
          fill(aside, el("div", {class: "aside-empty"}, pico("16-skill-gap.png"), el("p", {text: "Pick a saved job and its skill gaps show here while you review."})));
          return;
        }
        const [job, analysis, master] = await Promise.all([attempt(() => api.jobs.get(jobId)), attempt(() => api.jobs.analyze(jobId)), attempt(() => api.resume.get())]);
        if (mine !== asideSeq) return;
        if (!job) return;
        //the person's corrections ("I have this", "Not a requirement") count here too, so every page shows the same score
        const a = analysis?.value ? window.Fit.applyTo(analysis.value, window.Fit.get(window.Fit.keyFor(job.value))) : null;
        const missing = a ? [...a.required.tech.missing, ...a.required.soft.missing] : [];
        const preferredMissing = a ? [...a.preferred.tech.missing, ...a.preferred.soft.missing] : [];
        gaps = [...missing, ...preferredMissing].map(String);
        const prefGroups = a ? [a.preferred.tech, a.preferred.soft] : [];
        const preferredHave = prefGroups.reduce((n, g) => n + g.matched.length, 0);
        const preferredTotal = prefGroups.reduce((n, g) => n + g.matched.length + (g.likely || []).length + g.missing.length, 0);
        const titles = Object.fromEntries((master?.value?.experiences || []).map(x => [x.id, `${x.job_title}, ${x.company_name}`]));
        experienceTitles = titles;
        masterData = master?.value || null;
        reqStats = a ? {
          score: a.score, //the same number the side panel shows, so the two never disagree
          have: a.required.tech.matched.length,
          total: a.required.tech.matched.length + (a.required.tech.likely || []).length + a.required.tech.missing.length,
          missing: new Set(a.required.tech.missing.map(x => String(x).toLowerCase())),
        } : null;
        const rawAnalysis = analysis?.value || null;
        const fitHost = a ? el("div", {class: "skill-match tailor-fit"}) : null;
        const score = a ? Math.round(a.score * 100) : null;
        const scoreNode = el("span", {class: "score-number", text: String(score ?? 0)});
        const ring = el("div", {class: "score-ring"}, scoreNode, "%");
        ring.style.setProperty("--pct", String(score ?? 0)); //a style attribute would break the page's CSP
        const bridgeBox = missing.length ? buildKeywordBridge(missing) : null;
        fill(aside,
          el("h2", {text: job.value.position_title}),
          el("p", {class: "aside-company", text: job.value.company_name}),
          a ? el("div", {class: "score"}, ring,
            el("p", {text: "of required skills are already on your resume"})) : null,
          a && preferredTotal ? el("p", {class: "aside-preferred", text: `${preferredHave} of ${preferredTotal} nice-to-have skills are on your resume`}) : null,
          //the percentage is the ring above (or the desk's meter); this list says which skills
          fitHost,
          bridgeBox,
          !a ? el("p", {class: "hint", text: analysis === null ? "" : "Add your master resume to see how it matches."}) : null,
          el("p", {class: "hint", text: "Suggestions only reword what is already true. Skills you have not used stay missing until you add them yourself."}));
        //the same panel as the listing and the Job page; a correction there moves the ring and the review's fit meter here
        if (fitHost) window.FitPanel.render(fitHost, {
          analysis: rawAnalysis, master: master?.value || null, key: window.Fit.keyFor(job.value),
          onChange: adj => {
            scoreNode.textContent = String(adj.percent);
            ring.style.setProperty("--pct", String(adj.percent));
            reqStats = {score: adj.score, have: adj.required.have.length, total: adj.total,
              missing: new Set(adj.required.missing.map(x => String(x).toLowerCase()))};
            gaps = [...adj.required.missing, ...adj.preferred.missing].map(String);
            drawGapLine();
          },
        });
        drawGapLine();
        if (a && asideJob !== jobId) play(aside, "in", 220);
        asideJob = jobId;
        if (revId !== null && !tailoredId) markGaps();
      };

      // Transparent, visible keyword gap-bridging (no hidden text): lets candidates honestly list missing keywords
      // as "Currently learning" or "Don't have yet (eager to learn)" so automated filters pass them to a human.
      const BRIDGE_STYLES = [
        ["learning", "Currently learning"],
        ["dont_have", "Don't have yet (eager to learn)"],
        ["exploring", "Familiar with / ramping up on"],
      ];
      const buildKeywordBridge = missingSkills => {
        const picked = new Set(missingSkills.slice(0, 6));
        const styleSel = el("select", {"aria-label": "Honest phrasing style"},
          BRIDGE_STYLES.map(([v, label]) => el("option", {value: v, text: label})));
        const preview = el("textarea", {rows: 2, "aria-label": "Visible skill note preview"});
        const noteStatus = el("p", {class: "hint", role: "status"});
        const updatePreview = () => {
          const list = missingSkills.filter(s => picked.has(s));
          const prefix = BRIDGE_STYLES.find(([v]) => v === styleSel.value)?.[1] || "Currently learning";
          preview.value = list.length ? `${prefix}: ${list.join(", ")}` : "";
        };
        styleSel.addEventListener("change", updatePreview);
        const skillChecks = el("div", {class: "chips"}, missingSkills.slice(0, 10).map(skill => {
          const cb = el("input", {type: "checkbox", checked: picked.has(skill)});
          cb.addEventListener("change", () => {
            if (cb.checked) picked.add(skill); else picked.delete(skill);
            updatePreview();
          });
          return el("label", {class: "chip skill skill-gap"}, cb, " ", skill);
        }));
        updatePreview();
        const BRIDGE_LINE_RX = /^\s*(?:Currently learning|Don't have yet \(eager to learn\)|Familiar with \/ ramping up on):.*$/im;
        const insertLineIntoMarkdown = (md, line) => {
          const clean = line.trim();
          if (!clean) return md;
          if (BRIDGE_LINE_RX.test(md)) return md.replace(BRIDGE_LINE_RX, clean);
          if (/^##\s+Skills\s*$/im.test(md)) {
            return md.replace(/(^##\s+Skills\s*\n(?:[^#]*))/im, (m) => m.trimEnd() + "\n\n" + clean + "\n\n");
          }
          return md.trimEnd() + "\n\n## Skills\n\n" + clean + "\n";
        };
        const removeBridgeLineFromMarkdown = md => {
          let out = String(md || "").replace(/^\s*(?:Currently learning|Don't have yet \(eager to learn\)|Familiar with \/ ramping up on):.*(?:\r?\n)?/gim, "");
          out = out.replace(/\n{3,}/g, "\n\n");
          // Remove an empty trailing Skills section if the bridge was the only thing inside it.
          out = out.replace(/\n+##\s+Skills\s*$/im, "\n");
          return out.trimEnd() + "\n";
        };
        const copyBtn = el("button", {type: "button", onclick: async () => {
          if (!preview.value.trim()) return;
          try { await navigator.clipboard.writeText(preview.value.trim()); noteStatus.textContent = "Copied visible note."; }
          catch { noteStatus.textContent = "Select and copy the text above."; }
        }}, "Copy line");
        const hasUndoForJob = () => Boolean(lastBridgeSnapshot && Number(lastBridgeSnapshot.jobId) === Number(jobId));
        const undoBtn = el("button", {
          type: "button",
          hidden: !hasUndoForJob(),
          onclick: async () => {
            undoBtn.disabled = true;
            try {
              if (hasUndoForJob()) {
                const snap = lastBridgeSnapshot;
                lastBridgeSnapshot = null;
                if (snap.createdNew) {
                  const del = await attempt(() => api.tailored.delete(snap.targetId));
                  if (del) {
                    if (tailoredId === snap.targetId) tailoredId = null;
                    await loadRounds(false);
                    await drawBody();
                    noteStatus.textContent = "Undid keyword bridge addition.";
                  }
                } else {
                  const restored = await attempt(() => api.tailored.update(snap.targetId, snap.previousContent));
                  if (restored) {
                    tailoredId = snap.targetId;
                    await loadRounds(false);
                    await drawBody();
                    noteStatus.textContent = "Undid keyword bridge addition.";
                  }
                }
                return;
              }
              if (!tailoredId) return;
              const cur = await attempt(() => api.tailored.get(tailoredId));
              if (!cur) return;
              const cleaned = removeBridgeLineFromMarkdown(cur.value.content || "");
              const saved = await attempt(() => api.tailored.update(tailoredId, cleaned));
              if (saved) {
                await loadRounds(false);
                await drawBody();
                noteStatus.textContent = "Removed keyword bridge note.";
              }
            } finally {
              undoBtn.disabled = false;
              syncUndoBtn();
            }
          },
        }, "Undo");
        const syncUndoBtn = async () => {
          if (hasUndoForJob()) {
            undoBtn.textContent = "Undo";
            undoBtn.hidden = false;
            return;
          }
          if (!tailoredId) {
            undoBtn.hidden = true;
            return;
          }
          const cur = await attempt(() => api.tailored.get(tailoredId), () => {});
          const hasLine = Boolean(cur?.value?.content && BRIDGE_LINE_RX.test(cur.value.content));
          undoBtn.textContent = "Remove note";
          undoBtn.hidden = !hasLine;
        };
        syncBridgeUndo = syncUndoBtn;
        syncUndoBtn();
        const addBtn = el("button", {type: "button", class: "primary", onclick: async () => {
          const line = preview.value.trim();
          if (!line) return;
          addBtn.disabled = true;
          try {
            let targetId = tailoredId;
            let createdNew = false;
            if (!targetId) {
              const created = await attempt(() => api.tailored.createBlank(jobId, baseSelect.value ? Number(baseSelect.value) : null));
              if (!created) return;
              targetId = created.value.id;
              createdNew = true;
            }
            const cur = await attempt(() => api.tailored.get(targetId));
            if (!cur) return;
            const previousContent = cur.value.content || "";
            const nextContent = insertLineIntoMarkdown(previousContent, line);
            const saved = await attempt(() => api.tailored.update(targetId, nextContent));
            if (saved) {
              lastBridgeSnapshot = {jobId, targetId, previousContent, createdNew};
              tailoredId = targetId;
              showDrafts = false;
              nextTab = "changes";
              await loadRounds(false);
              await drawBody();
              noteStatus.textContent = "Added visible note under Skills.";
              syncUndoBtn();
            }
          } finally {
            addBtn.disabled = false;
          }
        }}, "Add to tailored resume");
        return el("div", {class: "cost-card keyword-bridge"},
          el("h3", {text: "Honest keyword bridge"}),
          el("p", {class: "hint", text: "Visible, honest phrasing (no hidden text) so automated keyword filters pass your resume to a human."}),
          skillChecks,
          styleSel,
          preview,
          el("div", {class: "round-actions"}, copyBtn, addBtn, undoBtn),
          noteStatus);
      };

      //skills a suggestion brings in that the job asks for
      const bringsIn = s => {
        const text = String(s.state === "edited" ? s.edited_text : s.proposed_text).toLowerCase();
        const before = String(s.original_text || "").toLowerCase();
        return gaps.filter(g => g && text.includes(g.toLowerCase()) && !before.includes(g.toLowerCase()));
      };
      const markGaps = () => {
        for (const c of cards) {
          const list = c.node.querySelector(".brings-in");
          if (list) list.replaceChildren(...bringsIn(c.s).map(g => el("li", {class: "chip gap", text: g})));
        }
      };

      //polling, once a second until the round is done, failed or canceled
      const stopPolling = () => {
        clearInterval(poll);
        poll = null;
      };
      const fmtSec = ms => ms < 10000 ? `${(ms / 1000).toFixed(1)} s` : `${Math.round(ms / 1000)} s`;
      const runTimedAI = async (label, fn, {statusEl = null, warnMs = 20000, timeoutMs = 90000} = {}) => {
        const started = Date.now();
        const setMsg = (msg, isError = false) => {
          if (statusEl) {
            statusEl.textContent = msg;
            statusEl.classList.toggle("error", isError);
          } else {
            say(msg, isError);
          }
        };
        setMsg(`${label}… 0 s`);
        let timer = null;
        let timeoutId = null;
        const tick = () => {
          const ms = Date.now() - started;
          const s = Math.round(ms / 1000);
          if (ms >= warnMs) {
            setMsg(`${label}… ${s} s (taking longer than usual. If it seems stuck, check Settings → AI suggestions)`);
          } else {
            setMsg(`${label}… ${s} s`);
          }
        };
        timer = setInterval(tick, 1000);
        try {
          const timeoutPromise = new Promise((_, reject) => {
            timeoutId = setTimeout(() => {
              reject(new Error(`AI stalled after ${Math.round(timeoutMs / 1000)} s without responding. Check Settings → AI suggestions or switch to Instant mode.`));
            }, timeoutMs);
          });
          const res = await Promise.race([fn(), timeoutPromise]);
          const elapsed = fmtSec(Date.now() - started);
          return {value: res, elapsed};
        } finally {
          clearInterval(timer);
          clearTimeout(timeoutId);
        }
      };

      let announcedWriting = null;
      let watchGen = 0;
      const watch = id => {
        const myGen = ++watchGen;
        stopPolling();
        let stallLevel = 0;
        const started = Date.now();
        poll = setInterval(async () => {
          const ms = Date.now() - started;
          const sec = Math.round(ms / 1000);
          const elapsed = document.getElementById("tailor-elapsed");
          if (elapsed) elapsed.textContent = `${sec} s`;
          const stall = document.getElementById("tailor-stall");
          if (stall) {
            if (ms >= 90000) {
              stall.textContent = `AI appears stalled after ${sec} s. Click Cancel to stop, check Settings → AI suggestions, or switch to Built-in rules.`;
              stall.className = "resume-status error tailor-stall-warn";
              stall.hidden = false;
              if (stallLevel < 2) { stallLevel = 2; speak(TR(stall.textContent), true); }
            } else if (ms >= 25000) {
              stall.textContent = `Taking longer than usual (${sec} s). Your model may still be loading, or it may be stuck. Keep waiting or click Cancel.`;
              stall.className = "hint tailor-stall-warn";
              stall.hidden = false;
              if (stallLevel < 1) { stallLevel = 1; speak(TR(stall.textContent)); }
            }
          }
          const r = await attempt(() => api.revisions.get(id));
          if (myGen !== watchGen) return;
          if (r && ["queued", "running"].includes(r.value.status)) return;
          stopPolling();
          speech?.flush();
          if (r?.value?.status === "done") {
            say(`Suggestions ready in ${fmtSec(Date.now() - started)}.`);
            window.Sound?.cue("ready");
            //the first finished draft gets Pico's note; every later one is just the line above
            window.UI.milestone("first-draft", {
              pose: "20-pdf-exported.png",
              title: "Your first draft is ready",
              text: "Go through the suggestions and accept, edit or reject each one. Nothing changes until you decide.",
            });
          }
          if (revId === id && !tailoredId) {
            //focus is only taken when the person is still on this screen with nothing of their own focused
            const here = !document.activeElement || document.activeElement === document.body || container.contains(document.activeElement);
            await loadRounds();
            await drawBody();
            if (r?.value?.status === "done" && cards.length) {
              speak(cards.length === 1 ? T("1 change to review") : T("{0} changes to review", cards.length));
              if (here && current >= 0) cards[current].node.focus?.({preventScroll: true});
            }
          }
        }, 1000);
      };

      // ---------- rounds ----------
      //Each round is a chip with its own little x, so a round can be removed from here.
      //resumes edited by hand, or whose round was deleted, have no round chip of their own
      const ownDrafts = () => tailored.filter(t => !rounds.some(r => r.id === t.revision_id));

      const drawRounds = () => fill(roundsBar, [...rounds.map(r => {
        const remove = el("button", {type: "button", class: "round-delete", title: "Delete round", "aria-label": `Delete round ${r.n}`}, icon("x"));
        remove.addEventListener("click", async event => {
          event.stopPropagation();
          if (!await ask(`Delete round ${r.n}? Its suggestions are removed and cannot be brought back.`, {confirm: "Delete", danger: true, title: "Delete round?"})) return;
          const done = await attempt(() => api.revisions.delete(r.id));
          if (!done) return;
          if (revId === r.id) revId = null;
          await loadRounds();
          drawBody();
        });
        const chip = el("button", {
          type: "button",
          class: "tailor-round",
          "aria-pressed": String(r.id === revId && !tailoredId && !showDrafts),
          onclick: () => { showDrafts = false; revId = r.id; tailoredId = null; drawRounds(); drawBody(); },
        }, `Round ${r.n}`, el("span", {class: "round-meta", text: `${STATUS[r.status] || r.status} · ${ENGINE[r.engine] || r.engine}`}));
        return el("div", {class: "tailor-round-item"}, chip, remove);
      }), ...ownDrafts().map((t, i, all) => {
        const label = `Your edit ${all.length - i}`;
        const remove = el("button", {type: "button", class: "round-delete", title: "Delete edit", "aria-label": `Delete ${label.toLowerCase()}`}, icon("x"));
        remove.addEventListener("click", async event => {
          event.stopPropagation();
          if (!await ask(`Delete ${label.toLowerCase()}? The resume text you wrote is removed and cannot be brought back.`, {confirm: "Delete", danger: true, title: "Delete edit?"})) return;
          if (!await attempt(() => api.tailored.delete(t.id))) return;
          if (tailoredId === t.id) tailoredId = null;
          await loadRounds();
          drawBody();
        });
        const chip = el("button", {
          type: "button", class: "tailor-round", "aria-pressed": String(t.id === tailoredId && !showDrafts),
          onclick: () => { showDrafts = false; tailoredId = t.id; drawRounds(); drawBody(); },
        }, label, el("span", {class: "round-meta", text: "Edited by you"}));
        return el("div", {class: "tailor-round-item"}, chip, remove);
      })]);

      // ---------- review ----------
      const releasePdf = () => { pdf?.dispose(); pdf = null; };

      //The saved jobs on the empty page: a way in without the dropdown.
      const suggestedJobs = () => {
        const visible = savedJobs.filter(j => !dismissedJobs.has(Number(j.id)));
        const hasDismissed = savedJobs.some(j => dismissedJobs.has(Number(j.id)));
        if (!visible.length) {
          return el("div", {class: "stage-jobs"},
            el("button", {type: "button", class: "quiet", onclick: () => {
              dismissedJobs.clear();
              saveDismissed();
              drawBody();
            }}, "Show dismissed job suggestions"));
        }
        return el("div", {class: "stage-jobs"},
          el("p", {class: "hint", text: "Or start with one of your saved jobs:"}),
          el("div", {class: "stage-job-list"}, visible.slice(0, 6).map(j => {
            const title = j.position_title || j.company_name || "";
            const company = j.position_title ? j.company_name : "";
            const dismiss = el("button", {
              type: "button",
              class: "round-delete stage-job-dismiss",
              title: "Dismiss suggestion",
              "aria-label": `Dismiss ${title}`,
            }, icon("x"));
            dismiss.addEventListener("click", event => {
              event.stopPropagation();
              dismissedJobs.add(Number(j.id));
              saveDismissed();
              drawBody();
            });
            const cardBtn = el("button", {type: "button", class: "stage-job", translate: "no", onclick: () => chooseJob(j.id)},
              el("strong", {text: title}),
              company ? el("span", {text: company}) : null,
              j.location ? el("small", {text: j.location}) : null);
            return el("div", {class: "stage-job-item"}, cardBtn, dismiss);
          })),
          hasDismissed ? el("button", {type: "button", class: "quiet", onclick: () => {
            dismissedJobs.clear();
            saveDismissed();
            drawBody();
          }}, "Show dismissed suggestions") : null);
      };

      //No saved jobs yet: point at the place where they come from.
      const noJobsYet = () => el("div", {},
        el("p", {class: "hint", text: "You have no saved jobs yet. Save one in the Jobs view first."}),
        el("button", {type: "button", onclick: () => window.App.go("jobs")}, "Find jobs"));

      const selectedDraftByGroup = new Map(); // groupKey -> draft id
      const downloadDraftFile = (filename, content, mime) => {
        const blob = new Blob([content], {type: mime});
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = filename;
        a.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
      };
      const safeFileSlug = text => String(text || "draft").replace(/[^a-z0-9_-]+/gi, "-").replace(/^-+|-+$/g, "").slice(0, 48) || "draft";
      const draftWordHtml = (title, body) => {
        const esc = s => String(s || "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
        const paras = String(body || "").split(/\n\s*\n/).map(p => `<p style="margin:0 0 11pt 0;line-height:1.45;">${esc(p).replace(/\n/g, "<br/>")}</p>`).join("");
        return `<!doctype html><html><head><meta charset="utf-8"><title>${esc(title)}</title></head><body style="font-family:Georgia,serif;font-size:11pt;color:#111827;margin:0.8in;">${paras}</body></html>`;
      };

      const drawDrafts = async () => {
        drawRounds();
        const listRes = await attempt(() => api.drafts.list(jobId));
        const drafts = listRes?.value || [];
        const activeJob = savedJobs.find(j => Number(j.id) === Number(jobId));
        const jobSlug = safeFileSlug(activeJob ? `${activeJob.company_name || ""}-${activeJob.position_title || ""}` : "application");

        // Group drafts by (kind, prompt) so multiple saved versions live together in one versioned card.
        const groupOrder = [];
        const groups = new Map();
        const chrono = [...drafts].sort((a, b) => (a.created_at < b.created_at ? -1 : a.created_at > b.created_at ? 1 : a.id - b.id));
        for (const d of chrono) {
          const key = `${d.kind}::${String(d.prompt || "").trim().toLowerCase()}`;
          if (!groups.has(key)) {
            groups.set(key, {key, kind: d.kind, prompt: d.prompt, versions: []});
            groupOrder.push(key);
          }
          groups.get(key).versions.push(d);
        }
        groupOrder.sort((ka, kb) => {
          const la = groups.get(ka).versions.at(-1);
          const lb = groups.get(kb).versions.at(-1);
          return la.updated_at < lb.updated_at ? 1 : la.updated_at > lb.updated_at ? -1 : lb.id - la.id;
        });

        const customPrompt = el("input", {type: "text", placeholder: "Add a custom question, e.g. Why do you want to work here?"});
        const cleanDot = s => String(s || "").trim().replace(/\.+$/, "");
        const buildFallbackInterviewPrep = async () => {
          const [jobRes, analysisRes, masterRes] = await Promise.all([
            attempt(() => api.jobs.get(jobId)),
            attempt(() => api.jobs.analyze(jobId)),
            attempt(() => api.resume.get()),
          ]);
          const job = jobRes?.value || activeJob || {};
          const a = analysisRes?.value;
          const master = masterRes?.value || {};
          const company = cleanDot(job.company_name) || "this company";
          const role = cleanDot(job.position_title) || "this role";
          const matched = (a?.required?.tech?.matched || []).map(m => m.skill);
          const missing = a?.required?.tech?.missing || [];
          const exps = (master.experiences || []).slice(0, 2);
          const pitch = master.profile?.summary?.trim() ||
            (exps[0] ? `Most recently as ${cleanDot(exps[0].job_title)} at ${cleanDot(exps[0].company_name)}${exps[0].impact ? `, ${cleanDot(exps[0].impact)}.` : "."}` : `Applying for ${role} at ${company}.`);
          return [
            `# Interview Prep: ${role} at ${company}`,
            `\n## 60-Second Pitch\n${pitch}`,
            matched.length ? `\n## Core Strengths to Highlight\n- Direct overlap with required skills: ${matched.slice(0, 6).join(", ")}.` : "",
            exps.length ? exps.map(e => `- ${cleanDot(e.job_title)} at ${cleanDot(e.company_name)}${e.impact ? `: ${cleanDot(e.impact)}` : ""}`).join("\n") : "",
            missing.length ? `\n## Gaps to Address Honestly\n- Skills not yet on your resume: ${missing.slice(0, 4).join(", ")}.\n- Framing: Be upfront about ramping up, connect adjacent fundamentals, and share how you're practicing.` : "",
            `\n## Practice Questions (STAR)\n1. Why ${company} and why this ${role} role right now?\n2. Walk through a tough problem you solved${matched.length ? ` using ${matched.slice(0, 2).join(" and ")}` : ""} and how you measured the outcome.\n3. ${missing.length ? `How do you plan to ramp up on ${missing[0]} in your first 30–60 days?` : "Tell me about a tough trade-off you had to make under tight constraints."}\n4. Describe a time you collaborated across teams or resolved a technical disagreement.`,
            `\n## Questions to Ask the Interviewer\n- What would success look like in the first 90 days for this ${role} role?\n- What are the biggest technical or product challenges the team at ${company} is tackling this quarter?\n- How does the team collaborate on code reviews, design decisions, and feedback?`,
          ].filter(Boolean).join("\n");
        };

        // Client-side fallback when an older fistbump-core binary rejects base_content / instruction / mode.
        const applyClientIteration = (baseText, instruction) => {
          const base = String(baseText || "").trim();
          const low = String(instruction || "").toLowerCase();
          const paras = base.split(/\n\s*\n/).map(p => p.trim()).filter(Boolean);
          if (/short|concise|tight/.test(low)) {
            if (paras.length >= 4) return [paras[0], paras[1], paras.at(-1)].join("\n\n");
            const sents = base.split(/(?<=[.!?])\s+/).filter(Boolean);
            return sents.length > 2 ? sents.slice(0, 2).join(" ") : base;
          }
          if (/formal|polish|executive/.test(low)) {
            return base
              .replace(/\bI'm\b/g, "I am")
              .replace(/\bI'd\b/g, "I would")
              .replace(/excited about/gi, "keenly interested in")
              .replace(/Best regards,|Thanks,|Best,/g, "Sincerely,");
          }
          if (/conversational|warm|friendly/.test(low)) {
            return base
              .replace(/Dear ([^,\n]+) Hiring Team,/i, "Hi $1 team,")
              .replace(/I am writing to apply for/gi, "I'd love to apply for")
              .replace(/Sincerely,/g, "Warmly,");
          }
          return `${base}\n\n[${cleanDot(instruction)}]`;
        };

        const EMAIL_KINDS = ["thank_you", "follow_up", "withdrawal"];
        //Streaming: while an AI draft is written, its text so far shows under the status line, marked as a preview.
        //The saved draft is the finished reply the request returns; this is removed when it arrives.
        const livePreview = (kind, statusEl) => {
          if (!statusEl?.parentNode) return () => {};
          const box = el("p", {class: "draft-preview", hidden: true, "aria-hidden": "true"});
          statusEl.after(box);
          const onDraft = event => {
            const detail = event.detail || {};
            if (detail.name !== "draft-progress") return;
            const d = detail.data || {};
            if (d.job_id !== jobId || d.kind !== kind || !d.preview) return;
            box.textContent = d.preview;
            box.hidden = false;
          };
          window.addEventListener("fistbump:events", onDraft);
          return () => { window.removeEventListener("fistbump:events", onDraft); box.remove(); };
        };

        const createDraftSmart = async (kind, prompt, {blank = false, baseContent = "", instruction = "", statusEl = null} = {}) => {
          const isAI = !blank && draftGenMode === "ai";
          const emailTone = EMAIL_KINDS.includes(kind) ? {tone: draftTone} : {};
          const payload = blank
            ? {kind, prompt, content: "Write your answer here…", generate: false}
            : instruction
              ? {kind, prompt, base_content: baseContent, instruction, mode: draftGenMode, generate: true, ...emailTone}
              : {kind, prompt, mode: draftGenMode, generate: true, ...emailTone};
          const label = instruction ? (isAI ? "Iterating with AI" : "Iterating")
            : kind === "cover_letter" ? (isAI ? "Writing cover letter with AI" : "Writing cover letter")
            : kind === "interview_prep" ? (isAI ? "Building interview prep with AI" : "Building interview prep")
            : kind === "thank_you" ? (isAI ? "Writing thank-you with AI" : "Writing thank-you")
            : kind === "follow_up" ? (isAI ? "Writing follow-up with AI" : "Writing follow-up")
            : kind === "withdrawal" ? (isAI ? "Writing withdrawal note with AI" : "Writing withdrawal note")
            : (isAI ? "Drafting answer with AI" : "Drafting answer");
          const run = () => api.drafts.create(jobId, payload);
          const stopPreview = isAI ? livePreview(kind, statusEl) : () => {};
          try {
            const {value, elapsed} = isAI
              ? await runTimedAI(label, run, {statusEl}).finally(stopPreview)
              : {value: await run(), elapsed: null};
            const actualEngine = value?.engine || "";
            const usedRealAI = actualEngine === "local" || actualEngine === "remote";
            if (actualEngine === "answers") {
              const note = "Used your saved answer. Edit the wording here, or manage it in Settings > Saved answers.";
              if (statusEl) statusEl.textContent = note; else say(note);
            } else if (isAI) {
              const msg = usedRealAI
                ? `Done with ${actualEngine} AI in ${elapsed}.`
                : "AI drafts need a rebuilt backend (npm run build:go), so Instant mode was used.";
              if (statusEl) statusEl.textContent = msg; else say(msg);
            } else if (!statusEl) {
              say("");
            }
            return {value, groupKind: kind, engine: actualEngine || "rules"};
          } catch (err) {
            const msg = err?.message || "";
            const oldBinary = /unknown field (?:mode|base_content|instruction)|kind must be cover_letter or qa/i.test(msg);
            if (oldBinary) {
              let fallbackKind = kind === "interview_prep" ? "qa" : kind;
              let fallbackPayload;
              if (instruction) {
                fallbackPayload = {kind: fallbackKind, prompt, content: applyClientIteration(baseContent, instruction), generate: false};
              } else if (kind === "interview_prep") {
                const content = await buildFallbackInterviewPrep();
                fallbackPayload = {kind: "qa", prompt, content, generate: false};
              } else {
                fallbackPayload = {kind: fallbackKind, prompt, generate: true};
              }
              const res = await attempt(() => api.drafts.create(jobId, fallbackPayload));
              if (res?.value) {
                if (isAI) say("AI drafts need a rebuilt backend (npm run build:go), so this was saved using Instant mode.");
                else say("");
                return {value: res.value, groupKind: fallbackKind};
              }
              return null;
            }
            if (statusEl) {
              statusEl.textContent = msg || "Could not create draft";
              statusEl.classList.add("error");
            } else {
              say(msg || "Could not create draft", true);
            }
            return null;
          }
        };

        const gen = async (kind, prompt, {blank = false, redraw = true} = {}) => {
          const res = await createDraftSmart(kind, prompt, {blank});
          if (res?.value) {
            selectedDraftByGroup.set(`${res.groupKind}::${prompt.trim().toLowerCase()}`, res.value.id);
            if (redraw) await drawDrafts();
          }
          return res;
        };
        const submitCustom = (blank = false) => {
          const q = customPrompt.value.trim();
          if (!q) return;
          customPrompt.value = "";
          gen("qa", q, {blank});
        };
        customPrompt.addEventListener("keydown", event => {
          if (event.key === "Enter") { event.preventDefault(); submitCustom(false); }
        });

        // Build tailored likely questions from the job posting and skill-gap analysis (Instant or AI).
        const likelyTray = el("div", {class: "likely-questions", hidden: true});
        const loadLikelyQuestions = async () => {
          likelyTray.hidden = false;
          const trayStatus = el("p", {class: "hint", text: draftGenMode === "ai" ? "Generating likely questions with AI… 0 s" : "Analyzing posting for likely questions…"});
          fill(likelyTray, trayStatus);
          const [jobRes, analysisRes] = await Promise.all([
            attempt(() => api.jobs.get(jobId)),
            attempt(() => api.jobs.analyze(jobId)),
          ]);
          const job = jobRes?.value || activeJob || {};
          const a = analysisRes?.value;
          const company = job.company_name || "this company";
          const role = job.position_title || "this role";
          const matched = (a?.required?.tech?.matched || []).map(m => m.skill);
          const missing = (a?.required?.tech?.missing || []);
          let candidates = null;
          let fallbackNote = "";
          let timingNote = "";
          if (draftGenMode === "ai") {
            try {
              const {value: res, elapsed} = await runTimedAI(
                "Generating likely questions with AI",
                () => api.drafts.create(jobId, {kind: "questions", mode: "ai", generate: true}),
                {statusEl: trayStatus},
              );
              if (Array.isArray(res?.questions) && res.questions.length) {
                candidates = res.questions;
                const eng = res.engine === "local" || res.engine === "remote" ? `${res.engine} AI` : "Instant";
                timingNote = `Generated with ${eng} in ${elapsed}.`;
                say("");
              }
            } catch (err) {
              const msg = err?.message || "";
              if (/unknown field mode|kind must be cover_letter or qa/i.test(msg)) {
                fallbackNote = "AI questions need a rebuilt backend (npm run build:go), so these are Instant questions.";
              } else {
                say(msg || "Could not generate AI questions", true);
                fallbackNote = `${msg || "AI is unavailable"}. Showing Instant questions instead.`;
              }
            }
          }
          if (!candidates) {
            candidates = [
              `Why are you interested in the ${role} role at ${company}?`,
              matched.length >= 2
                ? `Tell us about a time you used ${matched[0]} and ${matched[1]} in production.`
                : matched.length === 1
                  ? `Walk through a concrete project where you used ${matched[0]} and how you measured the impact.`
                  : "Describe a project you're most proud of and how you measured its impact.",
              missing.length
                ? `This role mentions ${missing.slice(0, 2).join(" and ")}. How would you ramp up quickly?`
                : "Tell us about a tough technical trade-off you had to make under constraints.",
              job.work_mode && job.work_mode !== "Any"
                ? `How do you collaborate effectively and stay aligned in a ${job.work_mode.toLowerCase()} team?`
                : "Describe a time you collaborated across teams or resolved a disagreement.",
              `What excites you most about what ${company} is building right now?`,
            ];
          }
          const existingPrompts = new Set(groupOrder.map(k => k.replace(/^[^:]+::/, "")));
          const fresh = candidates.filter(q => !existingPrompts.has(q.toLowerCase()));
          const shown = fresh.length ? fresh : candidates;
          const inputs = shown.map(q => {
            const inp = el("input", {type: "text", class: "likely-q-input", value: q, "aria-label": "Edit generated question"});
            inp.value = q;
            return inp;
          });
          fill(likelyTray,
            el("div", {class: "likely-q-head"},
              el("strong", {text: `Likely questions for ${role} at ${company}`}),
              timingNote ? el("span", {class: "hint", text: timingNote}) : null,
              el("div", {class: "round-actions"},
                el("button", {type: "button", class: "primary", onclick: async () => {
                  const edited = inputs.map(i => i.value.trim()).filter(Boolean);
                  const started = Date.now();
                  let aiCount = 0;
                  let lastAiEngine = "";
                  for (let i = 0; i < edited.length; i++) {
                    const r = await createDraftSmart("qa", edited[i], {statusEl: null});
                    if (r?.engine === "local" || r?.engine === "remote") { aiCount++; lastAiEngine = r.engine; }
                  }
                  if (draftGenMode === "ai") {
                    say(aiCount === edited.length && aiCount > 0
                      ? `Drafted ${edited.length} answers with ${lastAiEngine} AI in ${fmtSec(Date.now() - started)}.`
                      : `Drafted ${edited.length} answers (${aiCount} with AI, ${edited.length - aiCount} Instant) in ${fmtSec(Date.now() - started)}.`);
                  }
                  likelyTray.hidden = true;
                  drawDrafts();
                }}, `Draft all (${shown.length})`),
                el("button", {type: "button", class: "quiet", onclick: () => { likelyTray.hidden = true; }}, "Hide"))),
            fallbackNote ? el("p", {class: "hint", text: fallbackNote}) : null,
            el("ul", {class: "likely-q-list"}, inputs.map(inp => el("li", {class: "likely-q-item"},
              inp,
              el("div", {class: "likely-q-actions"},
                el("button", {type: "button", onclick: () => { const q = inp.value.trim(); if (q) gen("qa", q); }}, "Draft"),
                el("button", {type: "button", class: "quiet", onclick: () => { const q = inp.value.trim(); if (q) gen("qa", q, {blank: true}); }}, "Blank"))))));
        };

        const exportAllBtn = groupOrder.length ? el("button", {type: "button", title: "Download the latest version of every draft for this job as one Markdown file", onclick: () => {
          const sections = groupOrder.map(k => {
            const g = groups.get(k);
            const latest = g.versions.at(-1);
            return `## ${g.prompt} (v${g.versions.length})\n\n${latest.content.trim()}`;
          });
          const title = activeJob ? `# Application Drafts: ${activeJob.position_title} at ${activeJob.company_name}` : "# Application Drafts";
          downloadDraftFile(`${jobSlug}-drafts.md`, `${title}\n\n${sections.join("\n\n---\n\n")}\n`, "text/markdown;charset=utf-8");
          say("Exported all drafts as Markdown.");
        }}, "Export all (.md)") : null;

        // 1-click segmented mode toggle (Instant | AI)
        const modeBtns = [["deterministic", "Instant", "Fast built-in resume-grounded templates"], ["ai", "AI", "Use your configured local or remote AI model"]].map(([val, label, tip]) => {
          const btn = el("button", {
            type: "button",
            class: "draft-mode-btn",
            "aria-pressed": String(draftGenMode === val),
            title: tip,
            onclick: () => {
              setDraftGenMode(val);
              modeBtns.forEach(([v, b]) => b.setAttribute("aria-pressed", String(draftGenMode === v)));
            },
          }, label);
          return [val, btn];
        });
        const modeToggle = el("div", {class: "draft-mode-toggle", role: "group", "aria-label": "Generation mode"}, modeBtns.map(([, b]) => b));

        // Tone for the short-email drafts (thank-you, follow-up, withdrawal). Few controls on
        // purpose; the choice persists and is sent only with email-kind drafts.
        const toneBtns = [["brief", "Brief", "Short and direct (default)"], ["warm", "Warm", "Friendly and personable"], ["formal", "Formal", "Polished and businesslike"]].map(([val, label, tip]) => {
          const btn = el("button", {
            type: "button",
            class: "draft-mode-btn",
            "aria-pressed": String(draftTone === val),
            title: tip,
            onclick: () => {
              setDraftTone(val);
              toneBtns.forEach(([v, b]) => b.setAttribute("aria-pressed", String(draftTone === v)));
            },
          }, label);
          return [val, btn];
        });
        const toneToggle = el("div", {class: "draft-mode-toggle", role: "group", "aria-label": "Email tone for short-email drafts"}, toneBtns.map(([, b]) => b));

        const generateKitBtn = el("button", {
          type: "button",
          class: "primary",
          title: "One-click: generate a cover letter and interview prep sheet together",
          onclick: async () => {
            generateKitBtn.disabled = true;
            try {
              const hasCL = groupOrder.some(k => k.startsWith("cover_letter::"));
              const hasPrep = groupOrder.some(k => k.startsWith("interview_prep::") || k === "qa::interview prep");
              if (!hasCL) await gen("cover_letter", "Cover letter", {redraw: false});
              if (!hasPrep) await gen("interview_prep", "Interview prep", {redraw: false});
              await drawDrafts();
            } finally {
              generateKitBtn.disabled = false;
            }
          },
        }, "Generate kit");

        const quickBar = el("div", {class: "round-actions drafts-quickbar"},
          modeToggle,
          generateKitBtn,
          el("button", {type: "button", onclick: () => gen("cover_letter", "Cover letter")}, "+ Cover letter"),
          el("button", {type: "button", onclick: () => gen("interview_prep", "Interview prep")}, "+ Interview prep"),
          el("button", {type: "button", title: "Short post-interview thank-you email", onclick: () => gen("thank_you", "Thank-you note")}, "+ Thank-you"),
          el("button", {type: "button", title: "Short follow-up email after silence", onclick: () => gen("follow_up", "Follow-up")}, "+ Follow-up"),
          el("button", {type: "button", title: "Short withdrawal note", onclick: () => gen("withdrawal", "Withdrawal")}, "+ Withdrawal"),
          toneToggle,
          el("button", {type: "button", onclick: loadLikelyQuestions}, "Likely questions"),
          exportAllBtn,
          el("button", {type: "button", class: "quiet", onclick: () => { showDrafts = false; drawBody(); }}, "Back to resume"));
        const customForm = el("div", {class: "round-actions draft-custom-form"},
          customPrompt,
          el("button", {type: "button", onclick: () => submitCustom(false)}, "Draft answer"),
          el("button", {type: "button", class: "quiet", onclick: () => submitCustom(true)}, "Add blank"));

        const KIND_LABEL = {cover_letter: "Cover letter", qa: "Q&A", interview_prep: "Interview prep", thank_you: "Thank-you", follow_up: "Follow-up", withdrawal: "Withdrawal"};
        const badgeForGroup = g => g.kind === "qa" && String(g.prompt || "").trim().toLowerCase() === "interview prep"
          ? "Interview prep"
          : (KIND_LABEL[g.kind] || "Q&A");
        const ITERATE_CHIPS = [
          ["Shorter", "Make it shorter and more concise"],
          ["More detailed", "Make it more detailed with another concrete highlight from my resume"],
          ["Stronger opening", "Give it a stronger opening hook"],
          ["More formal", "Make the tone more formal and polished"],
          ["Warm tone", "Make the tone warmer and more conversational"],
          ["Impact", "Highlight quantified impact and measurable results"],
        ];

        const cardsEl = groupOrder.length ? groupOrder.map(key => {
          const group = groups.get(key);
          const wantedId = selectedDraftByGroup.get(key);
          const active = group.versions.find(v => v.id === wantedId) || group.versions.at(-1);
          const activeIdx = group.versions.indexOf(active);
          selectedDraftByGroup.set(key, active.id);

          const isEmailKind = ["thank_you", "follow_up", "withdrawal"].includes(group.kind);
          const area = el("textarea", {rows: (group.kind === "interview_prep" || badgeForGroup(group) === "Interview prep") ? 10 : isEmailKind ? 6 : 7, value: active.content});
          area.value = active.content;
          area.addEventListener("focus", () => {
            if (area.value.trim() === "Write your answer here…") area.select();
          });
          const wc = el("span", {class: "hint"});
          const syncWC = () => {
            const n = area.value.trim() ? area.value.trim().split(/\s+/).length : 0;
            // Short emails are capped at 150 words; show the cap so the writer can see it.
            wc.textContent = isEmailKind ? `${n}/150 words` : `${n} word${n === 1 ? "" : "s"}`;
          };
          syncWC();
          const copyStatus = el("span", {class: "hint"});

          const promptInput = group.kind === "qa" ? (() => {
            const inp = el("input", {type: "text", class: "draft-prompt-input", value: group.prompt, "aria-label": "Edit question"});
            inp.value = group.prompt;
            return inp;
          })() : null;
          const currentPrompt = () => (promptInput ? promptInput.value.trim() : group.prompt) || group.prompt;

          // Auto-save edits (debounced 600ms + on blur) so users never need to click Save manually.
          let saveTimer = null;
          let lastSavedText = active.content;
          let lastSavedPrompt = group.prompt;
          const persistEdits = async () => {
            clearTimeout(saveTimer);
            const nextText = area.value;
            const nextPrompt = currentPrompt();
            if (!nextText.trim()) return;
            if (nextText === lastSavedText && nextPrompt === lastSavedPrompt) return;
            copyStatus.textContent = "Saving…";
            if (nextPrompt !== lastSavedPrompt) {
              for (const v of group.versions) {
                const body = v.id === active.id ? nextText : v.content;
                await attempt(() => api.drafts.update(jobId, v.id, {prompt: nextPrompt, content: body}));
              }
              lastSavedPrompt = nextPrompt;
              lastSavedText = nextText;
              active.content = nextText;
              group.prompt = nextPrompt;
              selectedDraftByGroup.set(`${group.kind}::${nextPrompt.toLowerCase()}`, active.id);
              copyStatus.textContent = `Saved v${activeIdx + 1}`;
              return;
            }
            if (await attempt(() => api.drafts.update(jobId, active.id, {prompt: nextPrompt, content: nextText}))) {
              lastSavedText = nextText;
              active.content = nextText;
              copyStatus.textContent = `Saved v${activeIdx + 1}`;
            }
          };
          const scheduleSave = () => {
            syncWC();
            clearTimeout(saveTimer);
            saveTimer = setTimeout(persistEdits, 600);
          };
          area.addEventListener("input", scheduleSave);
          area.addEventListener("blur", persistEdits);
          if (promptInput) {
            promptInput.addEventListener("input", scheduleSave);
            promptInput.addEventListener("blur", persistEdits);
          }

          const versionTabs = el("div", {class: "draft-versions", role: "group", "aria-label": "Saved versions"},
            group.versions.map((v, i) => el("button", {
              type: "button",
              class: "draft-version-chip",
              "aria-pressed": String(v.id === active.id),
              title: v.updated_at ? `Updated ${new Date(v.updated_at).toLocaleString()}` : `Version ${i + 1}`,
              onclick: () => {
                selectedDraftByGroup.set(key, v.id);
                drawDrafts();
              },
            }, `v${i + 1}`)));

          const iterateInput = el("input", {
            type: "text",
            class: "draft-iterate-input",
            placeholder: "Custom tweak (press Enter), e.g. emphasize Python & leadership…",
          });
          const runIterate = async instruction => {
            const clean = String(instruction || "").trim();
            if (!clean) return;
            const nextPrompt = currentPrompt();
            const res = await createDraftSmart(group.kind, nextPrompt, {
              baseContent: area.value,
              instruction: clean,
              statusEl: copyStatus,
            });
            if (res?.value) {
              selectedDraftByGroup.set(`${res.groupKind}::${nextPrompt.toLowerCase()}`, res.value.id);
              drawDrafts();
            }
          };
          iterateInput.addEventListener("keydown", event => {
            if (event.key === "Enter") { event.preventDefault(); runIterate(iterateInput.value); }
          });

          const iterateRow = el("div", {class: "draft-iterate"},
            el("div", {class: "draft-iterate-chips"},
              // Letter chips that push toward length would fight the short-email word cap.
              ITERATE_CHIPS.filter(([label]) => !isEmailKind || (label !== "More detailed" && label !== "Impact")).map(([label, inst]) => el("button", {
                type: "button",
                class: "quiet draft-chip",
                onclick: () => runIterate(inst),
              }, label))),
            el("div", {class: "draft-iterate-bar"},
              iterateInput,
              el("button", {type: "button", onclick: () => runIterate(iterateInput.value)}, "Iterate")));

          // structured cover-letter blocks (greeting/pitch/evidence/close).
          const blocksSection = group.kind === "cover_letter" ? (() => {
            const host = el("div", {class: "draft-blocks"});
            const redraw = async () => {
              let blocks = [];
              let answers = [];
              try { blocks = await api.draftBlocks.list(active.id) || []; } catch {}
              try { answers = await api.answers.list() || []; } catch {}
              const run = async fn => { try { await fn(); await redraw(); } catch (error) { say(error.message, true); } };
              // Positions can tie after a delete, so a move renumbers every block.
              const move = (from, to) => run(async () => {
                const order = blocks.slice();
                order.splice(to, 0, ...order.splice(from, 1));
                for (const [position, b] of order.entries()) await api.draftBlocks.update(b.id, {position});
              });
              const kindSelect = el("select", {"aria-label": "Block kind"},
                ["greeting", "pitch", "evidence", "close"].map(k => el("option", {value: k}, k)));
              const textInput = el("input", {type: "text", "aria-label": "Block text", placeholder: "Block text"});
              const answerSelect = answers.length ? el("select", {"aria-label": "Add from your answers", onchange: () => {
                const id = Number(answerSelect.value);
                if (id) run(() => api.draftBlocks.create({draft_id: active.id, kind: kindSelect.value, answer_id: id}));
              }}, el("option", {value: ""}, "Add from your answers"),
                answers.map(a => el("option", {value: a.id}, a.question))) : null;
              let replaceArmed = false;
              const assemble = el("button", {type: "button", text: "Assemble blocks", onclick: async () => {
                try {
                  const r = await api.draftBlocks.assemble(active.id);
                  if (!r.content) { say("No blocks yet."); return; }
                  // The draft already holds text, so ask once before writing over it.
                  if (area.value.trim() && area.value.trim() !== r.content.trim() && !replaceArmed) {
                    replaceArmed = true;
                    assemble.textContent = "Replace the draft text?";
                    return;
                  }
                  replaceArmed = false;
                  assemble.textContent = "Assemble blocks";
                  area.value = r.content;
                  syncWC();
                  await persistEdits();
                  say("Blocks placed in the draft.");
                } catch (error) { say(error.message, true); }
              }});
              host.replaceChildren(
                el("h4", {text: "Cover-letter blocks"}),
                ...blocks.map((b, i) => {
                  const text = el("textarea", {rows: 2, "aria-label": "Text of this block", placeholder: "e.g. Why your skills match the role"});
                  text.value = b.text;
                  text.addEventListener("change", () => {
                    if (text.value.trim()) run(() => api.draftBlocks.update(b.id, {text: text.value}));
                  });
                  return el("div", {class: "draft-block"},
                    el("b", {text: b.kind}),
                    text,
                    el("div", {class: "draft-block-actions"},
                      el("button", {type: "button", class: "btn btn-text", text: "Move up", disabled: i === 0 ? "disabled" : null, onclick: () => move(i, i - 1)}),
                      el("button", {type: "button", class: "btn btn-text", text: "Move down", disabled: i === blocks.length - 1 ? "disabled" : null, onclick: () => move(i, i + 1)}),
                      el("button", {type: "button", class: "btn btn-text", text: "Delete block", onclick: () => run(() => api.draftBlocks.delete(b.id))})));
                }),
                el("div", {class: "draft-block-form"},
                  kindSelect,
                  textInput,
                  el("button", {type: "button", text: "Add block", onclick: () => run(() => api.draftBlocks.create({draft_id: active.id, kind: kindSelect.value, text: textInput.value}))}),
                  answerSelect,
                  assemble));
            };
            redraw();
            return host;
          })() : null;
          const decide = decision => async () => {
            try { await api.drafts.decide(active.id, {decision}); say(decision === "accept" ? "Draft accepted." : "Draft rejected."); } catch (error) { say(error.message, true); }
          };
          return el("section", {class: "tailor-card draft-card"},
            el("div", {class: "card-head"},
              promptInput || el("h3", {text: group.prompt}),
              el("span", {class: "engine-badge", text: badgeForGroup(group)}),
              versionTabs,
              el("button", {type: "button", class: "btn btn-text", text: "Accept", onclick: decide("accept")}),
              el("button", {type: "button", class: "btn btn-text", text: "Reject", onclick: decide("reject")}),
              wc),
            area,
            iterateRow,
            blocksSection,
            el("div", {class: "tailor-actions"},
              el("button", {type: "button", title: "Keep the current version and snapshot your edits as a new version", onclick: async () => {
                if (!area.value.trim()) return;
                const nextPrompt = currentPrompt();
                const created = await attempt(() => api.drafts.create(jobId, {kind: group.kind, prompt: nextPrompt, content: area.value, generate: false}));
                if (created?.value) {
                  selectedDraftByGroup.set(`${group.kind}::${nextPrompt.toLowerCase()}`, created.value.id);
                  drawDrafts();
                }
              }}, `+ Save v${group.versions.length + 1}`),
              el("button", {type: "button", onclick: async () => {
                try { await navigator.clipboard.writeText(area.value); copyStatus.textContent = "Copied."; } catch {}
              }}, "Copy"),
              el("div", {class: "draft-export-group", role: "group", "aria-label": "Export format"},
                el("button", {type: "button", onclick: () => {
                  const title = currentPrompt();
                  const base = `${jobSlug}-${safeFileSlug(title)}-v${activeIdx + 1}`;
                  downloadDraftFile(`${base}.txt`, area.value.trim() + "\n", "text/plain;charset=utf-8");
                  copyStatus.textContent = "Exported .txt.";
                }}, ".txt"),
                el("button", {type: "button", onclick: () => {
                  const title = currentPrompt();
                  const base = `${jobSlug}-${safeFileSlug(title)}-v${activeIdx + 1}`;
                  downloadDraftFile(`${base}.md`, `# ${title}\n\n${area.value.trim()}\n`, "text/markdown;charset=utf-8");
                  copyStatus.textContent = "Exported .md.";
                }}, ".md"),
                el("button", {type: "button", onclick: () => {
                  const title = currentPrompt();
                  const base = `${jobSlug}-${safeFileSlug(title)}-v${activeIdx + 1}`;
                  downloadDraftFile(`${base}.doc`, draftWordHtml(title, area.value), "application/msword;charset=utf-8");
                  copyStatus.textContent = "Exported .doc.";
                }}, ".doc")),
              el("button", {type: "button", class: "quiet", onclick: async () => {
                const label = group.versions.length > 1 ? `version v${activeIdx + 1} of "${currentPrompt()}"` : `"${currentPrompt()}"`;
                if (!await ask(`Delete ${label}? This cannot be undone.`, {confirm: "Delete", danger: true, title: "Delete draft?"})) return;
                if (await attempt(() => api.drafts.delete(jobId, active.id))) {
                  selectedDraftByGroup.delete(key);
                  drawDrafts();
                }
              }}, group.versions.length > 1 ? `Delete v${activeIdx + 1}` : "Delete"),
              copyStatus));
        }) : [el("p", {class: "hint", text: "No drafts yet. Click Generate kit above for a cover letter + interview prep in one click, or add a custom question."})];

        onPaper(true);
        fill(stage,
          el("div", {class: "round-head drafts-head"}, el("h2", {text: "Cover letter, Q&A & interview prep"}), quickBar),
          customForm,
          likelyTray,
          el("div", {class: "cards"}, cardsEl));
      };

      const drawBody = async () => {
        stopPolling();
        releasePdf();
        cards = [];
        draftsBtn.disabled = !jobId;
        draftsBtn.setAttribute("aria-pressed", String(Boolean(showDrafts && jobId)));
        syncBridgeUndo?.();
        if (showDrafts && jobId) {
          return drawDrafts();
        }
        if (tailoredId) {
          const tab = nextTab;
          nextTab = "changes";
          return drawTailored(tab);
        }
        drawRounds();
        if (problem) {
          onPaper(true);
          fill(stage, problemPanel(problem));
          play(stage, "enter", 500);
          return;
        }
        if (!jobId || revId === null) {
          const empty = el("div", {class: "stage-empty"},
            pico(jobId ? "17-tailoring-in-progress.png" : "14-writing.png"),
            el("h2", {text: jobId ? "Nothing tailored for this job yet" : "Pick a job to tailor your resume for"}),
            el("p", {text: jobId
              ? "Press Generate suggestions and approve each change, or press Edit it myself to change your resume directly."
              : "Choose a saved job above. Nothing changes in your resume until you accept it."}));
          //with no job chosen, the saved jobs are offered here, so there is something to start from
          if (jobId) { empty.insertBefore(gapLine, empty.querySelector("p").nextSibling); drawGapLine(); }
          if (!jobId) empty.append(savedJobs.length ? suggestedJobs() : noJobsYet());
          onPaper(false);
          fill(stage, empty);
          play(stage, "enter", 500);
          return;
        }
        const asked = revId;
        const r = await attempt(() => api.revisions.get(asked));
        if (r && r.value.id === revId && asked === revId) show(r.value);
      };

      const show = rev => {
        const round = rounds.find(x => x.id === rev.id);
        const busy = rev.status === "queued" || rev.status === "running";
        const draft = tailored.find(t => t.revision_id === rev.id);
        if (busy) {
          watch(rev.id);
          //said once per round, not per redraw; the elapsed seconds on screen are not a live region
          if (announcedWriting !== rev.id) {
            announcedWriting = rev.id;
            speech?.reset();
            speak(T("Writing suggestions with the {0}", TR((ENGINE[rev.engine] || "engine").toLowerCase())));
          }
        }
        cards = [];
        const roundActions = el("div", {class: "round-actions"},
          draft && el("button", {type: "button", class: "primary", onclick: () => { tailoredId = draft.id; drawRounds(); drawBody(); }}, "View tailored resume"),
          busy && el("button", {type: "button", onclick: async () => { await attempt(() => api.revisions.cancel(rev.id)); await loadRounds(); drawBody(); }}, "Cancel"),
          confirmFirst(el("button", {type: "button", class: "quiet"}, "Delete round"), "Delete round?", async () => {
            if (await attempt(() => api.revisions.delete(rev.id))) { revId = null; await loadRounds(); drawBody(); }
          }));
        onPaper(rev.status !== "done");
        fill(stage,
          el("div", {class: "round-head"},
            el("h2", {text: `Round ${round?.n ?? ""}`}),
            el("span", {class: "round-meta", text: `${STATUS[rev.status] || rev.status} · ${ENGINE[rev.engine] || rev.engine}`}),
            roundActions),
          rev.status === "failed" ? problemPanel(explain(rev.error)) : null,
          busy && writing(rev),
          rev.status === "done" && !draft && bankPanel(rev),
          rev.status === "done" && proof(rev));
        if (!busy && (rev.status !== "done" || !rev.suggestions?.length)) play(stage, "enter", 220);
      };

      // the bullet bank (js/bullet-bank.js): the panel ranks saved bullets for this job, and Insert adds one as a
      //pending suggestion of this round, so it is reviewed like the rest. After an insert the round is read again.
      const bankPanel = rev => window.BulletBank?.panel({jobId, revision: rev, experiences: masterData?.experiences || [], onInserted: async () => {
        const r = await attempt(() => api.revisions.get(rev.id));
        if (r && r.value.id === revId) show(r.value);
      }});
      const bankSave = s => window.BulletBank?.fromSuggestion(s);

      //the wait: Pico thinking, a clock, and cards taking shape
      const writing = rev => {
        const thinking = motion()
          ? el("img", {class: "mascot thinking", src: "views/graphics/mascots/animations/thinking-anim.png", alt: "", "aria-hidden": "true"})
          : pico("animations/thinking.png");
        return el("div", {class: "writing"},
          thinking,
          el("div", {},
            el("p", {class: "writing-title", text: `Writing suggestions with the ${(ENGINE[rev.engine] || "engine").toLowerCase()}`}),
            el("p", {class: "hint"}, el("span", {id: "tailor-elapsed", text: "0 s"}), " elapsed. Nothing is changed in your resume yet."),
            el("p", {id: "tailor-stall", class: "hint tailor-stall-warn", hidden: true})),
          el("div", {id: "draft-stream", class: "draft-stream", "aria-live": "off"}),
          el("div", {class: "skeletons", id: "tailor-skeletons", "aria-hidden": "true"}, [0, 1, 2].map(() => el("div", {class: "skeleton"}))));
      };

      //Streaming: while a model writes, the part it is on shows as a draft that fills in. It is only a preview.
      //The text has not been checked yet, so it has no Accept, Reject or Edit; the suggestions appear, with their
      //controls, when the round finishes and the checked result replaces this. The rules engine never sends chunks, so
      //its wait stays the skeletons: nothing here pretends to stream what is instant.
      const draftKey = d => `${d.section}#${d.target_id ?? ""}`;
      const onProgress = event => {
        if (!container.isConnected) { window.removeEventListener("fistbump:events", onProgress); return; }
        const detail = event.detail || {};
        if (detail.name !== "revision-progress") return;
        const d = detail.data || {};
        if (d.revision_id !== revId || d.stage !== "chunk" || !d.preview) return;
        const host = document.getElementById("draft-stream");
        if (!host) return;
        const key = draftKey(d);
        let card = [...host.children].find(c => c.dataset.key === key);
        if (!card) {
          card = el("article", {class: "draft-card", "data-key": key},
            el("h4", {}, d.label || SECTION[d.section] || d.section, " ", el("span", {class: "draft-tag", text: "Draft, still being written"})),
            el("p", {class: "draft-text"}));
          host.append(card);
          //the first words replace one placeholder, so the page keeps its shape
          document.querySelector("#tailor-skeletons .skeleton")?.remove();
        }
        card.querySelector(".draft-text").textContent = d.preview;
        //read out in finished sentences, a few seconds apart, not token by token
        speech?.push(key, TR(d.label || SECTION[d.section] || d.section), d.preview);
      };
      window.addEventListener("fistbump:events", onProgress);

      // ---------- the proofing desk (v3) ----------
      //The review shows the resume as a page. Each suggestion sits where it applies, marked like a proof:
      //added words highlighted, removed words struck through. Its note in the margin says why, and holds
      //Accept, Reject and Edit. J/K/A/R/E work as before; the notes are the "cards" the keys act on.
      const inline = (s, mode) => {
        const final = s.state === "edited" ? s.edited_text : s.proposed_text;
        const words = window.WordDiff.diff(s.original_text || "", final || "");
        const frag = document.createDocumentFragment();
        const put = (tag, text) => {
          const parts = window.WordDiff.plain(text).split("\n");
          parts.forEach((part, i) => {
            if (i > 0) frag.append(el("br"));
            if (!part) return;
            frag.append(tag ? el(tag, {text: part}) : document.createTextNode(part));
            //colour and a line are not enough for a screen reader: say what the mark means
            if (tag === "ins" || tag === "del") frag.append(el("span", {class: "visually-hidden", text: tag === "ins" ? " (added)" : " (removed)"}));
          });
          frag.append(" ");
        };
        for (const w of words) {
          if (w.op === "eq") put(null, w.text);
          else if (w.op === "del" && mode === "proof") put("del", w.text);
          else if (w.op === "del" && mode === "original") put(null, w.text);
          else if (w.op === "add" && mode === "proof") put("ins", w.text);
          else if (w.op === "add" && mode === "final") put("mark", w.text);
        }
        return frag;
      };
      const modeOf = s => s.state === "pending" ? "proof" : s.state === "rejected" ? "original" : "final";
      const norm = t => window.WordDiff.plain(String(t || "")).replace(/\s+/g, " ").trim().toLowerCase();

      const proof = rev => {
        const list = rev.suggestions;
        if (!list.length) {
          return el("div", {class: "stage-empty"}, pico("34-no-changes.png"),
            el("h2", {text: "Your resume already fits this job"}),
            el("p", {text: "No wording changes found. Try another round, or a different job."}));
        }
        const pending = () => list.filter(x => x.state === "pending");
        const m = masterData || {profile: null, experiences: [], education: []};
        const p = m.profile || {};

        // ---- the bar over the desk: progress, fit, privacy and the build step ----
        const ENGINE_LINE = {rules: "Built-in rules · no AI · stays on this computer", local: "Local model · stays on this computer", remote: "Remote provider · your text goes to it"};
        const fitN = el("span", {class: "t3-fit-n num"});
        const fitNote = el("span", {class: "t3-fit-note"});
        const track = el("div", {class: "t3-track", "aria-hidden": "true"}, el("i"));
        const counter = el("span", {class: "t3-count"});
        const acts = el("div", {class: "t3-bar-acts"});
        const hint = el("p", {class: "t3-hint"});
        const bar = el("div", {class: "t3-bar"},
          el("div", {class: "t3-bar-meta"},
            el("span", {class: rev.engine === "remote" ? "t3-priv remote" : "t3-priv"}, icon(rev.engine === "remote" ? "cloud" : "shield"), ENGINE_LINE[rev.engine] || ENGINE[rev.engine] || ""),
            counter, helpBtn = el("button", {type: "button", class: "btn btn-text t3-keys-btn", "aria-haspopup": "dialog", "aria-expanded": "false", "aria-keyshortcuts": "?", onclick: () => setHelp(!helpOpen)}, "Keyboard shortcuts")),
          el("div", {class: "t3-meter"}, el("span", {class: "t3-fit"}, fitN, el("span", {class: "t3-fit-pc", text: "%"})), el("div", {}, track, fitNote)),
          acts);

        const gained = which => {
          if (!reqStats) return [];
          const found = new Set();
          for (const x of which) for (const g of bringsIn(x)) if (reqStats.missing.has(g.toLowerCase())) found.add(g.toLowerCase());
          return [...found];
        };
        //the analysis score, plus each required skill an accepted change brings in
        const pct = gain => reqStats ? Math.min(100, Math.round((reqStats.score + (reqStats.total ? gain / reqStats.total : 0)) * 100)) : null;
        let shownFit = null;
        const drawBar = () => {
          const left = pending().length;
          const done = list.length - left;
          counter.textContent = `${done} of ${list.length} decided`;
          const kept = list.filter(x => x.state === "accepted" || x.state === "edited");
          const now = reqStats ? pct(gained(kept).length) : null;
          const ifAll = reqStats ? pct(gained([...kept, ...pending()]).length) : null;
          if (now === null) {
            fitN.textContent = "\u2014";
            if (fitN.nextElementSibling) fitN.nextElementSibling.hidden = true;
            fitNote.textContent = "Fit appears once your master resume is saved";
          } else {
            if (fitN.nextElementSibling) fitN.nextElementSibling.hidden = false;
            if (shownFit !== null && shownFit !== now) countTo(fitN, now, 600);
            else {
              fitN.textContent = String(now);
              fitN.dataset.value = String(now);
            }
            shownFit = now;
            const base = pct(0); //the score before any suggestion, so the lift from tailoring is said plainly
            fitNote.textContent = ifAll > now ? `fit · ${now > base ? `up from ${base}%, ` : ""}${ifAll}% if you accept the rest`
              : now > base ? `fit · up from ${base}% before tailoring` : "fit · required skills on your resume";
            track.firstChild.style.transform = `scaleX(${now / 100})`; //CSSOM, allowed by the page's CSP
          }
          const build = el("button", {
            type: "button", class: "btn btn-mark", disabled: left > 0,
            onclick: async () => {
              const r = await attempt(() => api.tailored.create(rev.id));
              if (!r) return;
              tailoredId = r.value.id;
              warned.set(tailoredId, r.value.warnings || []);
              await loadRounds();
              drawBody();
            },
          }, "Build tailored resume");
          const rest = left > 1 ? confirmFirst(el("button", {type: "button", class: "btn btn-text"}, `Accept the other ${left}`), `Accept all ${left}?`, async () => {
            for (const x of pending()) {
              const r = await attempt(() => api.suggestions.accept(rev.id, x.id));
              if (!r) break;
              Object.assign(x, r.value);
            }
            show(rev);
          }) : null;
          fill(acts, rest, build);
          hint.textContent = left ? (left === 1 ? "Decide 1 more change to build the tailored resume." : `Decide ${left} more changes to build the tailored resume.`) : "";
          hint.hidden = !left;
          finish.hidden = left > 0;
          peek.hidden = left === 0;
          if (!left && cards.length) { current = -1; markCurrent(false); } //nothing left to point at
          return left;
        };

        // ---- the page ----
        const rows = []; //[{s, row, note}]
        const sheet = el("article", {class: "paper t3-sheet", "aria-label": "Your resume with the suggested changes"});
        const finish = el("div", {class: "t3-finish", hidden: true}, pico("20-pdf-exported.png"),
          el("div", {}, el("b", {text: "All decided."}), el("span", {text: "Build your tailored resume, then export it as a PDF from there."})));
        const peek = el("img", {class: "t3-peek", src: "views/graphics/mascots/14-writing.png", alt: "", "aria-hidden": "true"});

        const changeRow = s => {
          const text = el("div", {class: "t3-text", translate: "no"}); //your resume text, never translated
          const paintText = () => fill(text, inline(s, modeOf(s)));
          const row = el("div", {class: "t3-row t3-change", "data-state": s.state}, text);
          const note = noteFor(s, () => { paintText(); row.dataset.state = s.state; });
          row.append(note);
          paintText();
          row.addEventListener("click", event => {
            if (event.target.closest("button, textarea")) return;
            current = cards.findIndex(c => c.s === s);
            markCurrent(false);
          });
          rows.push({s, row, note});
          return row;
        };
        const plainRow = (text, cls = "") => text ? el("div", {class: `t3-row ${cls}`.trim()}, el("div", {class: "t3-text", translate: "no", text: window.WordDiff.plain(text)})) : null;
        const heading = text => el("h3", {class: "t3-h", text});
        const by = (section, id = undefined) => list.filter(x => x.section === section && (id === undefined || x.target_id === id));
        const placed = new Set();
        const take = arr => arr.filter(x => !placed.has(x)).map(x => { placed.add(x); return x; });

        sheet.append(el("header", {class: "t3-head"},
          el("h2", {class: "t3-name", translate: "no", text: p.full_name || "Your name"}),
          el("p", {class: "t3-contact", translate: "no", text: [p.home_location, p.email, p.phone].filter(Boolean).join(" · ")})));
        for (const x of take(by("header"))) sheet.append(changeRow(x));

        const summary = take(by("summary"));
        if (p.summary || summary.length) {
          sheet.append(heading("Summary"));
          if (summary.length) summary.forEach(x => sheet.append(changeRow(x)));
          else sheet.append(plainRow(p.summary));
        }

        const exps = m.experiences || [];
        if (exps.length || by("experience").length) {
          sheet.append(heading("Experience"));
          for (const e of exps) {
            const dates = [e.start_date, e.end_date || (e.date_na ? "" : "now")].filter(Boolean).map(d => String(d).slice(0, 4)).join(" – ");
            sheet.append(el("div", {class: "t3-row t3-role"}, el("div", {class: "t3-text", translate: "no"},
              el("b", {translate: "no", text: [e.job_title, e.company_name].filter(Boolean).join(", ")}), el("span", {text: dates}))));
            const mine = take(by("experience", e.id));
            //each line of the role's text, with any suggestion that rewrites it standing in its place
            const lines = [e.description, e.impact].filter(Boolean).join("\n").split("\n").map(t => t.trim()).filter(Boolean);
            const used = new Set();
            const spots = new Map(); //line index -> suggestion
            for (const x of mine) {
              const orig = norm(x.original_text);
              const hit = lines.findIndex((l, i) => !used.has(i) && orig && (orig.includes(norm(l)) || norm(l).includes(orig)));
              if (hit >= 0) {
                lines.forEach((l, i) => { if (!used.has(i) && orig.includes(norm(l))) used.add(i); });
                used.add(hit);
                spots.set(hit, x);
              }
            }
            lines.forEach((l, i) => {
              if (spots.has(i)) sheet.append(changeRow(spots.get(i)));
              else if (!used.has(i)) sheet.append(plainRow(l, "t3-line"));
            });
            for (const x of mine.filter(x => ![...spots.values()].includes(x))) sheet.append(changeRow(x));
          }
          for (const x of take(by("experience"))) sheet.append(changeRow(x)); //a role the master no longer has
        }

        const edus = m.education || [];
        if (edus.length || by("education").length) {
          sheet.append(heading("Education"));
          for (const ed of edus) {
            sheet.append(plainRow([ed.degree, ed.field_of_study, ed.school_name || ed.institution].filter(Boolean).join(", ") || "", "t3-line"));
            for (const x of take(by("education", ed.id))) sheet.append(changeRow(x));
          }
          for (const x of take(by("education"))) sheet.append(changeRow(x));
        }

        const skillChanges = take(by("skills"));
        const allSkills = [...new Set([...(p.skills || []), ...exps.flatMap(e => e.skills || [])])];
        if (allSkills.length || skillChanges.length) {
          sheet.append(heading("Skills"));
          if (skillChanges.length) skillChanges.forEach(x => sheet.append(changeRow(x)));
          else sheet.append(plainRow(allSkills.join(", ")));
        }
        for (const x of take(list)) sheet.append(changeRow(x)); //anything the page had no place for
        sheet.append(peek);

        // the notes are the keyboard's cards, in page order
        cards = rows.map(r => ({s: r.s, node: r.note, row: r.row}));
        drawBar();
        const firstPending = cards.findIndex(c => c.s.state === "pending");
        current = firstPending >= 0 ? firstPending : 0;
        markCurrent(false);
        markGaps();

        function noteFor(s, repaint) {
          const roleTitle = s.target_id && experienceTitles[s.target_id] ? experienceTitles[s.target_id] : "";
          const where = roleTitle ? `${SECTION[s.section] || s.section} · ${roleTitle}` : (SECTION[s.section] || s.section);
          //a group, not a landmark: a dozen "complementary" regions would bury the real ones. The name carries the state.
          const node = el("aside", {class: "t3-note", role: "group", "data-state": s.state, tabindex: "-1"});
          const nameIt = () => node.setAttribute("aria-label", T("{0}: suggested change, {1}", TR(where), TR(STATE[s.state]?.label || s.state)));
          const paint = () => {
            node.dataset.state = s.state;
            nameIt();
            repaint();
            const n = list.indexOf(s) + 1;
            const decided = s.state !== "pending";
            const act = (label, key, fn, primary) => el("button", {
              type: "button", class: primary ? "btn btn-primary" : decided ? "btn btn-text" : "btn",
              "aria-label": T(`${label} change {0}`, n), "aria-keyshortcuts": key,
              onclick: async () => {
                if (node.dataset.busy) return; //a second press while this one is saving
                node.dataset.busy = "1";
                //move on at once, so a quick second A or R lands on the next change, not this one again
                const lastOne = s.state === "pending" && pending().length === 1; //this decision finishes the review
                const at = cards.findIndex(c => c.s === s);
                const next = cards.findIndex((c, i) => i > at && c.s.state === "pending");
                if (next >= 0) { current = next; markCurrent(true); }
                //The decision is stored on this computer, so show it now and take it back only if saving fails.
                const guess = {Accept: "accepted", Reject: "rejected"}[label];
                const before = guess ? {...s} : null;
                if (guess) { s.state = guess; paint(); play(node, "decided", 500); drawBar(); keepFocus(node, next >= 0, lastOne); }
                const r = await attempt(fn);
                delete node.dataset.busy;
                //An edit opened while this was saving keeps its box and its focus; Save or Cancel repaints the card.
                const editing = () => Boolean(node.querySelector("textarea"));
                if (!r) {
                  if (before) { Object.assign(s, before); if (!editing()) { paint(); keepFocus(node, next >= 0, false); } drawBar(); speak(T("Could not save. {0} was put back.", label === "Accept" ? T("Accept") : T("Reject")), true); }
                  return;
                }
                Object.assign(s, r.value);
                if (!editing()) paint();
                if (!guess) play(node, "decided", 500);
                drawBar();
                if (!container.querySelector(".t3-note textarea")) keepFocus(node, next >= 0, lastOne);
                speak(T(`${STATE[s.state]?.label || s.state}. {0} of {1} decided`, list.length - pending().length, list.length)
                  + (lastOne && !pending().length ? ` ${T("All decided. Build the tailored resume when you are ready.")}` : ""));
              },
            }, label, el("kbd", {text: key, "aria-hidden": "true"}));
            fill(node,
              el("div", {class: "t3-note-k"}, el("span", {text: `Change ${n} of ${list.length} · ${where}`})),
              s.reason && !decided ? el("p", {class: "t3-why", text: s.reason}) : null,
              el("ul", {class: "chips brings-in t3-brings", "aria-label": "Skills this brings in that the job asks for"}),
              decided ? el("p", {class: "t3-decided"}, el("b", {text: STATE[s.state]?.label || s.state}), el("span", {class: "ink-2", text: " · you can still change your mind"})) : null,
              el("div", {class: "tailor-actions t3-acts"},
                act("Accept", "A", () => api.suggestions.accept(rev.id, s.id), !decided),
                act("Reject", "R", () => api.suggestions.reject(rev.id, s.id), false),
                el("button", {type: "button", class: decided ? "btn btn-text" : "btn", "aria-label": T("Edit change {0}", n), "aria-keyshortcuts": "E", onclick: () => edit(rev, s, node, paint, drawBar)}, "Edit", el("kbd", {text: "E", "aria-hidden": "true"}))),
              s.state === "accepted" || s.state === "edited" ? bankSave(s) : null);
            const chipList = node.querySelector(".brings-in");
            chipList.replaceChildren(...bringsIn(s).map(g => el("li", {class: "chip gap", text: g})));
            chipList.hidden = !chipList.children.length;
          };
          node.paint = paint;
          paint();
          return node;
        }

        const desk = el("div", {class: "v3 t3-desk"}, bar, hint, helpPanel, sheet, finish);
        stagger(sheet, 14, 8);
        return desk;
      };

      //A decision redraws the card, which removes the button that was pressed and drops focus to the page. Put it
      //back: on the next card (already done by markCurrent), on Build once nothing is left to decide, else on the card.
      const keepFocus = (node, movedOn, lastOne) => {
        const a = document.activeElement;
        const lost = !a || a === document.body || !a.isConnected || (!container.contains(a));
        if (lastOne) { container.querySelector(".t3-bar-acts .btn-mark:not([disabled])")?.focus({preventScroll: true}); return; }
        if (lost && !movedOn) node.focus({preventScroll: true});
      };

      const markCurrent = scroll => {
        cards.forEach((c, i) => {
          c.node.classList.toggle("current", i === current);
          if (i === current) c.node.setAttribute("aria-current", "true");
          else c.node.removeAttribute("aria-current");
          c.row?.classList.toggle("current", i === current);
        });
        if (scroll) {
          //Real DOM focus, so screen readers follow the review; the scroll brings
          //the card into view (preventScroll keeps focus from doing it first).
          cards[current]?.node.focus?.({preventScroll: true});
          cards[current]?.node.scrollIntoView({block: "nearest", behavior: window.UI?.fullMotion?.() ? "smooth" : "auto"});
        }
      };

      const edit = (rev, s, node, paint, onDecided) => {
        const area = el("textarea", {rows: 6, "aria-label": `Edit ${SECTION[s.section] || s.section}`, value: s.state === "edited" ? s.edited_text : s.proposed_text});
        const save = el("button", {type: "button", class: "primary", onclick: async () => {
          const r = await attempt(() => api.suggestions.edit(rev.id, s.id, area.value));
          if (r) {
            Object.assign(s, r.value); paint(); play(node, "decided", 460); onDecided?.();
            node.focus({preventScroll: true}); //the textarea is gone: land on the card, not the page
            speak(T("Edit saved. {0} of {1} decided", rev.suggestions.filter(x => x.state !== "pending").length, rev.suggestions.length));
          }
        }}, "Save edit");
        fill(node,
          el("h3", {text: `Edit ${SECTION[s.section] || s.section}`}),
          area,
          el("div", {class: "tailor-actions"}, save, el("button", {type: "button", onclick: () => { paint(); node.focus({preventScroll: true}); speak(T("Edit canceled")); }}, "Cancel")));
        //Cmd/Ctrl+Enter saves, Esc cancels; plain Enter stays a newline in the text.
        area.addEventListener("keydown", event => {
          if (event.key === "Escape") { event.preventDefault(); paint(); node.focus({preventScroll: true}); speak(T("Edit canceled")); }
          else if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) { event.preventDefault(); save.click(); }
        });
        area.focus();
      };

      //A J K move, A accepts, R rejects, E or Enter edits, ? lists the keys,
      //while the review is on screen. The decisions live in review-keys.js.
      document.addEventListener("keydown", event => {
        if (event.key === "Escape" && helpOpen) { setHelp(false); event.preventDefault(); return; }
        const action = window.ReviewKeys?.decide(event, {
          active: document.querySelector(".app")?.dataset.route === "tailor" && !tailoredId && cards.length > 0,
          dialogOpen: Boolean(document.querySelector("dialog[open]")),
        });
        if (!action) return;
        const card = cards[current];
        if (action.type === "move") {
          current = action.delta > 0 ? Math.min(cards.length - 1, current + 1) : Math.max(0, current - 1);
          event.preventDefault();
          markCurrent(true);
        } else if (action.type === "accept" || action.type === "reject") {
          card?.node.querySelectorAll(".tailor-actions button")[action.type === "accept" ? 0 : 1]?.click();
        } else if (action.type === "edit") {
          card?.node.querySelectorAll(".tailor-actions button")[2]?.click();
          event.preventDefault();
        } else if (action.type === "help") {
          setHelp(!helpOpen);
          event.preventDefault();
        }
      });

      // ---------- the tailored resume ----------
      const side = (h, which) => {
        if (h.status === "changed") return window.WordDiff.render(h.words, which);
        const text = window.WordDiff.plain(which === "before" ? h.before : h.after);
        const tag = h.status === "added" ? "ins" : h.status === "removed" ? "del" : null;
        return tag && text ? el(tag, {text}) : text;
      };

      //"Data Analyst, Acme" for an experience, else the section name
      const hunkTitle = h => h.heading.replace(/^#+\s*/, "") || SECTION[h.section] || h.section;

      const drawTailored = async (startTab = "changes", savedMessage = "") => {
        const [t, d] = await Promise.all([attempt(() => api.tailored.get(tailoredId)), attempt(() => api.tailored.diff(tailoredId))]);
        if (!t || !d) { tailoredId = null; return; }
        drawRounds();
        let showAll = false;
        const hasChanges = d.value.hunks.some(h => h.status !== "unchanged");
        const showAllBox = el("input", {type: "checkbox", onchange: event => { showAll = event.target.checked; drawHunks(); }});
        const diffHead = el("div", {class: "diff-cols"}, el("h4", {text: "Your resume"}), el("h4", {text: "Tailored"}));
        const hunks = el("div", {class: "tailor-stage"});
        const drawHunks = () => {
          diffHead.hidden = !hasChanges && !showAll;
          if (!hasChanges && !showAll) {
            fill(hunks, el("div", {class: "stage-empty changes-empty"},
              el("p", {text: "No changes from your base resume yet."}),
              el("div", {class: "round-actions"},
                el("button", {type: "button", class: "primary", onclick: () => pick("edit")}, "Edit resume"),
                el("button", {type: "button", onclick: () => { showAll = true; showAllBox.checked = true; drawHunks(); }}, "Show full text"))));
            return;
          }
          const nodes = [];
          let hiddenLines = 0;
          const flushHidden = () => {
            if (!hiddenLines) return;
            const n = hiddenLines;
            hiddenLines = 0;
            nodes.push(el("button", {
              type: "button",
              class: "quiet unchanged-fold",
              onclick: () => { showAll = true; showAllBox.checked = true; drawHunks(); },
            }, `Show ${n} unchanged line${n === 1 ? "" : "s"}`));
          };
          for (const h of d.value.hunks) {
            if (h.status === "unchanged" && !showAll) {
              hiddenLines += h.before.split("\n").filter(Boolean).length;
              continue;
            }
            flushHidden();
            nodes.push(el("div", {class: "diff-cols"},
              el("div", {class: "diff-col"}, el("h4", {text: `${hunkTitle(h)} · ${h.status}`}), side(h, "before")),
              el("div", {class: "diff-col"}, side(h, "after"))));
          }
          flushHidden();
          fill(hunks, nodes);
        };

        const PDF_STYLES = [
          ["classic", "Classic"],
          ["modern", "Modern"],
          ["minimal", "Minimal"],
          ["compact", "Compact"],
          ["executive", "Executive"],
        ];
        const styleSelect = el("select", {id: "tailor-pdf-style", class: "pdf-style-select", "aria-label": "PDF style", title: "Choose PDF layout style"},
          PDF_STYLES.map(([v, label]) => el("option", {value: v, text: label})));
        styleSelect.value = window.Prefs?.get("pdfStyle") || "classic";
        const exportNote = el("div");
        const exportButton = el("button", {type: "button", class: "primary", title: "Export the tailored resume as a PDF file"}, "Export PDF");
        exportButton.addEventListener("click", async () => {
          exportButton.disabled = true;
          exportNote.replaceChildren();
          const r = await attempt(() => exportFile(format => api.tailored.export(t.value.id, format, styleSelect.value)));
          exportButton.disabled = false;
          if (r?.value?.saved) {
            exportNote.replaceChildren(el("div", {class: "exported"}, pico("20-pdf-exported.png"), savedNote(r.value.path)));
            play(exportNote, "enter", 500);
          }
        });
        const exportDocxButton = el("button", {type: "button", title: "Export the tailored resume as an ATS-safe DOCX file"}, "Export DOCX");
        exportDocxButton.addEventListener("click", async () => {
          exportDocxButton.disabled = true;
          exportNote.replaceChildren();
          const r = await attempt(() => api.tailored.export(t.value.id, "docx", styleSelect.value));
          exportDocxButton.disabled = false;
          if (r?.value?.saved) {
            exportNote.replaceChildren(el("div", {class: "exported"}, pico("20-pdf-exported.png"), savedNote(r.value.path)));
            play(exportNote, "enter", 500);
          }
        });

        const textExports = [["md", "Markdown", "Save the tailored resume as Markdown, to keep editing elsewhere"], ["html", "HTML", "Save the tailored resume as a web page that opens in any browser"]].map(([format, label, title]) => {
          const button = el("button", {type: "button", title}, label);
          button.addEventListener("click", async () => {
            button.disabled = true;
            exportNote.replaceChildren();
            const r = await attempt(() => api.tailored.export(t.value.id, format, styleSelect.value));
            button.disabled = false;
            if (r?.value?.saved) {
              exportNote.replaceChildren(el("div", {class: "exported"}, savedNote(r.value.path)));
              play(exportNote, "enter", 500);
            }
          });
          return button;
        });

        const exportPacket = el("button", {type: "button", title: "Save the reviewed PDF and DOCX, listing and latest drafts as a ZIP"}, "Export packet");
        exportPacket.addEventListener("click", async () => {
          exportPacket.disabled = true;
          exportNote.replaceChildren();
          try {
            const result = await attempt(() => api.tailored.exportPacket(t.value.id, styleSelect.value));
            if (result?.value?.saved) {
              exportNote.replaceChildren(el("div", {class: "exported"}, savedNote(result.value.path)));
              play(exportNote, "enter", 500);
            }
          } finally {
            exportPacket.disabled = false;
          }
        });

        //track the job with this tailored resume, or set it on the job's application
        const trackButton = el("button", {type: "button", title: "Add this job to the Tracker with this resume"}, "Track with this resume");
        trackButton.addEventListener("click", async () => {
          const tailoredResumeId = t.value.id;
          const list = await attempt(() => api.applications.list({archived: "include"}));
          if (!list) return;
          const existing = list.value.find(a => a.job_id === t.value.job_id);
          let done = null;
          if (!existing) {
            done = await attempt(() => api.applications.create({job_id: t.value.job_id, tailored_resume_id: tailoredResumeId}));
          } else if (existing.tailored_resume_id === tailoredResumeId) {
            done = {value: existing};
          } else {
            if (!await ask("This job is already tracked. Use this tailored resume for its application?", {confirm: "Use this resume", title: "Already tracked"})) return;
            done = await attempt(() => api.applications.update(existing.id, {tailored_resume_id: tailoredResumeId}));
          }
          if (done) {
            window.dispatchEvent(new CustomEvent("fistbump:applications", {detail: {invalidateMatches: false}}));
            say("Tracked with this resume.");
            trackButton.replaceWith(el("button", {type: "button", onclick: () => window.App.ensure("tracker").then(() => window.Tracker.open(done.value.id))}, "Open in tracker"));
          }
        });

        //Changes or PDF, as tabs
        const panels = {};
        const tabs = [["changes", "Changes"], ["edit", "Edit resume"], ["pdf", "PDF preview"]];
        pdf = window.PdfPreview.create(async () => (await api.tailored.previewPdf(t.value.id, styleSelect.value)).data_base64, {title: "Tailored resume as a PDF"});
        styleSelect.addEventListener("change", () => {
          window.Prefs?.set("pdfStyle", styleSelect.value);
          if (!panels.pdf.hidden) pdf.load();
        });
        panels.changes = el("div", {class: "panel", id: "tailor-panel-changes", role: "tabpanel", "aria-labelledby": "tailor-tab-changes"},
          el("p", {class: "hint"}, el("label", {class: "changes-toggle-label"}, showAllBox, " Show unchanged text")),
          diffHead,
          hunks);
        //your own edits: the whole resume as text, saved over the tailored version
        const editor = el("textarea", {id: "tailor-editor", rows: 28, spellcheck: "true", "aria-label": "Tailored resume text", value: t.value.content});
        const editNote = el("p", {class: "hint", role: "status", text: savedMessage});
        const saveEdit = el("button", {type: "button", class: "primary", disabled: true, onclick: async () => {
          saveEdit.disabled = true;
          const r = await attempt(() => api.tailored.update(t.value.id, editor.value));
          if (r) await drawTailored("changes", "Your edits are saved.");
          else saveEdit.disabled = false;
        }}, "Save edits");
        const revert = el("button", {type: "button", onclick: () => { editor.value = t.value.content; saveEdit.disabled = true; }}, "Discard changes");
        editor.addEventListener("input", () => { saveEdit.disabled = editor.value === t.value.content || !editor.value.trim(); });
        panels.edit = el("div", {class: "panel", id: "tailor-panel-edit", role: "tabpanel", "aria-labelledby": "tailor-tab-edit", hidden: true},
          el("p", {class: "hint", text: "Change anything in the tailored resume yourself. It is Markdown: # for the name, ## for sections, - for bullets. The Changes tab and the PDF follow what you save."}),
          editor,
          el("div", {class: "round-actions"}, saveEdit, revert),
          editNote);
        panels.pdf = el("div", {class: "panel", id: "tailor-panel-pdf", role: "tabpanel", "aria-labelledby": "tailor-tab-pdf", hidden: true},
          el("p", {class: "hint", text: "This is the PDF that Export PDF saves. Check it before you send it."}), pdf.node);
        const tabButtons = tabs.map(([key, label]) => el("button", {
          type: "button", role: "tab", id: `tailor-tab-${key}`, "aria-controls": `tailor-panel-${key}`,
          "aria-selected": String(key === "changes"), tabindex: key === "changes" ? "0" : "-1",
          onclick: () => pick(key),
        }, label));
        const pick = (key, animate = true) => {
          tabs.forEach(([k], i) => {
            tabButtons[i].setAttribute("aria-selected", String(k === key));
            tabButtons[i].tabIndex = k === key ? 0 : -1;
            panels[k].hidden = k !== key;
          });
          if (key === "pdf") pdf.load();
          else if (animate) play(panels[key], "enter", 220);
        };
        const tablist = el("div", {class: "tabs", role: "tablist", "aria-label": "Tailored resume view"}, tabButtons);
        tablist.addEventListener("keydown", event => {
          if (event.key !== "ArrowRight" && event.key !== "ArrowLeft") return;
          const now = tabButtons.findIndex(b => b.getAttribute("aria-selected") === "true");
          const next = tabs[(now + (event.key === "ArrowRight" ? 1 : tabs.length - 1)) % tabs.length][0];
          pick(next);
          tabButtons[tabs.findIndex(([k]) => k === next)].focus();
        });

        onPaper(true);
        fill(stage,
          el("div", {class: "round-head"},
            el("h2", {text: "Tailored resume"}),
            el("div", {class: "round-actions"},
              styleSelect,
              exportButton,
              exportDocxButton,
              ...textExports,
              exportPacket,
              trackButton,
              el("button", {type: "button", onclick: () => { tailoredId = null; drawRounds(); drawBody(); }}, t.value.revision_id ? "Back to suggestions" : "Close"),
              confirmFirst(el("button", {type: "button", class: "quiet"}, "Delete"), "Delete resume?", async () => {
                if (await attempt(() => api.tailored.delete(t.value.id))) { tailoredId = null; await loadRounds(); drawBody(); }
              }))),
          exportNote,
          (warned.get(tailoredId) || []).map(w => el("p", {class: "resume-status error", role: "alert", text: String(w)})),
          tablist,
          panels.changes,
          panels.edit,
          panels.pdf);
        drawHunks();
        if (startTab !== "changes") pick(startTab, false);
        play(stage, "enter", 220);
      };

      // ---------- entry, runs now and every time the view is shown again ----------
      //arriving on a different job: swap to it before the pickers load, so the old page is not seen first
      const sync = async () => {
        const want = window.Tailor.jobId;
        const changed = want && want !== jobId;
        if (changed) {
          jobId = want;
          revId = null;
          tailoredId = null;
          problem = null;
          jobSelect.value = String(jobId);
          generate.disabled = false;
        }
        drawBack();
        const pickers = loadPickers();
        if (changed) await swapJob();
        await pickers;
        loadEngine();
      };
      drawBack();
      //A job opened while the pickers load is drawn by sync. Drawing it again here would replace the cards under
      //the person's hands, losing the selected card or an open edit.
      const swapsAtMount = swaps;
      loadPickers().then(() => { if (swaps === swapsAtMount) swapJob(); });
      loadEngine();
      return sync;
    },
  };
})();

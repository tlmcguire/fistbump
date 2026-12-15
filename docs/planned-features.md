# Planned Features Roadmap
This document plans the next wave of Fistbump improvements, aligned with [PRODUCT.md](../PRODUCT.md): **local-first by default**, **human-approved AI edits**, **fast deterministic analysis**, and **zero cloud lock-in**.
Semantic search shipped in v0.9.1 as an opt-in embedding layer on top of the deterministic funnel, never a replacement; its design is recorded in [vector-search-plan.md](vector-search-plan.md).

**Shipped since this roadmap was drafted** (verified against `main` at v0.9.2): Wave 1 items 1–13 — Lever & Ashby connectors, saved searches, company watchlists, consecutive resume imports, custom resume sections, PDF fit audit, DOCX export, cover-letter/Q&A drafts, CSV export + backup/restore, interview prep sheets, `.ics` export, funnel/skill-gap stats, and side-by-side offer comparison — shipped across v0.6–v0.7; see the release notes. Four Wave 2 items also shipped: **22 local semantic search** (v0.9.1), **27 command palette** (⌘P/⌘K, navigation + plugin commands), **14's saved-search scheduler** (v0.8.0 — interval runs, schedule UI, "N new/updated" indicators, run history, background checks in the tray), and **15's follow-up-due notifications** (v0.5.0 desktop integration — tray, global shortcut, native notifications). Wave 1 (automation core) then shipped the rest of Phase E — items 14, 15, 16, 17, 18 and 40 — plus quick wins 20, 26 and 28, on `feat/wave1-automation-core`. Item numbers are kept stable so plan files and cross-references stay valid; shipped items are dropped from the tables below.

## Wave 2 — Automation, Scope, Insight & UX
**Shared foundation:** the saved-search scheduler is in the app (interval runs, schedule CRUD, run history in `saved_search_runs`, tray background checks). Wave 1 added the push channel it was missing: an SSE event bus (14) so the renderer learns about runs and other background work without polling, consumed by notifications (15), the auto-tailor queue (16) and auto-save rules (17), and an Automations page (40) that gives scheduled searches, rules, queues and notification toggles a single home. Streaming AI output (30) is the main remaining consumer of the bus.

### Phase E — Automation & Freshness (shipped in Wave 1)
The SSE event bus (14), new-match and download notifications (15), the auto-tailor queue (16),
auto-save rules (17), start at login (18) and the Automations page (40) all shipped on
`feat/wave1-automation-core`. Numbers are kept so plan files and cross-references stay valid.

### Phase F — Search Scope (shipped in Wave 2)
Skill-first search (23), posting currency handling (21) and the remaining ATS connectors
(19 — the iCIMS reader joins the SmartRecruiters, Workable, Recruitee, Personio and BambooHR
ones already in the `ats` package) all shipped on `feat/wave2-search-scope`. Numbers are kept
so plan files and cross-references stay valid.

### Phase G — Job Discovery & Insight
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 24 | Cross-search dedupe awareness ("seen in another search") | S | [plans/24-cross-search-dedupe.md](plans/24-cross-search-dedupe.md) |
| 25 | Company view: every opening at one company across boards | M | [plans/25-company-view.md](plans/25-company-view.md) |

### Phase H — UI/UX (Wave 3 shipped 29, 30, 31, 33; 43 built, awaits hardware check; 32 open)
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 29 | First-run setup wizard | M | [plans/29-first-run-wizard.md](plans/29-first-run-wizard.md) |
| 30 | Streaming AI output | M | [plans/30-streaming-ai.md](plans/30-streaming-ai.md) |
| 31 | Resume version-to-version diff | S | [plans/31-resume-version-diff.md](plans/31-resume-version-diff.md) |
| 32 | Native Anthropic & Gemini providers | M | [plans/32-anthropic-gemini-providers.md](plans/32-anthropic-gemini-providers.md) |
| 33 | Hardware-aware model advice | S | [plans/33-hardware-model-advice.md](plans/33-hardware-model-advice.md) |
| 43 | Custom titlebar & menu strip: File/Edit/View/Go/Window/Help on Windows and Linux (macOS keeps its system menu bar, gains Go for parity) | M | [plans/43-custom-titlebar-windows-linux.md](plans/43-custom-titlebar-windows-linux.md) |

### Phase I — Tracker & Applications
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 34 | Application activity log | M | [plans/34-application-activity-log.md](plans/34-application-activity-log.md) |
| 35 | Follow-up & thank-you draft templates | S | [plans/35-follow-up-drafts.md](plans/35-follow-up-drafts.md) |
| 36 | Tracker CSV import | M | [plans/36-tracker-csv-import.md](plans/36-tracker-csv-import.md) |
| 37 | Response-rate analytics (time series) | S | [plans/37-response-rate-analytics.md](plans/37-response-rate-analytics.md) |

### Phase J — Data & Resilience
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 38 | Full JSON export | S | [plans/38-json-export.md](plans/38-json-export.md) |
| 39 | Webhook / script hooks | S | [plans/39-webhook-hooks.md](plans/39-webhook-hooks.md) |

### Phase K — Market Intelligence (for later)
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 41 | Market intelligence pack & signals: seasonality ("industries hire in May–Aug"), demand trends, compensation trends (BLS OEWS/JOLTS, Indeed CC-BY index, H-1B disclosures, O*NET mapping) | L | [plans/41-market-intelligence-signals.md](plans/41-market-intelligence-signals.md) |
| 42 | Adjacent-demand recommendations: fit-gated "you searched X, but Y is in demand and matches your resume" nudges, with frequency caps, mute, and evidence disclosure | M | [plans/42-adjacent-demand-recommendations.md](plans/42-adjacent-demand-recommendations.md) |

## Remaining Work After Wave 1
Wave 1 shipped the whole of Phase E (14, 15, 16, 17, 18, 40) plus quick wins 20, 26 and 28. The phases F–K tables above are the catalog of what each remaining feature is; the authoritative order they land in is the [wave overview tracker](plans/wave-overview.md), which groups them into Wave 2 (search scope), Wave 3 (UX & AI feel), Wave 4 (tracker CRM), Wave 5 (fill-in), and 41 → 42 for later.

## Backlog — brainstorm (not yet planned)
Ideas captured in a December 2026 brainstorm against v0.9.2 and Wave 1, plus a desktop-feel audit after the `feat/ui-v3` reconciliation. Not numbered and not planned yet: promoting one gives it the next item number (44+), a plan file under `plans/`, and its place in the [wave overview tracker](plans/wave-overview.md). All are subject to the same positioning: local-first, deterministic-first, opt-in AI, no listing scraping. ★ = top pick by impact/effort. Item 43 (custom titlebar & menu strip) was promoted out of this audit and lives in Phase H.

### Desktop feel (from the native-feel audit)
What already earns the "real app" label is verified on main: overlay titlebar with repositioned traffic lights and Sidebar vibrancy (macOS), Mica + custom window controls (Windows), frameless chrome, press states, View Transitions, FLIP reordering, `countTo` count-ups, tooltip shortcut hints, selection-greying on window blur, window-state persistence, styled scrollbars. The residue:
- **Context menus beyond links** — right-click on tracker rows (stage/copy/delete), job cards (save/open/copy link), text selections. The existing link-only HTML menu (`tauri-bridge.js`) already has the right bones (role=menu, Escape/blur/click-out).
- **File-drop affordance** — drop routing is smart (.eml → Find import, resumes → Resume view, postings → paste tab) but invisible until you drop; add a drag-enter veil ("Drop to import") keyed to the extension, highlighting the destination view.
- **Double-click conventions** — double-click a row opens it; double-click the titlebar toggles maximize (the titlebar half lands with item 43). Zero `dblclick` handlers today.
- **Keyboard-depth audit** — arrow navigation in menus/lists/dialogs, Escape layering (palette > dialog > menu), focus traps, focus-visible coverage (13 rules — verify every interactive control), ⌘F behavior, and window-state restore verification across platforms/monitors.
- **Motion coverage verification** — `countTo` coverage across all stats, slight overshoot on transient surfaces (menus/toasts/dialogs), soft highlight on rows arriving from the auto-tailor queue.
- **Sound-cue expansion** — opt-in toggle/undo/palette cues beyond the milestone tones (`sound.js`), staying very quiet.
- **Theme/hover/focus micro-audit** — hover-state consistency across the 23 themes, focus-ring thickness per theme, High-Contrast focus rings, icon-set consistency check.

### Trust & safety
- **Sketchy "AI trainer" gig detection** (user-reported) — postings claiming to "train AI" or "rate conversations" that are really sketchy: unverifiable employers, pay-bait ("up to $X/hr"), requests for upfront payment or sensitive personal info, tasks rating sexual or offensive content. Deterministic red-flag heuristics plus optional local-AI classification; warning chip on job detail and search results with "why flagged" transparency. Shares its mechanism with the scam heuristics below.
- **Scam-posting heuristics** — free-mail domains, "training fee" language, company-domain mismatch → local warning chip.

### Discovery signal quality
- ★ **Posting lifecycle signals** — ghost-job/repost detection (live 90+ days, reappearing after vanishing), posting-change watchdog (content hash → "requirements changed"), posting-vanished detection ("likely filled", pairs with the shipped notifications).
- ★ **Company ATS auto-discovery** — probe a company's career page to detect which ATS it runs and auto-add the board; turns watchlists (25) into automatic coverage.
- **EU connector family** — Personio, Teamtailor, Homepage (the dominant European ATSes); extends item 19.
- **"More like this"** — similar jobs from one posting via the opt-in semantic search.
- **Pay-transparency chip** — static reference data on salary-disclosure laws (CO/NY/CA/WA etc.) on job detail; belongs in item 41's pack.

### Personal intelligence (own data only)
- ★ **Resume-version performance** — link tailored versions to outcomes: "version B got 3× the responses." Deterministic local math on shipped data.
- **Time-to-apply analytics** — response rate by days-since-posting → "apply within 3 days."
- **Rejection-reason taxonomy** — structured reasons → analytics of what blocks you (location/comp/role/timing).
- **Stalled-application alerts** — "3 applications stuck 21+ days" → notification (pairs with the shipped notifications).
- **Personal skill-gap trend** — missing skills across searches over time → learning priorities (extends 37).
- **Weekly reflection card** — local weekly digest: applications, responses, new matches, momentum vs. previous weeks; exportable; one card per week, no bombardment.
- **Draft-learning loop** — bias future drafts using the recorded accept/reject/edit history; human-approved by construction.

### Automation extensions (build on the shipped automation core)
- ★ **Interview-stage auto-prep** — tracker moves to *Interviewing* → auto-generate the prep pack (posting, tailored version used, company notes, question bank); extends the shipped interview-prep drafts and notifications.
- **Application kit bundle** — one click → folder with tailored resume + cover letter + posting snapshot + notes.
- **Pipeline templates** — canned stage sequences per job type.
- **Quiet-company watchdog** — watchlisted company stopped posting → hiring-freeze signal.
- **Scheduled local digest** — weekly HTML/CSV summary of search results, generated and stored locally.

### Documents & career toolkit
- **Salary negotiation prep sheet** — from offer comparison + local AI + item 41's compensation data: counter range, script, leverage notes.
- **Reference manager** — references, who got which resume version, contact notes (extends 34's activity log).
- **Offer decision tracker** — expiration countdowns, decision deadlines, multi-offer matrix (extends the shipped offer comparison).
- **Bullet quantifier** — AI suggests metric placeholders in resume bullets; the user fills the numbers.
- **Job-vs-job compare** — side-by-side of two postings (the offer-compare dialog widened).

### Platform & power users
- ★ **MCP server** — expose local jobs/tracker/resume data to the user's own agent over MCP; fully local. Greenfield (the `feat/mcp-agent-integration` branch has no commits).
- **Headless CLI** — `fistbump search / save / export` over the same backend for scripting.
- **Calendar invite import** — `.ics` import of interview invites → auto tracker entries (export is shipped).
- **LinkedIn data-export import** — JSON import complementing CSV import (36).
- **i18n expansion** — ja/pt/pl locales on the existing de/fr/es infrastructure.

### Whimsy & retention (Pico)
- **Momentum meter** — gentle personal streaks ("your best application week yet"); local, opt-in, no leaderboards.
- **Mascot states** — Pico reacts to tracker/automation events (interview countdown, digest ready).
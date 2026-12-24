# Planned Features Roadmap
This document plans the next wave of Fistbump improvements, aligned with [PRODUCT.md](../PRODUCT.md): **local-first by default**, **human-approved AI edits**, **fast deterministic analysis**, and **zero cloud lock-in**.
Semantic search shipped in v0.9.1 as an opt-in embedding layer on top of the deterministic funnel, never a replacement.
Current release: v0.10.0. The next wave of ideas — items 44–64 from the December 2026 code-read brainstorm — is planned with phases, build checkboxes, and acceptance criteria in [plans/wave-6-roadmap.md](plans/wave-6-roadmap.md).

**Shipped since this roadmap was drafted** (verified against `main` at v0.9.2): Wave 1 items 1–13 — Lever & Ashby connectors, saved searches, company watchlists, consecutive resume imports, custom resume sections, PDF fit audit, DOCX export, cover-letter/Q&A drafts, CSV export + backup/restore, interview prep sheets, `.ics` export, funnel/skill-gap stats, and side-by-side offer comparison — shipped across v0.6–v0.7; see the release notes. Four Wave 2 items also shipped: **22 local semantic search** (v0.9.1), **27 command palette** (⌘P/⌘K, navigation + plugin commands), **14's saved-search scheduler** (v0.8.0 — interval runs, schedule UI, "N new/updated" indicators, run history, background checks in the tray), and **15's follow-up-due notifications** (v0.5.0 desktop integration — tray, global shortcut, native notifications). Wave 1 (automation core) then shipped the rest of Phase E — items 14, 15, 16, 17, 18 and 40 — plus quick wins 20, 26 and 28, on `feat/wave1-automation-core`. Wave 3 (UX & AI feel) and Wave 4 (tracker CRM) shipped next, on `feat/wave3-ux-ai-feel` and `feat/wave4-tracker-crm`. Wave 5's fill-in items — 24, 25, 31, 32, 38 and 39 — completed the sequence on `feat/wave5-fill-in`. Item numbers are kept stable so plan files and cross-references stay valid; shipped items are dropped from the tables below.

## Merge order of open PRs

Kept current by hand: update this section whenever a feature PR is opened, merged or retargeted. Last updated 2026-12-23. `main` ends at migration 046.

All open PRs are based on `main`, none stacked. #164–#202 conflict with `main` and need it merged in first.

1. #203 (e2e harness fix for #163): no migration. `main` fails End-to-end without it.
2. #204 (omnibox Escape fix): no migration. Update from `main` after #203.
3. #164 (item 42): migration 047.
4. #165 (item 43): no migration.
5. In this order, because a lower-numbered migration merged later is skipped on existing databases: #175 (048), #200 (049), #177 (050), #191 (051), #193 (052), #194 (053).
6. No migration, one at a time: #166, #168–#174, #176, #178–#190, #192, #195–#199, #201, #202.

Every new `window.api` channel also needs entries in `e2e/harness.js`. The next migration after 053 is 054.

## Top priority — next up
Plan: [plans/65-salary-breakdown-sankey.md](plans/65-salary-breakdown-sankey.md) · tracker slot: [wave overview](plans/wave-overview.md).

### 65. Sankey diagram for salary breakdown — effort M — **shipped**
A visual breakdown of compensation as a Sankey diagram: how an offer's total comp flows from its components (base, bonus, equity, signing, benefits) through deductions (taxes, retirement, insurance) to estimated net pay, with several offers laid side by side so the differences are visible at a glance. Deterministic arithmetic on data the app already holds — the pay fields the ATS connectors parse (`backend/internal/connectors`, e.g. `greenhouse/pay.go`) and the offer records behind the shipped side-by-side offer comparison — with no model calls and nothing leaving the machine. Feeds the salary negotiation prep sheet and offer decision tracker backlog ideas and complements item 41's compensation trends.
**Build**
- [x] Model per-offer comp components and deductions in the offer/tracker store (local SQLite; user-entered or connector-parsed values only).
- [x] Add a Sankey layout and SVG renderer in `app/renderer/js` (no chart dependency in `package.json` today — keep it that way or vendor deliberately), theme-safe across all 23 themes, reduced-motion aware.
- [x] Surface it in the offer comparison view with hover tooltips showing the arithmetic behind each flow, plus a side-by-side multi-offer mode.
**Acceptance**
- [x] Every figure traces to user-entered or connector-parsed data; drawing the diagram makes no network or model call.
- [x] Two offers can be compared in one view and component-level differences are obvious without hovering.
- [x] Readable in Day/Night/Darker theme variants and respects reduced motion.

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

### Phase G — Job Discovery & Insight (shipped in Wave 5)

Cross-search dedupe awareness (24) and the company view (25) shipped on `feat/wave5-fill-in`. Numbers
are kept stable; see [wave-overview](plans/wave-overview.md) and the wave tracker for the evidence.

### Phase H — UI/UX (Wave 3 shipped 29, 30, 31, 32, 33; 43 shipped in PR #165, hardware check pending)
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 29 | First-run setup wizard | M | [plans/29-first-run-wizard.md](plans/29-first-run-wizard.md) |
| 30 | Streaming AI output | M | [plans/30-streaming-ai.md](plans/30-streaming-ai.md) |
| 33 | Hardware-aware model advice | S | [plans/33-hardware-model-advice.md](plans/33-hardware-model-advice.md) |
| 43 | Custom titlebar & menu strip: File/Edit/View/Go/Window/Help on Windows and Linux (macOS keeps its system menu bar, gains Go for parity) | M | [plans/43-custom-titlebar-windows-linux.md](plans/43-custom-titlebar-windows-linux.md) |

### Phase I — Tracker & Applications (shipped in Wave 4)

Application activity log (34), follow-up & thank-you draft templates (35), tracker CSV import (36)
and response-rate analytics (37) all shipped on `feat/wave4-tracker-crm`. Numbers are kept stable;
see [wave-overview](plans/wave-overview.md) and the wave tracker for the evidence.

### Phase J — Data & Resilience (shipped in Wave 5)

Full JSON export & import (38) and webhook / script hooks (39) shipped on `feat/wave5-fill-in`. Numbers
are kept stable; see [wave-overview](plans/wave-overview.md) and the wave tracker for the evidence.

### Phase K — Market Intelligence (for later)
| # | Feature | Effort | Plan |
|---|---------|--------|------|
| 41 | Market intelligence pack & signals: seasonality ("industries hire in May–Aug"), demand trends, compensation trends (BLS OEWS/JOLTS, Indeed CC-BY index, H-1B disclosures, O*NET mapping) | L | [plans/41-market-intelligence-signals.md](plans/41-market-intelligence-signals.md) |
| 42 | Adjacent-demand recommendations: fit-gated "you searched X, but Y is in demand and matches your resume" nudges, with frequency caps, mute, and evidence disclosure | M | [plans/42-adjacent-demand-recommendations.md](plans/42-adjacent-demand-recommendations.md) |

## Remaining Work After Wave 1
Wave 1 shipped the whole of Phase E (14, 15, 16, 17, 18, 40) plus quick wins 20, 26 and 28. The phases F–K tables above are the catalog of what each remaining feature is; the authoritative order they land in is the [wave overview tracker](plans/wave-overview.md), which grouped them into Wave 2 (search scope), Wave 3 (UX & AI feel), Wave 4 (tracker CRM) and Wave 5 (fill-in) — all shipped — leaving 41 → 42 for later.

## Backlog — brainstorm (not yet planned)
Ideas captured in a December 2026 brainstorm against v0.9.2 and Wave 1, plus a desktop-feel audit after the `feat/ui-v3` reconciliation. Not numbered and not planned yet: promoting one gives it the next item number (66+, since 44–64 are planned in [plans/wave-6-roadmap.md](plans/wave-6-roadmap.md) and 65 is the top-priority Sankey item above), a plan file under `plans/`, and its place in the [wave overview tracker](plans/wave-overview.md). All are subject to the same positioning: local-first, deterministic-first, opt-in AI, no listing scraping. ★ = top pick by impact/effort. Item 43 (custom titlebar & menu strip) was promoted out of this audit and lives in Phase H.

### Desktop feel (from the native-feel audit)
What already earns the "real app" label is verified on main: overlay titlebar with repositioned traffic lights and Sidebar vibrancy (macOS), Mica + custom window controls (Windows), frameless chrome, press states, View Transitions, FLIP reordering, `countTo` count-ups, tooltip shortcut hints, selection-greying on window blur, window-state persistence, styled scrollbars. The residue:
- **Context menus beyond links** — right-click on tracker rows (stage/copy/delete), job cards (save/open/copy link), text selections. The existing link-only HTML menu (`tauri-bridge.js`) already has the right bones (role=menu, Escape/blur/click-out). *Promoted as item 94 ([plan](plans/94-desktop-feel-interactions.md)); the core already shipped in c5ad5f5, item 94 completes it.*
- **File-drop affordance** — drop routing is smart (.eml → Find import, resumes → Resume view, postings → paste tab) but invisible until you drop; add a drag-enter veil ("Drop to import") keyed to the extension, highlighting the destination view. *Promoted as item 94 ([plan](plans/94-desktop-feel-interactions.md)); the core already shipped in c5ad5f5, item 94 completes it.*
- **Double-click conventions** — double-click a row opens it; double-click the titlebar toggles maximize (the titlebar half lands with item 43). Zero `dblclick` handlers today. *Promoted as item 94 ([plan](plans/94-desktop-feel-interactions.md)); the core already shipped in c5ad5f5, item 94 completes it.*
- **Keyboard-depth audit** — arrow navigation in menus/lists/dialogs, Escape layering (palette > dialog > menu), focus traps, focus-visible coverage (13 rules — verify every interactive control), ⌘F behavior, and window-state restore verification across platforms/monitors. *Promoted as item 98 — see [plans/98-keyboard-depth-audit.md](plans/98-keyboard-depth-audit.md).*
- **Motion coverage verification** — `countTo` coverage across all stats, slight overshoot on transient surfaces (menus/toasts/dialogs), soft highlight on rows arriving from the auto-tailor queue. *Promoted as item 99 — see [plans/99-motion-coverage.md](plans/99-motion-coverage.md).*
- **Sound-cue expansion** — opt-in toggle/undo/palette cues beyond the milestone tones (`sound.js`), staying very quiet. *Promoted as item 100 — see [plans/100-sound-cues.md](plans/100-sound-cues.md).*
- **Theme/hover/focus micro-audit** — hover-state consistency across the 23 themes, focus-ring thickness per theme, High-Contrast focus rings, icon-set consistency check. *Promoted as item 101 — see [plans/101-theme-hover-focus-audit.md](plans/101-theme-hover-focus-audit.md).*

### Trust & safety
Both ideas below were promoted together as item 66, [scam and sketchy-gig red flags](plans/66-posting-red-flags.md) (shipped).
- **Sketchy "AI trainer" gig detection** (user-reported) — postings claiming to "train AI" or "rate conversations" that are really sketchy: unverifiable employers, pay-bait ("up to $X/hr"), requests for upfront payment or sensitive personal info, tasks rating sexual or offensive content. Deterministic red-flag heuristics plus optional local-AI classification; warning chip on job detail and search results with "why flagged" transparency. Shares its mechanism with the scam heuristics below. *Promoted as item 102 — see [plans/102-ai-trainer-gig-detection.md](plans/102-ai-trainer-gig-detection.md).*
- **Scam-posting heuristics** — free-mail domains, "training fee" language, company-domain mismatch → local warning chip. *Promoted as item 103 — see [plans/103-scam-posting-heuristics.md](plans/103-scam-posting-heuristics.md).*

### Discovery signal quality
- ★ **Posting lifecycle signals** — ghost-job/repost detection (live 90+ days, reappearing after vanishing), posting-change watchdog (content hash → "requirements changed"), posting-vanished detection ("likely filled", pairs with the shipped notifications). *Promoted as item 68 — see [plans/68-posting-lifecycle-signals.md](plans/68-posting-lifecycle-signals.md).*
- ★ **Posting lifecycle signals** — ghost-job/repost detection (live 90+ days, reappearing after vanishing), posting-change watchdog (content hash → "requirements changed"), posting-vanished detection ("likely filled", pairs with the shipped notifications).
- ★ **Company ATS auto-discovery** — probe a company's career page to detect which ATS it runs and auto-add the board; turns watchlists (25) into automatic coverage. *Promoted as item 88 — see [plans/88-company-ats-auto-discovery.md](plans/88-company-ats-auto-discovery.md).*
- ★ **Company ATS auto-discovery** — probe a company's career page to detect which ATS it runs and auto-add the board; turns watchlists (25) into automatic coverage.
- **EU connector family** — Personio, Teamtailor, Homepage (the dominant European ATSes); extends item 19. **Promoted as item 93** ([plan](plans/93-eu-connector-family.md)): Teamtailor and Pinpoint ship; Homerun has no keyless public feed, so it stays out.
- **"More like this"** — similar jobs from one posting via the opt-in semantic search. *Promoted as item 104 — see [plans/104-more-like-this.md](plans/104-more-like-this.md).*
- **Pay-transparency chip** — static reference data on salary-disclosure laws (CO/NY/CA/WA etc.) on job detail; belongs in item 41's pack. *Promoted as item 89 — see [plans/89-pay-transparency-chip.md](plans/89-pay-transparency-chip.md).*

### Personal intelligence (own data only)
- ★ **Resume-version performance** — link tailored versions to outcomes: "version B got 3× the responses." Deterministic local math on shipped data.
- **Time-to-apply analytics** — response rate by days-since-posting → "apply within 3 days." *Promoted as item 79; see [plans/79-time-to-apply-analytics.md](plans/79-time-to-apply-analytics.md).*
- ★ **Resume-version performance** — link tailored versions to outcomes: "version B got 3× the responses." Deterministic local math on shipped data. Promoted as item 67, [resume-version performance](plans/67-resume-version-performance.md) (shipped).
- **Rejection-reason taxonomy** — structured reasons → analytics of what blocks you (location/comp/role/timing). *Promoted as item 95 — see [plans/95-rejection-reason-taxonomy.md](plans/95-rejection-reason-taxonomy.md).*
- **Stalled-application alerts** — "3 applications stuck 21+ days" → notification (pairs with the shipped notifications). *Promoted as item 105 — see [plans/105-stalled-application-alerts.md](plans/105-stalled-application-alerts.md).*
- **Personal skill-gap trend** — missing skills across searches over time → learning priorities (extends 37). *Promoted as item 106 — see [plans/106-skill-gap-trend.md](plans/106-skill-gap-trend.md).*
- **Weekly reflection card** — local weekly digest: applications, responses, new matches, momentum vs. previous weeks; exportable; one card per week, no bombardment. *Promoted as item 97 (weekly reflection digest); see [plan 97](plans/97-weekly-reflection-digest.md).*
- **Draft-learning loop** — bias future drafts using the recorded accept/reject/edit history; human-approved by construction. *Promoted as item 107 — see [plans/107-draft-learning-loop.md](plans/107-draft-learning-loop.md).*

### Automation extensions (build on the shipped automation core)
- ★ **Interview-stage auto-prep** — tracker moves to *Interviewing* → auto-generate the prep pack (posting, tailored version used, company notes, question bank); extends the shipped interview-prep drafts and notifications.
- **Application kit bundle** — one click → folder with tailored resume + cover letter + posting snapshot + notes. *Promoted as item 90 — see [plan 90](plans/90-application-kit-bundle.md).*
- **Pipeline templates** — canned stage sequences per job type. *Promoted as item 108 — see [plans/108-pipeline-templates.md](plans/108-pipeline-templates.md).*
- **Quiet-company watchdog** — watchlisted company stopped posting → hiring-freeze signal. *Promoted as item 109 — see [plans/109-quiet-company-watchdog.md](plans/109-quiet-company-watchdog.md).*
- **Scheduled local digest** — weekly HTML/CSV summary of search results, generated and stored locally. *Promoted as item 97, combined with the weekly reflection card; see [plan 97](plans/97-weekly-reflection-digest.md).*

### Documents & career toolkit
- **Salary negotiation prep sheet** — from offer comparison + local AI + item 41's compensation data: counter range, script, leverage notes. *Promoted as item 110 — see [plans/110-salary-negotiation-prep.md](plans/110-salary-negotiation-prep.md).*
- **Reference manager** — references, who got which resume version, contact notes (extends 34's activity log). *Promoted as item 111 — see [plans/111-reference-manager.md](plans/111-reference-manager.md).*
- **Offer decision tracker** — expiration countdowns, decision deadlines, multi-offer matrix (extends the shipped offer comparison). *Promoted as item 112 — see [plans/112-offer-decision-tracker.md](plans/112-offer-decision-tracker.md).*
- **Bullet quantifier** — AI suggests metric placeholders in resume bullets; the user fills the numbers. *Promoted as item 113 — see [plans/113-bullet-quantifier.md](plans/113-bullet-quantifier.md).*
- **Job-vs-job compare** — side-by-side of two postings (the offer-compare dialog widened). Promoted as item 83: see [plans/83-job-vs-job-compare.md](plans/83-job-vs-job-compare.md).

### Platform & power users
- **MCP server** — shipped on `main`: a local MCP server (`backend/internal/agent/`) exposing jobs/tracker/resume data, plus the Connected Agents settings view. Remaining work (committed-change refresh + scope-grant audit) is planned as item 64 in [plans/wave-6-roadmap.md](plans/wave-6-roadmap.md).
- **Calendar invite import** — `.ics` import of interview invites → auto tracker entries (export is shipped). **Promoted as item 77** — see [plans/77-calendar-invite-import.md](plans/77-calendar-invite-import.md).
- **Headless CLI** — `fistbump search / save / export` over the same backend for scripting. *Promoted as item 87 — see [plans/87-headless-cli.md](plans/87-headless-cli.md).*
- **LinkedIn data-export import** — JSON import complementing CSV import (36). *Promoted as item 91; see [plans/91-linkedin-export-import.md](plans/91-linkedin-export-import.md).*
- **i18n expansion** — ja/pt/pl locales on the existing de/fr/es infrastructure. *Promoted as item 114 — see [plans/114-i18n-expansion.md](plans/114-i18n-expansion.md).*

### Whimsy & retention (Pico)
- **Momentum meter** — gentle personal streaks ("your best application week yet"); local, opt-in, no leaderboards. **Promoted as item 76** ([plan](plans/76-application-goal-streak.md)) together with the application goal.
- **Mascot states** — Pico reacts to tracker/automation events (interview countdown, digest ready). *Promoted as item 115 — see [plans/115-mascot-states.md](plans/115-mascot-states.md).*

### Brainstorm round 2 (December 2026, second code-read against v0.10.0)
A follow-up pass after the Wave 6 planning; these complement items 44–64 rather than repeat them. Not numbered and not planned yet — promoting one gives it the next item number (66+) and a plan file under `plans/`. Same positioning: local-first, deterministic-first, opt-in AI, no listing scraping.
- **Pay-vs-market chip** — on job detail, show "this pay is X% below/above market for your area" using the local `cost` package data already shipped; deterministic, no model. **Promoted as item 73** — see [plans/73-pay-vs-market-chip.md](plans/73-pay-vs-market-chip.md).
- **Commute / hybrid-fit filter** — filter results by real commute time from home and hybrid-days fit, built on the `places` package. *Promoted as item 116 — see [plans/116-commute-hybrid-fit.md](plans/116-commute-hybrid-fit.md).*
- **Master bullet bank** — save strong bullets per skill/achievement and reuse them when tailoring; a deterministic suggestion source alongside the AI drafts. *Promoted as item 96 — see [plans/96-master-bullet-bank.md](plans/96-master-bullet-bank.md).*
- **Duplicate-application guard** — warn before applying twice to the same company/role; extends `search_seen` to the applications table. **Promoted as item 72** — plan: [72-duplicate-application-guard](plans/72-duplicate-application-guard.md).
- **Per-task model routing** — pick the local model by task: a fast model for search triage, a careful one for tailoring; extends item 33's hardware advice. *Promoted as item 117 — see [plans/117-per-task-model-routing.md](plans/117-per-task-model-routing.md).*
- **Offline degraded-mode banner** — a clear "offline — showing cached results" state when sources are unreachable, instead of silent empty lists. *(Promoted as item 78 — see [plans/78-offline-degraded-mode.md](plans/78-offline-degraded-mode.md).)*
- **Role-family grouping** — group the tracker and response analytics by role family (engineer / analyst / manager) for cleaner insight. *Promoted as item 118 — see [plans/118-role-family-grouping.md](plans/118-role-family-grouping.md).*
- **Notification routing rules** — per-event-type delivery: interview invites immediate + sound, new matches digest-only; builds on the shipped notification prefs. *Promoted as item 81 — see [plans/81-notification-routing-rules.md](plans/81-notification-routing-rules.md).*
- **Structured cover-letter blocks** — a paragraph-block cover-letter editor (greeting, pitch, evidence, close) beyond the shipped one-off drafts. *Promoted as item 119 — see [plans/119-cover-letter-blocks.md](plans/119-cover-letter-blocks.md).*
- **Tracker import from sheets** — import application history from Google Sheets / Notion exports, complementing CSV import (36) and the LinkedIn export idea. *Promoted as item 120 — see [plans/120-tracker-sheets-import.md](plans/120-tracker-sheets-import.md).*
- **Timezone-safe interview scheduling** — schedule remote interviews with correct timezone handling and a prep countdown; distinct from `.ics` import, which creates tracker entries. *Promoted as item 121 — see [plans/121-interview-scheduling.md](plans/121-interview-scheduling.md).*
- **Search query optimizer** — suggest queries that would have matched jobs you missed, derived from your own saved searches and seen listings. *Promoted as item 122 — see [plans/122-search-query-optimizer.md](plans/122-search-query-optimizer.md).*

### Brainstorm round 3 (December 2026, third code-read against v0.10.0)
A third pass; these complement rounds 1–2 and the items above rather than repeat them. Not numbered and not planned yet — promoting one gives it the next item number (66+) and a plan file under `plans/`. Same positioning: local-first, deterministic-first, opt-in AI, no listing scraping. A multi-factor “listing quality” score was considered and set aside: the match `Score` in `analyze.Run` stays skill-match-only, and the other factors (pay, remote, location, posting age) already surface as chips on each listing, so a combined score would be redundant.
- **Estimated pay band for silent postings** — when a listing omits pay, estimate a range from role + location using the local `cost`/BLS data, clearly labeled “estimated,” to help triage. *Promoted as item 123 — see [plans/123-estimated-pay-band.md](plans/123-estimated-pay-band.md).*
- **Company culture red-flag chips** — deterministic scan of posting text for toxic/pay-bait phrasing (“fast-paced,” “wear many hats,” “up to $X/hr” with no floor) with a “why flagged” chip; shares the mechanism planned for scam heuristics but targets culture, not fraud. *Promoted as item 124 — see [plans/124-culture-red-flag-chips.md](plans/124-culture-red-flag-chips.md).*
- **“What left my machine” audit log** — a Settings/Intel panel listing every outbound call (source, time, purpose, size), built from the existing connector/relay/webhook call sites; nothing new leaves the machine, it just becomes visible. *Promoted as item 69 — plan: [plans/69-outbound-call-log.md](plans/69-outbound-call-log.md).*
- **Demo / sample-data mode** — “explore with example jobs” seeds a clearly-marked scratch set so newcomers see a populated tailor, tracker, and intel page before their first real search; one-click clear, never mixed with real data. *Promoted as item 125 — see [plans/125-demo-mode.md](plans/125-demo-mode.md).*
- **Achievements gallery** — the transient Pico milestone toasts exist; add a durable collection of milestones earned (first tailored resume, 10th application, first interview, first offer) using the existing award art, so progress feels permanent. *(Promoted as item 92: see [plans/92-achievements-gallery.md](plans/92-achievements-gallery.md).)*
- **Manual application batch queue** — select several results and queue fit-checks + tailored-resume drafts in one pass, reviewed as a group; extends the shipped auto-tailor queue (item 16) to deliberate bulk work. *Promoted as item 126 — see [plans/126-batch-queue.md](plans/126-batch-queue.md).*
- **Application deadline & portal notes** — per-application portal link, deadline, and “last touched” reminder, surfaced in Home's “what needs you.” *Promoted as item 127 — see [plans/127-deadline-portal-notes.md](plans/127-deadline-portal-notes.md).*
- **Application journey timeline** — a visual saved→applied→interview→offer timeline per application with dates and gaps, exportable for career services or self-review. *Promoted as item 85: [plan](plans/85-application-journey-timeline.md).*
- **Screen-reader pass for AI streaming & the tailor loop** — announce streaming text and diff accept/reject states via ARIA live regions; verify the tailor keyboard loop is fully keyboard + screen-reader operable (WCAG 2.1 AA target). *Promoted as item 80 — see [plans/80-screen-reader-tailor-pass.md](plans/80-screen-reader-tailor-pass.md).*
- **Text-scaling control** — a user font-size scale independent of the 23 themes that keeps layout intact, for comfortable reading. *Promoted as item 74* ([plan](plans/74-text-scaling.md)).
- **Backup-to-folder sync** — opt-in: point Fistbump at a folder the user already syncs (Syncthing/iCloud/Dropbox) and keep the SQLite + exports there, conflict-safe; user-owned, no new service, built on the shipped JSON export and sealed backups. *Promoted as item 128 — see [plans/128-backup-folder-sync.md](plans/128-backup-folder-sync.md).*

### Brainstorm round 4 (December 2026, fourth code-read against v0.10.0)
A fourth pass. Each idea was checked against the code first, and anything that already ships was excluded rather than repeated: interview prep questions, offer comparison, the weekly digest, `intelligence:explain` and fit explanations, resume versioning, skill-gap display, paste-capture, the first-run wizard, undo notices, and per-application notes all exist. Not numbered and not planned yet — promoting one gives it the next item number (66+) and a plan file under `plans/`. Same positioning: local-first, deterministic-first, opt-in AI, no listing scraping.
- **Kanban-style stage board** — a drag-and-drop board grouping applications by stage (saved→applied→interview→offer), complementing the tracker table; no board view exists today. **Promoted as item 75** — see [plans/75-kanban-stage-board.md](plans/75-kanban-stage-board.md) (built on `feat/kanban-board`).
- **Interview outcome & lessons journal** — record what happened in each interview, the feedback received, and lessons for the next round; distinct from the existing prep questions and the stage timeline. *Promoted as item 129 — see [plans/129-interview-journal.md](plans/129-interview-journal.md).*
- **Multi-track / parallel job searches** — run and keep separate several searches (say “senior backend” and “staff platform”) with their own saved queries, results, and stats; no multi-track support exists. *Promoted as item 130 — see [plans/130-multi-track-searches.md](plans/130-multi-track-searches.md).*
- **Application goal & streak** — set a weekly application goal and show progress plus a streak on Home to build momentum; no goal/target exists. **Promoted as item 76** ([plan](plans/76-application-goal-streak.md)).
- **Customizable Home layout** — pin, reorder, or hide Home cards so the dashboard matches how the person works; no widget customization exists. *Promoted as item 86: see [plans/86-customizable-home-layout.md](plans/86-customizable-home-layout.md).*
- **Advanced search operators** — Boolean, site, and skill operators in the search bar to narrow queries precisely; no operator syntax exists. *Promoted as item 131 — see [plans/131-search-operators.md](plans/131-search-operators.md).*
- **Source attribution analytics** — show which sources (boards, ATS, pastes) produce the best-fit jobs and applications, so effort goes where it pays; no attribution analytics exists. *Promoted as item 84: [source attribution analytics](plans/84-source-attribution-analytics.md).*
- **DB integrity check & guided self-repair** — a periodic integrity check with guided repair and a clear report; only legacy-row fixes exist, no integrity check. *Promoted as item 70: see [plans/70-db-integrity-check.md](plans/70-db-integrity-check.md).*
- **Resume layout templates** — several ATS-safe layout templates to choose from when tailoring, keeping parsing clean; no layout templates exist. *Promoted as item 132 — see [plans/132-resume-layout-templates.md](plans/132-resume-layout-templates.md).*
- **Customizable keyboard shortcuts** — rebind keybindings for common actions for power users; no shortcut remapping exists. *Promoted as item 133 — see [plans/133-custom-keyboard-shortcuts.md](plans/133-custom-keyboard-shortcuts.md).*
- **Theme auto-scheduling** — switch themes automatically by time of day (day/night) on top of the 23 manual themes; no time-based scheduling exists. *Promoted as item 71:* see [plans/71-theme-auto-schedule.md](plans/71-theme-auto-schedule.md).
- **Hide saved and seen jobs in search** — Promoted as item 82: two opt-in filters in the Find panel, "Hide jobs I've saved" and "Hide jobs I've already seen", with an "N hidden · Show them" note and a "Saved" tag linking to the job. Plan: [plans/82-hide-saved-and-seen-jobs.md](plans/82-hide-saved-and-seen-jobs.md).
- **Pico tone & verbosity setting** — let the person choose how much Pico speaks and how chatty he is, from quiet to lively; no tone/verbosity setting exists. *Promoted as item 134 — see [plans/134-pico-tone-verbosity.md](plans/134-pico-tone-verbosity.md).*

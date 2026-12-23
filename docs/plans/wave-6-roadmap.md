# Wave 6 roadmap — the December 2026 brainstorm, planned

**Status:** proposed. Nothing here is committed work until an item is promoted into a wave and gets its own `plans/NN-slug.md` plan file.
**Source:** a code-read brainstorm against `main` at v0.10.0 — PRODUCT.md, architecture.md, the Go backend (connectors, store, AI engine, parser, agent/MCP), the renderer views, the plugin catalog, the community relay, and the existing roadmap docs.
**Scope guard:** every item honors [PRODUCT.md](../../PRODUCT.md) — local-first by default, deterministic-first, opt-in AI with the user approving every word, and no listing scraping. Anything that leaves the machine is called out explicitly and is off by default.
**Numbering:** items 44–64 continue the stable numbering from [planned-features.md](../planned-features.md). Item 64 closes out the agent/MCP work whose planning doc (`mcp-agent-integration.md`) was retired as superseded.

## How to read this doc
- Each item lists **effort** (S/M/L), **what it is** (grounded in the code it touches), **Build** checkboxes, and **Acceptance** checkboxes.
- **Phases L–Q** group items by theme. Within a phase, build top-to-bottom; phases that touch different files can run in parallel.
- An item is done when every acceptance box is checked and the repo's test suites pass (Go tests, `app/tests`, and the Playwright `e2e` suite).

## Phase L — Search trust & quality
The search funnel is deterministic and fast; these items make *why* it returned a result visible and let the user steer it without a model.

### 44. "Why this matched" chips — effort S — **built**
A one-line, deterministic explanation on each search result: title overlap, N of M skills present, location, and pay band. Built from the same fields the `analyze` package and `connectors` already compute; never calls a model.
**Build**
- [x] Collect match facts (title terms, skill hits, location, pay) in the search-result shape in `backend/internal/connectors` and `backend/internal/api` (`annotateMatches` runs where every search path goes through, so the facts agree with the ranking).
- [x] Render a "why this matched" chip line in the results list (`app/renderer/views/job-parser/job-parser.js`, the signals row under each result).
- [x] Keep it localizable through `i18n.js` (es/de/fr) and theme-safe across all 23 themes (a quiet accent tint; `--accent` is defined in every theme).
**Acceptance**
- [x] Every result shows a match reason with no network or model call.
- [x] The reason is derived from the same data the skill-gap analysis uses, so it never contradicts it.
- [x] Respects reduced motion (no motion added) and is readable in Day/Night/Darker variants.

### 45. Explicit relevance feedback — effort M — **built**
A quiet 👍/👎 on search results that feeds local ranking. Intel already learns from save/apply/trash evidence (`store/intel_insight.go`); this adds the signal a user has *before* deciding to save, fully local.
**Build**
- [x] A feedback store: `search_feedback` (`039_search_feedback.sql`), one row per listing keyed by its stable identity (`connectors.VoteKey` — `source/board/external_id`), with set/replace/clear in `store/search_feedback.go`.
- [x] The vote wired into local result ordering: a deterministic rank bump (`connectors.ApplyVotes`) applied before paging on both ranking paths (the greenhouse client and `finishCustom`) and to the finished page in `runSearch`; relevance sorts only, no model.
- [x] Show/undo the vote in the UI: quiet 👍/👎 buttons on search results (`voteControl` in job-parser.js, pressed state via `aria-pressed`), `POST /v1/search/feedback`; pressing the same one again clears it.
**Acceptance**
- [x] Votes persist across launches and change ordering on the next run of the same search: keyed by stable identity and loaded before ranking on every run (Go tests show the order changing and coming back when the vote is cleared).
- [x] No data leaves the machine; the vote is never sent to any provider: it lives only in local SQLite and the route never calls a connector.
- [x] A vote can be undone and does not permanently hide a listing: polarity 0 deletes the row, and `ApplyVotes` only moves postings, never filters them (tested).

### 46. Source-level conversion analytics — effort S — **built**
Response-rate analytics (item 37) measures per-search; extend it to per-*source* (Greenhouse vs Lever vs web) so the user sees where replies actually come from and spends search budget well.
**Build**
- [x] Sources are already stored on jobs; `appStats` resolves each application's job source (`store.GetJob`), so no new tagging was needed.
- [x] `buildBySource` aggregates applications, responses (the same reached-Interviewing/Offered rule as item 37) and reply rate per source; `GET /v1/applications/stats` returns it as `by_source`.
- [x] Surfaces on the tracker analytics panel ("Reply rate by source" next to "By role"), where item 37's charts already live.
**Acceptance**
- [x] The analytics distinguish sources; an application whose job has no source is grouped as `unknown` rather than dropped or hidden.
- [x] Numbers reconcile with the item 37 analytics: the same application set and the same response rule, and the buckets add up to the total (Go-tested, no double counting).
- [x] Empty/unknown sources are shown as "Unknown," not silently dropped.

### 47. User-editable skill aliases — effort S — **built**
`backend/internal/parser/skills.go` ships a canonical/alias dictionary weighted toward tech skills. Let users add their own aliases ("our CMS = Contentful") that feed gap analysis and skill-first search. Deterministic and testable.
**Build**
- [x] Add a user-alias store (the `search.skill_aliases` settings key, a validated alias → skill object) merged with the built-in dictionary via `parser.ApplyUserAliases`.
- [x] Apply user aliases in skill scanning and gap analysis: applied at startup and on every settings write, so `Canon`, text scanning and skill-first search all know them.
- [x] A Settings control to add/remove aliases (Search group: two inputs, a chip list, add/remove; pure helpers in `js/skill-aliases.js`).
**Acceptance**
- [x] A user alias makes a "missing skill" resolve to present when the alias appears in a posting: the alias canonicalizes to the very name its target does, so the gap closes.
- [x] Built-in canonical names still win on conflict: an alias colliding with a built-in spelling is left alone.
- [x] Unit-tested in `app/tests` (`skill-aliases.test.js`) and the Go parser tests (`skills_user_test.go`, plus settings and api tests).

## Phase M — Post-application intelligence
Everything here reads data Fistbump already has and proposes an action the user approves. None of it auto-sends anything.

### 48. Inbound email → stage suggestion — effort M
`.eml` drop-import already routes to Find. Extend it to read a recruiter reply and *propose* a tracker stage move ("this looks like an interview invite → move to Interviewing?"). Approval-gated, so it fits principle #1.
**Build**
- [ ] Parse `.eml` headers/body for stage signals (invite, rejection, offer, update).
- [ ] Propose the stage move as a reviewable suggestion on the application.
- [ ] Apply only on user accept; log it in the activity log (item 34).
**Acceptance**
- [ ] No stage changes without an explicit accept.
- [ ] Ambiguous emails produce "needs review," never a guessed move.
- [ ] The suggestion shows its evidence (the matched phrase) in the payload preview.

### 49. Post-interview reflection capture — effort M — **shipped**
A 30-second structured note after each interview (what was asked, how it went, what to study), stored per application. Feeds the interview-stage prep pack and the career record.
**Build**
- [x] A reflection form tied to an application + interview event.
- [x] Store reflections (`application_events` or a new table) and show them on the job page.
- [x] Include past reflections in the interview prep pack.
**Acceptance**
- [x] A reflection is linked to exactly one application and one interview event.
- [x] Reflections appear in the prep pack for the next interview at that company/role.
- [x] Reflections stay local and are included in the JSON export.

### 50. Company dossier — effort M — **shipped**
Company pages exist (item 25). Add "what Fistbump knows" in one view: every application, response history, posting timeline, watchlist notes, and interview reflections. Zero external calls.
**Build**
- [x] Aggregate per-company data from `store/company.go`, applications, watchlist, and reflections.
- [x] A dossier panel on the company page.
- [x] Link each application and reflection from the dossier.
**Acceptance**
- [x] The dossier renders with no network call.
- [x] It shows every application to that company with its current stage.
- [x] It is reachable from both the company page and a job page.

### 51. Follow-up cadence templates — effort S
Follow-up-due notifications (item 15) exist. Add configurable per-stage cadence templates ("nudge 7 days after applying, thank-you within 48h of interview") built on the same machinery.
**Build**
- [ ] Cadence template settings per stage (delay, action).
- [ ] Drive due-follow-up notifications from the template.
- [ ] Defaults that match the shipped behavior, so nothing regresses.
**Acceptance**
- [ ] Changing a cadence changes when the due notification fires.
- [ ] Defaults reproduce today's follow-up behavior.
- [ ] Cadences are local and exported in the JSON backup.

## Phase N — Resume depth
The master resume is the source of truth; these items make tailoring deeper and the resume healthier, all deterministic or user-approved.

### 52. Career-track resumes — effort M
One master resume today. Make career tracks first-class: multiple master resumes (e.g., "backend" vs "platform lead"), each with its own tailoring lineage and version history. The `resumes` table already exists.
**Build**
- [ ] A track concept linking resumes; pick the active track.
- [ ] Scope tailoring, the library, and versions to a track.
- [ ] Migrate the current single resume into a default track.
**Acceptance**
- [ ] Existing data imports cleanly into a default track with no loss.
- [ ] Tailoring and the library show resumes for the active track.
- [ ] Version history stays per-resume within a track.

### 53. Resume health score — effort M
`backend/internal/pdf/audit.go` ships a fit audit. Extend to a deterministic 0–100 health score with reasons: date gaps, tense consistency, bullet length, keyword density vs. the target posting, ATS-hostile patterns. Shown on the Resume view.
**Build**
- [ ] Deterministic checks in `analyze`/`pdf` (no model).
- [ ] A score + reason list on the Resume view.
- [ ] Keep the analysis inside the 1.5s budget (NFR-3).
**Acceptance**
- [ ] The score is reproducible for the same resume + posting.
- [ ] Each deducted point has a visible reason.
- [ ] Analysis stays under 1.5s on the reference hardware.

### 54. Application answers library — effort M
Cover-letter/Q&A drafts shipped as one-off text. Make them a durable asset: managed, versioned answers to common application questions (why this company, visa status, availability) that drafts can pull from.
**Build**
- [ ] An answers store (question, answer, tags, version).
- [ ] Pick answers when generating a draft; edit in place.
- [ ] Manage them in a Settings or Library surface.
**Acceptance**
- [ ] A saved answer is offered when a matching question appears in a draft.
- [ ] Edits to an answer are versioned, not destructive.
- [ ] Answers stay local and export in the JSON backup.

### 55. Markdown/HTML resume export — effort S — **shipped**
PDF and DOCX export ship. Add Markdown and HTML export of a tailored resume for people who keep editing elsewhere or paste into web forms. Reuses the existing export pipeline.
**Build**
- [x] Render the tailored resume to Markdown and HTML from the same content model.
- [x] Export buttons alongside PDF/DOCX.
- [x] Keep formatting faithful (headings, bullets, sections).
**Acceptance**
- [x] Markdown and HTML exports open cleanly in their native viewers.
- [x] Content matches the PDF/DOCX export for the same resume.
- [x] No new network calls.

## Phase O — Time & energy
Job searching is stressful; these items reduce noise and respect the user's time. All local; opt-in where they touch notifications.

### 56. Vacation mode with auto-resume — effort S
"Pause all scheduled checks" exists as a bare toggle (`search.schedules_paused`). Add a resume date ("back Dec 28") so schedules auto-resume, plus a note about what was missed.
**Build**
- [ ] A resume date alongside the pause toggle.
- [ ] Auto-resume schedules at the date; surface a "while you were away" summary.
- [ ] Persist the setting and restore on launch.
**Acceptance**
- [ ] Schedules stay paused until the resume date, then resume without manual action.
- [ ] The missed-run summary lists what would have run.
- [ ] Works across relaunch and sleep/wake.

### 57. Quiet hours & digest batching — effort S
Notifications (item 15) ship. Add a quiet-hours window and batch non-urgent events into one digest instead of pinging each time.
**Build**
- [ ] Quiet-hours setting; suppress non-urgent notifications in the window.
- [ ] Batch queued non-urgent events into a single digest notification.
- [ ] Urgent events (interview invites) can bypass, per user choice.
**Acceptance**
- [ ] No non-urgent notification fires inside quiet hours.
- [ ] Batched events arrive as one digest, not N pings.
- [ ] The user can mark an event type as always-urgent.

### 58. Daily agenda with effort estimates — effort S
Home already says "the one thing to do next." Add an estimated effort per item (5-min follow-up vs. 45-min tailoring) so the day is plannable.
**Build**
- [ ] Effort class per action type (deterministic mapping).
- [ ] Show effort on Home agenda items and let the user sort by it.
- [ ] Localizable labels.
**Acceptance**
- [ ] Every agenda item shows an effort hint.
- [ ] Sorting by effort reorders the agenda correctly.
- [ ] The hint is derived from the action type, not a model.

## Phase P — Data & resilience
Local-first means the user owns the data. These items make storage visible, backups verifiable, and the supply chain auditable.

### 59. Storage dashboard — effort S
NFR-5 caps install size, but users can't see what's eating disk. A Settings panel showing model weights, `embedding_cache`, `listing_index`, and tailored resumes, with one-click cleanup.
**Build**
- [ ] Measure sizes of models, embedding cache, listing index, and tailored resumes.
- [ ] A Storage panel in Settings with per-category sizes.
- [ ] Safe cleanup actions (cache/model) with confirmation.
**Acceptance**
- [ ] Sizes reflect real on-disk usage.
- [ ] Cleanup removes only safe-to-remove caches and never resumes/applications.
- [ ] The panel works offline.

### 60. Backup restore drill — effort S — **shipped**
Sealed intel backups and JSON export (item 38) ship. Add a "test my backup" that restores the JSON export into a scratch DB and verifies counts, without touching real data.
**Build**
- [x] Restore an export into a temporary/scratch database.
- [x] Verify record counts and key tables against the export.
- [x] Report pass/fail with a diff, leaving real data untouched.
**Acceptance**
- [x] The drill never writes to the live database.
- [x] A corrupt/partial export is reported as failed with the reason.
- [x] A good export round-trips with matching counts.

### 61. Release hygiene: SBOM + dependency audit — effort M — **shipped**
Add a software bill of materials and a dependency audit to the release pipeline. Fits a privacy-positioned app that asks for trust.
**Build**
- [x] Generate an SBOM for the Go and JS deps in CI.
- [x] Run a dependency vulnerability audit (`govulncheck` / `npm audit`) as a release gate.
- [x] Document the steps in `release-checklist.md`.
**Acceptance**
- [x] A release cannot publish with an un-audited high-severity dependency.
- [x] The SBOM is produced and stored with the release artifacts.
- [x] The checklist step is reproducible on a clean machine.

## Phase Q — Ecosystem, agent & engineering
Make the extension surface and the agent surface real, and harden the test suite against network flakiness.

### 62. Plugin starter kit — effort M — **shipped**
The catalog UI and the `extensions.js` registry are in place. Add a documented SDK and two sample plugins (e.g., markdown export, a shell hook on new match) so third parties have a template.
**Build**
- [x] Document the extension surface (tokens, commands, menus, context menus).
- [x] Two working sample plugins in `plugin-catalog/` or a `plugins-example/` dir.
- [x] A "create a plugin" pointer in the catalog README.
**Acceptance**
- [x] A third party can build a working plugin from the docs alone.
- [x] Both samples load, run, and are removable via the registry.
- [x] Samples make no network calls unless explicitly opt-in.

### 63. Connector fixture-replay tests — effort M — **shipped**
Record real ATS JSON responses (Greenhouse, Lever, Ashby, the ATS family) as fixtures and replay them offline, so parsing stays deterministic in CI without network. Removes the "slow CI" flakiness the tests already tolerate.
**Build**
- [x] Capture representative ATS responses as committed fixtures.
- [x] A replay harness that feeds fixtures to the connectors/parsers.
- [x] Wire into `go test` so it runs offline.
**Acceptance**
- [x] Connector/parser tests pass with the network disabled.
- [x] Fixtures cover each connector family's shapes.
- [x] CI time for these tests is bounded and stable.

### 64. Finish agent/MCP access — effort M — **shipped**
The MCP server ships on `main` (`backend/internal/agent/`: search, collections, workflow and resume tools) with a Connected Agents settings view. Remaining work from the retired `mcp-agent-integration.md`: emit a committed-change event so the app refreshes after agent writes, and audit scope-grant enforcement.
**Build**
- [x] Emit a committed-change event from the core and forward it through Tauri so Saved Jobs, Home, Tracker, and search indexes refresh after agent writes.
- [x] Audit that every agent call checks its granted scopes at call time (edits apply without restart).
- [x] Show capability names and last authenticated use in Connected Agents.
**Acceptance**
- [x] An agent write is visible in the app without a manual refresh.
- [x] Narrowing or revoking a grant takes effect on the next call, no restart.
- [x] The activity log contains no tokens, posting bodies, or resume contents.

## Quick wins
- [x] Fix the stale MCP backlog entry in `planned-features.md` (MCP shipped; remaining work is item 64).
- [x] Prune the fully-merged `docs/backlog-brainstorm` and `feat/mcp-agent-integration` branches.
- [x] Retire the superseded planning docs (`proposal.pdf`, `job-search-improvements.md`, `vector-search-plan.md`, `mcp-agent-integration.md`) and fix their references.
- [x] Update the stale "placeholders until items 17 and 16 land" comment in the `automations.js` header — both shipped in Wave 1.

## Suggested build order
1. **Phase L first** (44, 47, 46, 45) — cheapest trust wins on the core search loop.
2. **Phase P** (59, 60, 61) — resilience the privacy position depends on.
3. **Phase M** (51, 49, 50, 48) — post-application intelligence on shipped data.
4. **Phase N** (55, 53, 54, 52) — resume depth.
5. **Phase O** (56, 57, 58) — time & energy.
6. **Phase Q** (63, 62, 64) — engineering hardening, then ecosystem and agent.

Phases L, P, and Q touch different files and can run in parallel once L's search-shape change (44) lands, since 45 and 46 depend on it.
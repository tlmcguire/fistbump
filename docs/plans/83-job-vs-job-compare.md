# 83. Job-vs-job compare

**Wave:** unsequenced (backlog, "Documents & career toolkit") · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/job-compare`
**Depends on:** nothing hard. It reuses the shipped skill analysis (`s.analyze`), the cost analysis (`backend/internal/cost`) and `window.Listing`; it widens the idea of the Tracker's offer-compare dialog (`openCompareOffers`) from offers to saved postings.

## Goal
Pick two or three saved jobs and see them in one table, a column per job: company, title, location and work mode, pay with its market rating, benefits found in the posting text, required skills you have and are missing (fit percent), posting freshness and tracker stage. The better value in each row is marked; no overall winner is declared. A "differences only" toggle hides rows where the jobs agree. Deterministic and local: no model, nothing leaves the machine.

## Current state (verified 2026-12-20)
- `POST /v1/cost/compare` compares 2–5 *offers* (pay, bonus, equity, Sankey breakdown) and the Tracker dialog collects those numbers by hand; it does not read skills or tracker stage.
- Fit comes from `POST /v1/jobs/{id}/analyze`, one call per job; the cost analysis from `POST /v1/cost`, another per job; the stage from the application. Three round trips per column from the renderer would be chatty, so a batch endpoint is cheaper.
- The Find tab already has a "Compare jobs" dialog for unsaved search results (`job-parser.js`); it is a separate, search-result-only surface and is left alone.
- The Jobs list (`jobs-list.js`) has a multi-select with a bulk bar; the Job page has a "More actions" list.

## Scope
In:
- `POST /v1/jobs/compare` (2–3 job ids) returning one column per job, built from `analyze.Run`, `cost.Analyze` and the application lookup.
- `window.JobCompare` (`app/renderer/js/job-compare.js`): the comparison dialog and a "Compare with…" picker.
- A **Compare** button in the Jobs list bulk bar (enabled for 2–3 selected) and **Compare with…** in the Job page's More actions.

Out:
- Comparing unsaved search results (the Find tab's own dialog stays), more than three jobs, offer arithmetic (bonus/equity/Sankey stay in the offer dialog), and any scoring that ranks jobs overall.

## Design
- One request, one table. The server returns facts and the skill split; the renderer decides which cell is "better" per row and never aggregates across rows.
- Better value: higher midpoint pay; better market verdict; higher benefits score (only when the posting lists benefits); higher fit percent; fewer missing required skills; fresher posting. A tie or a single known value marks nothing. Company, title, location, work mode and stage are never ranked.
- Marking is a visible "Better" tag plus a tinted cell, so it never relies on colour alone.
- Accessible table: a real `<table>` with a screen-reader caption, `scope="col"` job headers and `scope="row"` row headers, inside a focusable scrollable region.
- Differences only: a checkbox that drops rows where every column has the same value; if nothing differs, a polite note says so.
- Without a resume profile `skills.analyzed` is false and the fit rows say so instead of showing zeroes.

## Phases & tasks
### Phase 1 — Backend
- [x] `POST /v1/jobs/compare`, Go tests (fit and missing skills, stage, pay midpoint and market rating, benefits found, no-profile case, validation and 404).

### Phase 2 — Renderer
- [x] Dialog with better-value marks and differences-only toggle; Jobs list bulk action; Job page "Compare with…".
- [x] es/fr/de strings with identical keys.

### Phase 3 — Docs & tests
- [x] `docs/api.md`; four-channel wiring (`tauri-bridge.js`, `api.js`, `routes.rs`, `e2e/harness.js`); `e2e/job-compare.spec.js`.

## API / schema changes
- New `POST /v1/jobs/compare` (documented in `docs/api.md`). No schema change, **no migration**.

## Merge notes
- Migrations used: none.
- Shared files edited (expect small conflicts): `app/renderer/views/jobs-list/jobs-list.js` (bulk bar), `app/renderer/views/job/job.js` (More actions), `app/renderer/index.html` (one script tag), `app/renderer/styles/v3.css` (appended block), `app/renderer/js/locales/{es,fr,de}.js` (appended block), `app/renderer/js/api.js`, `app/renderer/js/tauri-bridge.js`, `src-tauri/src/routes.rs`, `e2e/harness.js`, `backend/internal/api/server.go` (one route), `docs/api.md`, and the backlog bullet in `docs/planned-features.md`. The "Merge order" section is untouched.
- Depends on no open PR.

## Acceptance criteria
- [x] Two or three saved jobs open in one table, a column per job, from the Jobs list or from "Compare with…" on the Job page.
- [x] Every row traces to the posting or to the user's resume; making the table calls no model and no network.
- [x] The better value per row is marked and no overall winner is named; the differences-only toggle works.
- [x] The table is a real `<table>` with row headers; es/fr/de carry every new string.

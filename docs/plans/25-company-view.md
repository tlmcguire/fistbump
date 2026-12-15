# 25. Company view

**Wave:** 2 · **Phase:** G — Job Discovery & Insight · **Effort:** M · **Status:** Done (Wave 5, branch `feat/wave5-fill-in`)
**Depends on:** nothing. Uses the existing `Company` query field and saved jobs.

## Goal
One click from any result, saved job, or tracker row opens "everything this company is hiring for" across the boards Fistbump knows — plus the user's own history with that company. Job seekers research companies, not just postings.

## Current state (verified 2026-12-13)
- `Query.Company` filters a search to one company; connectors fetch that company's board.
- Saved jobs and applications carry `company_name`; no company-level aggregation exists in the UI.
- `backend/internal/logos` already resolves company logos.

## Scope
In:
- A company panel (drawer, per the overhaul plan's drawer pattern) with three blocks:
  1. **Open roles**: live search of that company's curated + watchlisted boards (reuses `Query.Company`), with fit and pay pills.
  2. **Your history**: saved jobs, applications and their stages for that company, from the local DB.
  3. **Identity**: logo, company site link, ATS source(s) found.
- Entry points: company name on search results, saved jobs, tracker rows.
Out:
- Company reputation/review data (no local source; would break the privacy story).
- Company pages as full views — drawer first; promote to a view if it grows.

## Design
- Backend: `GET /v1/companies/{name}/overview` returns history (jobs + applications grouped by company_name, case-insensitive) and the boards known for that company (curated catalogs + watchlist). Live open-role fetching happens through the existing search route with `company` set, so no new connector work.
- Name matching: exact (case-insensitive) first; fuzzy suggestions when the name matches no board but the user has saved jobs with that name.
- Drawer renders from the overhaul plan's slide-over pattern; keyboard accessible, closes with Esc.

## Phases & tasks

### Phase 1 — Backend
- [x] Overview route: history grouping + known-boards lookup.
- [x] Tests: name matching, empty-history case, multiple sources.

### Phase 2 — Renderer
- [x] Company drawer component; entry-point wiring on results, saved jobs, tracker.
- [x] Open-roles block runs the existing search with fit/rating pills; loading and rate-limit states reuse existing UI.

### Phase 3 — Docs & tests
- [x] api.md route; user guide; e2e for drawer open + history block.

## API / schema changes
- `GET /v1/companies/{name}/overview`. No DB change.

## Acceptance criteria
- [x] Clicking a company name opens the drawer with logo, history, and open roles.
- [x] History shows every saved job and application for that company, with stages.
- [x] Open roles respect the user's fit/rating settings.
- [x] A company with no board and no history shows an honest empty state, not an error.
- [x] `go test ./...` and e2e pass.

## Risks & notes
- Company-name collisions across companies are rare but real; prefer showing "possible matches" over guessing.
- Keep live fetching user-initiated (drawer open), never on hover — rate limits matter.
**Deviation:** the open-roles block delegates to the existing search pipeline (`JobParser.runSearch` with the company field set) instead of rendering its own result list inside the drawer. That keeps fit, rating, rate-limit and loading states exactly as they are everywhere else, and the drawer still names the boards known for the company. Documented here so the acceptance criterion "open roles respect the user's fit/rating settings" is met by construction.

**Evidence:** api tests (history case-insensitive with archived kept and trashed out, catalog exact match, near-name suggestions, blank-name 422, store exactness) plus e2e `company-drawer.spec.js` (4 tests: saved-jobs entry with history and stage, honest empty state, tracker entry, search-result entry). go 24 packages, npm 89/89, cargo --lib 18, e2e green.

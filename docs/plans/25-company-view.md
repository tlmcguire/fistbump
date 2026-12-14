# 25. Company view

**Wave:** 2 · **Phase:** G — Job Discovery & Insight · **Effort:** M · **Status:** Planned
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
- [ ] Overview route: history grouping + known-boards lookup.
- [ ] Tests: name matching, empty-history case, multiple sources.

### Phase 2 — Renderer
- [ ] Company drawer component; entry-point wiring on results, saved jobs, tracker.
- [ ] Open-roles block runs the existing search with fit/rating pills; loading and rate-limit states reuse existing UI.

### Phase 3 — Docs & tests
- [ ] api.md route; user guide; e2e for drawer open + history block.

## API / schema changes
- `GET /v1/companies/{name}/overview`. No DB change.

## Acceptance criteria
- [ ] Clicking a company name opens the drawer with logo, history, and open roles.
- [ ] History shows every saved job and application for that company, with stages.
- [ ] Open roles respect the user's fit/rating settings.
- [ ] A company with no board and no history shows an honest empty state, not an error.
- [ ] `go test ./...` and e2e pass.

## Risks & notes
- Company-name collisions across companies are rare but real; prefer showing "possible matches" over guessing.
- Keep live fetching user-initiated (drawer open), never on hover — rate limits matter.
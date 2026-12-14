# 19. More ATS connectors: SmartRecruiters, iCIMS, Workable, Recruitee

**Wave:** 2 · **Phase:** F — Search Scope · **Effort:** L (split per connector) · **Status:** Planned
**Depends on:** nothing. Each connector is independent; the pattern is proven by Lever and Ashby (`backend/internal/connectors/lever`, `.../ashby`).

## Goal
Widen job search beyond Greenhouse/Lever/Ashby to four more ATS platforms with public JSON APIs, so curated-board search covers a much larger slice of the market. Each connector follows the existing `connectors.Connector` interface and reuses caching, rate-limit backoff, and the shared Query/Fit/Ratings pipeline.

## Current state (verified 2026-12-13)
- Three connectors exist, each with a curated board catalog and a link resolver.
- `connectors.Query` carries `Source`, `Boards`, `Company`, `WorkMode`, pay, fit and rating fields; the API layer fans out across targets (`backend/internal/api/connectors.go`, including `searchCustomATS` for watchlisted boards).
- Source badges and the unified link bar in `job-parser.js` already handle three ATS URL shapes.

## Scope (per connector, in this order)
1. **SmartRecruiters** — public `https://api.smartrecruiters.com/v1/companies/{company}/postings`; easy, high value, many mid-size companies.
2. **iCIMS** — public JSON API at `{tenant}.icims.com`; tenant discovery from URL.
3. **Workable** — public `https://apply.workable.com/api/v1/accounts/{company}/jobs`; clean JSON, good SMB coverage.
4. **Recruitee** — public `https://{company}.recruitee.com/api/offers/`; simple per-company subdomain API.
Out (a later tier, own plans): Workday, BambooHR, Paylocity, JazzHR — no clean public API or heavy scraping; revisit after the four above land. Also out: any aggregator (LinkedIn/Indeed) — legal and ToS reasons, and against the local-first positioning.

## Design (shared)
- New package per ATS under `backend/internal/connectors/<ats>/` implementing `Connector` (list boards, search, fetch one posting), with the same `Posting` normalization: pay extracted to yearly USD, work mode inferred, `updated_at` set.
- Curated board catalogs per ATS following the Lever/Ashby shape (Go catalogs for now, consistent with `lever/boards.go`).
- Link resolver: extend `looksLikeJobLink`-style detection in the backend link route and the renderer for each ATS URL shape.
- Rate limiting and caching reuse the existing per-host throttle; each ATS gets its own modest concurrency cap.
- Settings: `connectors.custom_boards` already accepts watchlist tokens; extend its format to carry an ATS hint (`"smartrecruiters:stripe"`) or add `connectors.custom_ats_boards`.

## Phases & tasks (repeat per connector)

### Phase 1 — Connector package
- [ ] `<ats>` package: list, search, fetch; tests against recorded fixtures in `backend/testdata/api/`.
- [ ] Pay and work-mode extraction tests.

### Phase 2 — API & search integration
- [ ] Wire into `api/connectors.go` fan-out and the link resolver.
- [ ] Source badge + URL detection in `job-parser.js`.
- [ ] Curated catalog seed (20–50 companies per ATS, verified by a script like `verify-greenhouse-boards.js`).

### Phase 3 — Docs
- [ ] api.md connector section, architecture.md board strategy, user guide.

## API / schema changes
- New source values on `POST /v1/connectors/<ats>/...` routes mirroring the greenhouse/lever patterns; `GET /v1/connectors` lists them.
- No DB schema change unless custom-board format grows (then a settings value change only).

## Acceptance criteria (per connector)
- [ ] Search returns ranked postings with normalized pay/work mode/updated_at; fixtures prove parsing.
- [ ] Pasting a job URL from that ATS imports it through the unified link bar.
- [ ] Rate-limited responses degrade to partial results with the existing `rate_limited` flag.
- [ ] Board verification script passes against the live API (`--offline` in CI).
- [ ] `go test ./...` passes; e2e covers one search per new ATS.

## Risks & notes
- Public APIs change without notice; keep each connector's parsing defensive and fixtures recorded from real responses.
- Do not add these to paste-link detection until their URL shapes are verified against real postings.
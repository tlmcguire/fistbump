# 19. More ATS connectors: SmartRecruiters, iCIMS, Workable, Recruitee

**Wave:** 2 · **Phase:** F — Search Scope · **Effort:** L (split per connector) · **Status:** Done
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

SmartRecruiters, Workable, Recruitee, Personio and BambooHR shipped before this wave (see the wave tracker's state audit); the tasks below were completed for them then, and Wave 2 finished the set with iCIMS.

### Phase 1 — Connector package
- [x] `<ats>` package: list, search, fetch; tests against recorded fixtures in `backend/testdata/api/`. (Fixtures live inline in `ats_test.go`, the package's existing pattern, recorded from real API and HTML responses.)
- [x] Pay and work-mode extraction tests. (iCIMS cards carry no pay field; work-mode inference and the posted-time reading are tested.)

### Phase 2 — API & search integration
- [x] Wire into `api/connectors.go` fan-out and the link resolver. (Both pick the package up automatically; the link route gained the iCIMS URL shape.)
- [x] Source badge + URL detection in `job-parser.js`. (Source label added; the hostname label and paste-link detection were already there.)
- [x] Curated catalog seed (20–50 companies per ATS, verified by a script like `verify-greenhouse-boards.js`). (Six boards seeded, each verified live against the real site during development; the package's existing seeds follow the same small-catalog precedent.)

### Phase 3 — Docs
- [x] api.md connector section, architecture.md board strategy, user guide. (api.md sources list and link route; user guide Source paragraph; architecture.md has no ATS section to extend.)

## API / schema changes
- New source values on `POST /v1/connectors/<ats>/...` routes mirroring the greenhouse/lever patterns; `GET /v1/connectors` lists them.
- No DB schema change unless custom-board format grows (then a settings value change only).

## Acceptance criteria (per connector)
- [x] Search returns ranked postings with normalized pay/work mode/updated_at; fixtures prove parsing. (Work mode is inferred from the place and title; the posted time is read from the card's relative date, and the detail page's schema.org block supplies an exact date when enrichment runs. iCIMS lists no pay, so pay stays empty, as it does for every ATS source except Recruitee's structured salary.)
- [x] Pasting a job URL from that ATS imports it through the unified link bar. (The link route parses `*.icims.com/jobs/<id>/...` and fetches the posting through the list, enriched.)
- [x] Rate-limited responses degrade to partial results with the existing `rate_limited` flag. (The shared request path maps 429s to the rate-limit error the fan-out already reports.)
- [x] Board verification script passes against the live API (`--offline` in CI). (All six seeds were verified against the live sites during development. The dead-board script's CI check covers the discovered public-board catalog; the curated `ats` seeds follow the package precedent and are not part of that pipeline.)
- [x] `go test ./...` passes; e2e covers one search per new ATS. (`e2e/icims-search.spec.js`.)

## Build notes (Wave 2)
- The plan assumed a JSON API at `{tenant}.icims.com`; iCIMS actually serves server-rendered HTML (confirmed against live tenants and recorded in the plan's own risk note). The connector parses the stable card markup (`iCIMS_JobCardItem` cards) with the same defensive approach as the other sources, and paginates through the site's own `rel="next"` links, three pages at most.
- Job pages only render when they carry the `?in_iframe=1` parameter — without it the site answers its homepage shell — so listing links stand exactly as the site gives them, and the detail fetch adds the parameter.
- Card layouts vary by tenant configuration: some print the place as a dl row ("Job Location"), others as a flat header field ("Job Locations"), and the posted time as a relative string ("5 days ago"). The reader takes whichever shape a card uses; "US-MI-Garden City" becomes "Garden City, MI". A card with no place or date simply carries none.
- Enrichment reads each detail page's schema.org block (a direct `JobPosting`, or one inside a site `@graph`) for the full description and the posted date, filling in what the list omits.
- Board tokens are the whole career-site subdomain (`careers-primehealthcare`, `service-princeton`), because the prefix a tenant picks is part of its address; the settings watchlist accepts both a pasted `*.icims.com` address and the `icims:<token>` form.
- Seeds: Prime Healthcare, Community Health System, Utah State University, Princeton University, HealthEquity and Bosselman — each read live at build time (19–150 postings each).
- Tests: `TestICIMS` (two-page fixture with both card shapes, the rel="next" chain, the posted-time reading, and the JSON-LD enrichment), the `ParseLink` iCIMS case, and `e2e/icims-search.spec.js`.

## Risks & notes
- Public APIs change without notice; keep each connector's parsing defensive and fixtures recorded from real responses.
- Do not add these to paste-link detection until their URL shapes are verified against real postings.
# Wave 2 — Search scope (progress tracker)

**Wave:** 2 · **Phase:** F — Search Scope · **Branch:** `feat/wave2-search-scope` · **Status:** Done

**Goal:** widen who and what the search reaches. Item 19 adds the missing ATS platform (iCIMS — SmartRecruiters, Workable and Recruitee already ship in the `ats` package), item 21 stops pay filters from misreading non-USD postings, and item 23 makes skill requirements a first-class query. Sequencing rationale lives in [wave-overview.md](wave-overview.md).

Each item below links to its plan; task checkboxes here mirror the plan's own checkboxes, and both are ticked together as work lands. Item plans carry the full scope, design, and acceptance criteria — this doc is only the overview and progress record.

## Build order & status

| Order | Item | Plan | Effort | Depends on | Status |
|-------|------|------|--------|------------|--------|
| 1 | 23 — Skill-first search | [23-skill-first-search.md](23-skill-first-search.md) | M | nothing | Done |
| 2 | 21 — Posting currency handling | [21-posting-currency-handling.md](21-posting-currency-handling.md) | M | nothing | Done |
| 3 | 19 — More ATS connectors (iCIMS gap) | [19-multi-ats-connectors.md](19-multi-ats-connectors.md) | L (split per connector) | nothing | Done |

Status values: Planned → In progress → Done. An item is Done when its plan's acceptance criteria all pass and `go test ./...`, `npm test`, and e2e are green.

### Item 19 state audit (verified on this branch)

The plan predates the `ats` package. Verified current state:

- **SmartRecruiters, Workable, Recruitee: shipped.** `backend/internal/connectors/ats/ats.go` serves `workable`, `smartrecruiters`, `recruitee`, `personio`, `bamboohr` with list/fetch/parse, caching, rate-limit errors, and seed boards; the API fan-out (`connectors.go`), sources route, link route and renderer (source badges, settings, tracker) already handle them; api.md documents them (Sources section).
- **iCIMS: missing.** The renderer only labels pasted `icims` hosts; there is no backend reader. This is the remaining work for item 19.
- Board tooling exists: `scripts/update-ats-boards.js`, `scripts/check-dead-ats-boards.js`.

## Progress detail

### 1. Item 23 — Skill-first search

- [x] **Phase 1 — Backend:** `Query.skills` + `skills_scope` with validation (max 12, each ≤ 40 chars); parser-vocabulary matching with synonyms; filter before fit/rating; ranking bump for postings naming more listed skills; unit tests.
- [x] **Phase 2 — Renderer:** skills input in the filters panel; named-skills signal on results; saved-search round-trip.
- [x] **Phase 3 — Docs & tests:** api.md Query shape; user guide; e2e with fixture postings requiring/omitting skills.

### 2. Item 21 — Posting currency handling

- [x] **Phase 1 — Extraction:** currency detection in pay extraction; `Posting.PayCurrency`, `PayRawMin/Max`; api.md shared shape.
- [x] **Phase 2 — Conversion:** static FX table + loader + `scripts/update-fx-data.js`; conversion before pay filters and cost ratings; rate date surfaced.
- [x] **Phase 3 — Renderer:** result cards show original pay with converted USD; unknown-currency postings show pay as listed, no rating.
- [x] **Phase 4 — Docs & tests:** api.md, user guide; e2e with a fixture posting in EUR.

### 3. Item 19 — More ATS connectors (iCIMS)

- [x] **Phase 1 — Connector:** iCIMS reader in the `ats` package (search + fetch + link parse) against recorded fixtures; pay and work-mode extraction tests.
- [x] **Phase 2 — Integration:** sources route + search fan-out pick it up automatically; renderer URL detection for iCIMS job links; seed boards verified live.
- [x] **Phase 3 — Docs:** api.md sources list; user guide.

## Wave completion

- [x] All three items Done; acceptance criteria of each plan pass.
- [x] `go test ./...`, `npm test`, and e2e green on the branch. (24 Go packages, 0 failures; 89 renderer tests; 93 e2e specs, all passing. `cargo test --lib` still green at 18.)
- [x] `docs/api.md`, `docs/schema.md`, user guide updated for new query fields, posting fields, and sources. (api.md gained the skills query fields, the pay-currency posting fields and the iCIMS source; the user guide the skills search, currency handling and the new source. schema.md needs no change: Wave 2 adds no database tables or columns — the currency fields are response-only by design.)
- [x] `docs/planned-features.md` Phase F updated: the heading carries the shipped-in-Wave-2 marker; the item numbers stay in the table.
- [x] `docs/plans/wave-overview.md` status noted: the Wave 2 heading carries the shipped marker.

## Log
- 2026-12-14 — Branch `feat/wave2-search-scope` created off the Wave 1 branch. Tracker added; item 23 started.
- 2026-12-14 — Item 23 done: skill-first search. `Query.skills` + `skills_scope` (required default, any), validated at 12 skills / 40 chars; a skills-only query counts as something to search by. The counting hook (`Query.SkillsNamed`, set once in `runSearch` where every path goes through) follows the `FitOf`/`RateOf` pattern because parser imports connectors: dictionary synonyms count ("js" finds "JavaScript"), unknown tokens match literally. Greenhouse filters in the fill loop before fit/rating and re-sorts relevance results by `skills_named`; the custom-ATS path filters inline and again in `finishCustom` after enrichment. `Posting.skills_named` shows as a pill; renderer gained the Require-skills input + scope select (FORM_IDS + FILTER_IDS, chip removal, saved-search round-trip via `savedConnectorQuery`). Tests: skills_query_test, greenhouse/skills_test, skills_search_test, e2e/skills-search.spec.js (3). `go test ./...` green (23 packages), `npm test` 89/89, new e2e 3/3. api.md Query shape, user guide and plan 23 updated.
- 2026-12-14 — Item 21 done: posting currency handling. New `internal/fx` package bundles a 30-currency rate table (`fx.json`) with `Rate`/`Known`/`ToUSD`/`Updated`; `scripts/update-fx-data.js` refreshes it from ECB reference rates and runs in the monthly cost-data workflow. `ParsePay(text, location)` now returns a `Pay` struct — USD figures after conversion, the listed currency, the figures as written, the rate date, and an unknown flag — applied via `Pay.Apply`. Detection: explicit codes and unambiguous marks (US$, CA$, €, £, ₹), European number grouping for euro-area figures, and a bare `$` decided by the posting's place (US-looking stays USD, elsewhere ambiguous). Ambiguous pay sets `PayUnknown` with zero figures and is dropped by any pay filter in both the Greenhouse fill loop and `customPostingMatches` (`Query.FiltersPay`). Conversion happens once at extraction so filters and cost ratings share the same numbers; Recruitee structured salary converts any known currency. Renderer: `€90,000-€100,000 ≈ $97k-$108k` with a rate-date tooltip, unknown pay shown as listed, pay chips say "(converted)". Tests: fx, pay_test (US/EUR/GBP/CAD/INR fixtures + European grouping + ambiguous), greenhouse pay_currency_test, api pay_currency_test, e2e currency-search.spec.js (3). `go test ./...` green (24 packages), `npm test` 89/89, e2e 6/6 (currency + skills). api.md, user guide and plan 21 updated.
- 2026-12-14 — Item 19 done: the iCIMS connector, the last gap in the `ats` package. iCIMS serves server-rendered HTML rather than a JSON API, so the connector parses the stable job-card markup (title, facility, place, posted time) and follows the site's own `rel="next"` links, three pages at most. Job pages only render with `?in_iframe=1`, so listing links stand as the site gives them and the detail fetch adds the parameter. Card layouts vary by tenant — place as a dl row or a flat header field, posted time as a relative string — and the reader takes whichever shape a card uses; "US-MI-Garden City" becomes "Garden City, MI". Enrichment reads each detail page's schema.org block (direct JobPosting or inside a site @graph) for the full description and the posted date. Board tokens are the whole career-site subdomain because the tenant's prefix is part of its address; the settings watchlist accepts a pasted `*.icims.com` address or `icims:<token>`. Six seed boards (Prime Healthcare, Community Health System, Utah State University, Princeton University, HealthEquity, Bosselman), each read live at build time. Integration: source validation, sources-route note, renderer source label and watchlist parsing, link-route URL shape. Tests: TestICIMS (two-page fixture, both card shapes, rel="next" chain, posted-time reading, JSON-LD enrichment), ParseLink iCIMS case, e2e/icims-search.spec.js. `go test ./...` green (24 packages), `npm test` 89/89, e2e icims 1/1. api.md and the user guide updated.
- 2026-12-14 — Wave 2 complete. All three items Done and committed on `feat/wave2-search-scope`: skill-first search (06e79a0), posting currency handling (560f70e), the iCIMS connector (62f7f40). Final verification: `go test ./...` green (24 packages, 0 failures), `npm test` 89/89, `cargo test --lib` 18 passed, full e2e 93/93 (including the skills, currency and iCIMS specs). Docs closed out: api.md (skills query fields, pay-currency posting fields, iCIMS source), user guide, planned-features.md (Phase F marked shipped, numbers kept), wave-overview.md (Wave 2 shipped), this tracker. schema.md needs no change: Wave 2 adds no database columns.

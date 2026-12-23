# 88. Company ATS auto-discovery

**Wave:** unsequenced (★ backlog, "Discovery signal quality") · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/ats-autodiscovery`
**Depends on:** nothing hard. It builds on the shipped company view (25), the connector families (Greenhouse, Lever, Ashby and the `ats` package: Workable, SmartRecruiters, Recruitee, Personio, BambooHR, iCIMS) and the watchlist setting. Soft: item 63's replay fixtures (open PR) would let the per-ATS list responses be recorded; until it lands the tests use plain `httptest` servers and fakes.

## Goal
Given a company name or a careers page address, work out which ATS the company runs and offer to add its board, so a watchlist (25) becomes automatic coverage instead of a hand-typed `lever:netflix`. The person always confirms; nothing is added silently.

## Current state (verified 2026-12-21)
- Watched boards live in the `connectors.custom_boards` setting as `ats:token` (a bare token means Greenhouse). Searches read it for every ATS family; `POST /v1/connectors/watchlist` (agents) and the Settings field both append to it.
- The Settings field already parses a pasted board address (`parseBoardEntry`), but not a company's own careers page, and not a bare name for anything but Greenhouse (the search's "try the company name as a Greenhouse token" fallback).
- Each family has a `ListBoard` reader with its own cache; Greenhouse also has the shared request budget, the 429 back-off and the in-flight limit.
- The logo fetcher (`backend/internal/logos`) already has a connect-time SSRF check.

## Scope
In:
- `backend/internal/connectors/discover`: the prober (extraction, name variants, verification, confidence, ambiguity, probe budget, SSRF-safe page fetch).
- `POST /v1/connectors/discover`, with the four channel edits (`tauri-bridge.js`, `api.js`, `routes.rs`, `e2e/harness.js`).
- A "Find careers board" dialog (`app/renderer/js/board-finder.js`), opened from the company view and from the Settings watchlist field, that shows each match with its evidence and an "Add this board" button.
Out:
- Scraping listings or following links beyond the one page. The page is read only for links, frame and script sources and its own title.
- Boards for systems with no public list endpoint here (Teamtailor, Homepage, Workday); the extractor table is the place to add them with item 19's EU family.
- Adding a board without the person pressing the button. No background discovery, no bulk discovery of the watchlist.
- A new table or migration.

## Design
- **Input.** `{company?, url?}`. A name pasted into the address box (or the reverse) is sorted by the UI.
- **Page probe.** An address that already is a board address is read as text with no request. Otherwise one GET (8 s, 512 KiB, HTML only, at most 5 redirects, http or https only) and the HTML is walked for `a/link/iframe/script/form` references, inline script text and `og:site_name`/`<title>`. Marker regexes cover the ten families; reserved words (`www`, `api`, `embed`, ...) are never tokens.
- **Name probe.** Bundled lists first (`PublicBoards`, same normalised name), then token variants (joined, hyphenated, legal suffix dropped, first word). Rank: whole name on the first four families, then variants on the first three, then the whole name on the rest. iCIMS is not guessed (its tokens are `careers-<x>`).
- **Verification.** One list request per candidate through the existing readers, so the Greenhouse budget, back-off, cache and in-flight cap apply. The board must have at least one posting and its company name must plausibly match (equal after dropping case and punctuation, or one contains the other at 4+ characters). A board that reports no name is judged by its token.
- **Confidence.** `high`: linked from the page or in the bundled lists. `medium`: the whole name as the token. `low`: a variant, or a page board whose name does not match the name given. More than one non-`low` match sets `ambiguous` and the UI preselects nothing.
- **Budget and errors.** At most 12 requests per call (the page fetch counts), 4 at a time. A rate-limit class error stops the rest; "offline" (every probe failed for a reason other than not-found) is `502` with a plain message; no board is `200` with a message.
- **SSRF.** The address is refused up front when it is a literal private/loopback/link-local/CGNAT address or a `localhost`, `.local`, `.internal`, single-label name; the dialer re-checks the resolved address for every connection, including each redirect hop, and uses no proxy. The page client never follows a redirect to a non-http(s) scheme.
- **Confirm.** The dialog shows ATS, token, company, posting count, sample titles and the evidence lines; "Add this board" appends `ats:token` to `connectors.custom_boards` exactly like the Settings field (and shares it the same way when sharing is on). Already-watched boards say so.

## Phases & tasks

### Phase 1: Prober
- [x] Extraction table, name variants, confidence, ambiguity, probe cap, rate-limit stop, offline class.
- [x] SSRF-safe page client; tests for literal addresses, connect-time refusal, non-http(s) redirects, redirect loops, size and content-type caps.
- [x] Tests per ATS marker through `httptest` page servers, no match, ambiguous match, rate limit, offline.

### Phase 2: Route
- [x] `POST /v1/connectors/discover`, production verifier over the existing readers, tests with a fake verifier.
- [x] `docs/api.md` entry; four channel edits.

### Phase 3: UI
- [x] Board-finder dialog; "Find careers board" in the company view and next to the Settings watchlist field.
- [x] es/fr/de strings with identical keys; e2e spec against stubbed probe responses.

## API / schema changes
- New `POST /v1/connectors/discover` (see `docs/api.md`). No migration, no new setting.

## Acceptance criteria
- [x] A pasted careers page that links to any of the ten families yields that board, verified non-empty, with the link as evidence.
- [x] A company name yields boards on the families that have one, never more than 12 requests, with `ambiguous` set when several match.
- [x] Nothing is added until "Add this board" is pressed.
- [x] Addresses on this machine or a private network are refused, including through redirects and DNS.
- [x] `go test ./...`, `npm test`, `cargo check` and the Playwright suite pass.

## Merge notes
No migration. Shared files edited: `backend/internal/api/server.go` (one route and two test-seam fields), `app/renderer/js/tauri-bridge.js`, `app/renderer/js/api.js`, `src-tauri/src/routes.rs`, `e2e/harness.js` (one `connectors:discover` line each), `app/renderer/index.html` (one script tag and one button), `app/renderer/views/settings/settings.js`, `app/renderer/js/company-drawer.js`, `app/renderer/styles/views.css` (appended block), the three locale files (strings appended at the end) and `docs/api.md` (one row after the Greenhouse boards rows). Depends on no open PR. Item 63 (replay fixtures) and #132 (outbound request log) are independent: the prober's list requests go through the existing readers, so #132's transport wrapper sees them, and the page fetch uses its own client, which that PR may want to label as "careers page check".

## Risks & notes
- A guessed token can belong to a different company with a similar name ("square"). The dialog shows the posting count and sample titles so the person can tell, `low`/`medium` never read as certain, and several matches preselect nothing.
- Greenhouse boards report no company name through the list reader, so a Greenhouse name match is judged by the curated name when there is one, else by the token. The sample titles are the backstop.
- Not run against live company sites during development: every probe in the tests is a fake or a local server.

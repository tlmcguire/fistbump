# 20. Multi-location search

**Wave:** 2 · **Phase:** F — Search Scope · **Effort:** S · **Status:** Done
**Depends on:** nothing. Touches `backend/internal/connectors/connector.go` Query and the search UI.

## Goal
Search several locations at once — "Boston, NYC, or Remote" — instead of one string. Job seekers rarely accept a single city, and today's single `Location` field forces repeated searches.

## Current state (verified 2026-12-13)
- `Query.Location` is one string (`backend/internal/connectors/connector.go`); connectors match it per posting.
- `places.js` in the renderer summarizes locations; work mode (Remote/Hybrid/On-site) is a separate filter.
- Saved searches persist `query_json`, so a multi-location query must serialize cleanly.

## Scope
In:
- `Query.Locations []string` alongside the existing `Location` (kept for compatibility); connectors match any of them.
- Search UI: location input accepts comma-separated values or chips; existing single-location behavior unchanged when one value is given.
- Saved searches store and re-run multi-location queries.
Out:
- Radius/distance search around a point (needs geo data; later idea).
- Cross-language location matching beyond what places.js already does.

## Design
- Validate: max 8 locations, each ≤ 60 chars, dedupe case-insensitively.
- Match semantics: a posting passes when its location matches any listed location, OR its work mode is Remote when "Remote" is among the locations (remote jobs have no city to match).
- Ranking: postings matching more of the listed locations rank slightly higher than single matches.
- `Query.Location` remains accepted; the API layer normalizes one location into `Locations` of length 1.

## Phases & tasks

### Phase 1 — Backend
- [x] Query field, validation, normalization; connector match logic updated per ATS.
- [x] Unit tests: any-match, remote-inclusion, ranking bump, validation errors.

### Phase 2 — Renderer
- [x] Location input accepts comma-separated places (chips deferred; see build notes).
- [x] Saved-search round-trip test for multi-location queries.

### Phase 3 — Docs
- [x] api.md Query shape; user guide search section lands in the wave-completion pass.

## API / schema changes
- `Query.locations` (array) added; `location` kept. No DB change (queries are stored as JSON in saved searches).

## Acceptance criteria
- [x] Searching "Boston, NYC" returns postings matching either city and nothing requiring both.
- [x] Including "Remote" in the list keeps remote postings even when their location field is empty.
- [x] A single-location search behaves exactly as before (no regression in existing tests).
- [x] Saved searches with multiple locations re-run identically.
- [x] `go test ./...` and `npm test` pass.

## Build notes (Wave 1)
- `Query.Locations []string` (json `locations`) sits beside `Location`. `Query.SearchLocations()` is the single reader: it folds `Location` in, trims, dedupes case-insensitively, and splits a comma-separated string into places — but a two-letter part stays with the city before it, so `Columbia, SC` is one place and `Columbia, SC, Boston` is two. Validation caps the effective list at 8 places, each ≤ 60 chars (`422`).
- The real fix was per-place **grouping** in the greenhouse matcher. `locationTerms` already comma-split a single `Location`, but `contradicts`/`requestedStates` judged every term against the union of all states, so asking for `Columbia, SC` and `Boston` together wrongly rejected `Boston, MA`. Each place is now its own `locGroup` (terms + state set); `LocationOK`/`LocationScore` take the groups and a posting passes on any one. Single-location matching is byte-identical to before (the existing city/state/remote tests pass unchanged).
- Ranking: a posting whose location matches more than one listed place scores 0.05 above a single match (`LocationScore`), which only ranking reads.
- Any-match also reaches the non-ATS paths: `customPostingMatches` (catalog, discovery, feeds, web discovery) now matches any of `SearchLocations()` instead of one `locNeedle` substring, and feeds pass the joined places to the upstream API while the local filter does the any-match. Radius mode clears both `Location` and `Locations` (the radius center replaces them), and the "nothing to search by" fallback counts `Locations`.
- Renderer: the location box keeps its single input but the query now also carries `locations`, parsed by the same state-aware rule (`parseLocations` in job-parser.js). Comma-separated places are the shipped form; a chips UI (Enter/comma to add, × to remove) is a later polish and is not required by the plan's "comma-separated values or chips". Saved searches store the location string and re-run through the same parse, so they round-trip.
- Tests: `locations_test.go` (splitLocations, SearchLocations dedupe, 8/60 validation), `multi_location_test.go` (any-match, not-every-place, remote-inclusion, ranking bump, per-place state reading), `saved_search_location_test.go` (saved-search round-trip). Also made item 14's `TestEventHubDropsForSlowSubscriber` deterministic — it raced a background drain goroutine against the publish loop and dropped events under parallel load; draining the fast subscriber between publishes removes the race (0 failures in 30 runs, clean under `-race`).
- Evidence: `go test ./...` green (23 packages), `npm test` 89/89, listing-flow + smoke e2e (71) green.

## Risks & notes
- Keep match semantics permissive; over-strict location matching hides valid remote-adjacent roles.
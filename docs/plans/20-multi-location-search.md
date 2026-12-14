# 20. Multi-location search

**Wave:** 2 · **Phase:** F — Search Scope · **Effort:** S · **Status:** Planned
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
- [ ] Query field, validation, normalization; connector match logic updated per ATS.
- [ ] Unit tests: any-match, remote-inclusion, ranking bump, validation errors.

### Phase 2 — Renderer
- [ ] Location input → chips UI with Enter/comma to add; × to remove.
- [ ] Saved-search round-trip test for multi-location queries.

### Phase 3 — Docs
- [ ] api.md Query shape; user guide search section.

## API / schema changes
- `Query.locations` (array) added; `location` kept. No DB change (queries are stored as JSON in saved searches).

## Acceptance criteria
- [ ] Searching "Boston, NYC" returns postings matching either city and nothing requiring both.
- [ ] Including "Remote" in the list keeps remote postings even when their location field is empty.
- [ ] A single-location search behaves exactly as before (no regression in existing tests).
- [ ] Saved searches with multiple locations re-run identically.
- [ ] `go test ./...` and `npm test` pass.

## Risks & notes
- Keep match semantics permissive; over-strict location matching hides valid remote-adjacent roles.
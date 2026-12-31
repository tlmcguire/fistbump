# Instant search over your own data

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** New features · ★ top pick
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — migration 059 FTS5 (trigger-synced) over jobs/applications + GET /v1/search/local + Jobs-list search box; store+API tests green. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- The catalog has an FTS5 index for semantic recall (`backend/internal/store/listing_index.go`), but saved jobs and application history have no full-text index.
- Migrations end at `058_resume_layouts.sql`; a new index migration would be 059.

## Open questions
- Index `jobs` only, or also `applications` and drafts?
- Ranking: plain FTS5 match order, or BM25 weighting like the catalog index?
- Where it surfaces: the saved-jobs list, the omnibox, or both?

# Offline search queue

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** New features
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — migration 061 + offline runs requeue at 10 min + “Queued” badge in Automations; TestSavedSearchOfflineQueue green. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- The offline banner (item 78) already detects the disconnected state, and the saved-search scheduler (item 14, `saved_search_schedules` table) already runs in the background — the queue builds on both.

## Open questions
- Queue persistence: a DB table (survives restarts) or in-memory only for the session?
- Badge UX: "queued" on the saved search until the run completes; what if the query is stale by then?
- Interaction with scheduled runs — does a queued manual run dedupe against a scheduled one?

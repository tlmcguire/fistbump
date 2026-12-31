# Batch analyze for Home

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** Optimizations · ★ top pick
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — POST /v1/jobs/analyze-batch + Home gapTip one batch call; TestJobAnalyzeBatch green; cargo check OK. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- `gapTip` in `app/renderer/views/home/home.js` fires one `jobs.analyze` call per active job — up to 25 separate requests per Home refresh.
- No per-listing analysis cache exists in the renderer or backend (verified during the round-5 expansion).

## Open questions
- Batch endpoint vs cache, or both? An endpoint keeps Home dumb; a cache helps every caller.
- Does the batch response need to stay within the 1.5 s gap-analysis budget (see the performance-budgets tracker)?

# Performance & size budgets

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** Optimizations
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — gap-analysis latency test (1.5 s budget, actual 0.03 s), renderer compile+size budget test, build.yml 250 MB installer gate. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- PRODUCT.md promises skill-gap analysis under 1.5 s and an install under 250 MB (excluding model weights); neither is enforced — no timing test covers the gap path, and no workflow gates bundle size (verified).
- Cold start (backend spawn → migrations → first Home paint) is unmeasured; every added view widens it.

## Open questions
- Where cold start gets measured: an `app/tests` startup-timing test, or an e2e that times launch?
- Threshold policy for the release size check: warn-only or fail the build?
- The 1.5 s gap budget varies by machine — assert on a median of N runs, or a generous p95?

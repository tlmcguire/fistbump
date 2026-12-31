# CSS split & dead-rule audit

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** Optimizations
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — scripts/css-audit.js (canary-verified detector, prefix heuristic, --prune); pruned 17 dead rules (3 KB), re-audit 0 dead; split not needed — audit shows no dead weight. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- `v3.css` alone is 239 KB and the stylesheets total 572 KB (`app/renderer/styles/`); first paint and theme switches pay for the whole catalog.

## Open questions
- Prune first or split first? A dead-rule audit (measured across the shipped themes) tells you how much there is to remove before deciding on a split strategy.
- What size budget should the result be held to — and should the performance-budgets tracker enforce it?

# Renderer module diet

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** Refinements
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — first split proven: link-shapes.js (4 link helpers) out of job-parser.js (3516→3475 lines) + unit tests; wiring tests repointed to the new home. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- Largest renderer files (`wc -l`): `job-parser.js` 3,516, `settings.js` 2,336, `diff-view.js` 2,139, `tracker.js` 1,907, `home.js` 1,085. The `views/` tree already splits other features into per-panel modules.

## Open questions
- Split order: `job-parser.js` first (biggest, most self-contained parsing logic), then settings, then diff-view?
- Keep the existing IIFE-per-view pattern or move to ES modules? Consistency with the current renderer matters more than fashion.
- Each split must keep `app/tests` and the e2e suite green without rewriting them — scope the first split small to prove the pattern.

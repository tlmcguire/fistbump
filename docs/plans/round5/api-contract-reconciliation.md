# API contract reconciliation

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** Refinements
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — built resume/summary, categories PUT, models/token; struck 4 superseded routes; TestAPIDocsContract drift test green. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- `backend/internal/api/server.go` serves 275 routes but still lists 8 in `unbuiltRoutePatterns` (resume/summary, connector fetch/import, greenhouse board CRUD, models/token) — the 501 list no longer tells the truth against `docs/api.md`.

## Open questions
- For each of the 8: build it, replace it, or strike it from `docs/api.md`? Some (greenhouse board CRUD) may have been superseded by newer routes.
- Durability: a test that diffs `routes()` against the endpoints documented in `docs/api.md` — Go-side test or a docs-check script?

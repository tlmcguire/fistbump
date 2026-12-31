# Interview-stage auto-prep

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** New features — the round-1 backlog's standing unpromoted ★
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — migration 060 + stage-change hook (single & bulk) + GET /v1/applications/{id}/prep + job-page panel; TestInterviewPrepPack green. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- Still unshipped: `backend/internal/api/interviews.go` only exposes a countdown; no stage-change hook builds a prep pack.
- The pack can be grounded entirely in deterministic output that already exists: match facts (`backend/internal/api/match_facts.go`), the gap analysis, and the tailored-resume record — model-free by default, consistent with the product principles.

## Open questions
- Trigger: the stage transition to *Interviewing* automatically, or a button on the application?
- Pack contents: posting, tailored version used, company notes, question bank — what else (interview journal from 129, references from 111)?
- An e2e flow for the stage-change → pack path (item 131 shipped without one; don't repeat that).

# Link-domain sanity chip

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** New features
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — redflags link_shortener / free_mail_link / lookalike_link (deterministic, quotes the link); TestLinkFlags green. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- The deterministic red-flag mechanism ships (`backend/internal/redflags/`; items 66, 103 and 124 use it) — a link-domain check slots into it.
- No check of links inside a posting against the claimed company domain exists.

## Open questions
- Heuristic set: lookalike domains, URL shorteners, free-mail application portals — what else, and how is each "why flagged" worded?
- Where the chip shows: the job page only, or also search results?
- False-positive policy: warn-only with transparent reasons, never blocking.

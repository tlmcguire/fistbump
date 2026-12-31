# Parser golden corpus & fuzz targets

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** Optimizations
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — 6 messy fixtures with goldens (corpus_test.go, -update flag) + FuzzParse/FuzzFindSkills; 73k+570k live execs, no crashers. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- The parsing core is `backend/internal/parser` — unit tests exist (`parser_test.go`, skills tests) but zero `Fuzz` targets (verified).
- The renderer's `job-parser.js` view (3,516 lines, the largest renderer file) feeds it untrusted posting text.

## Open questions
- Corpus provenance: synthetic messy fixtures (broken HTML, mixed encodings, odd salary formats, international addresses) vs scrubbed real postings — the no-scraping positioning rules out fetching live postings; fixtures should be hand-built or user-contributed.
- Where do the Go parser and the JS view overlap, and does the corpus need cases for both?

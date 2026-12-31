# Cross-platform e2e

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** Optimizations · ★ top pick
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — e2e-windows job runs smoke/menustrip/desktop-feel/context-menu specs on windows-latest (pure-Go backend, no cgo); YAML validated. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- The e2e suite runs on ubuntu-22.04 only (`.github/workflows/e2e.yml:19`), while `build.yml` already matrix-builds releases for multiple OSes (`matrix.os`).
- Item 43's Windows/Linux hardware check is the only shipped feature still awaiting verification (open item in the roadmap) — CI Windows would catch platform regressions automatically, though a real-hardware pass is still worth doing once.

## Open questions
- Which specs run on `windows-latest` first? Minimum: smoke, window-chrome and titlebar specs.
- Add macOS to the matrix at the same time, or Windows first?
- Runner-minute cost vs the value of automated platform coverage.

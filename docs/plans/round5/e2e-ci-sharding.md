# E2E CI sharding

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** Optimizations · ★ top pick
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — e2e.yml matrix shards 1–4 (npx playwright test --shard=N/4), per-shard report artifacts; YAML validated. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- 98 spec files run on a single ubuntu-22.04 runner with `workers: 1` (`playwright.config.js`) and a 30-minute timeout.
- CI already retries once (`retries: process.env.CI ? 1 : 0`), so sharding cuts retry noise as well as wall-clock time.

## Open questions
- Shard count and how specs are assigned (by directory, by runtime, or balanced by recorded duration)?
- Each shard needs its own window + backend; confirm fixtures seed cleanly in parallel.
- Keep `retries: 1` after sharding, or drop it once flake is measured per shard?

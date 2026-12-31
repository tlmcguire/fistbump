# Locale-aware money & dates

**Source:** Brainstorm round 5 in [planned-features.md](../../planned-features.md) · **Category:** Refinements
**Status:** Not promoted
**Branch status:** implemented on `feat/round5-planned-features` (uncommitted) — LocaleFormat.money (Intl, reader locale, en-US/$ fallback) in listing.js & sankey.js; locale-routed dates in answers.js/agents.js; tests green; $120k compact format left test-pinned. · **Item number:** unassigned (135+ on promotion)

## Progress
- [ ] Promoted — item number assigned; this file becomes `docs/plans/NN-slug.md`; the roadmap bullet links the plan
- [ ] Plan written — Goal / Current state / Scope / Build / Acceptance, like the numbered plan files
- [ ] Built; `go test ./...`, `npm test` and relevant e2e pass
- [ ] Acceptance criteria checked in the plan file
- [ ] Shipped — PR merged; plan header marked Shipped; release notes and roadmap updated

## Evidence (verified against `main` at v0.11.0)
- Several surfaces hardcode `en-US` and `$` (`app/renderer/js/listing.js`, `app/renderer/js/sankey.js`).
- The de/fr/es/ja/pt/pl locales shipped with item 114, so user locale is known.

## Open questions
- Display formatting in the user's locale while keeping the source currency visible (e.g. "120,000 $ (USD)") — exact pattern to settle in the plan.
- Audit pass first: enumerate every hardcoded format site so the fix is complete, not spot-by-spot.
- Tests: a locale-matrix unit test over the formatting helper.

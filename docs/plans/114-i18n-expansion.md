# 114. i18n expansion

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 114; ja/pt/pl locales on the de/fr/es infrastructure, word-dictionary translation with English fallback, i18n test covers all six)
**Depends on:** the shipped foundations named in Current state.

## Goal
ja/pt/pl locales on the existing de/fr/es infrastructure.

## Current state (verified against `main`)
de/fr/es locales ship; ja/pt/pl missing.

## Scope
In:
- Translate all UI strings to ja/pt/pl; locale-aware formatting; fallback to English.

Out:
- Anything requiring a new service, account, or listing scraping; anything that auto-applies an AI edit without user approval.

## Design
- Local-first, deterministic-first, opt-in AI. All figures render with source + vintage where data is external.
- Build on the shipped foundations named above; no new backend package unless the scope needs one.

## Phases & tasks
### Phase 1 — Core
- [ ] Implement the scope above on the shipped foundations.
- [ ] Go tests (backend) and `app/tests` (renderer) covering the acceptance criteria.

### Phase 2 — Surface + polish
- [ ] Wire the renderer surface and i18n (de/fr/es) for new strings.
- [ ] e2e test for the main user flow.

## API / schema changes
- None (locale files).

## Acceptance criteria
- [ ] All strings present in ja/pt/pl; missing keys fall back to English; locale switch works without restart.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.

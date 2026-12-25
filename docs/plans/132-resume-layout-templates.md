# 132. Resume layout templates

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 132; ATS-safe layout store + template field on resume export)
**Depends on:** the shipped foundations named in Current state.

## Goal
Several ATS-safe layout templates to choose from when tailoring, keeping parsing clean.

## Current state (verified against `main`)
No layout templates exist; one export layout.

## Scope
In:
- Template store with ATS-safe layouts; choose at tailor time; parsing stays clean.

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
- POST /v1/resume/export (template field).

## Acceptance criteria
- [ ] Templates parse cleanly in ATS tools; content identical across templates; default unchanged.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.

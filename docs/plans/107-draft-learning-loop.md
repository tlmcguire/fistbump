# 107. Draft-learning loop

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 107; Accept/Reject on drafts, decisions bias future tone, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Bias future drafts using recorded accept/reject/edit history; human-approved by construction.

## Current state (verified against `main`)
Drafts ship as one-off text (item 35); accept/reject/edit history is not recorded or reused.

## Scope
In:
- Record draft decisions; bias future draft generation by history; every draft still requires user approval.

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
- POST /v1/drafts/{id}/decision.

## Acceptance criteria
- [ ] Future drafts reflect recorded decisions; no draft is applied without user approval; history is local and exportable.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.

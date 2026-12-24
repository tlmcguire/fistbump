# 110. Salary negotiation prep sheet

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 110; negotiation sheet from posted pay range and other offers, in the Offers panel)
**Depends on:** the shipped foundations named in Current state.

## Goal
From offer comparison + local AI + item 41 compensation data: counter range, script, leverage notes.

## Current state (verified against `main`)
Offer comparison (65) and item 41 pack ship (PR #163); no negotiation sheet.

## Scope
In:
- Generate a prep sheet from the offer, pack median, and local AI; user approves every line.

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
- POST /v1/offers/{id}/negotiation-sheet.

## Acceptance criteria
- [ ] Sheet shows counter range, script, and leverage notes with pack source+vintage; AI output is user-approved.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.

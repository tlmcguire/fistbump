# 119. Structured cover-letter blocks

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 119; greeting/pitch/evidence/close blocks, assemble in order, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Paragraph-block cover-letter editor (greeting, pitch, evidence, close) beyond shipped one-off drafts.

## Current state (verified against `main`)
Cover-letter drafts ship as one-off text (item 35).

## Scope
In:
- Block editor with greeting/pitch/evidence/close blocks; reorder and edit per block; pull from answers library (54).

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
- POST /v1/drafts/blocks.

## Acceptance criteria
- [ ] Blocks render in order; edits are per-block; export matches the one-off draft format.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.

# 108. Pipeline templates

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 108)
**Depends on:** the shipped foundations named in Current state.

## Goal
Canned stage sequences per job type for the tracker.

## Current state (verified against `main`)
Tracker stages are fixed; no per-job-type sequences.

## Scope
In:
- Template store (name, stage sequence); apply a template to new applications; edit sequences.

Out:
- Anything requiring a new service, account, or listing scraping; anything that auto-applies an AI edit without user approval.

## Design
- Local-first, deterministic-first, opt-in AI. All figures render with source + vintage where data is external.
- Build on the shipped foundations named above; no new backend package unless the scope needs one.

## Phases & tasks
### Phase 1 — Core
- [x] Implement the scope above on the shipped foundations.
- [x] Go tests (backend) and `app/tests` (renderer) covering the acceptance criteria.

### Phase 2 — Surface + polish
- [x] Wire the renderer surface and i18n (de/fr/es) for new strings.
- [x] e2e test for the main user flow.

## API / schema changes
- POST/GET /v1/pipeline-templates.

## Acceptance criteria
- [x] Templates apply cleanly to new applications; default sequence unchanged; templates export in JSON backup.
- [x] `go test ./...`, `npm test` pass; e2e covers the main flow.

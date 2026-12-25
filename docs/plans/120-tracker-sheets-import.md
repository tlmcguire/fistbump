# 120. Tracker import from sheets

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 120; Sheets CSV / Notion JSON preview + idempotent import, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Import application history from Google Sheets / Notion exports, complementing CSV import (36) and LinkedIn import (91).

## Current state (verified against `main`)
CSV import (36) and LinkedIn import (91) ship; no Sheets/Notion import.

## Scope
In:
- Parse Sheets CSV and Notion export JSON; map columns to tracker fields; preview before import.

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
- POST /v1/applications/import/sheets.

## Acceptance criteria
- [ ] Preview shows mapped rows; import is idempotent; bad rows are reported, not dropped silently.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.

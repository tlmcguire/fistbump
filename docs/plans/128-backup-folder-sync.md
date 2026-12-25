# 128. Backup-to-folder sync

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 128; timestamped never-overwriting SQLite copy, verified)
**Depends on:** the shipped foundations named in Current state.

## Goal
Opt-in: point Fistbump at a folder the user already syncs (Syncthing/iCloud/Dropbox) and keep SQLite + exports there, conflict-safe; user-owned, no new service, built on shipped JSON export and sealed backups.

## Current state (verified against `main`)
JSON export (38) and sealed backups ship; no folder sync.

## Scope
In:
- Opt-in folder target; copy SQLite + exports there; conflict-safe (timestamped, never overwrite newer); verify on write.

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
- POST /v1/backup/sync.

## Acceptance criteria
- [ ] Sync is opt-in and offline-capable; conflicts keep the newer copy; no new service or account.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.

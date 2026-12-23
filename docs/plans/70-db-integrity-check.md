# 70. DB integrity check and guided self-repair

**Wave:** unsequenced (promoted from the round-4 backlog) · **Effort:** M · **Status:** Built on branch `feat/db-integrity`
**Depends on:** nothing. Sits beside the Storage and Clean up sections of Settings > Data and privacy.

## Goal
Tell the person, in plain words, whether their local database is sound, and fix the problems that can be fixed safely, only when they ask and only after a full backup. Nothing leaves the machine and no model is involved.

## Current state (verified 2026-12-19 against `main` at 56efadc)
- No integrity check of any kind. The only repairs are legacy-row fixes: `PurgeOrphanSearchSeen` in `store/gc.go` (a safety net run by storage cleanup) and the Greenhouse provider relabel in `store/job.go`.
- Foreign keys are on for every pooled connection (`db.dsn`), so new orphans can only come from older builds, from writes made with keys off, or from tables that declare no key. `application_drafts` declares none, and `DELETE FROM jobs` (job delete and garbage collection) leaves a deleted job's drafts behind today.
- There was no backup of the database file to reuse. The existing backups are JSON: the renderer's "Local backup" export, the full JSON export (`GET /v1/export/full`), which skips caches, catalog and agent tables, and the sealed Intel backup. The repair therefore takes its own whole-file copy with `VACUUM INTO`.

## Scope
In:
- `PRAGMA quick_check` at startup and `integrity_check` on request, then `PRAGMA foreign_key_check`.
- App-level checks: dangling references grouped by table and key, named by the key's delete rule (`docs/schema.md`, "Delete behavior"); applications whose job is missing; drafts of deleted jobs; `listing_index` drift against `catalog_listings` plus FTS5's own `integrity-check`; settings outside `knownSettings`.
- A structured report: per problem a stable id, kind, severity, row count, plain-language title and explanation, and the repair if one is safe.
- Repairs only for the safe classes: rebuild the FTS index, clear a dangling `SET NULL` key, remove orphans of a `CASCADE` key or orphan drafts, remove unknown settings. Each is a separate request with `confirm: true`, after a safety backup.
- A startup check at most once a day, recorded with its result.
- Settings > Data and privacy > Database health: last result, Check now, the report, and a Repair button per repairable problem that asks first.

Out:
- Repairing page-level damage (`sqlite_integrity`): the guidance is to export and restore; rewriting a damaged file risks making it worse.
- Removing or re-pointing applications whose job is missing: the application is the person's own record.
- Fixing the cause of orphan drafts (deleting drafts with their job). A follow-up, see below.
- Restoring a safety backup from the UI. The file is a plain SQLite database in `backups/`; the person can swap it in by hand.

## Design
- `store/integrity.go`: `CheckIntegrity` (read-only), `RepairIntegrity` (checks again, then repairs only a problem the check found, by id), `BackupTo` (`VACUUM INTO`). Table, column and parent of a dangling-reference repair come from `pragma_foreign_key_list`, never from the request.
- `api/integrity.go`: three routes, a mutex so a check never runs beside a repair, the last report written atomically to `integrity/last-check.json` in the data folder (outside the database it describes, so a damaged database cannot lose its own diagnosis), and safety backups in `backups/before-repair-<stamp>.db`, newest three kept.
- `RunIntegrityCheck` starts with the backend: a quick check when the last one is over a day old, then an hourly look so an app left open still checks daily. Problems go to the log.
- No migration: nothing new is stored in the database.
- Titles and explanations are English sentences with no numbers in them, so the renderer's i18n translates them like the page's own text.

## Phases & tasks
- [x] Store checks, repairs and backup, with tests that seed each class of corruption with foreign keys off and check detection, repair, and that the application and sound rows are never touched.
- [x] API routes, startup run, tests for confirm, unknown ids, missing data folder, backup content and the backup cap.
- [x] Channels: `tauri-bridge.js`, `api.js`, `src-tauri/src/routes.rs` (with a test), `e2e/harness.js`.
- [x] Settings section, styles, es/fr/de strings.
- [x] e2e: a draft of a deleted job is found, cancelling the confirm changes nothing, confirming backs up and repairs.
- [x] `docs/api.md`, backlog note.

## Follow-ups
- Delete a job's `application_drafts` when the job is deleted (job delete and garbage collection), so this check stops finding them.
- A "Restore this backup" action for the safety copies.

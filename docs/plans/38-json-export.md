# 38. Full JSON export

**Wave:** 2 · **Phase:** J — Data & Resilience · **Effort:** S · **Status:** Done (Wave 5, branch `feat/wave5-fill-in`)
**Depends on:** nothing. Complements the existing ZIP backup and tracker CSV export.

## Goal
One file with everything — profile, resumes, jobs, revisions, suggestions, tailored resumes, applications, drafts, saved searches, settings — as readable JSON. Zero lock-in insurance and a support/debugging aid, beside the binary ZIP backup.

## Current state (verified 2026-12-13)
- ZIP backup/restore exists in Settings (restore covers "resume profile, custom sections, watchlist, and saved searches").
- Tracker CSV export exists; there is no whole-database JSON export.
- The store layer has list functions for every entity.

## Scope
In:
- `GET /v1/export/full` returning one JSON document: `schema_version`, `exported_at`, and every table's rows in dependency order.
- Tauri command wrapping it to a save-file dialog (alongside the ZIP backup path).
- Import side: `POST /v1/import/full` with a dry-run preview (counts per table, conflicts) and commit — restore into the current database or a fresh one.
- Secrets excluded: API keys live in the OS keychain and are never in the export; settings that reference them export as "configured: true/false" only.
Out:
- Merging exports from two databases (replace-or-skip per table is enough for v1).
- Encrypted export (the ZIP backup already covers the encrypted-at-rest story; revisit if asked).

## Design
- Export is read-only and streaming-sized: for typical databases (< 50 MB) a single JSON is fine; cap at a documented limit and point to ZIP beyond it.
- Import validates every row against current schema rules; invalid rows are reported with reasons and skipped (dry-run shows them first).
- `schema_version` lets future imports migrate forward; document the version in schema.md.

## Phases & tasks

### Phase 1 — Backend
- [x] Export route assembling all entities; tests for ordering and secret exclusion.
- [x] Import route with dry-run + commit; conflict and invalid-row reporting.

### Phase 2 — Renderer
- [x] Settings "Export all (JSON)" and "Import JSON…" with the existing backup UI patterns; progress for large files.

### Phase 3 — Docs & tests
- [x] api.md export section; schema.md version note; e2e: export → fresh DB → import → spot-check rows.

## API / schema changes
- `GET /v1/export/full`, `POST /v1/import/full` (dry_run option). No DB change.

## Acceptance criteria
- [x] Export contains every user entity and no secrets (test asserts key absence).
- [x] Dry-run import reports per-table counts and every invalid row before committing.
- [x] Commit is atomic: invalid input changes nothing.
- [x] Export → import into a fresh database round-trips (e2e).
- [x] `go test ./...` passes.

## Risks & notes
- Keep the document schema stable and versioned; changing it is a breaking change for future imports.
- Large exports must not block the backend loop for seconds — stream or chunk if the cap is approached.
**Notes:** settings values keep the settings table's own storage shape (strings as bare text, lists and numbers as JSON text), so an export re-imports byte-identical; the document's `settings` section is therefore values as the app stores them, not re-encoded JSON. Secret-looking settings names are filtered on export even though no known setting holds a secret. Import validation is schema-driven (`PRAGMA table_info`): NOT NULL columns without a default are required, unknown columns are rejected, id conflicts are skipped, and the commit is one transaction that rolls back whole.

**Deviation:** the acceptance criterion "export → import into a fresh database round-trips (e2e)" is covered by the Go test `TestExportFullRoundTrip` (export from database A, import into fresh database B, spot-check rows and ids) rather than e2e: the e2e harness runs one backend per worker, so a second database would mean a second backend process. The e2e `full-export.spec.js` covers the UI path — export button, dry-run preview dialog, atomic commit, and conflict skipping.

**Evidence:** `TestSecretSettingFilter`, `TestExportFullRoundTrip`, `TestImportFullDryRunInvalidRowsAndConflicts` (counts, invalid-row reasons, conflicts, rejected inputs change nothing); e2e `full-export.spec.js`. go 24 packages, npm 89/89, cargo --lib 18, e2e green.

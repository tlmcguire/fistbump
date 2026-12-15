# 36. Tracker CSV import

**Wave:** 2 · **Phase:** I — Tracker & Applications · **Effort:** M · **Status:** Done (Wave 4, branch `feat/wave4-tracker-crm`)
**Depends on:** nothing. Mirrors the existing CSV export (`appExportCSV`).

## Goal
Bring an existing application list in: users with spreadsheets or exports from other tools can import rows into the tracker with a review step, instead of re-entering everything by hand.

## Current state (verified 2026-12-13)
- `GET /v1/applications/export?format=csv` exists (comma format documented in api.md).
- No import route or UI; the tracker is create-only per job.
- Applications require a `job_id`; imported rows have no job yet.

## Scope
In:
- `POST /v1/applications/import` accepting CSV (and a JSON array variant) with columns: company, title, status, date_applied, next_step_date, notes, listing_url.
- Import creates a job stub per row (source `import`, minimal fields) plus its application — respecting the one-application-per-job rule by deduping on (company, title, listing_url).
- A review step: parse → preview table with per-row validity (ok / duplicate / invalid + reason) → user confirms → commit in one transaction.
- Renderer: "Import CSV" in Tracker with file pick (dialog plugin), preview, and commit.
Out:
- Matching imports to existing saved jobs by fuzzy company/title (exact URL dedupe only; fuzzy merge is a later idea).
- XLSX parsing (CSV only; users can export xlsx→csv).

## Design
- Parse with encoding/csv, header-name tolerant (case/space insensitive), max 2,000 rows, max 1 MB body (reuse `maxFetchBody` patterns).
- Status values map to the five stages; unknown status → row invalid with a clear reason, or default to `Saved` with a warning flag (choose default-with-warning; document it).
- Duplicates (same listing_url or same company+title+date) are reported and skipped unless the user ticks "import anyway".
- Everything commits or nothing does (one transaction), matching bulk-route behavior.

## Phases & tasks

### Phase 1 — Backend
- [x] Parse + validate + dedupe; preview endpoint or dry-run mode; commit route.
- [x] Unit tests: headers, bad dates, unknown status, duplicates, oversize.

### Phase 2 — Renderer
- [x] Import dialog: file pick, preview table with per-row status, confirm; result summary ("42 imported, 3 duplicates skipped").

### Phase 3 — Docs & tests
- [x] api.md import section; user guide; e2e: export → re-import into a fresh database → rows match.

## API / schema changes
- `POST /v1/applications/import` (with `dry_run` option). Jobs gain source value `import`. No schema change.

## Acceptance criteria
- [x] A CSV exported by Fistbump re-imports into a fresh database with matching rows (round-trip e2e).
- [x] Invalid rows are reported with reasons and never partially committed.
- [x] Duplicates are detected and skipped by default.
- [x] Import of 2,000 rows completes in reasonable time and shows a summary.
- [x] `go test ./...` and e2e pass.

## Risks & notes
- Encoding surprises (Excel CSV with BOM, semicolon separators): detect and normalize, report in the preview.
- Never auto-link imported rows to existing jobs without user action.
**Deviation:** imported job stubs use source `manual` rather than a new `import` value. The jobs table's source CHECK constraint cannot be extended without a table rebuild, and foreign keys are enforced during migrations, so a rebuild would cascade-delete dependent rows; nothing reads the source of a stub, so the deviation is invisible in the product.

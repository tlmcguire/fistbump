# 84. Source attribution analytics

**Wave:** unsequenced (Brainstorm round 4) · **Phase:** — · **Effort:** S · **Status:** Built on branch `feat/source-attribution`
**Depends on:** nothing hard. It extends item 37's stats response and Tracker charts (response definition, `by_role`).

## Goal
Show which sources produce the best-fit jobs and the applications that get replies, so effort goes where it pays. Deterministic arithmetic over the person's own jobs and applications; no model, no network, no migration. Honest about small samples.

## Current state (verified 2026-12-20)
- `jobs.source` holds the connector (`greenhouse`, `lever`, `ashby`, the other ATS families, the feed names, `community`) or `pasted`/`manual`; `connector_source` can override it and the store already reads `COALESCE(connector_source, source)`. Catalog jobs are stored as `pasted` on board `catalog`.
- `GET /v1/applications/stats` already carries `timeline`, `by_role`, `time_to_response`; `reachedInterviewingOrOffered` defines a response.
- `analyze.Run` is set matching over the skill lists; the stats endpoint already runs it for every tracked job, and search ranking runs it per result, so running it over every saved job is cheap.

## Scope
In: a `by_source` list on the stats response; a "Where your jobs come from" block in the Tracker charts card (bars plus a table fallback); es/fr/de strings; docs and tests.
Out: per-board or per-company breakdowns (board names stay out of the response), any change to how jobs are stored, attribution for jobs that were edited to another source.

## Design
- Family grouping is a pure function of `(source, board)`: board `catalog` first, then the nine ATS families by name, the five feeds into `feeds`, `community`, `pasted`/`manual`/empty into `pasted`, anything else `other`.
- Per family: `jobs` saved (not trashed), `avg_fit` over saved jobs that list at least one required technical skill (a job with none would score a meaningless 100%), `applied` (status past Saved or a date applied), `responded` (same test as the timeline), `response_rate`, `offers`, `small_sample` (under 5 applied). `avg_fit` is null with no resume.
- Applications keep counting after their job is trashed, so the job query reads trashed rows too.
- The plain-language line appears only when a source has at least 10 applications and a reply rate at least 15 points above every other source pooled (which need 5 applications to compare against). Otherwise the block shows numbers only.
- Bars show the reply rate; the label carries the counts, and a small sample is drawn fainter and labelled.

## Phases & tasks
- [x] Backend: `applications_sources.go`, `store.AllJobsForSources`, `by_source` on the stats response; Go tests (grouping, small samples, no-source jobs, response detection, endpoint).
- [x] Renderer: `sourceBlock`/`sourceTable` in `tracker.js`, CSS, es/fr/de strings.
- [x] Docs and e2e: `docs/api.md`, `e2e/source-attribution.spec.js`.

## API / schema changes
- `GET /v1/applications/stats` gains `by_source` (see `docs/api.md`). No new route, so no bridge, `api.js`, `routes.rs` or harness edit. No migration.

## Acceptance criteria
- [x] Each family's figures match hand-computed fixtures, including trashed jobs, never-sent applications and jobs with no source.
- [x] Small samples are labelled; the "leads" sentence needs 10 applications and a clear gap.
- [x] No board name appears in the response or page.
- [x] `go test ./...`, `npm test` and the Playwright suite pass.

## Risks & notes
- Attribution is only as good as the stored source: a job re-saved from another source keeps its first one.
- Reply rates on a handful of applications are noise; the label and the 10-application threshold are the guardrails.

## Merge notes
Migrations used: none. Shared files edited: `backend/internal/api/applications_extra.go` (one struct field and one assignment in `appStats`), `app/renderer/views/tracker/tracker.js` (new functions above `drawCharts` plus two lines in it), `app/renderer/styles/v3.css`, the three locale files, `docs/api.md` (the stats row and one paragraph), and the backlog bullet in `docs/planned-features.md`. Depends on no open PR; PRs #128 (by_resume), #140 (by_speed) and #133 (goal) touch the same stats struct and `drawCharts`, so expect trivial adjacent-line conflicts there.

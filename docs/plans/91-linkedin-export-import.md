# 91. LinkedIn data-export import

**Wave:** unsequenced (from the "Platform & power users" backlog) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/linkedin-import`
**Depends on:** nothing hard. It builds on the shipped tracker CSV import ([36](36-tracker-csv-import.md), `POST /v1/applications/import`) and the resume import apply path. Related: the open `.ics` import PR (#142) adds a similar drop-and-preview flow; this item does not depend on it.

## Goal
Let a person bring their own LinkedIn data in: the zip LinkedIn emails from Settings, Data privacy, "Get a copy of your data". Their job applications land in the tracker as Applied, and their positions, education and skills are offered to the master resume. Everything is parsed on this computer, the person confirms every import after a preview, and nothing is uploaded or overwritten.

## Current state (verified 2026-12-21)
- `POST /v1/applications/import` (`backend/internal/api/applications_import.go`) parses a CSV, previews with `dry_run`, and commits in one transaction; imported jobs are stubs with source `manual`.
- `POST /v1/resume/import` + `/apply` build and merge a draft of the master resume; `applyImportedEducation` merges by school and degree.
- `resumeparse` reads docx/odt zips with `archive/zip` and a per-entry read cap, but nothing checks declared against actual sizes across a whole archive.

## Scope
In:
- `backend/internal/linkedin`: safe zip reader, forgiving CSV reader, parsers for Job Applications, Positions, Education and Skills.
- `POST /v1/import/linkedin/preview` and `/apply` (stateless: apply re-parses the same upload and writes only the ticked sections).
- One dialog, "Import from LinkedIn", opened from the Tracker toolbar and the Resume view; per-section checkboxes, grouped preview, result summary.
Out:
- `Profile.csv` (name, email, phone, address, headline are never read), `Connections.csv`, `Messages.csv`, `Saved Jobs.csv` and everything else in the archive. Saved Jobs could become Saved-status applications later.
- Row-level selection (sections only), merging into existing entries, and any network call.

## Design
- **Zip safety.** The upload is capped at 25 MiB. Only `.csv` entries are read. Before inflating anything the declared sizes are checked (1,000 entries, 8 MiB per CSV, 40 MiB of CSV in all); a path with `..`, a leading `/`, a backslash or a NUL refuses the whole archive; while reading, at most the declared size plus one byte is inflated, so an entry that inflates past its declared size is refused. Nothing is extracted to disk.
- **CSV.** BOM stripped, UTF-16 with a BOM decoded, invalid bytes replaced, lazy quotes, quoted commas and newlines, short rows padded, blank rows dropped, and up to ten explanatory lines above the header skipped. 5,000 rows a file.
- **Recognition.** By file name first (`Job Applications`, `Positions`, `Education`, `Skills`, `Profile`), then by columns, so a renamed file still imports. A second file of a kind that was already read is ignored. A missing file or column is a note in the preview, never an error.
- **Dedupe (never overwrite).** Applications: same listing URL, or same company and normalized title as any saved job; a repeat of company, title and date inside the file also counts. Positions: same company and title with the same start month, or either start missing. Education: the master resume's `SameEducationDegree`. Skills: case-insensitive against the profile's and every role's skills; the 200-item list cap is respected. Apply only creates rows; no existing row is updated.
- **Mapping.** Applications become a job (source `manual`) plus an application with status `Applied` and the application date. A job URL is kept only when it starts with `http://` or `https://`. Positions with no finish date and a start date are current; no dates at all marks the entry date-unknown. `Degree Name` such as "Bachelor of Science, Computer Science" splits at its first comma into level and discipline. `Activities` and `Notes` go to education details.
- **Dates.** `Jan 2022`, `January 2022`, `2022-01-05`, `01/05/2022` (month first, day first only when the first number is above 12), `1/5/22`, `Mar 4, 2021`, `4 Mar 2021`, `2022-03`, `2022`. A year or month alone widens to the first of the period. An unreadable application date imports the row without a date and warns; impossible dates (`02/30/2022`) are unreadable.

## Privacy notes
- The zip is read in memory by the local backend. The renderer sends it over the existing local channel (bridge to the Rust shell to `127.0.0.1`); no external host is contacted.
- Contact email and phone columns are never read. The screening-answers column is kept in the application's notes after email addresses and phone numbers are replaced with `[removed]`, capped at 1,500 characters; the resume file name is kept.
- The preview response lists company, title and dates only. `Profile.csv` content is never parsed past its header.
- Fixtures in the tests are invented; no real export was used.

## Assumed column names
Matched after lowercasing and removing spaces and punctuation. **These are assumptions from published descriptions of the export and could not be checked against a real export**; LinkedIn changes them. Aliases in `backend/internal/linkedin/parse.go`.
- Job Applications.csv: `Application Date`, `Contact Email`, `Contact Phone Number` (never read), `Company Name`, `Job Title`, `Job Url`, `Resume Name`, `Question And Answers`.
- Positions.csv: `Company Name`, `Title`, `Description`, `Location`, `Started On`, `Finished On`.
- Education.csv: `School Name`, `Start Date`, `End Date`, `Notes`, `Degree Name`, `Activities`.
- Skills.csv: `Name`.

## Phases & tasks
- [x] `linkedin` package with synthetic-fixture tests (BOM, quotes, newlines, missing columns, three date styles, duplicates, hostile zips).
- [x] Preview and apply routes with API tests; `docs/api.md`.
- [x] Four channel files: `tauri-bridge.js`, `api.js`, `src-tauri/src/routes.rs`, `e2e/harness.js`.
- [x] Dialog, Tracker and Resume entries, es/fr/de strings, e2e spec with a zip built in the test.

## Acceptance criteria
- [x] A zip with the four files previews with counts of new, duplicate and skipped rows and the reasons, and writes nothing.
- [x] Only the ticked sections are written; applying twice adds nothing the second time.
- [x] No contact email or phone reaches the preview, the notes or the database.
- [x] Path traversal, oversize and under-declared archives are refused with a message and write nothing.

## Merge notes
- **Migration:** none.
- **Shared files edited:** `app/renderer/js/tauri-bridge.js`, `app/renderer/js/api.js`, `src-tauri/src/routes.rs`, `e2e/harness.js` (one block each, lines added only), `backend/internal/api/server.go` (two route lines), `app/renderer/index.html` (one script tag), `app/renderer/styles/v3.css` (appended), the three locale files (a block at the top of each map, so it does not collide with appends at the end), `app/renderer/views/tracker/tracker.js` (one button) and `app/renderer/views/resume-builder/resume-builder.js` (one button and a handler).
- **Related PRs:** #142 (.ics import) has a similar drop-and-preview flow; this item shares no code with it and does not depend on it.

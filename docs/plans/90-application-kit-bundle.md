# 90. Application kit bundle

**Wave:** unsequenced (Automation extensions backlog) · **Phase:** — · **Effort:** S · **Status:** Built on branch `feat/application-kit`
**Depends on:** nothing hard. Builds on the shipped Tracker activity log (34), application drafts (35), tailored resumes and the PDF export pipeline.

## Goal
One click produces everything for an application in one place: the resume that was used, the cover letter, a snapshot of the posting that survives the listing being taken down, and the notes with their history. Local-first: built from data already stored, no model call, no network, nothing outside the person's own data.

## Current state (verified 2026-12-21)
- `POST /v1/tailored-resumes/{id}/packet` already zips PDF, DOCX, listing and drafts for a *tailored resume*, but needs one, and carries no notes or stage history. The kit is per *application*, so it works for a base-resume application too.
- Applications carry `tailored_resume_id`, `base_resume_id` and `notes`; the activity log (`application_events`) holds stage moves and dates.
- Downloads go through the desktop shell's save dialog (`save_export` in `src-tauri/src/commands.rs`); file names come from `fileName` and `contentDisposition` in `backend/internal/api/export.go`.

## Scope
In:
- `GET /v1/applications/{id}/kit` returns a ZIP built in memory with `archive/zip`.
- Contents, inside one top-level folder named from the company and role (sanitized with `fileName`): `resume.pdf`, `resume.txt`, `cover-letter.txt`, `posting.txt`, `notes.md`, `README.txt`.
- "Download application kit" on the job page (More actions) and as a Tracker row button, each with a status line; an `kit_exported` entry in the activity log.
Out:
- DOCX or Markdown resumes (PR #116 covers those formats; the kit can adopt them later).
- Generating anything: a missing cover letter is listed, not written.
- Writing a loose folder: the shell saves one ZIP through the normal save dialog.

## Design
- Resume choice: the linked tailored resume; else the linked base resume version; else the master resume rendered to Markdown. `resume.pdf` uses the classic style; if the renderer fails the kit still ships `resume.txt` and the README says so.
- Cover letter: the newest `cover_letter` draft for the job. Drafts have no accepted flag, so "accepted" means saved.
- `posting.txt`: title, company, URL, location, the capture date (the job's `created_at`, so the file is deterministic), then `raw_text` (falling back to `description`).
- `notes.md`: stage, applied and next-step dates, the notes text, then the activity log, oldest first.
- Safety: every entry name is checked (no `..`, absolute, backslash, drive or control characters); hostile company names fall through `fileName`. The fixed order and fixed 1980 timestamps make equal data give equal bytes. Total uncompressed size is capped at 8 MB (`422` beyond). Only the five stored parts are read, so settings, tokens and keys cannot appear.
- The log entry is written when the kit is built, before the desktop save dialog, so cancelling the dialog still leaves the entry. The log records "a kit was made", not "a file was saved".

## Phases & tasks
- [x] Go builder, handler and tests (all parts, parts missing, hostile names, size cap, readable by `archive/zip`, no secrets, determinism).
- [x] Channel edits: `tauri-bridge.js`, `api.js`, `commands.rs` (the save path; `routes.rs` needs none because exports save through the shell, like the tailored packet), `e2e/harness.js` (method list plus a handler that saves under the data folder).
- [x] UI on the job page and Tracker row; es/fr/de strings.
- [x] e2e spec, `docs/api.md`, this plan, backlog note.

## API / schema changes
- New route `GET /v1/applications/{id}/kit`; new event kind `kit_exported`. No migration.

## Acceptance criteria
- [x] One click saves a ZIP with the parts above; missing parts are named in the README.
- [x] No network or model call; no secrets in the archive.
- [x] Unknown application is `404`; response carries `Content-Disposition` and `nosniff`.

## Merge notes
- Migration: none.
- Shared files edited (add-only lines): `backend/internal/api/server.go` (one route), `app/renderer/js/api.js` (`exportKit` in the applications list), `app/renderer/js/tauri-bridge.js`, `e2e/harness.js` (method list and a handler), `src-tauri/src/commands.rs`, `app/renderer/js/locales/{es,fr,de}.js` (appended keys), `docs/api.md`, `docs/planned-features.md` (the backlog bullet only; the Merge order section is untouched).
- Relates to: #148 and #134 (routes next to this one in the same files), #116 (Markdown/HTML export; the kit could adopt it).

# 95. Rejection-reason taxonomy

**Wave:** unsequenced (Personal intelligence) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/rejection-reasons`
**Depends on:** the shipped Tracker, its activity log ([34](34-application-activity-log.md)) and response-rate analytics ([37](37-response-rate-analytics.md)). Uses migration **044**.

## Goal
Let a person say why an application stopped, in a fixed, structured way, and show them what blocks them: location, compensation, role fit, timing and so on. Own data only: counts of the person's own applications, computed locally, no model call, nothing leaves the computer. Saying why is always optional.

## Current state (verified 2026-12-21)
- The Tracker has the stage `Rejected` (`STAGES` in `app/renderer/views/tracker/tracker.js`), set from the stage select, which saves with one `PUT /v1/applications/{id}`; bulk moves use `POST /v1/applications/bulk-status`.
- Nothing records why. The activity log (`application_events`) records the stage move only.
- `GET /v1/applications/stats` (`applications_extra.go`, `applications_timeline.go`) already reads every application and the whole event log in one pass, and `reachedInterviewingOrOffered` already reads stages out of the log.

## Scope
In:
- A fixed taxonomy with stable ids: `no_response` (ghosted), `position_filled`, `not_enough_experience`, `overqualified`, `skills_mismatch`, `location_or_work_mode`, `compensation`, `timing_or_headcount`, `culture_or_fit`, `withdrew`, `other`, `unknown`; an optional free-text note.
- Two columns on `applications`, validation, clearing on leaving Rejected, an activity-log entry for each change.
- `by_rejection_reason` in the stats, with the stage the application had reached.
- A "What happened?" picker offered when an application is moved to Rejected, editable later, and a "Why applications stop" block in the Tracker analytics.
Out:
- Any required prompt, any nag, any reminder to fill reasons in. Dismissing is remembered.
- Guessing a reason from the posting, an email or a model. Reasons are the person's word only.
- Cross-person or market comparison ("people are usually rejected for…"). Own data only.
- Reading the rejection from an email, and a per-reason table of advice.

## Design
- **Storage.** `rejection_reason TEXT` (CHECK against the taxonomy, NULL otherwise) and `rejection_note TEXT` (CHECK length ≤ 1000), added by `044_rejection_reasons.sql`. The CHECK is a second line of defence; the API validates first and answers `422`. 044 is also registered in `columnMigrations` so a database whose `user_version` another build moved past it still gets the columns.
- **API.** Both fields ride on `PUT /v1/applications/{id}` and are accepted only while the resulting status is `Rejected`. Leaving Rejected (by `PUT` or bulk) clears both in the same transaction and logs `rejection_reason` / `(cleared)`. A whole-row write-back that changes the stage is not an error; the values are dropped. Notes are trimmed, blank means NULL, and the note's text is never copied into the activity log.
- **Stats.** Over the currently Rejected applications: reasons by count (most common first), each with its share and its own "stopped after" split, plus the overall split. `unknown` covers explicit "I don't know" and Rejected with no reason. "Stopped after" is the furthest of Applied / Interviewing / Offered in the log before the last move into Rejected: `after_applying`, `after_interview`, `after_offer`; `unknown` when the log does not say (imports already Rejected, rejected from Saved, no log).
- **Honesty about small samples.** The block names a leading reason in one sentence only with at least 10 rejections, when that reason holds at least 35% of them and beats the runner-up by at least two applications; "I don't know" and "Other" never lead. With fewer than 10 it says how few there are and that the bars are counts, not a trend. Bars show share of all rejections, never scaled to the biggest bar.
- **UI.** New file `app/renderer/views/tracker/rejection.js` (loaded before `tracker.js`) owns the picker, the chip and the block. `tracker.js` gets small hooks: the chip beside the stage select, the picker rows under a row, one call after a stage change, a container under the charts, and `refreshStats`. The picker is a `fieldset` of radios plus a note box, opened under the row when a stage moves to Rejected (focus is not moved), by the chip afterwards (focus goes to the options), closed by Save, Not now, Clear or Escape. "Not now" is remembered per application in local storage and forgotten when the application leaves Rejected. The block has a "View as table" fallback; bars are decorative and every figure is text.
- **Language.** All strings are the English text with es/fr/de entries, the same keys in each.

## Phases & tasks

### Phase 1 — Backend
- [x] Migration 044, `store.RejectionReasons`, columns read and written, clearing on leaving Rejected (single and bulk), activity-log kind `rejection_reason`.
- [x] `checkRejection` in the update handler; `by_rejection_reason` in the stats.
- [x] Go tests: validation (422s), round trip, clearing and its log entries, bulk clearing, stats counts including `unknown` and the stage split, the stage walk, migration on an existing database, repair of a skipped version.

### Phase 2 — Renderer
- [x] Picker, chip, analytics block, table fallback, activity-log label.
- [x] es/fr/de strings.
- [x] Node tests for the one-sentence rule and the taxonomy matching the backend.

### Phase 3 — Docs & e2e
- [x] `docs/api.md`, `docs/schema.md`, this plan, the backlog note.
- [x] `e2e/rejection-reasons.spec.js`.

## API / schema changes
- `applications.rejection_reason`, `applications.rejection_note` (migration 044).
- `PUT /v1/applications/{id}` accepts them while Rejected; `GET` list/get return them.
- `GET /v1/applications/stats` gains `by_rejection_reason`.
- Activity-log kind `rejection_reason`.
- No new IPC channel: the renderer uses `applications.update` and `applications.stats`, which already exist in `tauri-bridge.js`, `api.js`, `routes.rs` and `e2e/harness.js`.

## Acceptance criteria
- [x] An application can be moved to Rejected with no reason, and nothing blocks or repeats the offer after "Not now".
- [x] An invalid reason, or a reason on an application that is not Rejected, is a `422`; leaving Rejected clears both fields and logs it.
- [x] Stats count Rejected applications with no reason as `unknown` and report the stage reached when the log shows it.
- [x] Fewer than 10 rejections never produces a "most common reason" sentence.
- [x] Migration 044 upgrades a database that already has applications and leaves their data alone.
- [x] `go test ./...`, `npm test` and the Playwright suite pass.

## Risks & notes
- Small numbers invite over-reading, so the block says how few there are and keeps the insight line behind a floor.
- Imported applications that arrived already Rejected have no log, so their "stopped after" is `unknown`. That is shown, not guessed.
- A rejected application the person moves back to Applied and rejects again keeps the furthest stage it had reached, which is the honest reading of "what got me that far".

## Merge notes
This item uses **migration 044**, so it must merge after the pull requests that hold migrations 039 to 043: #104 and #109 both hold 039, #112 holds 040, #115 holds 041, #130 holds 042 and #132 holds 043. Another session reserves 045. The migration files do not conflict by name, but the numbers must land in order so no database sees a version gap that a later PR then fills. `tracker.js` is also edited by open PRs #128, #135, #140, #146 and #148; this change keeps its edits there to a few small hook lines, so expect trivial conflicts only. The "Merge order" section of `docs/planned-features.md` is left to the session that maintains it.

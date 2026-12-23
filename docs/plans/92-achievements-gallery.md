# 92. Achievements gallery

**Wave:** unsequenced (promoted from Brainstorm round 3) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/achievements-gallery`
**Depends on:** nothing. It reads data that exists on `main` (saved searches, tailored resumes, drafts, applications and the application activity log) and reuses the shipped Pico art and milestone toast.

## Goal
Make progress feel permanent. The transient Pico milestone toasts say a thing once and are gone; a durable gallery keeps a collection of what has been earned, with its date, and shows what is still ahead as a quiet outline with how to earn it. Local, calm and opt-in in feel: no leaderboards, no streak pressure, no guilt for what is locked, nothing leaves the machine.

## Current state (verified 2026-12-21)
- `UI.milestone(id, {pose, title, text})` in `app/renderer/js/ui.js` shows one toast per id, remembered in local storage; `UI.moment(key)` mapped the Home journey steps to texts held in `ui.js`; `api.js` fired three of them (Applied, Interviewing, Offered) when an application changed status. Two more first-time toasts (`first-import`, `first-draft`) live in their views.
- Pico art: `app/renderer/views/graphics/mascots`, including `fun-screen/06-achievement.png`.
- `GET /v1/applications/stats` and `application_events` hold stage moves with timestamps; `tailored_resumes`, `saved_searches` and `application_drafts` carry `created_at`.
- `knownSettings` (`backend/internal/store/settings.go`) takes small string-list settings without a migration.

## Scope
In:
- One catalog in Go (`backend/internal/achievements`): id, title, description, art, rule. Eleven entries: first saved search, first tailored resume, first cover letter, first PDF export, first application sent, 10th and 25th application, five applications in one week, first follow-up message, first interview, first offer.
- `GET /v1/achievements` returning `[{id, title, description, art, earned_at|null, progress?}]`, computed from existing data on every call; the earned date is the earliest the data supports.
- An Achievements section in Settings (`#/jobs/settings/achievements`, also a command-palette entry): a grid of badges as an accessible list, earned in full colour with the date, locked as quiet outlines with how to earn them and a progress line ("7 of 10 applications").
- The toast path reads the same list, so toast and gallery cannot disagree.
Out:
- Leaderboards, streaks, points, levels, sharing, any server or relay involvement.
- An achievement for an interview reflection (no such data on `main` yet) or anything needing an unmerged PR; the catalog is one list, so a later item adds a row and a rule.
- Persisting earned dates: they are recomputed, so deleting applications can lower what is earned. Accepted: it keeps the list deterministic and avoids a migration.

## Design
- **Rules** are pure functions over a `Facts` struct (`achievements.go`); `store.AchievementFacts` gathers the facts with a few `MIN(created_at)` queries and one pass over applications and their events. Tests drive the rules with plain structs, so every boundary is cheap to check.
- **Sent time** of an application: its first move to Applied (or Interviewing or Offered, if Applied was skipped) in the activity log, or the row's `date_applied` if that is earlier; rows older than the log fall back to their status and timestamps. Saved-then-Rejected is not "sent".
- **Counting rules** (`10th`, `25th`) use the sorted sent times, so the earned date is the day the nth was sent regardless of row order. **Five in a week** is a sliding seven-day window, earned at the fifth; progress shows the best week so far.
- **Seen marker.** The setting `achievements.seen` (a string list) holds the ids whose toast already showed, plus `_init`. The first check (shortly after launch) writes `_init` and every id already earned and shows nothing: that is the silent backfill. Later checks toast the first unseen earned id (one toast, even if several arrived together; the rest are in the gallery) and record all of them. If another milestone toast is on screen, the check waits for the next one rather than stacking.
- **When it checks.** `api.js` wraps the calls that can earn something (saved search create, tailored create, draft create, application update, bulk status, CSV import) and asks `Achievements.soon()` to look once, 1.2 s later, so a burst of changes is one look.
- **Journey toasts.** `UI.moment` keeps only the first two Home steps (resume ready, a job to aim at). The Tailored, Application sent, An interview and An offer moments moved into the catalog, so those toasts and the gallery are one source.
- **Look.** Earned badges: full-colour Pico art on `--paper-2` with a `--mark` ring and the date. Locked: transparent with a thin outline, greyed art at low opacity, the "Not yet earned" text and the how-to line. State is always in text, never colour alone; the art is decorative (`alt=""`) and the list item's text is the alternative. No animation is added, so reduced motion has nothing to turn off; the toast keeps the existing motion rules. Forced-colors gets outlines.
- **i18n.** The catalog's English title and description are the translation keys (the page is translated as it is drawn); es, fr and de carry all of them plus the gallery strings. `app/tests/achievements.test.js` fails if a catalog string is missing from a language.

## Phases & tasks

### Phase 1: Backend
- [x] `achievements` package with the catalog and rules; `store.AchievementFacts`; `GET /v1/achievements`; the `achievements.seen` setting.
- [x] Go tests: nothing earned, each rule at its boundary (9 and 10 applications, a week and a week plus an hour), earliest date wins, row order does not matter, deterministic catalog order, art exists on disk, fallbacks for imported and older rows, API round trip.

### Phase 2: Renderer
- [x] Settings section, nav link, command-palette entry, gallery drawing, toast path, `api.js` hooks, styles for all themes (contrast checked at 4.5:1 or better in all 24 theme options, night and day).

### Phase 3: Docs & tests
- [x] `docs/api.md` route and setting; es/fr/de strings; e2e spec (empty state, earned state with date, silent backfill then one toast that does not repeat after a reload).

## API / schema changes
- New route `GET /v1/achievements`; new setting `achievements.seen`. **No migration.** Channel `achievements:list` in `tauri-bridge.js`, `api.js`, `src-tauri/src/routes.rs` and `e2e/harness.js` (both its channel table and its method list).

## Acceptance criteria
- [x] A new person sees every badge locked, each with how to earn it; counting badges show "0 of N" progress.
- [x] Earned badges show the earliest date the data supports, not today's.
- [x] Opening the app with old data produces no toasts; a newly earned milestone produces exactly one, and it never repeats.
- [x] Toast text and gallery text come from the same catalog.
- [x] List semantics and text alternatives; readable in every theme in night and day; no motion added.

## Merge notes
- **Migration:** none (a setting holds the seen marker).
- **Shared files edited:** `app/renderer/js/tauri-bridge.js`, `app/renderer/js/api.js`, `src-tauri/src/routes.rs`, `e2e/harness.js` (one channel line each, plus the harness method list); also `app/renderer/index.html` (a Settings section, nav link, script tag), `app/renderer/views/settings/settings.js` (a category), `app/renderer/js/commands.js` (one command), `app/renderer/js/ui.js` (four journey moments removed), `app/renderer/styles/v3.css` (appended), the three locale files (appended), `docs/api.md`.
- **Relates to:** #133 (goal and streak card) and #149 (Home card registry). Neither is needed. A Home "latest achievement" card would register with #149's registry as a card whose data is `Achievements`' list filtered to the newest `earned_at`; `window.Achievements` already exposes the list through `FistBumpAPI.achievements.list()`. It should link to `App.openSettings("achievements")` and stay out of #133's streak card, since a streak is the pressure this gallery avoids.
- Conflicts to expect: the locale files, `v3.css`, `api.js` and `index.html` are appended or edited near their ends or Settings nav; resolve by keeping both sides.

## Risks & notes
- Deleting an application or draft can lower what is earned; the seen marker means a toast never repeats even if a badge is lost and regained.
- The gallery only counts what is stored locally; data moved in by CSV import counts through `date_applied` and the activity log.

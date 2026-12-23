# 97. Weekly reflection digest

**Wave:** unsequenced · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/weekly-digest`
**Depends on:** nothing hard. It reads the application activity log (item 35), the stats timeline definitions (item 37), saved-search run history (items 14 and 18) and the existing scheduler. Combines two backlog bullets: "Weekly reflection card" and "Scheduled local digest".

## Goal
A calm, local look back at the week: applications sent, responses, interviews, offers, new matches from saved searches, tailored resumes and follow-up drafts, set beside the previous week and a four-week average. One card per week, stored as a printable web page and a spreadsheet in the data folder. Opt-in, no notification bombardment, nothing leaves the machine.

## Current state (verified 2026-12-21)
- `GET /v1/applications/stats` and `applications_timeline.go` bucket by Monday-start UTC weeks; "responded" means the application reached Interviewing or Offered (current status or a logged move).
- `saved_search_runs` keeps `new_count` per finished run (history capped per search); `RunSavedSearchSchedules` ticks once a minute inside the desktop-owned core.
- `application_events` logs status moves; `application_drafts` has `follow_up` drafts; `tailored_resumes` has `created_at`.
- Notifications: item 15 raises OS notices from the event bus in `desktop.js` behind per-kind prefs.

## Scope
In: the Go builder, `GET /v1/digest`, `POST /v1/digest/generate`, files under `digests/` (newest 26), settings `digest.enabled` and `digest.language`, a Settings "Weekly review" section, localised HTML/CSV labels, a content-free `weekly_digest` event, an opt-in notice.
Out: new tables or a migration; backfilling old weeks automatically; email or any outbound delivery; a Home card (item 86's registry is separate); scoring or goals (the digest describes, it does not grade).

## Design
- **Week and counts.** `2026-W51` ISO labels, Monday 00:00 UTC to the next Monday. Applied and responses follow the timeline's cohort definition; interviews and offers count applications that moved into the stage that week. New matches sum error-free saved-search runs finished that week. Applications include archived ones.
- **Comparison.** `change` is current minus previous (an integer), so a zero previous week never divides. `average_4_weeks` is the mean of the four prior weeks.
- **Momentum.** `quiet`, `fresh`, `lighter`, `steady`, `up`, chosen from effort (everything but new matches). Wording is fixed per language, never red, never "you failed"; a lighter week reads as rest.
- **Files.** Written atomically (temp file and rename, mode 0600) as `digests/YYYY-Www.html` and `.csv`; the name comes from the validated label. The HTML is one page with inline CSS, no scripts and no remote assets, escaped through `html/template`, with a print stylesheet. The CSV reuses `safeCSVCell`; counts are plain numbers.
- **Automatic.** The existing scheduler loop calls `maybeAutoDigest` on each tick, throttled to once an hour: only when `digest.enabled` is `on` and the last closed week has no file. So the first launch after a week closes writes it, and an idle app does nothing new. No backfill.
- **Language.** Generated files use `digest.language` (the app keeps it equal to the interface language while the switch is on); the Settings card and the buttons ask for the current language explicitly.
- **Event.** A newly written digest publishes `weekly_digest` with only the week label. `desktop.js` shows one OS notice behind the new `notifyWeeklyDigest` pref (off by default); the key is the week, so it is said once. Routing work (#138, #118) can adopt the kind later. It is deliberately not on the webhook whitelist.
- **UI.** Settings → Data and privacy → "Weekly review": opt-in switch, notice switch, week picker, the card, "Save this week", "Open HTML", "Download CSV". Strings in es/fr/de with identical keys.

## Acceptance criteria
- [x] The builder is deterministic for a given week; week boundaries, an empty week, a zero previous week, the comparison and the average are tested.
- [x] Files are written and pruned to 26 weeks; HTML escapes hostile names and carries no script or remote asset; CSV guards formulas.
- [x] Off by default; turning it on writes the last closed week once; nothing else runs.
- [x] `docs/api.md` documents the routes, settings and event; the four channel files carry the new channels; es/fr/de are complete.
- [x] An e2e spec covers the card, the switch, saving, the files' safety and the CSV download.

## Risks & notes
- "Open HTML" opens a blob page; where the desktop shell refuses `window.open`, the page is saved as a file instead. Not verified in a packaged Tauri build.
- Saved-search run history is capped per search, so weeks older than a dozen runs may undercount new matches.
- "Follow-ups" are follow-up email drafts written, since Fistbump does not know what was actually sent.

## Merge notes
- Migration: none (files plus two settings keys).
- Shared files edited: `backend/internal/api/server.go` (two routes, two struct fields), `saved_search_schedule.go` (one call in the scheduler loop), `store/settings.go` (two keys), `docs/api.md`, `app/renderer/js/tauri-bridge.js`, `api.js`, `prefs.js`, `desktop.js`, `app/renderer/index.html` (one Settings section), `views/settings/settings.js`, `styles/v3.css`, the es/fr/de locale files, `src-tauri/src/routes.rs`, `e2e/harness.js`, and the two backlog bullets in `docs/planned-features.md`.
- Relates to #138 (notification routing) and #118 (quiet hours and digest batching): `weekly_digest` is a ready-made event kind for them. Relates to #149 (Home card registry): no Home edit here. It is independent of all three.

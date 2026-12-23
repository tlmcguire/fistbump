# 71. Theme auto-scheduling

**Wave:** unsequenced (promoted from the round-4 brainstorm backlog) · **Phase:** — · **Effort:** S · **Status:** Built on branch `feat/theme-schedule`
**Depends on:** nothing — it builds on the 23 themes, the Day/Night/Darker mode and the view-transition helper already in the renderer.

## Goal
Switch themes on their own by time of day: a **day theme** and a **night theme**, changed at set times or with the computer's light and dark appearance, on top of the 23 manual themes. Calm and local: no network, no backend, no motion beyond one slow fade (none under Reduce motion).

## Current state (verified 2026-12-19)
- `app/renderer/js/prefs.js` keeps preferences in local storage, validated against `DEFAULTS`/`ALLOWED`, and applies them before first paint: `theme` (11 styles, `auto-season`, 12 months) sets `html[data-theme]`; `mode` (`night | darker | day | system`) sets the `day`/`darker` classes; `system` follows `prefers-color-scheme` live.
- Settings > Appearance draws the theme select as a swatch gallery and the look settings as segmented rows (`segRow` in `views/settings/settings.js`).
- `UI.transition(update, type)` (`js/ui.js`) runs a view transition and calls `update()` directly when motion is off or the page is hidden.
- `auto-season` resolves the month at apply time, but nothing re-applies on a clock: no time-based scheduling existed.

## Scope
In:
- Preferences `themeSchedule` (`off | times | system`), `dayTheme`, `nightTheme` (any theme value, `auto-season` included), `dayStart`/`nightStart` (`HH:MM`, local, validated by shape) and `scheduleAppearance` (also switch Day and Night).
- A pure time module, `js/theme-schedule.js`: `isDay`, `nextBoundary`, `period`, `delayUntilNext`, with spans that cross midnight either way.
- Live switching without a reload: a timer armed for just past the next boundary (capped at 15 minutes), plus re-checks on `focus`, `pageshow`, `visibilitychange` and the system appearance changing — so sleep, wake and clock changes catch up.
- A manual theme pick (`Prefs.set("theme", …)` from anywhere) turns the schedule off; listeners get `("themeSchedule", "off", "manual-theme")` and Settings says why.
- Settings > Appearance: a "Theme schedule" row (Off / Set times / Match system), day and night theme pickers, the two times (Set times only), the "Also switch Day and Night" switch, and a live status line ("Day theme now, until 19:00.").
- es/fr/de strings; unit tests; an e2e spec with a faked clock; user-guide lines.
Out:
- Sunrise/sunset by location (would need a location and solar arithmetic; Match system already covers OSes that do this).
- Per-weekday schedules, more than two periods, or scheduling the accent or paper.
- Any backend or Tauri setting: the schedule is a look preference of this computer, like the theme itself.

## Design
- **Period rule.** Day runs from `dayStart` up to, not including, `nightStart`. When `dayStart < nightStart` that is an ordinary span; otherwise it wraps midnight (22:00–06:00). Equal or unreadable times mean "always day", so nothing flaps.
- **Boundaries** are built with local `Date` constructors (today and tomorrow at each time, soonest strictly after now), so month/year roll-over and daylight-saving jumps follow the wall clock.
- **Resolution in `apply()`.** With a schedule on, the shown theme is `dayTheme` or `nightTheme`; `theme` keeps the manual choice for when the schedule is turned off. With `scheduleAppearance`, the day part sets the `day` class and the night part keeps Night, or Darker if that was the mode. `html[data-period]` names the part (`day | night`) for styles and tests.
- **Switching.** `recheck()` compares the current period with the one last applied; on a change it applies through `UI.transition(…, "theme")` — a 600 ms crossfade in `motion.css`, 160 ms fades under Gentle motion, and no transition under Reduce motion or while the window is hidden — and tells listeners `("period", …, "schedule")`.
- **Why not in the backend.** Preferences that change the look live in the renderer's local storage today; the schedule needs no persistence elsewhere and no OS hook beyond `prefers-color-scheme`.

## Phases & tasks
- [x] `js/theme-schedule.js` and its unit tests (midnight-crossing spans, exact boundaries, roll-over, caps).
- [x] `prefs.js`: new keys and validation, resolution in `apply()`, timer and focus/visibility re-checks, manual pick turns the schedule off.
- [x] Settings > Appearance row, panel and status line; `v3.css` styles; `motion.css` theme crossfade.
- [x] es/fr/de strings; e2e spec (`e2e/theme-schedule.spec.js`) with `page.clock`; user guide; backlog note.

## Acceptance criteria
- [x] With Set times 07:00/19:00, the night theme appears at 19:00 in the open window, without a reload.
- [x] After the computer sleeps through a boundary, the right theme is back as soon as the window is visible or focused.
- [x] Spans that cross midnight (22:00–06:00, night at 00:00) give the right period at and around each boundary.
- [x] Picking a theme by hand turns the schedule off, and Settings says so.
- [x] Under Reduce motion the switch starts no view transition.
- [x] `npm test` and the Playwright suite pass; keys are identical across the language files.

## Risks & notes
- The Day or night row still shows the mode the person picked while a schedule with "Also switch Day and Night" overrides it by day; the schedule row's status line says which theme is on, and turning the switch off returns control to the mode row.
- The 15-minute cap means a clock changed by hand (not by sleep) is caught within 15 minutes at worst, or at once on focus.

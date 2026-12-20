# 76. Application goal and streak

**Wave:** unsequenced · **Phase:** — · **Effort:** S · **Status:** Built on branch `feat/goal-streak`
**Depends on:** nothing hard — it reads the same `date_applied` weeks as item 37's timeline. Promoted from the "Application goal & streak" bullet in Brainstorm round 4 and the Whimsy "Momentum meter" idea.

## Goal
Let the person set a weekly application goal and see progress plus a streak on Home, to build momentum. Local, opt-in, no leaderboards, gentle tone: Pico congratulates, and nothing ever scolds.

## Current state (verified 2026-12-20)
- `GET /v1/applications/stats` already buckets applications by the Monday (UTC) of `date_applied` (`backend/internal/api/applications_timeline.go`, `weekStart`).
- Settings are a key-value table with a typed `knownSettings` map (`backend/internal/store/settings.go`); opt-in features default to `off`.
- Home (`app/renderer/views/home/home.js`) draws cards from already-loaded data; Pico art lives in `views/graphics/mascots`.
- No goal or target exists.

## Scope
In:
- `goal.weekly_applications` setting (integer 0–100, `0` = off, default off).
- `GET /v1/applications/goal`: goal, current week, applied count, met flag, streak, and `days`, zero-filled `{date, count, level}` for the heatmap window.
- Home card: "3 of 5 this week", a progress bar, the streak, a line from Pico when the goal is hit; a one-time dismissible prompt to set a goal.
- A GitHub-style contribution heatmap in the same card: one square per day, a column per week (Monday first) over 26 weeks, four shades plus empty, legend, hover tooltips ("2 applications on Mon 14 Dec"), `aria-label` summary and a "View as table" fallback.
- Settings control: number input plus off switch.
Out:
- Leaderboards, sharing, notifications, reminders or any "you're about to lose your streak" copy.
- Per-week historical goals (the current goal is applied to all history).
- Changes to `GET /v1/applications/stats` (kept separate so the open stats/Home PRs merge cleanly).

## Design
- Computation is deterministic Go (`buildGoalProgress`); the renderer only draws.
- Streak: consecutive weeks that met the goal, ending this week if met, else last week. A week in progress never breaks the streak; a missed past week ends it quietly (the card just stops showing a streak).
- Changing the goal re-evaluates history with the new number, which is simple and predictable.
- Heatmap: pure CSS grid (7 rows, column flow), no dependency. Levels are computed in Go (`heatLevel`: 1, 2, 3–4, 5+) and shaded with `color-mix` on the `--ink` token, so every theme gets a readable ramp. Cells carry `title` tooltips; the grid is `role="img"` with a text summary and a table of the days that have applications.
- Tone: no red states, no guilt copy, the bar is the ink colour; reduced motion drops the bar transition. With the goal off, nothing but the one-time prompt is shown, and "No thanks" is remembered locally.

## Phases & tasks
### Phase 1 — Backend
- [x] Setting, validation, `buildGoalProgress`, daily `days`, endpoint; tests for week boundaries, heatmap window edges, in-progress week, missed week, goal change, zero goal.
### Phase 2 — Renderer
- [x] Home card and prompt, Settings control, es/fr/de strings, API channel in all four places.
### Phase 3 — Docs & tests
- [x] `docs/api.md`, e2e spec `e2e/weekly-goal.spec.js`.

## API / schema changes
- New `GET /v1/applications/goal`; new setting `goal.weekly_applications`. No migration.

## Acceptance criteria
- [x] Off by default; nothing shows besides a dismissible prompt.
- [x] Progress, bar and streak match the backend's weekly counts, and Pico's line appears only once the goal is met.
- [x] A week still in progress never breaks the streak.
- [x] The heatmap covers 26 week columns, zero days are present, and its counts match the daily counts the backend returns.
- [x] Settings can turn the goal off; no network or model call is involved.

## Risks & notes
- Streaks can pressure people; copy stays neutral and the feature is opt-in and easy to switch off.
- Weeks are UTC Mondays, matching item 37, so a late-Sunday application in a far-west timezone may count in the next week.

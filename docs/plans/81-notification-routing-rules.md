# 81. Notification routing rules

**Wave:** unsequenced (Brainstorm round 2) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/notification-routing`
**Depends on:** the shipped notification prefs and OS notifications ([15](15-os-notifications.md)). Event kinds from the follow-up cadence reminders and posting lifecycle signals PRs join the table with one line each.

## Goal
Let a person choose how each kind of notification reaches them: interview reminders right away with a sound, new matches only in a daily digest, noisy kinds off. Defaults equal today's behaviour exactly, so nobody sees a change until they edit a row. Local only; nothing leaves the machine.

## Current state (verified 2026-12-20)
Notifications are renderer-decided and shell-delivered (`desk.notify` → `app:notify` in `src-tauri/src/desktop.rs`). Each kind has an on/off pref in `app/renderer/js/prefs.js`:

| Event kind | Pref | Raised from |
|---|---|---|
| Follow-up due / next step overdue | `notifyDue` | `Desktop.sync()` in `desktop.js`, once per key per day |
| Interview today or tomorrow | `notifyDue` | the same pass |
| New roles from a saved-search run | `notifyNewMatches` | `fistbump:events` `saved-search-run`, deduped per run |
| Model download finished | `notifyDownloadFinished` | Settings download poller, deduped per download |
| Agent approvals waiting | `notifyAgentApprovals` | the approvals poll in `views/settings/approvals.js` |

There is no quiet-hours feature and no notification sound today (`sound.js` cues are in-app, off by default, silent while the window is hidden). Settings are key-value (`knownSettings` in `backend/internal/store/settings.go`); prefs are local storage.

## Scope
In:
- A routing table: per kind a mode (`immediate` / `digest` / `off`) and a sound toggle, plus one digest time.
- Rules stored as one validated JSON setting, `notifications.routing`.
- One testable delivery module with an injected clock and delivery function.
- Settings > Desktop notifications table with a Reset to defaults button.
Out:
- Quiet hours (the feature does not exist; add its respect flag when it does).
- A new Tauri channel: delivery still goes through the existing `app:notify`.
- A per-kind custom sound; one soft cue (`alert`) is used.

## Design
- `app/renderer/js/notify-routing.js` holds `KINDS` (id, label, pref; **one line per kind**), `parseRules` / `serializeRules`, `nextWindow`, and `create({now, deliver, sound, storage, getRules})` returning `send(kind, title, body)`, `flush()` and `held()`.
- The per-kind pref still gates first (callers check it); routing only decides how an allowed notification travels. Pref off → nothing, as today.
- `immediate`: deliver now, then the sound when the row asks. `off`: drop silently. `digest`: append to a held list (local storage `fistbump.notify-digest`, capped at 200) and deliver at the next local `digest_at` after the event. `flush()` runs at startup, every minute, and after a rules change; everything whose window has passed goes out as one notification (a lone item goes out as itself). A kind turned off while held is dropped at its window.
- Restart: the held list is in local storage, so it survives a restart and is sent at the first flush after the window. It is per-profile on this computer and not part of backup/restore; clearing site data discards it.
- The sound plays through `Sound.cue("alert", {background: true})`: its own opt-in per kind, independent of the in-app cue switches, still silent under Motion: None.
- Storage: only rows that differ from the defaults are stored; all defaults is `""`. Go validates in `backend/internal/store/notify_routing.go`: at most 4096 bytes, at most 40 kinds, kind names are lowercase slugs (not a closed list, so a new kind needs no Go change), modes are the three values, `digest_at` is `HH:MM`, unknown fields rejected. An unreadable stored value falls back to defaults in the renderer, never to silence.
- Accessibility: a real `<table>`; each select and checkbox is labelled by its row header plus column header; the sound box is disabled while the row is off.
- No migration: one key in the existing `settings` table.

## Phases & tasks
- [x] Go validation and tests (`notify_routing_test.go`).
- [x] Router module and fake-clock unit tests (`app/tests/notify-routing.test.js`).
- [x] Route the five kinds through the router (`desktop.js`, `settings.js`, `approvals.js`).
- [x] Settings table, es/fr/de strings, `docs/api.md` row.
- [x] e2e spec (`e2e/notification-routing.spec.js`).

## API / schema changes
One new setting, `notifications.routing` (documented in `docs/api.md`). No new route, channel or table.

## Acceptance criteria
- With no saved rules, every kind behaves exactly as before: immediate, no sound.
- A digest-mode kind sends nothing until its window, then one notification; off sends and holds nothing.
- Invalid rules are `422` and leave the stored value untouched.
- Reset to defaults stores `""`.
- Adding a kind is one line in `KINDS`.

# 15. OS notifications — new matches & finished downloads

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Effort:** S · **Status:** Done (Wave 1, branch `feat/wave1-automation-core`; follow-up-due shipped in v0.5.0)
**Depends on:** [14](14-saved-search-auto-refresh.md) — new-match notifications consume the SSE event bus. Follow-up-due alerts are independent and shipped.

## Goal
The app tells the user, through the operating system, when something needs attention beyond follow-ups: a scheduled search found new roles, or a model download finished. No data leaves the machine; notifications are local and opt-in.

## Shipped since this plan was written (verified v0.9.2)
- `tauri-plugin-notification` wired in the Tauri host with the `app:notify` IPC channel, a global shortcut, a menu-bar (tray) item and deep links (`src-tauri/src/desktop.rs`) — shipped in v0.5.0.
- Follow-up-due notifications: the `notifyDue` setting, due items from the tracker, and dedupe of already-notified keys (`app/renderer/js/desktop.js`).
- The tray shows what is due and keeps scheduled searches running in the background.

## Scope
In:
- Two notification kinds: `new-matches` (a scheduled search found new roles, driven by item 14's bus) and `download-finished` (a model download completes; progress is already reported by `GET /v1/models/downloads/{id}`).
- Settings keys to enable each kind, next to the existing follow-up toggle, plus a "test notification" button.
- Renderer: permission request on first enable.

Out:
- Follow-up-due notifications and the tray (shipped).
- The event bus itself (item 14).

## Phases & tasks
### Phase 1 — Kinds
- [x] `new-matches`: subscribe to `saved-search-run` events; notify when `new_count > 0`, deduped per search per run.
- [x] `download-finished`: notify when a model download completes, using the existing download status flow.

### Phase 2 — Settings & tests
- [x] Enable toggles + test button in Settings; permission request on first enable.
- [x] E2E: a fake run with new results triggers one notification; dedupe holds across runs.

## Acceptance criteria
- [x] A scheduled search finding new roles raises one OS notification per run, only when the setting is on.
- [x] A finished model download notifies once.
- [x] `go test ./...`, `npm test` pass; e2e covers the trigger and the dedupe.

## Risks & notes
- macOS requires notification permission; request it only when the user enables a kind.
- Never put search terms or resume content in a notification body beyond counts and titles.
## Build notes (Wave 1)

- Both kinds are renderer-side: `new-matches` rides item 14's `fistbump:events` bus, and
  `download-finished` hooks the existing Settings download poller. No backend event work
  was needed beyond the bus.
- Dedupe is per signal: a run by its own timestamp (`run:<id>:<at>`), a download by its
  id. Keys live in a capped localStorage list (`fistbump.notified-events`, newest 200),
  separate from the daily follow-up dedupe.
- Permission: `app:notify-permission` IPC (`desktop.rs::request_notification_permission`)
  is called when the user first enables any notification kind. Desktop resolves it at once;
  macOS shows its own prompt at the OS level.
- Settings: two toggles next to the follow-up one plus a "Send a test notification" button;
  the Automations page carries the same toggles inline (item 40).
- e2e (`e2e/notifications.spec.js`): trigger, replay dedupe, distinct-run re-notify,
  zero-count silence, off-switch silence, and the test button.

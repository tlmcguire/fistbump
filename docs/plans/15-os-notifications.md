# 15. OS notifications — new matches & finished downloads

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Effort:** S · **Status:** Planned (follow-up-due shipped)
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
- [ ] `new-matches`: subscribe to `saved-search-run` events; notify when `new_count > 0`, deduped per search per run.
- [ ] `download-finished`: notify when a model download completes, using the existing download status flow.

### Phase 2 — Settings & tests
- [ ] Enable toggles + test button in Settings; permission request on first enable.
- [ ] E2E: a fake run with new results triggers one notification; dedupe holds across runs.

## Acceptance criteria
- [ ] A scheduled search finding new roles raises one OS notification per run, only when the setting is on.
- [ ] A finished model download notifies once.
- [ ] `go test ./...`, `npm test` pass; e2e covers the trigger and the dedupe.

## Risks & notes
- macOS requires notification permission; request it only when the user enables a kind.
- Never put search terms or resume content in a notification body beyond counts and titles.
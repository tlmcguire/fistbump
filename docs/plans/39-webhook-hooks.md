# 39. Webhook / script hooks

**Wave:** 2 · **Phase:** J — Data & Resilience · **Effort:** S · **Status:** Done (Wave 5, branch `feat/wave5-fill-in`)
**Depends on:** [14](14-saved-search-auto-refresh.md) — hooks fire from the event bus.

## Goal
Power users can wire Fistbump into their own scripts: a local webhook fires on meaningful events (new match saved, stage changed, follow-up due), so personal automations — a menu-bar script, a notes app, a filter pipeline — can react without polling.

## Current state (verified 2026-12-13)
- The SSE bus from item 14 will carry `saved-search-run`, progress and state events.
- No outbound HTTP from the backend except connector fetches and AI providers; no hook configuration exists.

## Scope
In:
- Settings: `automation.webhook_url` (localhost/loopback only by default; remote URLs require an explicit "I understand" toggle), optional per-event selection.
- A hook dispatcher on the bus: POST JSON `{event, at, data}` with a short timeout, retry once, log failures quietly (visible in Settings as "last hook error").
- Event whitelist: `saved-search-run`, `application-status`, `follow-up-due`, `revision-done`, `model-download-done`.
- A "Send test hook" button in Settings.
Out:
- Signing/HMAC payloads in v1 (add if remote URLs become allowed).
- Inbound webhooks (the API stays loopback-token-only).
- Cloud relay services.

## Design
- Dispatcher runs off the bus subscriber channel; a slow or dead hook never blocks other events (fire-and-forget with one retry, then drop + log).
- Loopback-only default keeps the privacy story: nothing leaves the machine unless the user explicitly enables a remote URL, and the UI says so plainly.
- Hook payloads contain no pay figures or resume text by default — event names and ids only; users can fetch details from the API with their token if they want more.

## Phases & tasks

### Phase 1 — Backend
- [x] Dispatcher + settings keys + URL validation (loopback default, explicit remote opt-in).
- [x] Event whitelist mapping from bus events; failure logging.

### Phase 2 — Renderer
- [x] Settings webhook section: URL, event checkboxes, remote-acknowledgement toggle, test button, last-error line.

### Phase 3 — Docs & tests
- [x] api.md/settings docs with a curl example; unit tests: dispatch, retry-once, drop, no-payload-leak.

## API / schema changes
- Settings: `automation.webhook_url`, `automation.webhook_events`, `automation.webhook_allow_remote`.
- No DB change (last hook error can live in settings or a small table).

## Acceptance criteria
- [x] With a local test server running, a saved-search run delivers exactly one JSON POST with the whitelisted event shape.
- [x] A dead hook URL retries once, then logs the error without affecting the app.
- [x] Remote URLs are blocked unless explicitly acknowledged; the acknowledgement is visible in Settings.
- [x] Hook payloads contain no resume text or pay figures.
- [x] `go test ./...` passes.

## Risks & notes
- This is the most "foot-gun" feature in Wave 2: default-deny remote URLs, minimal payloads, and clear settings copy are mandatory.
- Keep the whitelist small; every event added is a payload-shape commitment.
**Notes:** the dispatcher hangs off the SSE bus (item 14) through a 16-slot queue: publishers never block, and a full queue drops the event. Delivery has a 5-second timeout and one retry 250 ms later; failures land in `automation.webhook_last_error` (shown in the Automations view) and clear on the next success. Payloads carry ids and names only — suggestion text, job text, and pay figures stay behind the API. The `test` event bypasses the whitelist by design: the test button is a synchronous probe, not a bus event.

**Deviations:** the webhook controls live in the Automations view rather than Settings — that view already holds every other automation control (schedules, rules, auto-tailor, notifications), and the plan's Settings wording predates it; the acknowledgement is visible there as required. `follow-up-due` is whitelisted but has no backend publisher yet (follow-ups are computed client-side by the Calendar view) — the entry is the payload-shape commitment for when the backend emits it. `revision-done` and `model-download-done` are wired to `runRound` and the download manager.

**Evidence:** Go — `TestWebhookURLValidation`, `TestWebhookDispatchesWhitelistedEvent` (payload shape, no leaks, non-whitelisted events never fire), `TestWebhookRetriesOnceThenLogs` (exactly two attempts, error recorded), `TestWebhookSelectionFiltersEvents`, `TestWebhookRemoteNeedsAcknowledgement`, `TestWebhookTestRoute`; e2e `webhook.spec.js` — a real stage change delivers `application-status` over the bus to a local hook server, the Automations controls and test button work, remote addresses are refused without the acknowledgement. go 24 packages, npm 89/89, cargo --lib 18, e2e green.

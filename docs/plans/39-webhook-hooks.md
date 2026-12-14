# 39. Webhook / script hooks

**Wave:** 2 · **Phase:** J — Data & Resilience · **Effort:** S · **Status:** Planned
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
- [ ] Dispatcher + settings keys + URL validation (loopback default, explicit remote opt-in).
- [ ] Event whitelist mapping from bus events; failure logging.

### Phase 2 — Renderer
- [ ] Settings webhook section: URL, event checkboxes, remote-acknowledgement toggle, test button, last-error line.

### Phase 3 — Docs & tests
- [ ] api.md/settings docs with a curl example; unit tests: dispatch, retry-once, drop, no-payload-leak.

## API / schema changes
- Settings: `automation.webhook_url`, `automation.webhook_events`, `automation.webhook_allow_remote`.
- No DB change (last hook error can live in settings or a small table).

## Acceptance criteria
- [ ] With a local test server running, a saved-search run delivers exactly one JSON POST with the whitelisted event shape.
- [ ] A dead hook URL retries once, then logs the error without affecting the app.
- [ ] Remote URLs are blocked unless explicitly acknowledged; the acknowledgement is visible in Settings.
- [ ] Hook payloads contain no resume text or pay figures.
- [ ] `go test ./...` passes.

## Risks & notes
- This is the most "foot-gun" feature in Wave 2: default-deny remote URLs, minimal payloads, and clear settings copy are mandatory.
- Keep the whitelist small; every event added is a payload-shape commitment.
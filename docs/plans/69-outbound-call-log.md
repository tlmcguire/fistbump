# 69. "What left my machine" audit log

**Wave:** unsequenced (promoted from brainstorm round 3) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/outbound-log`
**Depends on:** nothing. Uses migration **043** (other open PRs hold 039–042).

## Goal
Make every outbound call visible. A Settings panel (category "Data and privacy") lists each request that left this computer, grouped by destination host, with the time, purpose, method, answer, and bytes sent and received. Nothing new leaves the machine; the existing call sites only become visible. Local-first and privacy-first: the log itself never holds query strings, bodies, headers, keys or tokens.

## Current state (verified 2026-12-19 against `main` at 56efadc)
Outbound HTTP in the Go backend (grep for `http.Client` / `http.NewRequest`):
- Connectors: `connectors/greenhouse` (list + posting), `lever`, `ashby`, `ats` (Workable, SmartRecruiters, … one client per source), `feeds` (aggregator feeds, user keys).
- Board list and cost-of-living refreshes: `connectors/public_boards.go`, `cost/updater.go` through `catalogfeed.Get`.
- Community relay listings: `api/discovery.go`. Web search: `api/web_discovery.go` (DuckDuckGo).
- Webhooks: `api/webhook.go`. Plugin catalog, stats and previews: `plugins/catalog.go`, `plugins/previews.go`.
- Logos: `logos/logos.go`, the one client with its own `http.Transport` (address check at dial time).
- AI providers: `ai/remote.go`, `ai/stream.go` (one client). Model downloads: `ai/download.go`.
- Stays on this computer (not logged): `ai/local.go` (llama-server health on loopback), `agent/mcp.go` (the MCP subprocess calling this backend on loopback).

Outbound HTTP in the Tauri shell (`src-tauri`): community relay posts and reads (`relay.rs`), published calendar feeds (`calendar.rs`), the updater check and download (`updates.rs`).

## Design
- **One recorder.** `backend/internal/outbound` holds a wrapping `http.RoundTripper`. `outbound.Install` (in `cmd/fistbump-core/main.go`, before any updater starts) wraps `http.DefaultTransport`, so every client without its own Transport is recorded with no change at its call site. The logos client wraps its own Transport with `outbound.Wrap`. A context marker stops a request from being counted twice when two recorders are stacked.
- **Purpose.** Clients whose host is user-configured carry a label (`outbound.Labeled(purpose, nil)` as their Transport, or `outbound.WithPurpose(ctx, …)`): AI provider, Model download, Webhook, Community relay, Web search, Job feeds, Job search: <source>, Company logos, Cost-of-living data, Job board list. Unlabeled requests are classified by host (`outbound.Classify`: Greenhouse, Lever, Ashby, Hugging Face, the plugin catalog repo, known AI hosts, …) or fall back to "Other".
- **What is kept.** Host name (lower case, no user info, no port), a path class, purpose, method, status, body bytes sent and received, failed flag, time. The path class keeps at most three segments, each only if it is a plain lower-case word (or `v1`-style version) and `:id` otherwise; deeper paths end in `/…`. Query strings and fragments are cut before anything else. Bodies are counted, never read into the entry; headers are never looked at.
- **Not logged.** Requests to loopback (`localhost`, `*.localhost`, 127/8, `::1`) never leave the machine.
- **Bounded, local.** Table `outbound_log` (migration 043, `CREATE TABLE IF NOT EXISTS`, also run on every open via `db.cacheMigrations` so the migration order of parallel PRs cannot skip it). The writer keeps the newest 2000 rows. Entries go through a buffered queue to one writer goroutine, so a request never waits on SQLite; a full queue drops the entry rather than block.
- **The shell's own requests.** `src-tauri/src/outbound.rs` queues a note (URL, purpose, method, status, bytes) from relay, calendar and updater calls and, after each IPC call, posts them to `POST /v1/outbound-log`. The backend reduces the URL with the same path class, accepts only the shell's three purposes, and keeps only the host for calendar feeds, whose address is a secret. The updater plugin's byte counts are not visible to the shell; those entries show "—".
- **UI.** Settings > Data and privacy > "What left my machine": one collapsible group per host (purposes, request count, bytes sent/received, last time), opening to a table of the latest 50 entries. Refresh, and "Clear log", which asks "Clear the log?" before it clears (the Settings confirm-twice pattern).

## Phases & tasks

### Phase 1 — Backend
- [x] `internal/outbound`: RoundTripper, path class, host classifier, labels, SQLite log (bounded, grouped read, clear).
- [x] Install in `main.go`; label the user-configured clients; wrap the logos Transport.
- [x] `GET` / `DELETE` / `POST /v1/outbound-log`; migration 043.
- [x] Tests: the log never contains a token, key, query string, body, or calendar path; path classes; loopback skipped; no double count; failed requests; the 2000-row bound; the routes.

### Phase 2 — Shell and renderer
- [x] `outbound.rs` notes for relay, calendar and updater calls, flushed after each IPC call.
- [x] Channels `outbound:list` and `outbound:clear` in `tauri-bridge.js`, `api.js`, `routes.rs` and `e2e/harness.js`.
- [x] Settings panel grouped by destination, with confirm-first clear; es/fr/de strings.
- [x] E2E spec `e2e/outbound-log.spec.js`.

## Acceptance
- [x] Every outbound call site in the backend is recorded through the one transport, without editing each request.
- [x] The panel shows host, time, purpose, method, answer, and bytes sent and received, grouped by destination.
- [x] No query string, body, header, key or token is ever stored (unit test and e2e check).
- [x] The log is bounded (2000 rows) and local (SQLite), and clearing it asks first.
- [x] Nothing new leaves the machine: the feature adds no outbound request of its own.

## Out of scope / follow-ups
- Requests made inside third-party code that opens its own sockets (the updater plugin's internals beyond the check and download, llama-server, the system browser when a link is opened) are not seen by either recorder.
- Export of the log, and per-destination "block" switches.

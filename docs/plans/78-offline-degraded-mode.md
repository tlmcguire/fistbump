# 78. Offline degraded-mode banner

**Wave:** unsequenced (Brainstorm round 2) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/offline-banner`
**Depends on:** nothing hard — it builds on the shipped listing caches (the Greenhouse cache and `cached_only` mode) and the search response's `errors`, `rate_limited`, `partial` and `boards_cached`.

## Goal
When the job sources cannot be reached, say so: a calm "You appear to be offline. Showing N cached results from …" note with a Try again button, and an honest "nothing is saved" state when there is nothing to show — instead of a silent empty list or a bare `502`.

## Current state (verified 2026-12-20)
- A search response carries `errors: [{board, message}]`, `rate_limited`, `partial`, `boards_searched`/`boards_total` and `boards_cached`. The error text is a short phrase, so a lost connection and a server error looked alike.
- `Greenhouse.Search` fails only when every board does, and then answers `502`. A board that fails with the cache holding an older listing was reported as failed and contributed nothing. Only a rate limit (`429`) or a low request budget served the older copy.
- `cached_only` (Home's matches) never lists a board, so it never learns about the network.
- Lever, Ashby, the other ATSs and the feeds wrapped transport errors with `%v`, so the cause (DNS, refused, timeout) was lost to callers.
- Find, Home's matches and the saved-search dialog each show their own empty text.

## Scope
In:
- A deterministic meaning of "offline", a response marker, and a renderer banner shared by Find, Home's matches and the saved-search check dialog.
- Serving a saved Greenhouse listing at any age when the board is unreachable.
- An honest empty state when nothing is saved.
Out:
- Any new network probe, ping or reachability endpoint: the app learns it is offline from the requests it already makes.
- Caching for Lever/Ashby/ATS/feeds beyond what they already keep in memory.
- Queuing actions (applying, exports) for later; this is about reading.

## Design
- **What "offline" means.** `SearchResult.MarkOffline` sets `offline: true` when the search has at least one error, every error is `network: true`, no rate limit was seen, and no board was listed live (`boards_searched <= boards_cached`). `network` is `connectors.IsNetworkError(err)`: a DNS error, a refused/unreachable/reset connection, an `*net.OpError`, a timeout or a deadline. A cancelled request, an HTTP error, `404` and `429` are not. Mixed outcomes (one board answered, or one returned a server error) are a partial search, not offline.
- **Cached results.** An unreachable Greenhouse board with a saved listing is served from it at any age and reported (`network: true`, "could not be reached; showing the saved listing"); `from_cache` is the number of postings on the page. With nothing saved, `Search` returns the empty result with its errors and no error (previously `502`), so the response can say `offline: true`.
- **Renderer.** `js/offline-banner.js` (`window.OfflineBanner`): `mount(host, data, {shown, from, emptyText, onRetry})` draws the banner when `data.offline` or `navigator.onLine === false`, else empties the host. It listens for `online` and clears every banner it shows; Try again calls the caller's retry, whose fresh results re-mount it (cleared when no longer offline). Neutral surface, no red, `role="status"`.
- **Surfaces.** Find: above the result note; the generic empty state is hidden while the banner explains. Home: above the matches (matches are not cached while offline, so coming back online shows fresh ones). Saved-search dialog: when the last check ended with the offline message; the list below is the last completed check.
- **Scheduled checks.** An offline run keeps the last completed snapshot and records "You appear to be offline…" as `last_error`, rather than overwriting it with saved listings.
- No migration, no new channel.

## Phases & tasks

### Phase 1 — Backend
- [x] `SearchError.network`, `SearchResult.offline`/`from_cache`, `IsNetworkError`, `MarkOffline`; wrap transport errors with `%w` in greenhouse, lever, ashby, ats and feeds.
- [x] Greenhouse serves a saved listing for an unreachable board; all-unreachable returns an empty result instead of `502`; `runSearch` marks the result.
- [x] Go tests: classification, marker rules, stale serving, nothing-saved, server error is not offline, API-level.

### Phase 2 — Renderer
- [x] Shared banner, Find / Home / saved-search dialog wiring, CSS, es/fr/de strings.

### Phase 3 — Docs & tests
- [x] `docs/api.md`, this plan, backlog note, Playwright spec with a stubbed offline response.

## API / schema changes
- Search responses gain `offline` (bool), `from_cache` (int); each `errors[]` entry may carry `network: true`. No new routes, tables or channels.

## Acceptance criteria
- [x] Every board unreachable → `offline: true`; a rate limit, an HTTP error or a partly-live search is never marked offline.
- [x] An unreachable board with a saved listing contributes its postings, and the banner says how many came from the cache.
- [x] Nothing saved → an honest "nothing saved" message, not "no results"; no `502` for a lost connection.
- [x] The banner clears on the `online` event and after a successful retry; no extra network request is made to detect offline.
- [x] `go test ./...`, `npm test` and the Playwright suite pass.

## Risks & notes
- A search that times out because a source is merely slow is classed as unreachable; with every board slow the banner appears, which is the honest description for the user.
- The saved-search dialog recognizes the offline run by its `last_error` text; a dedicated field would need a migration and was left out.
- Feeds and non-Greenhouse ATSs keep only short in-memory caches, so offline with those sources usually shows the empty state rather than saved results.

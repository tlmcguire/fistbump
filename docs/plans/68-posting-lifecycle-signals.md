# 68. Posting lifecycle signals

**Wave:** unsequenced (promoted from the ★ "Discovery signal quality" backlog) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/posting-lifecycle`
**Depends on:** nothing hard. It builds on item 24's cross-search sightings (`search_seen`, `enrichSeen`), the saved-search scheduler's run snapshots and observation history, and the posting parser. Pairs with the shipped notifications for a later "your saved job is no longer listed" alert.

## Goal
Say what a posting has been doing over time, from what searches already return: a role reposted again and again or open for months may be a ghost job, a posting whose requirements changed deserves a second read, and a posting that disappeared is likely filled. Local, deterministic, no model, and no request a search was not already making.

## Current state (verified 2026-12-19)
- `Hints.stale` (`app/renderer/js/hints.js`) flags a posting whose board `updated_at` is 60+ days old ("Old listing"). It reads the board's own timestamp, which boards bump on any edit, so it cannot tell a long-open role from an old edit.
- Item 24's `search_seen` (`036_search_seen.sql`) keeps first/last sighting per (saved search, posting key), written only by saved-search checks; `enrichSeen` reads it back as "seen in N searches".
- The scheduler (`backend/internal/api/saved_search_schedule.go`) keeps each search's last result as a snapshot and per-search `saved_search_observations` facts (title, place, pay…) to mark postings `new` or `updated` and count `changed_count`. It never looks at the description and has no notion of a posting disappearing.
- `parser.Parse` extracts requirement lines and required/preferred skills deterministically.
- The FTS listing index (`031_listing_index.sql`) covers catalog listings for recall; it has no history.

## Scope
In:
- A global (not per-search) history per posting key: first/last sighting, requirements hash, when it changed, vanished, came back.
- Sightings from every search: live Find searches and saved-search checks.
- Vanish detection from complete saved-search checks only.
- Signals on search results (Find and the saved-search check dialog) and a note on the Job page.
Out:
- Any extra request to check whether a posting is still up (no listing scraping, no link checks beyond what exists).
- Notifications for vanished saved jobs (a natural follow-up on the shipped notification bus).
- Diffing what changed in the requirements (the signal says that they changed and when; the user reads the posting).

## Design
- **Key.** Item 24's posting key (`source/board/external_id`, else the canonical identity), so saved jobs map onto it from their columns exactly like `enrichSeenJobs`.
- **Requirements hash.** SHA-256 over the parser's requirement lines (lower-cased, whitespace-collapsed, sorted) plus required and preferred tech skills. Rewording the intro or benefits does not change it; a new requirement does. Text that names no requirements hashes to `''`, and an empty hash never counts as a change, so a result without a fetched description cannot fake one.
- **Reposted.** A known key seen again after vanishing or after 21+ days unseen; or a new key whose role (`lower(company|title|location)`) matches a key that vanished or went quiet. A second requisition of a role that is still live is not a repost. A repost under a new ID inherits the role's earliest first sighting, so its age counts from the original.
- **Live N days.** Days from first to last sighting; a signal at 90+ while not vanished. The migration seeds history from `search_seen` so postings searches have followed for months are not reset to day 0.
- **Requirements changed.** Set when a sighting's hash differs from the stored one; shown for 30 days.
- **No longer listed.** A saved-search check marks the postings its previous check returned and it no longer does — only when both checks are complete (no board errors, not rate-limited, not partial, no `has_more`, so nothing was just ranked off the page) and ran the same query as far as the result shows (`keywords_used`, `work_mode_used`, `companies`), and only if no search saw the posting after the check began. Any later sighting clears it (and makes it a repost).
- **Read time.** Signals are worked out when results are read (`enrichLifecycle`, `enrichLifecycleJobs`), never baked into stored snapshots, so windows like "changed in the last 30 days" stay right.
- **Best-effort.** Like item 24, a failure to record or read never fails a search.

## Phases & tasks

### Phase 1 — Backend
- [x] Migration `042_posting_lifecycle.sql` (039–041 are taken by other open PRs) with the table, a partial role index and the `search_seen` seed.
- [x] `store/posting_lifecycle.go`: `RecordPostingSightings`, `MarkPostingsVanished`, `PostingLifecycles`, `RoleKey`; `PurgeOldPostingLifecycle` in `gc.go`, run by storage cleanup (one-year horizon).
- [x] `api/posting_lifecycle.go`: requirements hash, sightings from live searches and scheduled checks (before raw text is dropped), vanish detection, enrichment of search results, schedule results, the job list and `GET /v1/jobs/{id}`.
- [x] Go tests: long-live, change and its window, textless sightings, late sightings, vanish and the seen-since guard, repost by gap and under a new ID, parallel requisitions, purge, seed; scheduler end to end over a catalog listing (change, then close → vanished); job routes.

### Phase 2 — Renderer
- [x] `Hints.lifecycle` turns signals into `{kind, text, detail}`.
- [x] Chips on Find results and in the saved-search check dialog; a "Posting history" note under the Job page facts with one line of detail per signal.
- [x] es/fr/de strings with identical keys.

### Phase 3 — Docs & tests
- [x] `docs/api.md` and `docs/schema.md`; e2e `e2e/posting-lifecycle.spec.js` (real scheduler for "Requirements changed"; staged data for the Job page and Find chips).

## API / schema changes
- New table `posting_lifecycle` (see `docs/schema.md`).
- Postings in search results and schedule results, and jobs in `GET /v1/jobs` and `GET /v1/jobs/{id}`, gain an optional `lifecycle` `{ signals, first_seen_at, last_seen_at, live_days, reposted_at?, repost_count?, requirements_changed_at?, vanished_at? }`; `lifecycle` is read-only on `PUT /v1/jobs/{id}`.

## Acceptance criteria
- [x] No new network call and no model call: every signal comes from results searches already returned.
- [x] A requirement added to a listing shows "Requirements changed" on the next check; rewording the intro does not.
- [x] A listing that disappears from a complete check of the same saved search is "No longer listed"; one that only falls off the first page, or disappears from a check with board errors, is not.
- [x] A role that comes back after vanishing, or under a new ID, says "Reposted" and keeps its original age.
- [x] Locale files share identical keys; `go test ./...`, `npm test` and the e2e suite pass.

## Risks & notes
- Vanish detection only fires on complete checks, so broad searches that always have more pages never mark anything vanished. That is deliberate: a false "likely filled" is worse than a missing one. A board-level check (absent from a board's full listing) would cover more, but needs per-connector plumbing.
- The query guard compares what the result reports; an edit that changes only a filter the result does not echo (a pay floor, say) could still mark postings vanished once. The next sighting clears it.
- "Live N days" counts from Fistbump's first sighting (or the `search_seen` seed), not the board's publish date, so it understates age for postings first seen recently.
- Migration numbering: main is at 038 and 039–041 belong to other open PRs. If this merges first, a database migrated to 42 would skip 039–041 when they land; merge those first or renumber.

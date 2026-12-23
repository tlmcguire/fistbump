# 82. Hide already saved or seen jobs in search

**Wave:** unsequenced (user request) · **Phase:** — · **Effort:** S–M · **Status:** Built on branch `feat/hide-seen-saved`
**Depends on:** item 24 (cross-search dedupe: `search_seen`, `enrichSeen`). No migration.

## Goal
The person asked directly: "Ensure that you can filter out already saved or seen jobs in search." A search shows every posting today. Postings carry `seen_in_searches`, `seen_in_search_names` and `first_seen_at`, but nothing marks a posting that is already a saved job and nothing hides either kind. Add two opt-in filters, both off until chosen, so a person who searches every day sees only what is new to them. Deterministic, local, no model calls.

## Current state (verified 2026-12-20)
- `searchPostings`/`runSearch` (`backend/internal/api/connectors.go`) run one query through `findPostings`; every source pages inside its own connector (`greenhouse/search.go`) or in the shared `finishCustom` (custom ATS, catalog, community, feeds, web and combined discovery).
- `search_seen` (`backend/internal/store/search_seen.go`) keeps one row per saved search and posting key; the scheduler records each run, `enrichSeen` reads it back.
- Saved jobs are keyed `source/board/external_id` (`jobSeenKey`); pasted and manual jobs have none, so they can only match on their listing link. Trashed jobs have `trashed_at`; archived jobs have `archived_at`.
- Saved searches and search profiles store the Find form's field map (`search-…` ids) and rebuild a query with `savedConnectorQuery`; profiles reject unknown fields.

## Scope
In:
- `hide_saved` and `hide_seen` request options, both default off; `hidden_saved` and `hidden_seen` counts; `saved_job_id` on a posting that matches a saved job.
- Two checkboxes in the Find filter panel, "N hidden · Show them" beside the count, a "Saved" tag that opens the job, filter chips, and persistence in the form, saved searches and profiles.
Out:
- Hiding dismissed or "Viewed" results (a different, per-device state).
- A third state for "applied": an applied job is a saved job, so it already hides under `hide_saved`.
- Changing the default of either option.

## Design
- **Predicate before paging.** `Query.Hide` (set by the API layer, never decoded) is called by the connectors on each candidate before anything is counted or paged: after ranking and before duplicate folding in the Greenhouse path, and at the top of `finishCustom` for every other source. `matched`, `has_more`, `next_offset` and `limit` therefore describe the list the person sees, and paging never repeats or skips a posting.
- **One lookup per request.** `installHider` loads the non-trashed job references once (`SavedJobRefs`) and, for `hide_seen`, the seen keys once (`SearchSeenKeys`); each posting is then a map lookup. Counts are sets of distinct posting keys, so a posting found by several sources of a combined search counts once. A store failure leaves the filter off rather than failing the search.
- **What counts as saved.** A posting matches a job by its `source/board/external_id` key or by its canonical listing or apply link (`postingLinkIdentity`, which also maps connector links to the key shape). Jobs outside the Trash count, archived ones included; a job in the Trash does not.
- **What counts as seen.** The key `searchSeenKey` records for a posting. `search_id` (sent by the app when the form matches a saved search, and by the scheduler for its own run) drops that search's own rows, as `excludeSearchID` already does for the schedule view.
- **Marking.** `saved_job_id` is set on the returned page with one extra lookup, whatever the options, so a saved posting that is still shown (hiding off) carries a "Saved" tag that links to the job.
- **Persistence.** The checkboxes are form fields `search-hide-saved` and `search-hide-seen`; `pinnedSearchFields` and `savedConnectorQuery` accept them so saved searches, profiles and scheduled runs honour them.
- **UI.** `renderHiddenNote` shows "N hidden" with a tooltip that splits saved from seen; "Show them" unchecks the filters that hid something and runs the search again. Small additions to `job-parser.js` (new functions plus a few hook lines).

## Phases & tasks
### Phase 1 — Backend
- [x] Query fields, `Hide` hook, `SavedJobRefs`/`SearchSeenKeys`, `installHider`, `markSaved`, counts in the result; hook in the Greenhouse path and `finishCustom`.
- [x] Go tests: saved by key, saved by URL, trashed not counted, archived counted, seen by another search, own search excluded, paging counts after hiding, both off by default, saved-query round trip, Greenhouse-path paging.
### Phase 2 — Renderer
- [x] Checkboxes, query fields, chips, hidden note, "Show them", linked "Saved" tag; es/fr/de strings.
### Phase 3 — Docs & tests
- [x] `docs/api.md`, this plan, `docs/planned-features.md`, e2e spec `e2e/hide-seen-saved.spec.js`.

## API / schema changes
- `POST /v1/connectors/greenhouse/fetch` query gains `hide_saved`, `hide_seen`, `search_id`; the response gains `hidden_saved`, `hidden_seen`, and postings gain `saved_job_id`. All optional and omitted when unset. No migration, no new channel.

## Acceptance criteria
- [x] With neither option set a search returns exactly what it did before, apart from the additive `saved_job_id`.
- [x] `hide_saved` removes postings that match a saved job by key or link; trashed jobs do not count, archived jobs do.
- [x] `hide_seen` removes postings another saved search has shown; a saved search's own results never count against it.
- [x] `matched`, `has_more` and `next_offset` are correct after hiding, on every page.
- [x] The options persist in the form, saved searches and profiles.
- [x] "N hidden" and "Show them" work; a shown saved posting links to its job.

## Risks & notes
- `hidden_*` counts postings that passed the title, place and level filters; a later pay, skill or rating filter can drop some of them anyway, so "Show them" may reveal slightly fewer than the count says.
- Discovery pages are cached per query; `hide_*` are part of that key, so a cached page never serves a different hide setting.
- Combined discovery counts distinct postings, but a posting two sources list under different links can count twice.

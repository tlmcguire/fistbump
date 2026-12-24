# 42. Adjacent-demand recommendations

**Wave:** 2 · **Phase:** K — Market Intelligence (later) · **Effort:** M · **Status:** Shipped (item 42, PR #164, open)
**Wave:** 2 · **Phase:** K — Market Intelligence (later) · **Effort:** M · **Status:** Shipped (item 42, feat/adjacent-demand)
**Depends on:** [41](41-market-intelligence-signals.md) — the data pack, occupation mapping, and demand signals. Personal demand trends (items 26/37) inform the signal without the pack.

## Goal
The "consider this" nudge: *"You're searching for [UX designer]. Adjacent: [Product designer] demand is up 28% and pays 9% more — and 14 postings match your resume at ≥70% fit. Take a look?"* People want the specific job they want for personal reasons, so this is additive context beside their query — never a substitution, never career advice.

## Current state (verified v0.9.2)
- Fit engine computes a deterministic fit percent locally against the imported resume; suggestions already flow through accept/reject/edit.
- `saved_search_runs` gives per-search found/new counts over time; the offer-comparison dialog and tracker store the user's own compensation data.
- No recommendation or nudge surface exists anywhere in the renderer.

## Scope
In:
- **Nudge generation**: an adjacent occupation qualifies when (a) its demand signal is strong (rising postings — own-run-history first, pack sector index as fallback), (b) compensation context is favorable or at least known, and (c) ≥ N postings from the user's searches match their resume at fit ≥ threshold. All computed locally.
- **Nudge surface**: one contextual line near search results / Home, with the evidence inline ("demand +28%, 14 matching roles, median $118k in your metro") and a "why am I seeing this" disclosure naming sources and vintage.
- **Trust controls**: frequency cap (max one nudge per week), per-occupation mute, Settings toggle (ships default-off, discoverable), and a persistent "not now" that suppresses that pairing.
- **Evidence drill-through**: the nudge opens a filtered search of the matching adjacent roles, using the existing query machinery.

Out:
- The data pack and occupation mapping (item 41).
- Replacing or reordering the user's own search results — the nudge never touches result ranking.
- Career-change advice or anything that implies the user's chosen field is wrong.

## Design
- The nudge is a pure function of local signals: adjacent-occupation demand delta × resume-fit matches × compensation context. No remote calls, no profiling beyond what the app already stores.
- Adjacency is defined by the O*NET taxonomy (same occupation family / overlapping skill profiles from item 41's mapping), not by keyword similarity alone.
- Every nudge carries its evidence and its vintage; stale signals (> 90 days) suppress the nudge rather than render stale numbers.

## Phases & tasks
### Phase 1 — Qualification
- [x] Adjacent-occupation selection from the pack taxonomy + demand delta from run history / sector index.
- [x] Fit-gated candidate search (resume fit ≥ threshold, ≥ N postings) reusing the existing query path.

### Phase 2 — Surface + controls
- [x] Nudge line with evidence, "why am I seeing this", drill-through to a filtered search.
- [x] Frequency cap, mute, "not now", Settings toggle (default-off).

### Phase 3 — Tests
- [x] E2E: qualifying signals produce exactly one nudge; caps, mute, and stale-signal suppression hold; no nudge when fit is below threshold.

## API / schema changes
- `GET /v1/suggestions/adjacent` (local computation, cacheable); a `suggestion_mutes` table for muted pairings and "not now" suppressions. No changes to search ranking.

## Acceptance criteria
- [x] A nudge appears only when demand is strong, compensation context is present, and resume fit clears the threshold — and never when the user has muted that pairing.
- [x] At most one nudge per week; "why am I seeing this" names the data sources and vintage.
- [x] Drill-through shows real matching postings from the user's own searches.
- [x] Default-off setting is discoverable in Settings; turning it on produces nudges within one session.
- [x] `go test ./...`, `npm test` pass; e2e covers qualification, caps, mute, and stale-signal suppression.

## Risks & notes
- The failure mode is feeling like pushy career advice: err conservative — a weak signal renders nothing, and personal interest always wins over the nudge.
- Adjacency quality depends on item 41's mapping; if the mapping is weak for an occupation family, suppress rather than guess.
- Keep the evidence numbers identical to what item 41 renders elsewhere — one source of truth, no divergent computations.

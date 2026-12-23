# 73. Pay-vs-market chip

**Wave:** unsequenced (promoted from the "Brainstorm round 2" backlog) · **Phase:** — · **Effort:** S · **Status:** Built on branch `feat/pay-vs-market`
**Depends on:** nothing hard — it reuses the shipped `POST /v1/cost` analysis and the bundled `backend/internal/cost` figures. Sits beside [65](65-salary-breakdown-sankey.md), which draws the same cost analysis as a diagram.

## Goal
Say, in one glance and in plain words, how a posting's pay compares with the market for its role and the user's area: a chip reading "12% below market" on the job page and in the Find detail pane. Deterministic arithmetic on local data; no model call, no network.

## Current state (verified 2026-12-20)
- `cost.Analyze` already rates pay against a market midpoint (`pay.market_mid`, `pay.diff_percent`, `pay.verdict`) for the role, level and place, and returns the data sources and their refresh date.
- Search postings carry only a good/fair/bad `ratings.pay`; the job page (`job3-pay`) and the Find detail pane (`#cost`) both call `cost.analyze` and show a verdict tag and a headline, but no plain percent chip.
- Remote jobs are judged against the user's home location; on-site and hybrid jobs against the job's place.

## Scope
In:
- `pay.market_compare` on the `cost.Analyze` result, `{ percent, direction, label, area, basis, role, level, mid, market_mid, source, updated_at }`, one lookup shared with the existing verdict (the percent always equals `diff_percent`).
- `pay_currency` accepted by `POST /v1/cost` so a search result paying in another currency is not compared.
- `Listing.marketChip` in `app/renderer/js/listing.js`, used by the job page and the Find detail pane. The chip says "estimate" and its tooltip names the data source and the date of the figures.
- es/fr/de strings; Go tests; e2e spec; `docs/api.md`.
Out:
- Any new channel, route or migration: the field rides on the existing `cost:analyze` channel.
- A second market lookup, a per-company or per-employer benchmark, or live salary data.
- Filtering or sorting search results by the percent (the good/fair/bad pay rating and its filter already exist).

## Design
- The chip shows nothing, never a guess, when: the posting lists no pay; the role has no market figure; the place is only the national fallback (a remote job with no home location, or an unplaceable location); the location is outside the US; or the pay currency is not US dollars (the market figures are US data, and a converted salary is not comparable).
- Tone: above market is the good tone, below market the urgent tone, at market the neutral warn tone. Colors reuse the existing `--success`, `--warn` and `--urgent` tokens, so every theme works.
- The label text is built from fixed phrases ("{0}% below market", "{0}% above market", "At market") so every language file translates it by key.
- "Estimates, not quotes": the chip carries the word "estimate", and its tooltip repeats it with the arithmetic inputs, the data source and its date.

## Phases & tasks

### Phase 1 — Backend
- [x] `cost.MarketCompare` on `Pay`, built in `Analyze`; `pay_currency` on `POST /v1/cost`. Go tests: above, below, exact label, remote uses home, no pay, unknown role, non-USD pay, national fallback, outside the US.

### Phase 2 — Renderer
- [x] `Listing.marketChip`; wired into the job page's pay section and the Find detail pane's cost section; styles in `v3.css`; es/fr/de strings.

### Phase 3 — Docs & tests
- [x] `docs/api.md`; e2e spec `e2e/pay-vs-market.spec.js` (below, above, no pay, unknown role, non-USD, saved job page).

## API / schema changes
- `POST /v1/cost` request gains optional `pay_currency`; the response's `pay` gains `market_compare` (null when not comparable). No new channel, no migration.

## Acceptance criteria
- [x] A posting with listed USD pay for a known role in a placeable area shows "N% above/below market" with the word "estimate" and a tooltip naming the source and its date.
- [x] A posting with no pay, an unknown role, an unplaceable place or non-USD pay shows no chip.
- [x] The percent equals the one the pay card already reports; no network or model call is made.

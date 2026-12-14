# 21. Posting currency handling

**Wave:** 2 · **Phase:** F — Search Scope · **Effort:** M · **Status:** Done
**Depends on:** nothing directly; interacts with `cost` analysis and pay filters.

## Goal
Postings that list pay in EUR, GBP, CAD, INR, or any currency are understood: shown honestly, converted for pay filters and cost-of-living ratings, and never silently misread as USD.

## Current state (verified 2026-12-13)
- `Posting.PayMin/PayMax` are documented as "yearly USD"; pay extraction lives in the Greenhouse pay package (`backend/internal/connectors/greenhouse/pay.go`) and per-connector parsers.
- Pay filters (`pay_min`, `pay_max`, `require_pay`) and the `cost` ratings assume USD yearly figures.
- The `cost` package already ships a static data file with an updater script (`backend/internal/cost/`, `scripts/update-cost-data.js`) — the same offline pattern fits exchange rates.

## Scope
In:
- Currency detection in pay extraction (symbols, codes, "per annum" phrasing, localization like "1.000 €" vs "1,000").
- `Posting.PayCurrency` field; raw figures kept alongside converted USD for display honesty.
- Offline FX conversion using a bundled static rate table, refreshed by an updater script in the same style as cost data.
- Pay filters and ratings operate on converted USD; results show the original currency and rate date.
Out:
- Live FX APIs (breaks offline-first); the static table is refreshed at build/release time.
- Hourly/daily/equity normalization beyond what pay extraction already handles.

## Design
- Detection order: explicit code (EUR/GBP/…/$/€/£) → locale number format → company-country heuristic from the posting location. Ambiguous cases ($ alone with a US-looking location) stay USD; ambiguous elsewhere become "currency unknown" and are excluded from pay filters, not guessed.
- `Posting` gains `PayCurrency` (ISO code, empty = unknown/USD) and keeps pay fields in USD-after-conversion plus `PayRawMin/Max` strings for display.
- The FX table is tiny (30 currencies × 1 rate + date); bundled in the backend resources, updated by `scripts/update-fx-data.js` in CI like cost data.

## Phases & tasks

### Phase 1 — Extraction
- [x] Currency detection in each connector's pay parser; unit tests with fixtures per currency and format.
- [x] `Posting.PayCurrency`, `PayRawMin/Max` fields; api.md shared shape update.

### Phase 2 — Conversion
- [x] Static FX table + loader + `scripts/update-fx-data.js`.
- [x] Conversion applied before pay filters and cost ratings; rate date surfaced in UI tooltips.

### Phase 3 — Renderer
- [x] Result cards show original pay ("€90,000 ≈ $98,000"); pay filter labels note "converted".
- [x] Unknown-currency postings show pay as listed, with no rating.

### Phase 4 — Docs & tests
- [x] api.md, user guide; e2e with a fixture posting in EUR.

## API / schema changes
- `Posting` shape: `pay_currency`, `pay_raw_min`, `pay_raw_max` (response-only; no jobs table change unless saved jobs should keep raw pay — recommend adding `jobs.pay_currency` in the same migration).

## Acceptance criteria
- [x] A EUR posting is never compared against USD pay filters as if it were EUR=USD.
- [x] Converted figures carry a visible rate date; filters state they convert.
- [x] Ambiguous currency postings are excluded from pay filters rather than guessed.
- [x] Fixtures cover at least EUR, GBP, CAD, INR and US formats.
- [x] `go test ./...` passes; e2e covers one non-USD posting end to end.

## Build notes (Wave 2)
- New `internal/fx` package: a bundled `fx.json` (30 currencies, one rate per USD, plus a date) with `Rate`, `Known`, `ToUSD` and `Updated`. It ships with the app and is never fetched at search time, so conversions are deterministic and offline. `scripts/update-fx-data.js` refreshes it from the ECB reference rates (HTTPS-only, shape- and plausibility-checked) and now runs in the monthly `update-cost-data.yml` workflow alongside the cost sources.
- `greenhouse.ParsePay(text, location)` now returns a `Pay` struct: USD `Min`/`Max` after conversion, the listed `Currency` ("" = USD), the figures as written (`RawMin`/`RawMax`), the rate date, and an `Unknown` flag. `Pay.Apply` writes them onto a `Posting`, which gains `pay_currency`, `pay_raw_min`, `pay_raw_max`, `pay_rate_date` and `pay_unknown` (all response-only; no jobs-table migration — saved jobs keep the converted USD figures, which is what the rest of the app documents).
- Detection order as designed: an explicit code (EUR/GBP/CAD/INR/…) or an unambiguous mark (US$, CA$, €, £, ₹) names the currency; European number grouping (1.000, 1.000,50, 60.000 €) is parsed for euro-area figures; a bare `$` is decided by the posting's place — a US-looking location (state code, state or country name, remote, or empty) reads it as USD, anywhere else it is ambiguous. A bare `¥` is never dollars. Country words next to the figure (Canada, Australia) make a bare `$` ambiguous regardless of the stored location.
- Ambiguous pay sets `PayUnknown` with zero figures and the raw text kept for display. `Query.FiltersPay()` (a pay range or `require_pay`) drops such postings in both the Greenhouse fill loop and `customPostingMatches`, so they are excluded from pay filters rather than guessed; they still appear on unfiltered searches, shown as listed.
- Conversion happens once, at extraction, so the pay filters and the `cost` ratings compare the same converted USD numbers — no display-only conversion. Recruitee's structured salary now converts any known currency instead of accepting USD only.
- Renderer: the pay reads as `€90,000-€100,000 ≈ $97k-$108k`, with a tooltip giving the rate date (or why the currency is unknown); the pay filter chips say "(converted)". The meta line grew a dedicated pay span so the conversion note can hang off it without disturbing the rest of the row.
- Tests: `internal/fx` (table sanity, conversion), `greenhouse/pay_test.go` (US, EUR, GBP, CAD, INR, European grouping, ambiguous cases, `usLocation`), `greenhouse/pay_currency_test.go` (the pipeline converts a euro range and drops an unknown one under a pay filter), `api/pay_currency_test.go` (`customPostingMatches` excludes unknown pay), `e2e/currency-search.spec.js` (euro card with conversion and rate date, unknown-currency card, converted chip).

## Risks & notes
- FX rates drift; the static table is honest about its date and clearly better than misreading currency.
- Do not convert for display only — filters and ratings must use the same converted numbers or users get contradictions.
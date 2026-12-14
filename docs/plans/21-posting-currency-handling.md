# 21. Posting currency handling

**Wave:** 2 · **Phase:** F — Search Scope · **Effort:** M · **Status:** Planned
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
- [ ] Currency detection in each connector's pay parser; unit tests with fixtures per currency and format.
- [ ] `Posting.PayCurrency`, `PayRawMin/Max` fields; api.md shared shape update.

### Phase 2 — Conversion
- [ ] Static FX table + loader + `scripts/update-fx-data.js`.
- [ ] Conversion applied before pay filters and cost ratings; rate date surfaced in UI tooltips.

### Phase 3 — Renderer
- [ ] Result cards show original pay ("€90,000 ≈ $98,000"); pay filter labels note "converted".
- [ ] Unknown-currency postings show pay as listed, with no rating.

### Phase 4 — Docs & tests
- [ ] api.md, user guide; e2e with a fixture posting in EUR.

## API / schema changes
- `Posting` shape: `pay_currency`, `pay_raw_min`, `pay_raw_max` (response-only; no jobs table change unless saved jobs should keep raw pay — recommend adding `jobs.pay_currency` in the same migration).

## Acceptance criteria
- [ ] A EUR posting is never compared against USD pay filters as if it were EUR=USD.
- [ ] Converted figures carry a visible rate date; filters state they convert.
- [ ] Ambiguous currency postings are excluded from pay filters rather than guessed.
- [ ] Fixtures cover at least EUR, GBP, CAD, INR and US formats.
- [ ] `go test ./...` passes; e2e covers one non-USD posting end to end.

## Risks & notes
- FX rates drift; the static table is honest about its date and clearly better than misreading currency.
- Do not convert for display only — filters and ratings must use the same converted numbers or users get contradictions.
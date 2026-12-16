# 65. Sankey diagram for salary breakdown

**Wave:** unsequenced (top priority, user request) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/salary-breakdown-sankey` (top priority in the roadmap)
**Depends on:** nothing hard — it builds on the shipped offer comparison (`POST /v1/cost/compare` and the Tracker compare dialog). Complements [41](41-market-intelligence-signals.md)'s compensation trends; the salary negotiation prep sheet and offer decision tracker backlog ideas in the roadmap consume this.

## Goal
Show where comp actually comes from and what is left: a Sankey diagram of each offer's total compensation — base, bonus, annualized equity and signing bonus flowing through deductions (taxes, retirement, insurance) into estimated net pay — with 2–5 offers side by side so component-level differences are visible at a glance. Deterministic arithmetic on local data; no model calls, nothing leaves the machine.

## Current state (verified 2026-12-15)
- `POST /v1/cost/compare` (`backend/internal/api/cost_compare.go`) compares 2–5 offers: `pay_min`/`pay_max`, `bonus`, `annual_equity`, plus location, work mode and posting text; reads the profile's home location and minimum desired pay.
- The Tracker's compare dialog (`openCompareOffers` in `app/renderer/views/tracker/tracker.js`) already collects base, bonus and equity per offer — base prefilled from the job's `pay_min`/`pay_max` midpoint — and renders a result table with market pills.
- `backend/internal/cost` holds the pay-competitiveness analysis, benefits extraction from posting text, and bundled US cost-of-living figures (`sources.json`); its positioning is "estimates, not quotes".
- Jobs carry `pay_min`/`pay_max` (see `docs/schema.md`); connectors parse posted pay (`backend/internal/connectors/greenhouse/pay.go` and friends).
- No offers table in the DB — offers are ad hoc per comparison request. No chart library in `package.json`; item 37 established the inline-SVG chart pattern in the Tracker.

## Scope
In:
- Extend `/v1/cost/compare` with optional per-offer components and deductions (effective tax %, retirement %, insurance $/yr, signing bonus) and a `breakdown` per offer in the response: components → deductions → estimated net.
- Sankey renderer: inline SVG in the compare dialog — component column on the left, deduction outflows in the middle, net pay on the right — theme-safe across all 23 themes, reduced-motion aware, hover tooltips showing the arithmetic behind each flow.
- Deduction inputs in the dialog's offer cards, with the last-used assumptions remembered locally so re-comparisons don't start from zero.
Out:
- Tax-bracket simulation or state-by-state tax tables: user-entered rates only; a real tax engine is out of scope and would break the "estimates, not quotes" positioning.
- Reading deductions from posting text (postings rarely state net pay; user-entered only).
- Changes to the existing market-pill ratings or the cost-of-living analysis.

## Design
- Flows: one node per component (base, bonus, equity, signing), deduction outflows from gross (taxes, retirement, insurance), net pay as the final node. All values annual USD.
- Arithmetic is deterministic Go in the `cost` package; the renderer only draws what the API returns. Net = gross − deductions; when deductions are absent the diagram shows gross only — nothing is guessed.
- Sankey layout is a small fixed-column routine (no dependency): node heights proportional to values, cubic-bezier ribbons. Reuse the chart tones item 37's Tracker charts use so the views look consistent.
- Multi-offer: one stacked Sankey per offer, offer-colored ribbons; readability at 2–5 offers beats a merged single diagram (the endpoint already caps at 5).
- Accessibility: `role="img"` on the SVG plus a "View as table" fallback like item 37's charts; reduced motion skips ribbon transitions.

## Phases & tasks

### Phase 1 — Backend
- [x] Extend the compare request/response with components, deductions and `breakdown`; unit tests with fixture offers (hand-computed totals; edge cases: zero bonus/equity, missing deductions, 2 and 5 offers).

### Phase 2 — Renderer
- [x] Inline-SVG Sankey in the compare dialog with tooltips and table fallback; deduction inputs per offer card with local persistence of last-used assumptions; theme and reduced-motion pass.

### Phase 3 — Docs & tests
- [x] `docs/api.md` entry for the compare extension; `docs/schema.md` if the assumption persistence lands; user-guide paragraph; e2e for diagram presence with seeded data.

## API / schema changes
- `POST /v1/cost/compare` request gains, per offer, optional `deductions` `{ "tax_percent"?, "retirement_percent"?, "insurance_yearly"?, "signing_bonus"? }`; the response gains a `breakdown` per offer. No new tables unless the assumption persistence lands, in which case it is a small profile-level record documented in `schema.md`.

## Find-tab compensation toggle (added)
- [x] In the Find tab, the "Pay and cost of living" section of an opened result carries a
      small, round **Visual**/**Numeric** toggle beside its heading: the tables of pay and
      cost-of-living figures, or a monthly pay-flow diagram.
- [x] The diagram is drawn from the cost analysis's own lifestyle figures (`cost.analyze`),
      the same numbers the tables show — pay per month splitting into taxes and take-home,
      take-home splitting into living costs and what is left over — so the two views can
      never disagree. No backend change, no reliance on the compare dialog's assumptions.
- [x] The toggle is per viewing, and absent when no lifestyle analysis comes back. The
      earlier glance and Jobs-list placements were removed; geometry helpers are shared
      via `app/renderer/js/sankey.js`.

## Acceptance criteria
- [x] Every figure traces to user-entered or posting-parsed data; drawing the diagram makes no network or model call.
- [x] 2–5 offers render side by side and component-level differences are obvious without hovering.
- [x] Totals match hand-computed numbers on fixture data, including offers with no bonus/equity and offers with no deductions.
- [x] Diagrams render in all 23 theme variants and pass the reduced-motion check.
- [x] `go test ./...` and the Playwright e2e suite pass.

## Risks & notes
- Net-pay figures invite over-trust: label them "estimate" everywhere and never present them as quotes, matching the cost package's existing positioning.
- Sankey readability degrades past five offers; the compare endpoint's 2–5 cap is the guardrail.
- Ribbon colors must stay distinguishable across all themes; reuse the existing chart/cost-pill tone tokens rather than inventing new ones.
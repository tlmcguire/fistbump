# 37. Response-rate analytics

**Wave:** 2 · **Phase:** I — Tracker & Applications · **Effort:** S · **Status:** Done (Wave 4, branch `feat/wave4-tracker-crm`)
**Depends on:** [34](34-application-activity-log.md) makes the numbers richer (time-in-stage), but the base feature works on current application data.

## Goal
See how the search is actually performing over time: applications per week, response rate (Applied → Interviewing+), time-to-first-response, and which role types convert. Local data, local charts — no accounts, no cloud analytics.

## Current state (verified 2026-12-13)
- `GET /v1/applications/stats` exists with stage conversion counts and top missing skills (`applications_extra.go`); it is a snapshot, not a time series.
- Applications carry `date_applied`, `status`, `created_at`; with item 34's event log, stage-change dates become available.
- Home and Tracker already render a compact stats card.

## Scope
In:
- Extend `/v1/applications/stats` (or a new `/v1/applications/timeline`) with weekly buckets: applications started, stages reached, response rate per week, rolling 4-week average.
- Time-in-stage: days between stage changes (from item 34 events when present; fallback to `date_applied` and current status).
- Role-type breakdown: group by target position or a simple keyword bucket from job titles (engineer/analyst/designer/other) — deterministic, no model.
- Renderer: small line/bar charts in the existing stats card (inline SVG, no chart library — keep the bundle small).
Out:
- Predictions or "optimal application volume" advice.
- Company-level conversion (needs more data than exists; revisit later).

## Design
- Weekly buckets computed in SQL/Go over application rows; sparse weeks render as zero, not gaps.
- Response rate = applications that reached Interviewing or Offered ÷ applications with `date_applied` set, per week of `date_applied`.
- Charts are theme-safe: use existing chart tokens from the overhaul palette; honor reduced-motion.

## Phases & tasks

### Phase 1 — Backend
- [x] Timeline aggregation + role-type bucketing; unit tests with fixture dates (including sparse weeks).

### Phase 2 — Renderer
- [x] Inline SVG charts in the stats card; tooltips with exact numbers; accessible table fallback.

### Phase 3 — Docs & tests
- [x] api.md stats extension; user guide; e2e for chart presence with seeded data.

## API / schema changes
- `/v1/applications/stats` response gains `timeline` and `by_role`. No DB change (item 34's table is read when present).

## Acceptance criteria
- [x] Weekly buckets match hand-computed numbers on fixture data, including empty weeks.
- [x] Response rate only counts applications with a real applied date.
- [x] Role buckets are deterministic and documented (keyword list in api.md).
- [x] Charts render in all themes and pass the reduced-motion check.
- [x] `go test ./...` passes.

## Risks & notes
- Small datasets make rates jittery; show counts alongside rates and a rolling average to avoid misleading spikes.
- Keep the endpoint fast: one pass over applications, no connectors, no models.
# 79. Time-to-apply analytics

**Wave:** unsequenced · **Phase:** — · **Effort:** S · **Status:** Built on branch `feat/time-to-apply`
**Depends on:** [37](37-response-rate-analytics.md) (stats endpoint, chart pattern, "responded" definition). Promoted from the "Personal intelligence" backlog bullet.

## Goal
Answer "do my replies come from applying early?" from the person's own data: response rate by days between a posting appearing and the application. Deterministic arithmetic, no model, nothing leaves the machine.

## Current state (verified 2026-12-20)
- `GET /v1/applications/stats` already returns `timeline` and `by_role`; `reachedInterviewingOrOffered` defines a response.
- Jobs store `created_at` and `searched_at`; no connector posted date is persisted. Saved searches record `first_seen_at` per posting key (`search_seen`), which `enrichSeenJobs` attaches to jobs.

## Scope
In:
- `by_speed` and `speed_basis` on the stats response; a "By speed to apply" Tracker block with an insight line and table fallback; es/fr/de strings.
Out:
- Persisting connectors' own posted dates (would need a migration); guessing dates for applications without them; any causal claim.

## Design
- Days to apply = `date_applied` minus the posting date, whole UTC days. Posting date = earliest search sighting, else `job.created_at`. The API reports which was used (`speed_basis`).
- Buckets: same day (`0`), `1-3`, `4-7`, `8-14`, `15+`. Only non-empty ones are returned.
- Missing dates and negative gaps (applied before the job existed locally, usually back-dated entries) are excluded and counted, not clamped.
- Insight: at least 10 counted applications, and the best bucket (at least 3 applications) must beat the next qualifying bucket by 15 points with at least one reply. Otherwise a small-sample or "nothing stands out" note.

## Phases & tasks
- [x] Go aggregation, endpoint wiring, unit and endpoint tests (bucket boundaries, missing dates, negative gap, responded detection).
- [x] Tracker block, insight, table fallback, locale strings.
- [x] e2e spec, `docs/api.md`.

## API / schema changes
- Stats response gains `by_speed` and `speed_basis`. No migration.

## Acceptance criteria
- [x] Boundaries 0/1/3/4/7/8/14/15 land in the right bucket.
- [x] Applications without an applied or posting date, or with a negative gap, are excluded and counted.
- [x] An insight appears only with 10+ applications and a clear leader.
- [x] The table fallback carries the same numbers.

## Risks & notes
- `job.created_at` for a manually pasted job is when it was saved, which can be long after posting; the block says how days are counted. Small buckets are shown with counts so they are not over-read.

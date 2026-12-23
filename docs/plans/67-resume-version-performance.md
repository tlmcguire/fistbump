# 67. Resume-version performance

**Wave:** unsequenced (★ backlog) · **Effort:** S · **Status:** shipped on `feat/resume-version-performance`
**Depends on:** 37 (response-rate analytics). Applications already record `base_resume_id` and `tailored_resume_id`.

## Goal
Show which resume version gets replies: the response rate per version, so "General got 1 reply in 6; Data focus got 3 in 4" is visible at a glance. Deterministic local math on data the app already holds.

## Design
- `GET /v1/applications/stats` gains `by_resume`. It counts sent applications only (an applied date, or a stage past Saved), grouped by base resume and by whether a tailored copy went out. A response means reaching Interviewing or Offered, now or at any point in the activity log, which is item 37's definition.
- Applications without a recorded resume get their own "No resume recorded" row, rather than being dropped. A deleted resume keeps its id with the label "Deleted resume".
- Tracker analytics: a "By resume version" bar block, shown once there are two rows to compare, plus a matching table in the accessible fallback. A note warns while any row has fewer than 5 applications.

## Acceptance
- [x] Rates match the activity log and the stage definitions used by the rest of the analytics.
- [x] Unsent (Saved) applications never count.
- [x] Small samples are labelled; nothing leaves the machine.

# 35. Follow-up & thank-you draft templates

**Wave:** 2 · **Phase:** I — Tracker & Applications · **Effort:** S · **Status:** Done (Wave 4, branch `feat/wave4-tracker-crm`)
**Depends on:** the drafts machinery (`backend/internal/api/drafts.go`, kinds cover_letter/qa/interview_prep). Item 16 optional.

## Goal
The Kit grows the short emails job seekers actually send: a post-interview thank-you, a follow-up after silence, and a withdrawal note — grounded in the same resume facts and the same accept-before-send review as cover letters.

## Current state (verified 2026-12-13)
- Draft kinds `cover_letter`, `qa`, `interview_prep`, `questions` exist with resume-grounded prompts, guardrails, and an iterate-on-instruction flow (`drafts.go`).
- The Kit workspace in Tailor renders draft cards with Instant vs AI modes and export.
- No follow-up/thank-you kinds exist.

## Scope
In:
- New draft kinds: `thank_you`, `follow_up`, `withdrawal`.
- Prompt templates per kind with tone controls (brief/warm/formal) and length caps (these are short emails, not letters).
- Grounding: reuse the resume-fact verification and guard pipeline; thank-you/follow-up may reference the job's skills and the application's stage from the tracker.
- Kit UI: kind selector on draft cards; one-click copy (already exists) plus per-kind export.
Out:
- Sending email from the app (no mail integration; copy/export only).
- Scheduling send times.

## Design
- `POST /v1/jobs/{id}/drafts` accepts the new kinds; validation extends the existing kind check.
- Templates live beside the existing prompt strings in `drafts.go`; each names its constraints (e.g. thank-you: ≤ 150 words, no new claims about the candidate).
- Follow-up drafts may use the application's `date_applied`/stage for honest timing language ("It has been two weeks since…") when tracked.

## Phases & tasks

### Phase 1 — Backend
- [x] Kind validation + prompt templates + guard constraints; unit tests per kind.

### Phase 2 — Renderer
- [x] Kit kind selector; per-kind card layout (shorter, email-shaped); copy/export wiring.

### Phase 3 — Tests & docs
- [x] E2E: generate a thank-you for a tracked job; copy works; engine badge honest.
- [x] api.md kind list; user guide Kit section.

## API / schema changes
- Draft kind list extended (no schema change; drafts store kind as text).

## Acceptance criteria
- [x] All three kinds generate with the configured engine and pass the same guard checks as cover letters.
- [x] Drafts stay short (word caps enforced in prompts and validated after generation).
- [x] No fabricated claims: grounding tests prove resume facts are the only personal content.
- [x] Copy and export work per kind; engine badge is truthful.
- [x] `go test ./...` and e2e pass.

## Risks & notes
- Keep tone controls few (brief/warm/formal) — option sprawl hurts more than it helps.
- Follow-up timing language must come from real dates, never invented ones.
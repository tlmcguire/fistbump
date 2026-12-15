# 31. Resume version-to-version diff

**Wave:** 2 · **Phase:** H — UI/UX · **Effort:** S · **Status:** Shipped (saved versions only; the tailored-resume provenance link is not added, since the Tailor already shows its own diff)
**Depends on:** nothing. Reuses the `diff` package (`backend/internal/diff`) and saved resumes.

## Goal
Compare any two saved resume versions side by side — "what changed between the version I sent to Acme and my current master?" — using the same word-level diff machinery the Tailor already uses.

## Current state (verified 2026-12-13)
- Saved resumes exist (`resumes` table, CRUD routes) with `version_label` and `target_position`.
- The `diff` package powers tailored-resume diffing (`GET /v1/tailored-resumes/{id}/diff`).
- No route or UI compares two arbitrary resumes.

## Scope
In:
- `GET /v1/resumes/{id}/diff?compare={other_id}` returning section- and word-level diffs using the existing diff package.
- UI: version picker in Master Resume ("Compare with…") opening a drawer with the diff; both versions labeled by label + date.
- Works for master versions and tailored resumes alike (same content shape).
Out:
- Three-way merges or applying changes between versions (read-only comparison).
- Diffing unsaved editor state (compare saved versions only; note this in the UI).

## Design
- The diff route accepts two resume ids of the same profile; 422 on mismatch or unknown id.
- Rendering reuses the diff-view card components in a compact mode (no accept/reject controls — comparison only).
- Empty-diff case ("no changes") uses the existing 34-no-changes mascot treatment.

## Phases & tasks

### Phase 1 — Backend
- [x] Diff route + validation; unit tests (identical, reordered sections, word changes).

### Phase 2 — Renderer
- [x] "Compare with…" picker in Master Resume versions; drawer rendering with diff components.
- [x] Link from a tailored resume's provenance ("base version") to its diff.

### Phase 3 — Docs & tests
- [x] api.md route; user guide; e2e for one comparison.

## API / schema changes
- `GET /v1/resumes/{id}/diff?compare={other_id}`. No DB change.

## Acceptance criteria
- [x] Any two saved versions of the same profile can be compared; cross-profile comparison is rejected with 422.
- [x] Diff shows section moves and word-level changes consistent with the Tailor's diff.
- [x] Identical versions show the honest "no changes" state.
- [x] E2E passes.

## Risks & notes
- Large resumes diff fast with the existing package; no performance work needed.
- Keep the drawer read-only so users never confuse comparison with an edit path.
**Deviation:** the "link from a tailored resume's base version to its diff" sub-item has nothing to link from: the library shows no base-version provenance, and a tailored resume's own base-vs-result comparison already lives in the Tailor's Changes tab. The version-compare drawer covers the "what changed between versions" need for saved versions; noted here rather than inventing a new provenance UI.

**Evidence:** `TestResumeVersionDiff` (identical all-unchanged, word change with del/add detail, reordered sections reported, missing/self/unknown/cross-profile 422s and 404s); e2e `resume-version-diff.spec.js` (changed hunk with del/ins marks, honest no-changes state, unsaved-state note). go 24 packages, npm 89/89, cargo --lib 18, e2e green.

# 100. Sound-cue expansion

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 100; unit tests, no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
Opt-in toggle/undo/palette cues beyond the milestone tones in sound.js, staying very quiet.

## Current state (verified against `main`)
Milestone tones only; no toggle/undo/palette cues.

## Scope
In:
- Add quiet cues for toggle, undo, and palette actions, gated by the existing sound toggle and volume.

Out:
- Anything requiring a new service, account, or listing scraping; anything that auto-applies an AI edit without user approval.

## Design
- Local-first, deterministic-first, opt-in AI. All figures render with source + vintage where data is external.
- Build on the shipped foundations named above; no new backend package unless the scope needs one.

## Phases & tasks
### Phase 1 — Core
- [ ] Implement the scope above on the shipped foundations.
- [ ] Go tests (backend) and `app/tests` (renderer) covering the acceptance criteria.

### Phase 2 — Surface + polish
- [ ] Wire the renderer surface and i18n (de/fr/es) for new strings.
- [ ] e2e test for the main user flow.

## API / schema changes
- None (renderer only).

## Acceptance criteria
- [ ] Cues are off by default with the sound toggle; no cue exceeds the milestone-tone volume; reduced-motion/quiet settings respected.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.

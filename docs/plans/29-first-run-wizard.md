# 29. First-run setup wizard

**Wave:** 2 · **Phase:** H — UI/UX · **Effort:** M · **Status:** Shipped (renderer-only; completion flag is the `onboarded` preference rather than a backend setting)
**Depends on:** nothing. Renderer-only; coordinates with existing onboarding poses.

## Goal
A new user gets from install to first useful result in one guided flow: meet Pico, import or paste a resume, set target positions and preferred mode, run a first search, and land on a result — instead of facing a blank Master Resume form (the critique's "Jordan" red flag).

## Current state (verified 2026-12-13)
- An intro pose exists (`mascots/intro/meet-pico.png`) and Home shows greetings, but there is no wizard or completion state.
- Profile fields exist (`full_name`, `target_positions`, `preferred_mode`, `home_location`, `min_desired_pay`) and power Home's match features.
- Resume import supports PDF/DOCX/ODT/MD/TXT and paste.

## Scope
In:
- A first-run wizard shown when no profile exists and onboarding is not marked complete: 4 steps — Welcome (Pico), Resume (import/paste/skip), Goals (target positions, mode, location), First search (runs a saved-style search with defaults from goals).
- Skip and "do it later" on every step; the wizard never blocks using the app.
- Completion flag in settings (`onboarding.completed`) so it shows once; re-runnable from Settings ("Replay setup").
- Progress affordance: step dots, Back/Next, Esc to exit.
Out:
- Account creation, cloud anything, tutorial tooltips beyond step 4.
- Changing the import flow itself.

## Design
- The wizard is a modal flow over existing views; step 2 embeds the existing import component, step 4 embeds the existing search bar, so no logic is duplicated.
- Defaults from goals seed the first search's query (keywords from target positions, work mode from preferred mode); results render with the existing pipeline including fit.
- Pico poses per step from the existing mascot set (brand guardrail: use artwork verbatim).

## Phases & tasks

### Phase 1 — Flow shell
- [x] Wizard component: steps, dots, Back/Next/Skip, Esc; focus trap; theme-safe.
- [x] Completion flag via settings; trigger condition (no profile && !completed).

### Phase 2 — Steps
- [x] Step 1 welcome with Pico intro pose.
- [x] Step 2 resume import (reuse import component; paste alternative).
- [x] Step 3 goals form bound to profile PUT.
- [x] Step 4 first search seeded from goals; lands on results with a "what's next" hint (Tailor/Track).

### Phase 3 — Tests & docs
- [x] Unit: trigger condition, completion flag, skip paths.
- [x] E2E: fresh database → wizard → profile saved → first search shows results.
- [x] User guide "First run" section; release checklist note.

## API / schema changes
- Settings key `onboarding.completed` (bool). No schema change.

## Acceptance criteria
- [x] A fresh install shows the wizard once; completing or skipping it never shows it again.
- [x] Skipping any step leaves the app fully usable.
- [x] Finishing step 3 saves the profile; step 4 search runs without extra clicks.
- [x] "Replay setup" in Settings re-runs the wizard.
- [x] E2E passes; all steps keyboard-operable.

## Risks & notes
- Do not gate the app behind the wizard; it is an invitation, not a wall (PRODUCT.md: guidance without getting in the way).
- Keep step 4 honest: if search fails (offline), offer paste-a-link instead of an error dead-end.
# 104. "More like this"

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 104; deterministic saved-jobs match, surfaced on search results, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Similar jobs from one posting via the opt-in semantic search.

## Current state (verified against `main`)
Semantic search (item 22) and GET /v1/jobs/{id}/similar exist; no "More like this" surface on search results.

## Scope
In:
- Surface similar postings from a search result using the shipped semantic index, opt-in only.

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
- Reuses GET /v1/jobs/{id}/similar.

## Acceptance criteria
- [ ] Similar jobs appear only when semantic search is enabled; results rank by similarity; no model call when disabled.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.

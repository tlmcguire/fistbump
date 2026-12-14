# 23. Skill-first search

**Wave:** 2 · **Phase:** F — Search Scope · **Effort:** M · **Status:** Done
**Depends on:** nothing. Builds on `backend/internal/parser/skills.go` and the existing Fit pipeline.

## Goal
Search by what a job requires, not just what it is called: "jobs that require Rust and Kubernetes" as a first-class query, so users filter on skills the way they actually think about fit — and results rank by how many of those skills the posting names.

## Current state (verified 2026-12-13)
- `parser.Skills` extracts tech/soft skills from posting text; `analyze` compares them with the resume deterministically.
- `Query.Keywords` matches title/text words; there is no way to say "must require these skills".
- Fit filtering (`min_fit`, `max_missing`) exists but is resume-relative, not a pure skill requirement filter.

## Scope
In:
- `Query.Skills []string`: postings must name (required or preferred, configurable) every listed skill to pass.
- Skill matching reuses the parser's skill vocabulary and synonym handling (e.g. "JS" ≈ "JavaScript") so users need not guess exact tokens.
- Ranking: postings naming more of the listed skills rank higher; a "skills named" column on results.
- Saved searches persist skill queries; the search UI gets a skills chip input.
Out:
- Semantic skill matching is item 22, shipped in v0.9.1 as semantic search; this stays deterministic and explainable.
- Skill demand analytics across boards (later idea, fits Phase G).

## Design
- Validation: max 12 skills, each ≤ 40 chars; case-insensitive; match against required skills by default, with a `skills_scope` option (`required`, `any`).
- Implementation: after connectors fetch postings, filter by parser-extracted skills before fit/rating computation, so expensive steps run only on survivors.
- Synonyms come from the existing skills package; unknown tokens match literally.

## Phases & tasks

### Phase 1 — Backend
- [x] Query field + validation; filter stage in the search pipeline.
- [x] Synonym-aware matching tests; ranking bump for multi-skill matches.

### Phase 2 — Renderer
- [x] Skills chip input in the filters panel; results show named skills.
- [x] Saved-search round-trip for skill queries.

### Phase 3 — Docs & tests
- [x] api.md Query shape; user guide; e2e with fixture postings requiring/omitting skills.

## API / schema changes
- `Query.skills`, `Query.skills_scope`. No DB change (queries stored as JSON).

## Acceptance criteria
- [x] "Require Rust + Kubernetes" returns only postings naming both (or either, per scope setting).
- [x] Synonyms match ("js" finds "JavaScript" postings).
- [x] Results rank by how many listed skills are named.
- [x] Deterministic fit percents are unchanged by this feature.
- [x] `go test ./...` and e2e pass.

## Build notes (Wave 2)
- `Query.Skills` + `Query.skills_scope` (`required` default, `any`). Validation caps at 12 skills, each ≤ 40 chars; empty entries and a bad scope are `422`. A skills-only query counts as something to search by (no keyword fallback).
- The connectors package cannot import the parser (parser imports connectors), so the counting hook follows the established `FitOf`/`RateOf` pattern: the API layer sets `Query.SkillsNamed func(text) int` once in `runSearch`, where every search path goes through. It counts via the parser's dictionary (`ContainsSkill`, so synonyms count: "js" → JavaScript) with literal whole-word fallback (`ContainsTerm`) for tokens the dictionary does not know. `normalizeSkills` trims, drops empties and keeps one spelling per canonical skill, so "js" + "JavaScript" in one query count once.
- Greenhouse pipeline: the skill filter runs in the fill loop, before `annotateFit`/`annotateRatings`, so those only run on survivors; a posting whose text could not be read cannot show it names the skills and does not pass. On a relevance search the survivors are re-sorted by `skills_named` (stable, so ties keep relevance order); newest and score sorts stand unchanged.
- Custom-ATS path (lever/ashby/ats): listings that already carry text are filtered inline before the fit step; the rest wait for `finishCustom`, whose enrich trigger now includes `HasSkills()`. After enrichment the filter runs again (idempotent), and the relevance sort puts higher `skills_named` first.
- `Posting.skills_named` is search-results only (`omitempty`), shown as a pill: "All skills named" or "N of M skills".
- Renderer: comma-separated **Require skills** input + **All of them/Any of them** scope select in the filters panel (chips UI deferred, same call as item 20); both ids registered in FORM_IDS (saved-search round-trip, `sameSearch`) and FILTER_IDS (badge count); the query carries `skills`/`skills_scope`; a "Requires …" chip removes both; the nothing-to-search check counts skills.
- Saved searches: `pinnedSearchFields` gained `search-skills`/`search-skills-scope`; `savedConnectorQuery` splits and trims them, so scheduler runs and agent routes re-run the same query.
- Tests: `skills_query_test.go` (validation, scope semantics), `greenhouse/skills_test.go` (pipeline filter + ranking + unchanged no-skill search), `skills_search_test.go` (normalize, synonyms, literal fallback, saved-search round-trip, custom-path end-to-end), `e2e/skills-search.spec.js` (query shape, pills, chip removal, any scope, skills-only search). Fit percents are untouched: the filter only drops postings before fit runs.

## Risks & notes
- Skill vocabulary gaps will cause misses; log unmatched skill queries to guide vocabulary additions.
- Keep the filter cheap: it runs before description-heavy rating steps.
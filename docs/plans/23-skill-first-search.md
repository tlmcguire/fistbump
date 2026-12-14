# 23. Skill-first search

**Wave:** 2 · **Phase:** F — Search Scope · **Effort:** M · **Status:** Planned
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
- [ ] Query field + validation; filter stage in the search pipeline.
- [ ] Synonym-aware matching tests; ranking bump for multi-skill matches.

### Phase 2 — Renderer
- [ ] Skills chip input in the filters panel; results show named skills.
- [ ] Saved-search round-trip for skill queries.

### Phase 3 — Docs & tests
- [ ] api.md Query shape; user guide; e2e with fixture postings requiring/omitting skills.

## API / schema changes
- `Query.skills`, `Query.skills_scope`. No DB change (queries stored as JSON).

## Acceptance criteria
- [ ] "Require Rust + Kubernetes" returns only postings naming both (or either, per scope setting).
- [ ] Synonyms match ("js" finds "JavaScript" postings).
- [ ] Results rank by how many listed skills are named.
- [ ] Deterministic fit percents are unchanged by this feature.
- [ ] `go test ./...` and e2e pass.

## Risks & notes
- Skill vocabulary gaps will cause misses; log unmatched skill queries to guide vocabulary additions.
- Keep the filter cheap: it runs before description-heavy rating steps.
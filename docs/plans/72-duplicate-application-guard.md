# 72. Duplicate-application guard

**Wave:** unsequenced (promoted from "Brainstorm round 2") · **Phase:** — · **Effort:** S · **Status:** Built on branch `feat/duplicate-guard`
**Depends on:** nothing hard. It is the applications-table sibling of item 24's cross-search dedupe (`search_seen`, `enrichSeen`): item 24 says "you already saw this posting", this says "you already applied to this role".

## Goal
Warn, never block, when someone is about to apply to the same company and role twice, including when the same role comes back under a new listing link. Deterministic matching on local data; no model, no network.

## Current state (verified 2026-12-20)
- One job has at most one application (unique index on `applications.job_id`); `POST /v1/applications` answers 409 naming it. That catches the same job row, not the same role.
- Jobs de-duplicate on save by source and external id, and the CSV import de-dupes by listing URL or company+title+date. A re-posted role with a new URL or a pasted copy becomes a second job, so nothing says "you already applied".
- `search_seen` (item 24) records which saved searches saw a posting key; it never looks at applications.
- Applications are created from the job page, the Jobs list cards and the Tailor desk; the Tracker only edits and imports them.

## Scope
In:
- `GET /v1/jobs/{id}/similar-applications`: earlier applications, other than the job's own, matching by normalized company and normalized title.
- A quiet notice on the job page, and a short non-modal toast when someone marks a job Applied from the job page or a Jobs list card: "You applied to a similar role at Acme on Dec 3", with a button to open the earlier application.
- es/fr/de strings; Go tests with near-misses; an e2e spec.
Out:
- Refusing or confirming the action: the guard only informs.
- Fuzzy or model-based matching (embeddings, edit distance). A miss is acceptable; a false alarm erodes trust.
- The bulk move-to-Applied in the Tracker and Jobs list toolbar (no per-job toast there); a later pass can summarise it.
- A migration. Matching runs on the existing `jobs` and `applications` rows.

## Design
- Company key: lowercase, punctuation to spaces, trailing legal-form words dropped (`inc`, `llc`, `ltd`, `corp`, `co`, `gmbh`, ...). `Acme, Inc.` equals `ACME`; `Acme` and `Acme Labs` stay different.
- Title key: parenthetical text dropped, `&` read as "and", abbreviations folded (`Sr`/`Snr` to senior, `Jr`, `Mgr`, `Eng`, `Dev`), filler words (`and`, `the`, `of`, `remote`, `hybrid`, `onsite`) dropped, tokens sorted so word order does not matter. Tokens are a multiset: `Engineer II` and `Engineer III` differ, and `Software Engineer` does not match `Senior Software Engineer`.
- The listing URL is deliberately not compared.
- Counted: applications that are not `Saved` (nothing was sent), including archived ones. Newest first by `date_applied`, capped at 5. The job's own application is excluded.
- The route takes the job id, reads all applications with the job columns they already carry, and matches in Go. An individual's application count is small, so no index or table is needed.
- Renderer: `app/renderer/js/dup-guard.js` owns the lookup and the wording; lookup failures are silent so the guard can never break marking a job Applied.

## Phases & tasks
### Phase 1 — Backend
- [x] Matcher and route with Go tests: equal matches (Sr./Senior, punctuation, word order, re-posted URL) and near-misses (same company other role, similar title other company, different seniority, level numbers, Saved applications, the job itself).
### Phase 2 — Renderer
- [x] Job-page notice, Applied toast on the job page and Jobs list cards, link to the earlier application, es/fr/de strings.
### Phase 3 — Docs & tests
- [x] `docs/api.md` entry; the channel `jobs:similarApplications` in `tauri-bridge.js`, `api.js`, `routes.rs` (with a route test) and `e2e/harness.js`; e2e spec `e2e/duplicate-guard.spec.js`.

## API / schema changes
- New `GET /v1/jobs/{id}/similar-applications` returning `{ "matches": [...] }`. No schema change and no migration.

## Acceptance criteria
- [x] A re-posted role with a different URL, `Sr.` for `Senior` or different punctuation shows the notice.
- [x] Same company with a different role, and a similar title at another company, show nothing.
- [x] Marking Applied is never refused or delayed; the toast is non-modal and offers a link to the earlier application.
- [x] No network or model call; no migration.
- [x] `gofmt`, `go vet`, `go test ./...`, `npm test` and the Playwright suite pass.

## Risks & notes
- Conservative by design: a role retitled beyond the folding rules is missed rather than risking false alarms.
- The abbreviation table is small and English-only; extend it with tests when real misses show up.

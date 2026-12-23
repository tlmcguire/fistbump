# 96. Master bullet bank

**Wave:** unsequenced (backlog, "Brainstorm round 2") · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/bullet-bank`
**Depends on:** nothing hard. It reuses the skill dictionary (`parser`), the skill analysis (`analyze`) and the Tailor's suggestion and review loop (items 28 and the proofing desk). Complements item 54's answers library (open PR #115) (same "saved snippets" idea for application questions, not bullets) without depending on it.

## Goal
Save strong resume bullets once, tagged with the skills they show, and reuse them when tailoring. In the Tailor, offer the bank's bullets ranked for the open job: a deterministic suggestion source that sits beside the AI drafts and never calls a model. The person's own text only: the bank holds what they wrote or accepted, nothing is generated.

## Current state (verified 2026-12-21)
- The Tailor (`app/renderer/views/diff-view/diff-view.js`) shows a finished round as a proofed page: each suggestion is a margin card with Accept, Reject and Edit (J/K/A/R/E keys, item 28). `POST /v1/tailored-resumes` applies the decided suggestions to the base resume by replacing each suggestion's `original_text` with its final text (`render.Apply`).
- Suggestions belong to a revision and have `section`, `target_id` (an `experiences.id`), `original_text`, `proposed_text`, `reason` and an `engine` limited by a CHECK to `local`, `remote` or `rules`.
- The master resume keeps each role's `description` and `impact` as free text (bullets are lines starting with `- `), plus `skills`.
- `analyze.Run` splits a job's required and preferred skills into matched (with the roles that show them), likely and missing. `parser` holds the skill dictionary: `Canon`, `Implied` (a skill that covers another, `rest` covers `api`), `FindSkills`, `ContainsSkill`.

## Scope
In:
- A `bullet_bank` table and CRUD under `/v1/bullets` (list with `skill` and `q` filters, create, update, delete) with the same validation habits as the other text stores.
- `POST /v1/bullets/suggest {job_id}`: bank bullets ranked for a job by skill overlap, at most 10, each with the matching skills as its "why".
- `POST /v1/bullets/{id}/insert`: add a bullet to a role as a pending suggestion of the open round.
- Capture: "Save to bullet bank" on an accepted or edited suggestion in the Tailor, and on any line of a role in the master resume editor; skills pre-filled from the text by the skill dictionary and editable.
- A Bullet bank manager in the Resume view (browse, filter by skill and text, add, edit, delete) and a "From your bullet bank" panel in the Tailor.
Out:
- Writing or rewording bullets with a model (the AI drafts stay a separate, opt-in source).
- Semantic or embedding matching: the ranking is the dictionary's synonyms and coverage only, so it is explainable line by line.
- Syncing the bank between computers, and importing bullets from files.
- Changing the `suggestions.engine` CHECK: inserted bullets are recorded as `rules` suggestions (deterministic, no AI), with the bank named in the `reason`.

## Design
- **Storage.** `bullet_bank(id, text, skills JSON, source, experience_id FK SET NULL, uses, created_at, updated_at)`, migration **045**. `text` is one line (list marker and spacing dropped), 1 to 400 characters, unique ignoring case so saving twice is a `409`, not a copy. `skills` holds canonical names (`parser.Canon`), at most 12. The role link survives only while the role does. The table joins the full export after `experiences`.
- **Ranking** (`rankBullets`, no model). Each job skill is weighted 3 (required technical), 1.5 (required soft) or 1 (preferred). A bullet earns it in full when its own skill list has it under any spelling, three quarters when one of its skills covers it through `parser.Implied`, and half when only its text names it (`ContainsSkill` / `ContainsTerm`). A skill the master resume lacks evidence for (analysis: missing, likely, or matched by no role) counts half again as much, so bullets that fill a gap rise. Zero-score bullets are dropped; ties break by more skills matched, then the older bullet id, so the order is stable. `why` lists the job's matching skills in the job's own spelling, `gaps` the evidence-lacking ones among them, and `on_resume` marks a bullet already in a role's text so Insert is disabled for it.
- **Insert goes through the revision path.** It creates a `pending` suggestion in a `done` revision: `section: experience`, `target_id` the chosen role, `original_text` the role's text exactly as `render.Master` prints it (escaped), `proposed_text` that text plus the bullet as one more line in the role's own list style. Review, edit, undo (changing a decision), the tailored resume and its version history are therefore the ordinary ones. The `uses` counter increments in the same transaction. A role whose text another undecided change already rewrites, or that has no text, answers `409` with a plain reason (two changes to one block could not both be placed).
- **Capture.** The Tailor offers "Save to bullet bank" on an accepted or edited experience suggestion; the form pre-selects the line(s) the change added. The Resume editor shows each role's text a line at a time with its own "Save to bullet bank". Both open the same small form whose skills come from `POST /v1/bullets/skills` until the person edits them.
- **Where the code lives.** One renderer module, `app/renderer/js/bullet-bank.js` (manager, capture form, Tailor panel). The Tailor and Resume views gained a few lines each that call into it, kept in new functions, so open PRs touching those views stay mergeable.
- **Four channels** for the new routes: `tauri-bridge.js`, `api.js`, `src-tauri/src/routes.rs`, `e2e/harness.js` (and the harness's own method list), with es/fr/de strings.

## Phases & tasks

### Phase 1 — Backend
- [x] Migration 045 and a migration test on an existing database (data kept, defaults, case-insensitive uniqueness, source CHECK, SET NULL).
- [x] Store, validation and CRUD; the bank in the full export.
- [x] Ranking with synonyms, gaps and stable ties; insert through the revision path.
- [x] Go tests: CRUD and validation, filters, ranking with synonyms, ties and the cap of 10, no skills, empty bank, insert (pending suggestion, accept, tailored resume, uses, refusals), export.

### Phase 2 — Renderer
- [x] Bullet bank manager in the Resume view; "Save to bullet bank" on role lines and accepted suggestions; "From your bullet bank" panel with Insert.
- [x] es/fr/de strings (identical keys), styles in `v3.css`.
- [x] e2e: add a bullet, save a role line, filter, rank for a job, insert, accept, build the tailored resume.

### Phase 3 — Docs
- [x] `docs/api.md`, `docs/schema.md`, this plan, the backlog note.

## API / schema changes
See `docs/api.md` (Master bullet bank) and `docs/schema.md` (`bullet_bank`). New routes: `GET/POST /v1/bullets`, `PUT/DELETE /v1/bullets/{id}`, `POST /v1/bullets/skills`, `POST /v1/bullets/suggest`, `POST /v1/bullets/{id}/insert`.

## Acceptance criteria
- [x] Saving a bullet pre-fills its skills from the text and lets the person change them; the same bullet twice is refused.
- [x] `POST /v1/bullets/suggest` returns at most 10 bullets, ranked by synonym-aware skill overlap with a short "why", never calls a model, and returns the same order every time.
- [x] Insert adds the bullet as a pending suggestion that is reviewed, accepted or rejected like an AI suggestion, lands in the tailored resume, and counts a use.
- [x] A bullet can be saved from an accepted suggestion and from any line of a role in the master resume.
- [x] `go test ./...`, `npm test`, `cargo check` and the Playwright e2e suite pass.

## Merge notes
This item uses **migration 045**, so it must merge after the PRs that hold migrations 039 to 044: #104 and #109 hold 039, #112 holds 040, #115 holds 041, #130 holds 042, #132 holds 043, and item 95 reserves 044. Migrations apply by number and a gap is fine, so a database that has 045 before 044 still opens, but merge in number order to keep every build's `PRAGMA user_version` history honest. No file overlap is expected beyond small additions: the Tailor view (`diff-view.js`, near #139 and #115), `resume-builder.js`, `server.go` routes, `export_import.go`'s table list (#115 also edits it: a one-line textual conflict, keep both), and the four channel files (additive blocks).

## Risks & notes
- A bullet is saved as plain text: skills are a hint for ranking, not a claim checked against the resume. The ranking explains itself (`why`, `gaps`) so a wrong tag is easy to see and fix.
- Insert appends to the role's own text, so a role with no description and no impact has nowhere to put a line; the API says so (`409`) instead of guessing.
- Inserted suggestions use `engine: "rules"` because the column's CHECK predates the bank; widening it would mean rebuilding the `suggestions` table in a migration other open PRs also touch.

# Wave 5 — Fill-in (progress tracker)

**Wave:** 5 · **Branch:** `feat/wave5-fill-in` · **Status:** In progress

**Goal:** fill in the remaining gaps from [wave-overview.md](wave-overview.md) as capacity allows: item 24 makes cross-search duplicates visible ("seen in 2 other searches"), item 25 opens a company view from any result, item 31 diffs any two saved resume versions, item 32 adds native Anthropic and Gemini providers, item 38 adds a full JSON export with a round-trip import, and item 39 wires meaningful events into local scripts through webhook hooks.

Each item below links to its plan; task checkboxes here mirror the plan's own checkboxes, and both are ticked together as work lands. Item plans carry the full scope, design, and acceptance criteria — this doc is only the overview and progress record.

## Build order & status

| Order | Item | Plan | Effort | Depends on | Status |
|-------|------|------|--------|------------|--------|
| 1 | 24 — Cross-search dedupe awareness | [24-cross-search-dedupe.md](24-cross-search-dedupe.md) | S | 14 (shipped, Wave 1) | Planned |
| 2 | 25 — Company view | [25-company-view.md](25-company-view.md) | M | nothing | Planned |
| 3 | 31 — Resume version-to-version diff | [31-resume-version-diff.md](31-resume-version-diff.md) | S | nothing | Planned |
| 4 | 32 — Native Anthropic & Gemini providers | [32-anthropic-gemini-providers.md](32-anthropic-gemini-providers.md) | M | nothing | Planned |
| 5 | 38 — Full JSON export | [38-json-export.md](38-json-export.md) | S | nothing | Planned |
| 6 | 39 — Webhook / script hooks | [39-webhook-hooks.md](39-webhook-hooks.md) | S | 14 (shipped, Wave 1) | Planned |

Status values: Planned → In progress → Done. An item is Done when its plan's acceptance criteria all pass and `go test ./...`, `npm test`, and e2e are green.

## Progress detail

### 1. Item 24 — Cross-search dedupe awareness

- [ ] **Phase 1 — Backend:** `search_seen` table + migration; upsert on every search run (manual and scheduled); enrichment of results and saved jobs with `seen_in_searches` / `first_seen_at`; GC for deleted searches.
- [ ] **Phase 2 — Renderer:** "Seen in N searches" chip with named searches; "New only" toggle in the search toolbar.
- [ ] **Phase 3 — Docs & tests:** api.md, schema.md; unit tests for upsert/dedupe/GC; e2e for the chip and the toggle.

### 2. Item 25 — Company view

- [ ] **Phase 1 — Backend:** `GET /v1/companies/{name}/overview` — history grouping (saved jobs + applications by company name, case-insensitive) and known boards; name matching with possible matches; tests.
- [ ] **Phase 2 — Renderer:** company drawer (slide-over, keyboard accessible, Esc closes) with open roles (live search with fit/rating pills), your history, and identity (logo, site, sources); entry points on results, saved jobs, tracker.
- [ ] **Phase 3 — Docs & tests:** api.md route; user guide; e2e for drawer open + history block.

### 3. Item 31 — Resume version-to-version diff

- [ ] **Phase 1 — Backend:** `GET /v1/resumes/{id}/diff?compare={other_id}` using the existing diff package; 422 on unknown id or cross-profile mismatch; unit tests (identical, reordered sections, word changes).
- [ ] **Phase 2 — Renderer:** "Compare with…" picker in Master Resume versions; compact read-only diff drawer; link from a tailored resume's base version to its diff.
- [ ] **Phase 3 — Docs & tests:** api.md route; user guide; e2e for one comparison.

### 4. Item 32 — Native Anthropic & Gemini providers

- [ ] **Phase 1 — Abstraction:** provider discriminator (`ai.remote.provider`: openai default, anthropic, gemini); adapter interface; OpenAI path refactored behind it with no behavior change.
- [ ] **Phase 2 — Anthropic adapter:** Messages API client, system/user mapping, parse + guard, fixture tests, key redaction.
- [ ] **Phase 3 — Gemini adapter:** generateContent client, parse + guard, fixture tests.
- [ ] **Phase 4 — UI & docs:** settings provider picker with per-provider key/model fields and hints; test-connection diagnostics per provider; api.md, user guide; e2e with mocked providers.

### 5. Item 38 — Full JSON export

- [ ] **Phase 1 — Backend:** `GET /v1/export/full` — one versioned JSON document with every table in dependency order, secrets excluded; `POST /v1/import/full` with dry-run preview (per-table counts, invalid rows with reasons) and atomic commit.
- [ ] **Phase 2 — Renderer:** Settings "Export all (JSON)" and "Import JSON…" following the existing backup UI patterns.
- [ ] **Phase 3 — Docs & tests:** api.md export section; schema.md version note; e2e export → fresh DB → import → spot-check.

### 6. Item 39 — Webhook / script hooks

- [ ] **Phase 1 — Backend:** settings keys (`automation.webhook_url`, `automation.webhook_events`, `automation.webhook_allow_remote`); bus dispatcher with fire-and-forget, one retry, quiet failure logging; loopback-only by default with explicit remote acknowledgement; event whitelist.
- [ ] **Phase 2 — Renderer:** settings webhook section — URL, event checkboxes, remote acknowledgement, send-test button, last-error line.
- [ ] **Phase 3 — Docs & tests:** api.md with a curl example; unit tests for dispatch, retry-once, drop, and no payload leakage.

## Completion checklist

- [ ] All six items Done; acceptance criteria of each plan pass.
- [ ] `go test ./...`, `npm test`, `cargo test --lib`, and e2e green on the branch.
- [ ] `docs/api.md`, `docs/schema.md` (item 24 adds a table), user guide updated.
- [ ] `docs/planned-features.md` fill-in references updated; `docs/plans/wave-overview.md` status noted.

## Progress log

<!-- dated entries appended as items land -->
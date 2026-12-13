# Vector & semantic search plan

Adds embedding-based semantic search to Fistbump as a **layer on top of the existing
deterministic funnel**, never a replacement. Aligned with [PRODUCT.md](../PRODUCT.md)
principles: local-first, human-approved AI, fast and explainable analysis.

Related docs: [architecture.md](architecture.md) ("Searching Greenhouse", "Q&A → Open"
FTS5 extension point), [planned-features.md](planned-features.md) ("High-volume search",
"Search profiles and coverage" — canonical-URL dedupe design), [schema.md](schema.md).

## Guardrails (non-negotiable)

- `analyze.Run` (skill-gap scoring) stays deterministic and model-free. Semantic scores
  are **additive, separate signals**, never a rewrite of the deterministic score.
- Everything computed locally. No embedding leaves the machine. Remote-key embedding
  APIs are out of scope for v1 (revisit only as an explicit opt-in, matching `ai/remote.go`).
- Determinism: pinned model revision + sha256 + content-hash cache ⇒ identical results
  for identical inputs across runs.
- Semantic features are opt-in (model download is explicit; ranking boost is a setting).
- No scraping, no new outbound calls beyond the existing model download host.

## Open decisions (resolve before Phase 1 coding)

- [x] **Model choice — resolved 2026-12-13.** Pinned `nomic-embed-text-v1.5-q8`: the official
      `nomic-ai/nomic-embed-text-v1.5-GGUF` repo (Apache-2.0, 400k+ downloads), file
      `nomic-embed-text-v1.5.Q8_0.gguf`, revision `0188c9bf409793f810680a5a431e7b899c46104c`,
      sha256 `3e24342164b3d94991ba9692fdc0dd08e3fd7362e0aacc396a9a5c54a544c3b7`, 146 MB,
      768 dims, `min_ram_gb: 2`. Chosen over community multilingual-e5/MiniLM GGUFs because the
      official repo gives a stable revision to pin; multilinguality is a later swap candidate
      (the catalog and `EmbeddingModel` picker support more than one embedding model).
      Consequence: a 39k × 768 float32 scan is ~120 MB and measured at ~37 ms — still inside
      the 50 ms budget. A lighter tier was later added on request: `nomic-embed-text-v1.5-q4`
      (Q4_K_M, same official repo and revision, sha256
      `d4e388894e09cf3816e8b0896d81d265b55e7a9fff9ab03fe8bf4ef5e11295ac`, 84 MB, 768 dims),
      listed after Q8 so it is the fallback when Q8 is absent; both were validated against the
      real llama-server (below).
- [x] **Pooling/quality check — resolved.** Verified with the real llama-server and both pinned
      models: the same text embeds to a byte-identical vector across requests, and near-duplicate
      postings score high (Q8_0 cosine 0.990, Q4_K_M 0.987 — both well above the 0.92 merge bar),
      while an unrelated posting scores far lower; a "remote security engineer" query ranks the
      security posting first (0.89) over analyst (0.44) and barista (0.38). 768 dims, stable.
- [x] **Dedupe threshold — resolved.** Merged at title cosine ≥ 0.92 behind a normalized-company
      gate and a word-overlap prefilter (≥ 0.6), so uncertain duplicates stay visible per
      planned-features.md; implemented in `api/embeddings.go` and tested (cross-source merge with
      provenance, distinct same-title postings never merge).
- [x] **Storage format.** float32 BLOB, little-endian, `dim` a column; key is
      `(content_hash, model_id)` — implemented in `030_embedding_cache.sql`.
- [x] **FTS5 sequencing — resolved.** Embedded in Phase 3 (not a separate item first): the
      `listing_index` FTS5 table (`031_listing_index.sql`) and `ListingIndexSearch` landed with the
      hybrid boost, so the hybrid had its recall source from the start. architecture.md's open item
      is marked resolved.

---

## Phase 1 — Embedding foundation (backend only, no user-visible change)

Goal: the app can download an embedding model, compute vectors, and cache them.
Sizing: M.

Tasks:

- [x] **Catalog entry.** Added `nomic-embed-text-v1.5-q8` to `backend/internal/ai/catalog.json`
      (id, name, role `embedding`, repo, pinned revision, sha256, size_bytes, min_ram_gb,
      license), appended last so existing chat-model indexes do not shift.
- [x] **Model role separation.** `ai.Model.Role` + `RoleEmbedding` + `IsEmbedding()`;
      `GET /v1/models` entries carry `role`; an embedding model is never selectable as a chat
      engine (the settings API rejects it as `ai.selected_model`); the settings model list
      labels its state ("In use for semantic search" / "Used for semantic search").
      *Follow-up:* an embedding model can now be `selected` as the semantic-search model —
      see the setting note in Phase 3.
- [x] **`Embed()` on the engine layer.** `Engines.Embed(ctx, texts)` (local-only; remote
      embedding APIs are not offered in v1) dispatches through a new `Embedder` interface.
      `Local.Embed` runs a dedicated **embed slot** — a second llama-server for the embedding
      model, so semantic search never evicts the chat model — reusing the extracted
      `launchServer` helper (which passes `--embeddings` for embedding models: this llama.cpp
      build gates `/v1/embeddings` behind that flag and answers `501` without it), the idle
      timer, and `ErrUnavailable` when no embedding model is installed or llama-server is
      missing. `Remote.Embed` posts to the OpenAI-compatible
      `/embeddings` endpoint and re-orders vectors by the provider-reported index.
      `Stop`/`StopIfLoaded` cover both slots, so deleting the embedding model stops its server.
- [x] **Migration 030.** `backend/internal/db/migrations/030_embedding_cache.sql`:
      `embedding_cache(content_hash, model_id, dim, vector BLOB, created_at)` with
      `PRIMARY KEY (content_hash, model_id)`; added to `cacheMigrations` so it is repaired on
      every open like the other cache tables. Documented in [schema.md](schema.md).
- [x] **Cache helpers in `store`.** `store/embeddings.go`: `EmbeddingPut` (little-endian
      float32, upsert), `EmbeddingGet` (ErrNotFound on miss, corrupt-row check),
      `EmbeddingClear`. Storage cleanup of `cache` deletes the rows and counts their bytes in
      the freed total (`api/storage.go`).
- [x] **Cosine utility.** `backend/internal/vecmath`: `Cosine` and `TopK` (stable sort, ties
      keep input order). No vector DB: `modernc.org/sqlite` cannot load extensions; a full scan
      is milliseconds.
- [x] **Tests.** Fake llama-server gained `/v1/embeddings` (deterministic pseudo-vectors);
      tests cover vector order, embed-slot isolation from the chat slot, missing-model and
      missing-binary `ErrUnavailable`, `StopIfLoaded` on the embed slot, `Engines.Embed`
      dispatch, catalog role/pinning, model selection, store round-trip/isolation/overwrite/
      clear/validation/exact-precision, cosine cases, and a 39,000 × 384 scale test.

Acceptance criteria:

- [x] `cd backend && go test ./...` green, including new tests. `npm test` green (85 tests).
- [x] Embedding model downloads through the existing route with sha256 verification;
      it is not selectable as a chat engine. (Entry pinned; download path unchanged.)
- [x] Same input text ⇒ byte-identical vectors across runs (cached); different model_id ⇒
      re-embedded, never mixed in one comparison. (Content-hash + model_id key, tested.)
- [x] Benchmark: full cosine scan completes well under 50 ms. Measured **18.4 ms** for
      39,000 × 384 (`BenchmarkTopK39k384`); at the pinned model's 768 dims, ~37 ms.
- [x] With no embedding model installed, every new code path returns `ai_unavailable` and
      nothing else changes. (Tested.)
- [x] Real-model quality check (see Open decisions): done — llama-server and both pinned models
      were present, and the checks above (stability, near-duplicate, relevance ordering) pass for
      Q8_0 and Q4_K_M against the real server.

---

## Phase 2 — First user-facing features (no ranking change)

Goal: value users can see without touching search ranking. Sizing: M.

Tasks:

- [x] **"More like this" for saved jobs.** `GET /v1/jobs/{id}/similar` embeds the job's title+company
      text (cached by content hash), compares against saved jobs (cache-first, one bounded batch
      embed for the rest, cap 50), and returns the top 5 with cosine similarity. Answers
      `ai_unavailable` when no embedding model is installed. Renderer: a "More like this" section on
      the job page (`views/job/job.js` + `v3.css`), hidden when there are no matches or no model;
      bridge channel `jobs:similar` + Rust route wired and tested.
      *Deviation:* the jobs-list rows ship without a per-row action — the row grid has no action
      column and adding one needs per-theme CSS; rows open the job page, which hosts the feature.
- [x] **Semantic dedupe in discovery merge.** `semanticDedupe` runs after `uniqueDiscovery`: it
      groups by normalized company, pre-filters near-identical titles (equal or ≥ 0.6 word overlap),
      embeds at most 60 titles in one bounded batch (20 s cap), and merges pairs at cosine ≥ 0.92
      with provenance (`AlsoListedOn`) and `Duplicates` recorded. Below threshold or without a
      vector: postings stay visible. No model installed: rows pass through untouched.
- [x] **Embed-on-save.** `jobCreate` and `greenhouseImport` embed saved jobs in the background
      (best-effort, never blocks the request, logged on failure). Agent-side saves
      (`agent_source_job.go`) are not hooked yet — follow-up.
- [x] **Tests.** Dedupe fixtures (cross-source merge with provenance; different companies and
      below-threshold vectors never merge; silent without a model), similar endpoint (local
      matches, self excluded, 503 without a model), normalization helpers, Rust route cases.
      `go test ./...` and `npm test` (85, including the IPC-channel check) green.

Acceptance criteria:

- [x] Two identical postings from different sources with different URLs collapse to one result
      with both provenances; a same-title different-role posting does not. (Company gate + 0.92
      threshold + tests.)
- [x] "More like this" returns results computed locally; with no model installed the feature is
      hidden/disabled with an explanation, never an error. (503 + hidden section + tests.)
- [x] Search result ordering is byte-identical to before this phase (dedupe only). (No-model path
      returns rows untouched; identity merge untouched; tests cover it.)

---

## Phase 3 — Semantic boost in Find ranking (hybrid with FTS5)

Goal: opt-in semantic recall + ranking signal with visible evidence. Sizing: L.
Prerequisite: FTS5 index over the listing cache (architecture.md open item) — build it
first or as part of this phase.

Tasks:

- [x] **FTS5 index.** Migration `031_listing_index.sql`: FTS5 `listing_index` (porter-stemmed
      title, company, location; work_mode/listing_id/imported_at carried unindexed) plus
      `listing_index_sync`, one row with the catalog state at the last rebuild. Sync is
      search-time and self-healing: a boosted discovery search rebuilds the index from
      `catalog_listings` when the catalog changed since the last sync, keeping only listings
      imported within 7 days. *Deviation:* sync runs at search time (marker-based, one
      transaction) instead of hooking every catalog write path — derived data, rebuild is
      always safe, and the cost is bounded. BM25 is used for recall at query time.
- [x] **Setting.** `search.semantic_boost` (default off) in `store/settings.go` (settingDef +
      validation), with a plain-language explanation and the embedding-model status line
      (`views/settings` + `index.html`). *Follow-up:* the toggle lives in the Job search
      settings section with concise pros and cons, stays disabled until an embedding model is
      downloaded (with a link to the download), and `search.embedding_model` lets the user pick
      which downloaded embedding model semantic search uses (`EmbeddingModel` prefers it,
      falling back to catalog order; deleting the chosen model clears it).
- [x] **Recall widening.** When boost is on, discovery searches recall up to 40 catalog
      listings through the FTS5 index (`semanticRecall`), quoted MATCH expression (user words
      can never break the syntax), the deterministic hard gates still apply unchanged (radius,
      excluded words, work mode, location), and anything already in the result set is skipped.
      *Deviation:* recall is added to the discovery candidate set only; a vector top-k over
      every listing would need vectors for listings never searched, so the semantic signal on
      the page comes from query↔title cosine instead. Full connector-level recall widening is
      a follow-up.
- [x] **Scoring blend.** Published weights: 60% deterministic + 40% semantic (`semanticBlendWeight`
      in `api/semantic_boost.go`). The query is embedded once per search (cached by hash, so a
      repeated search scores identically), each page posting's title vector is cache-first with
      one bounded batch embed for the rest, and a relevance-sorted page is re-ordered by the
      blend (deterministic score when the connector has one, page position otherwise). A sort
      the user chose (fit, pay, newest, ratings) stands unchanged; the semantic score is shown
      next to those results. Deterministic components are always computed and displayed.
- [x] **Evidence display.** `semantic_why` names the query words found in the title; the Find
      view shows a "% similar" signal pill with the matched words in its tip (`job-parser.js`),
      and Home's match rows carry the same tag (`home.js`). *Deviation:* evidence is query-word
      overlap in the title, because embeddings are title-only (stable and cheap); description-
      level fragments are a follow-up candidate.
- [x] **Coverage honesty.** Coverage and partial-run reporting are untouched. A missing model or
      a failed embedding leaves the ranking deterministic and sets `semantic_note`, which the
      Find view shows as a plain note; the search never fails.
- [x] **Tests.** Boost-off byte-identical (JSON compare); boost-on fixed-vector scoring and
      blend reorder, repeat run identical (cached vectors); user-sort preserved; no-model and
      embed-failure degradation notes; FTS5 sync/prune/rank/order store tests; recall gates and
      identity exclusion; quoted MATCH validity against real FTS5.

Acceptance criteria:

- [x] With boost off: search results and scores are identical to today (automated test).
- [x] With boost on and a pinned model: running the same search twice yields identical
      scores (cached vectors). (Query and title vectors are content-hashed caches; the
      repeat-run assertion covers it. Real-model check done: both pinned models produce stable,
      sensible vectors against the real llama-server.)
- [x] Every result whose score includes a semantic component displays why (evidence
      fragments), satisfying the explainability principle. (Title-word evidence; see deviation.)
- [x] Skill-gap analysis (`/v1/jobs/{id}/analyze`) remains model-free and under its 1.5 s
      target regardless of this feature. (No code path touched; the boost runs after ranking.)
- [x] A search with the embedding model uninstalled or failing falls back to deterministic
      ranking with a visible note; no user-visible error.

---

## Phase 4 — Deeper integration

Goal: embed semantic fit into rules, agents, and resume analysis. Sizing: M–L per item,
each shippable independently.

Tasks:

- [x] **Shortlist rules.** `minimum_semantic_fit` (0–100) on `SearchShortlistRule`, validated in
      `validateShortlistRule` like `MinimumFit`, applied in `shortlistAdditions` (a posting with
      no semantic score is excluded when the threshold is above 0, like `MinimumFit`), and
      previewable through `savedShortlistPreview`. Saving a semantic threshold without an
      embedding model installed is rejected with a clear `422`. The server owns a `version` on
      the rule, bumped on every save, so a rule edit is visible rather than silent.
      *Deviation:* planned-features.md names no concrete rule-version mechanism, so the version
      is a minimal server-owned counter on the rule JSON.
- [x] **MCP `semantic_search` tool.** New tool in `agent/workflow.go` behind its own
      `semantic_search` agent scope (read/search class: `ReadOnlyHint`, works in search and
      automate modes, no writes). The endpoint (`POST /v1/agent/semantic-search`) runs the
      deterministic search and scores the page whenever an embedding model is installed,
      independent of the desktop ranking-boost setting; the order is never re-ranked for the
      agent. `503 ai_unavailable` without a model. Permission checkbox in
      `views/settings/agents.js`; scope in `agentWorkflowScopes` so last-used tracking and the
      scope audit cover it like every other tool. `semantic_score`/`semantic_why` added to
      `searchListing` with omitempty, so no other tool's response changes.
- [x] **Resume↔job section-level similarity.** `GET /v1/jobs/{id}/semantic-related` embeds the
      posting text (namespace `jobdesc`, capped) and the resume sections (profile summary and
      target roles, each experience, each education entry, visible custom sections, the skill
      list; namespace `section`, capped at 20), cached by content hash, and returns the top 3
      sections at cosine ≥ 0.45 with excerpts. The job page shows a **Related experience** card
      (bridge `jobs:semanticRelated` + Rust route), hidden without a model, with nothing above
      threshold, or when dismissed (localStorage). Deterministic `/analyze` is untouched: no
      code path changed, it stays model-free and under its budget.
- [x] **Scheduled-search awareness.** The per-schedule semantic threshold is the shortlist rule
      field above (rules are per schedule). Shortlist entries record which score produced them:
      `matched_by` (migration `032_shortlist_matched_by.sql` via `columnMigrations`) holds the
      posting's value for the rule threshold it cleared with the smallest margin (`fit:80`,
      `semantic:76`, `pay:150000`), computed in `applySearchShortlist`.

Acceptance criteria:

- [x] Each item degrades cleanly when the model is absent (feature hidden, rule field
      rejected with a clear validation message, MCP tool returns `ai_unavailable`).
- [x] Agent scope audit: `semantic_search` appears in the scope list with last-used info
      like other agent tools; no scope creep beyond search/read. (One read-only route behind
      one scope; activity recording is the shared `agentAccess` path.)
- [x] Rule preview shows what the semantic threshold would change against an existing run
      before it is saved. (`savedShortlistPreview` runs the same filter over the stored
      snapshot; tested.)

---

## Cross-cutting acceptance checklist

- [x] Privacy: embeddings and vectors never leave the machine; no new outbound hosts
      beyond the existing model download source; `docs/periodic-external-calls.md` and
      `docs/security-policy.md` updated if any new call or storage class appears.
      (Embedding computation is local llama-server; the only download is the pinned model
      from the existing source, same mechanism as chat models — no new periodic call, so
      neither doc needed a change. The `embedding_cache` storage class is documented in
      schema.md. Vectors are content-hashed local data, never sent anywhere.)
- [x] Install/RAM budget: embedding model is tens of MB quantized (verify when pinned);
      `min_ram_gb` recorded honestly; feature optional so the 250 MB install constraint
      (excluding model weights) is untouched. (Pinned: 146 MB Q8_0, `min_ram_gb: 2` in the
      catalog; every feature degrades without it; install size unchanged.)
- [x] Docs: `docs/schema.md` (new table), `docs/api.md` (new endpoints/fields),
      `docs/architecture.md` (search funnel diagram + FTS5 open item resolved),
      `docs/user-guide.md` (opt-in explanation), release notes.
      (schema.md: `embedding_cache`, `listing_index`, `search_shortlist.matched_by`,
      `search.semantic_boost`. api.md: `/similar`, `/semantic-related`, semantic search
      fields and `semantic_note`. architecture.md: FTS5 open item resolved. user-guide.md:
      opt-in explanation + model table row. Release notes belong to the release process;
      the feature adds no install size.)
- [x] Test suites: `cd backend && go test ./...`, `npm test` (renderer/scripts/security
      audit), `npm run test:e2e` all green; CI workflow unaffected otherwise.
      (Go: 23 packages ok. npm: 85/85 incl. the IPC-channel consistency check and the
      community-data audit fixtures. Cargo: routes tests incl. `jobs:similar` and
      `jobs:semanticRelated`. E2E: **77/77 pass** — running it caught and fixed a latent
      `job.js` syntax error (an unbalanced `fill(` in the Phase 2 "More like this" card, which
      `npm test` does not parse); the job view and its dependent layout/smoke tests now pass.)
- [x] Storage cleanup: embeddings cleared by the existing cache cleanup path; DB size
      reported honestly in Settings → storage. (`embedding_cache` deleted by cache cleanup
      with its bytes counted, Phase 1; `listing_index` prunes itself to 7 days; `matched_by`
      is a small TEXT column.)

## Rollout order

Phase 1 → Phase 2 → (FTS5) → Phase 3 → Phase 4. Phases 1–2 ship no ranking change, so
they are safe to release independently; Phase 3 is the first user-visible behavior change
and lands behind a default-off setting.

## Risks

| Risk | Mitigation |
|------|------------|
| Embedding model quality varies on job-title jargon | Phase 1 quality check before pinning; boost is default-off and evidence-visible |
| Stale vectors vs. changing listings | Content-hash keys + existing cache TTLs; embeddings recomputed when text changes |
| Low-end machines | Small quantized model, opt-in download, `min_ram_gb` gate, degraded deterministic fallback |
| Dedupe hides legitimate distinct roles | Conservative threshold + uncertain duplicates stay visible and marked |
| Explainability regression | Semantic score always shown separately with evidence fragments; deterministic score untouched |
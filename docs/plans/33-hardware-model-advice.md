# 33. Hardware-aware model advice

**Wave:** 2 · **Phase:** H — UI/UX · **Effort:** S · **Status:** Shipped (macOS reads total memory only, so its free-memory advice is off; Windows and Linux read free memory)
**Depends on:** nothing. Uses the existing per-platform memory readers (`backend/internal/ai/mem_darwin.go`, `mem_linux.go`, `mem_windows.go`).

## Goal
Fistbump knows how much RAM the machine has and recommends (or auto-selects) a model size that will actually run well, instead of the user guessing which quantization to download. Small feature, big relief for non-technical users.

## Current state (verified 2026-12-13)
- Memory-reading code exists per platform (`ai/mem_*.go`) but is used only for idle/unload decisions, not model choice.
- The models catalog (`backend/internal/ai/models.go`) lists downloadable models with sizes; Settings shows them plainly.
- Default-model decision is documented as an open question in `planned-features.md` (Wave 1 decisions table).

## Scope
In:
- A recommendation function: total RAM + free RAM → smallest model that fits comfortably (e.g. ≤ 60% of RAM for the weights plus KV cache headroom), with quantization guidance.
- Settings: "Recommended for this machine" badge on catalog rows; auto-select the recommended model when the user has not chosen one and enables local mode.
- A one-line explanation ("Your Mac has 16 GB — Q4_K_M of the 3B model fits comfortably").
Out:
- Benchmarks or speed guarantees (hardware varies too much; recommend size, not speed).
- Changing the model catalog or download flow.

## Design
- Pure function over (totalRAM, freeRAM, catalog) → model id + reason; unit-tested with a table of RAM sizes.
- Recommendation updates when RAM changes materially (sleep/wake); badge refreshes lazily, never blocks.
- Respect user choice: once `ai.selected_model` is set, the badge informs but never overrides.

## Phases & tasks

### Phase 1 — Backend
- [x] Recommendation function + tests (4/8/16/32/64 GB cases, low-free-RAM case).
- [x] Expose via `/v1/ai/status` or a small `/v1/models/recommendation` field.

### Phase 2 — Renderer
- [x] Badge + explanation line in the model picker; auto-select on first local-mode enable when nothing chosen.
- [x] Settings copy in Pico's voice; no speed promises.

### Phase 3 — Docs & tests
- [x] api.md; user guide; e2e for badge presence with a fake memory reading.

## API / schema changes
- `/v1/models` rows gain `recommended` + `reason`; or `/v1/ai/status` gains `recommended_model`. No DB change.

## Acceptance criteria
- [x] On an 8 GB machine the recommendation is a small model; on 32 GB it can be larger — table tests prove the mapping.
- [x] With low free RAM, the recommendation downshifts or explains why not to download now.
- [x] A user-chosen model is never overridden by the recommendation.
- [x] Explanation text names RAM and the model; no speed claims.
- [x] `go test ./...` passes.

## Risks & notes
- Free-RAM readings are noisy; recommend on totals with a free-RAM sanity check, not instantaneous values.
- Keep the function deterministic and offline — no phone-home for "best model" lists.
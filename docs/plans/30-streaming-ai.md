# 30. Streaming AI output

**Wave:** 2 · **Phase:** H — UI/UX · **Effort:** M · **Status:** Planned
**Depends on:** [14](14-saved-search-auto-refresh.md) — rides the SSE bus; the revision machinery exists (`backend/internal/api/revisions.go`).

## Goal
Suggestions and drafts appear as they are generated instead of arriving whole after a wait. The user sees work happening token by token, with the existing stall timers getting finer-grained truth — perceived speed improves even though total time does not change.

## Current state (verified 2026-12-13)
- No streaming anywhere in `backend/internal/ai` (verified: no stream handling); the renderer polls revision status once a second (`diff-view.js`).
- Live AI timers and stall errors exist from recent work; they measure whole-round elapsed time.
- Remote providers are OpenAI-compatible (`/chat/completions` supports `stream: true`); llama-server also supports streaming.

## Scope
In:
- Streaming in the ai package: request providers with `stream: true`, parse SSE chunks, accumulate the full reply (the stored result is unchanged).
- Progress events on the bus: `revision-progress` `{revision_id, stage: started|chunk|done|failed, preview}` where preview is a short slice of the accumulating text.
- Renderer: suggestion cards render progressively (text fills in), with the existing accept/reject/edit controls enabled only when the suggestion is complete.
- Cover-letter/QA drafts stream in the Kit workspace the same way.
Out:
- Streaming into partially-accepted state — a suggestion is editable only when complete (truthfulness guard).
- Changing the revision data model or engine order.

## Design
- Backend: provider clients gain a streaming variant; the revision runner forwards chunk previews to the bus at a throttled rate (e.g. every 200 ms) so the bus is not flooded.
- The final `done` event carries the complete suggestion set exactly as today; the renderer reconciles (streamed text is presentation only).
- Fallback and guard behavior is unchanged: if streaming fails mid-round, fall back to the existing non-streaming path and label the engine honestly.
- Rules engine emits instant `done` (nothing to stream); the UI must not pretend to stream rules output.

## Phases & tasks

### Phase 1 — Provider streaming
- [ ] SSE chunk parsing for OpenAI-compatible and llama-server responses; accumulate + validate JSON at the end.
- [ ] Unit tests: chunk reassembly, malformed chunk handling, mid-stream failure fallback.

### Phase 2 — Bus events
- [ ] `revision-progress` events, throttled; draft-progress events for Kit.
- [ ] Cancellation still works mid-stream (existing cancel route stops the provider request).

### Phase 3 — Renderer
- [ ] Progressive card rendering in diff-view and Kit; completion gating for controls.
- [ ] Replace whole-round elapsed timers with live "writing…" indicators; keep stall detection.

### Phase 4 — Docs & tests
- [ ] api.md event section; e2e: streamed revision completes with identical stored state as non-streaming.

## API / schema changes
- SSE events `revision-progress`, `draft-progress` on `GET /v1/events`. No DB change.

## Acceptance criteria
- [ ] First visible suggestion text arrives within ~1 s of round start on local and remote engines.
- [ ] Stored revisions are byte-identical to non-streaming runs (same engine, same input).
- [ ] Controls stay disabled until a suggestion is complete; no half-suggestion can be accepted.
- [ ] Cancel mid-stream stops generation and leaves honest state.
- [ ] `go test ./...` and e2e pass.

## Risks & notes
- Some providers advertise streaming but return errors late; keep the non-streaming fallback path tested.
- Do not stream raw model text to the bus without the guard pipeline — previews must pass through the same honesty checks before display.
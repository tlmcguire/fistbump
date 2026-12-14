# 32. Native Anthropic & Gemini providers

**Wave:** 2 · **Phase:** H — UI/UX · **Effort:** M · **Status:** Planned
**Depends on:** nothing. Extends `backend/internal/ai/remote.go` patterns; opt-in like all remote AI.

## Goal
Users whose AI keys are Anthropic (Claude) or Google (Gemini) can use them natively, without running a localhost OpenAI-compatible shim. Still fully opt-in, key in the OS keychain, nothing leaves the machine unless the user configures a remote provider.

## Current state (verified 2026-12-13)
- Remote AI is OpenAI-compatible `/chat/completions` only (`backend/internal/ai/remote.go`); Ollama and llama.cpp work via loopback, but Anthropic's Messages API and Gemini's `generateContent` have different shapes and cannot be used directly today.
- Keys are handled by the Tauri host keychain (`src-tauri/src/secrets.rs`); remote config lives in settings (`ai.remote.base_url`, `ai.remote.model`).
- The engine order (local → remote → rules) and fallback labeling exist.

## Scope
In:
- Provider abstraction: `remote` grows a `provider` discriminator (`openai` default, `anthropic`, `gemini`) with per-provider request/response adapters behind the existing interface.
- Anthropic: `POST /v1/messages` with `x-api-key`, system prompt handling, JSON-mode emulation via prompt + parse (Anthropic has no JSON mode; the guard pipeline already validates).
- Gemini: `POST /v1beta/models/{model}:generateContent` with key as query param or header; response parsing differs.
- Settings UI: provider picker with per-provider key/model fields; test-connection route reused.
- Loopback detection stays: a local Anthropic-compatible proxy (rare) is treated as keyless like Ollama today.
Out:
- Streaming for these providers in v1 (item 30 can extend); vertex/Azure variants; OAuth flows — key only.

## Design
- Keep one `Remote` client shape; adapters implement `chat(ctx, msgs, maxTokens, jsonMode) (string, error)` per provider. Errors are redacted the same way (key stripping) — reuse `redact`.
- Guard pipeline (`ai/guard.go`) runs identically: providers differ in transport, not in honesty checks.
- `ai.test` route reports provider-specific errors plainly (401 vs 403 vs quota).

## Phases & tasks

### Phase 1 — Abstraction
- [ ] Provider discriminator + adapter interface; refactor OpenAI path behind it (no behavior change; tests pass).
- [ ] Settings keys: `ai.remote.provider`; api.md update.

### Phase 2 — Anthropic adapter
- [ ] Messages API client; system/user message mapping; parse + guard; unit tests with recorded fixtures.

### Phase 3 — Gemini adapter
- [ ] generateContent client; parse + guard; unit tests with fixtures.

### Phase 4 — UI & docs
- [ ] Settings provider picker with per-provider hints; user guide section; e2e with mocked providers.

## API / schema changes
- Settings: `ai.remote.provider` (allowed: openai, anthropic, gemini).
- `/v1/ai/remote` PUT accepts the new field; `/v1/ai/test` reports per-provider diagnostics.

## Acceptance criteria
- [ ] A configured Anthropic key produces suggestions through the normal review flow, engine labeled "remote (anthropic)".
- [ ] Gemini behaves identically; both are covered by test-connection diagnostics.
- [ ] Keys never appear in logs or error text (redaction tests).
- [ ] With no provider configured, behavior is exactly as today (regression tests pass).
- [ ] `go test ./...` passes; e2e mocks both providers.

## Risks & notes
- Anthropic/Gemini response shapes shift; pin fixtures from real responses and keep parsing defensive.
- Do not imply these providers are "local" anywhere in the UI — the opt-in language must stay exact.
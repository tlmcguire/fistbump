# 32. Native Anthropic & Gemini providers

**Wave:** 2 · **Phase:** H — UI/UX · **Effort:** M · **Status:** Done (Wave 5, branch `feat/wave5-fill-in`)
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
- [x] Provider discriminator + adapter interface; refactor OpenAI path behind it (no behavior change; tests pass).
- [x] Settings keys: `ai.remote.provider`; api.md update.

### Phase 2 — Anthropic adapter
- [x] Messages API client; system/user message mapping; parse + guard; unit tests with recorded fixtures.

### Phase 3 — Gemini adapter
- [x] generateContent client; parse + guard; unit tests with fixtures.

### Phase 4 — UI & docs
- [x] Settings provider picker with per-provider hints; user guide section; e2e with mocked providers.

## API / schema changes
- Settings: `ai.remote.provider` (allowed: openai, anthropic, gemini).
- `/v1/ai/remote` PUT accepts the new field; `/v1/ai/test` reports per-provider diagnostics.

## Acceptance criteria
- [x] A configured Anthropic key produces suggestions through the normal review flow, engine labeled "remote (anthropic)".
- [x] Gemini behaves identically; both are covered by test-connection diagnostics.
- [x] Keys never appear in logs or error text (redaction tests).
- [x] With no provider configured, behavior is exactly as today (regression tests pass).
- [x] `go test ./...` passes; e2e mocks both providers.

## Risks & notes
- Anthropic/Gemini response shapes shift; pin fixtures from real responses and keep parsing defensive.
- Do not imply these providers are "local" anywhere in the UI — the opt-in language must stay exact.
**Notes:** the Gemini key rides in the `x-goog-api-key` header, never the URL query (the plan allowed either; the header is the safer default). Anthropic and Gemini have no JSON mode, so `jsonMode` is ignored for them — the prompt already asks for JSON and the guard pipeline validates the reply, as the plan anticipated. Both providers report `ErrUnavailable` for embeddings, so semantic search stays local; documented in api.md.

**Evidence:** unit tests — `TestValidateProvider`, `TestChatAnthropicMessagesShape` (system lift-out, text-block parsing, headers), `TestChatGeminiGenerateShape` (systemInstruction, model role, parts parsing), `TestNativeProvidersRejectEmbed`, `TestNativeProviderErrorsAreRedacted`, `TestNameCarriesNonDefaultProvider`, `TestRemoteProviderSelection` (API-level: persist, 422s, settings route, clear); e2e `ai-providers.spec.js` exercises both providers end to end against mock endpoints (picker, hint, auto-filled address, save, status, test-connection, exact request shape). go 24 packages, npm 89/89, cargo --lib 18, e2e green.

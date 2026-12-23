package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/tlmcguire/fistbump/backend/internal/outbound"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Message is one chat message in the OpenAI format.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// RemoteConfig is what the status route may show. It never holds the key.
type RemoteConfig struct {
	BaseURL  string
	Model    string
	HasKey   bool
	Provider string // openai (default), anthropic or gemini
}

// The providers the remote client can speak. openai is the OpenAI-compatible
// /chat/completions shape (a hosted provider, Ollama, or the local llama-server);
// anthropic and gemini are their native Messages and generateContent APIs.
const (
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
	ProviderGemini    = "gemini"
)

// ValidateProvider normalizes a provider name: empty means openai, anything else
// must be one of the three.
func ValidateProvider(p string) (string, error) {
	switch strings.TrimSpace(p) {
	case "":
		return ProviderOpenAI, nil
	case ProviderOpenAI, ProviderAnthropic, ProviderGemini:
		return strings.TrimSpace(p), nil
	}
	return "", errors.New("provider must be openai, anthropic or gemini")
}

// Configured reports whether a base URL and model are set.
func (c RemoteConfig) Configured() bool { return c.BaseURL != "" && c.Model != "" }

// NeedsKey reports a hosted provider with no key in memory. Loopback servers such as Ollama
// need none.
func (c RemoteConfig) NeedsKey() bool {
	return c.Configured() && !c.HasKey && !isLoopbackURL(c.BaseURL)
}

// Remote is a client for one remote AI provider: an OpenAI-compatible chat API
// (a hosted provider, Ollama, or the local llama-server), Anthropic's Messages API,
// or Gemini's generateContent API. The key is held in memory only and never logged
// or returned.
type Remote struct {
	// Label is the engine name on drafts: EngineRemote, or EngineLocal when Local drives it.
	Label string

	mu       sync.Mutex
	baseURL  string
	model    string
	key      string
	provider string
	client   *http.Client
}

const (
	maxReply      = 1 << 20 // bytes read from a chat response
	maxErrMessage = 300     // characters of an upstream error kept
	chatTimeout   = 2 * time.Minute
)

// NewRemote returns an unconfigured client.
func NewRemote() *Remote {
	r := &Remote{Label: EngineRemote, provider: ProviderOpenAI}
	r.client = &http.Client{
		Timeout:   chatTimeout,
		Transport: outbound.Labeled("AI provider", nil),
		// Follow a redirect only to the same host, so the key never goes anywhere else.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
				return errors.New("the provider redirected to another host")
			}
			return nil
		},
	}
	return r
}

// ValidateBaseURL checks a provider address and returns it without a trailing slash. It must use
// https, or http only when the host is this computer.
func ValidateBaseURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("base_url must be an http or https address")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("base_url must not contain a user name, query or fragment")
	}
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return "", errors.New("base_url must use https unless the host is this computer")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && isLoopbackHost(u.Hostname())
}

// Configure sets the provider. An empty key keeps the current one only when the host is
// unchanged, so a key is never sent to a host it was not given for.
func (r *Remote) Configure(baseURL, model, key, provider string) error {
	clean, err := ValidateBaseURL(baseURL)
	if err != nil {
		return err
	}
	prov, err := ValidateProvider(provider)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if key == "" && sameHost(r.baseURL, clean) {
		key = r.key
	}
	r.baseURL, r.model, r.key, r.provider = clean, strings.TrimSpace(model), key, prov
	return nil
}

func sameHost(a, b string) bool {
	ua, err1 := url.Parse(a)
	ub, err2 := url.Parse(b)
	return a != "" && err1 == nil && err2 == nil && ua.Scheme == ub.Scheme && ua.Host == ub.Host
}

// Clear forgets the provider and drops the key.
func (r *Remote) Clear() {
	r.mu.Lock()
	r.baseURL, r.model, r.key, r.provider = "", "", "", ProviderOpenAI
	r.mu.Unlock()
}

// Config returns the provider settings without the key.
func (r *Remote) Config() RemoteConfig {
	r.mu.Lock()
	defer r.mu.Unlock()
	provider := r.provider
	if provider == "" {
		provider = ProviderOpenAI
	}
	return RemoteConfig{BaseURL: r.baseURL, Model: r.model, HasKey: r.key != "", Provider: provider}
}

// Name is the engine name with the provider when it is not the default: drafts and
// status read "remote (anthropic)" instead of a bare "remote".
func (r *Remote) Name() string {
	r.mu.Lock()
	provider := r.provider
	r.mu.Unlock()
	if provider == "" || provider == ProviderOpenAI {
		return r.Label
	}
	return r.Label + " (" + provider + ")"
}

// Ready reports a configured provider that has a key, or needs none.
func (r *Remote) Ready() bool {
	c := r.Config()
	return c.Configured() && !c.NeedsKey()
}

type chatRequest struct {
	Model          string    `json:"model"`
	Messages       []Message `json:"messages"`
	MaxTokens      int       `json:"max_tokens,omitempty"`
	Temperature    float64   `json:"temperature"`
	ResponseFormat any       `json:"response_format,omitempty"`
	// Stream asks for the reply as server-sent chunks (stream.go).
	Stream bool `json:"stream,omitempty"`
	// ReasoningEffort "none" turns off a thinking model's chain of thought. Without it, a small thinking model
	// (qwen3.5 on Ollama, for one) spends its whole token budget thinking and sends an empty reply. Only sent
	// to a provider on this computer: a hosted one may not know the field, and a 400 for it is retried without.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

// Chat sends one chat completion and returns the reply text. With jsonMode it asks for a JSON
// object, and retries once without that if the server rejects it: 400 from most providers, 422, or 501
// from Ollama ("structured output is unavailable") for models that cannot do it. The prompt asks for JSON
// anyway, and ParseReply reads it out of a plain reply. Anthropic and Gemini have no JSON mode:
// the prompt already asks for JSON and the guard pipeline validates what comes back.
func (r *Remote) Chat(ctx context.Context, msgs []Message, maxTokens int, jsonMode bool) (string, error) {
	r.mu.Lock()
	baseURL, model, key, provider := r.baseURL, r.model, r.key, r.provider
	r.mu.Unlock()
	if baseURL == "" || model == "" {
		return "", ErrUnavailable
	}
	var reply string
	var status int
	var err error
	switch provider {
	case ProviderAnthropic:
		reply, status, err = r.postAnthropic(ctx, baseURL, model, key, msgs, maxTokens)
	case ProviderGemini:
		reply, status, err = r.postGemini(ctx, baseURL, model, key, msgs, maxTokens)
	default:
		reply, status, err = r.post(ctx, baseURL, model, key, msgs, maxTokens, jsonMode)
		if jsonMode && (status == http.StatusBadRequest || status == http.StatusUnprocessableEntity || status == http.StatusNotImplemented) {
			reply, _, err = r.post(ctx, baseURL, model, key, msgs, maxTokens, false)
		}
	}
	if err == nil && strings.TrimSpace(reply) == "" {
		return "", errors.New("the model sent an empty reply (a model that thinks first may need more room or a non-thinking mode)")
	}
	return reply, err
}

func (r *Remote) post(ctx context.Context, baseURL, model, key string, msgs []Message, maxTokens int, jsonMode bool) (string, int, error) {
	body := chatRequest{Model: model, Messages: msgs, MaxTokens: maxTokens, Temperature: 0.2}
	if isLoopbackURL(baseURL) {
		body.ReasoningEffort = "none"
	}
	if jsonMode {
		body.ResponseFormat = map[string]string{"type": "json_object"}
	}
	b, err := json.Marshal(body)
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return "", 0, redact(err.Error(), key)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReply))
	if err != nil {
		return "", resp.StatusCode, redact(err.Error(), key)
	}
	if resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, redact(fmt.Sprintf("provider answered %s: %s", resp.Status, upstreamMessage(data)), key)
	}
	var out struct {
		Choices []struct {
			Message Message `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil || len(out.Choices) == 0 {
		return "", resp.StatusCode, errors.New("provider sent a reply that is not a chat completion")
	}
	return out.Choices[0].Message.Content, resp.StatusCode, nil
}

// postAnthropic speaks Anthropic's Messages API: the system messages become one top-level
// system string, user and assistant messages map straight across, and the reply is the
// concatenation of the response's text blocks. Errors come back with the same
// error.message shape the OpenAI path already reads. The base URL is the versioned API
// root (https://api.anthropic.com/v1); the resource path is appended to it.
func (r *Remote) postAnthropic(ctx context.Context, baseURL, model, key string, msgs []Message, maxTokens int) (string, int, error) {
	var system strings.Builder
	chat := []Message{}
	for _, m := range msgs {
		switch m.Role {
		case "system":
			if system.Len() > 0 {
				system.WriteString("\n")
			}
			system.WriteString(m.Content)
		default:
			chat = append(chat, m)
		}
	}
	body := map[string]any{"model": model, "max_tokens": maxTokens, "messages": chat}
	if system.Len() > 0 {
		body["system"] = system.String()
	}
	b, err := json.Marshal(body)
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/messages", bytes.NewReader(b))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	if key != "" {
		req.Header.Set("x-api-key", key)
	}
	return r.send(ctx, req, key, func(data []byte) (string, error) {
		var out struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(data, &out); err != nil {
			return "", errors.New("provider sent a reply that is not a Messages response")
		}
		var text strings.Builder
		for _, block := range out.Content {
			if block.Type == "text" {
				text.WriteString(block.Text)
			}
		}
		return text.String(), nil
	})
}

// postGemini speaks Gemini's generateContent API: system messages become a systemInstruction,
// assistant messages become the "model" role, and the reply is the concatenation of the
// candidate's text parts. The key rides in a header, never in the URL. The base URL is the
// versioned API root (https://generativelanguage.googleapis.com/v1beta); the resource path
// is appended to it.
func (r *Remote) postGemini(ctx context.Context, baseURL, model, key string, msgs []Message, maxTokens int) (string, int, error) {
	var system strings.Builder
	contents := []map[string]any{}
	for _, m := range msgs {
		role := "user"
		switch m.Role {
		case "system":
			if system.Len() > 0 {
				system.WriteString("\n")
			}
			system.WriteString(m.Content)
			continue
		case "assistant":
			role = "model"
		}
		contents = append(contents, map[string]any{"role": role, "parts": []map[string]string{{"text": m.Content}}})
	}
	body := map[string]any{"contents": contents, "generationConfig": map[string]any{"maxOutputTokens": maxTokens, "temperature": 0.2}}
	if system.Len() > 0 {
		body["systemInstruction"] = map[string]any{"parts": []map[string]string{{"text": system.String()}}}
	}
	b, err := json.Marshal(body)
	if err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		baseURL+"/models/"+url.PathEscape(model)+":generateContent", bytes.NewReader(b))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("x-goog-api-key", key)
	}
	return r.send(ctx, req, key, func(data []byte) (string, error) {
		var out struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(data, &out); err != nil || len(out.Candidates) == 0 {
			return "", errors.New("provider sent a reply that is not a generateContent response")
		}
		var text strings.Builder
		for _, part := range out.Candidates[0].Content.Parts {
			text.WriteString(part.Text)
		}
		return text.String(), nil
	})
}

// send performs the request both native adapters share: redacted errors, a bounded body,
// and the provider-specific parse of a 200 reply.
func (r *Remote) send(ctx context.Context, req *http.Request, key string, parse func([]byte) (string, error)) (string, int, error) {
	resp, err := r.client.Do(req)
	if err != nil {
		return "", 0, redact(err.Error(), key)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReply))
	if err != nil {
		return "", resp.StatusCode, redact(err.Error(), key)
	}
	if resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, redact(fmt.Sprintf("provider answered %s: %s", resp.Status, upstreamMessage(data)), key)
	}
	text, err := parse(data)
	if err != nil {
		return "", resp.StatusCode, err
	}
	return text, resp.StatusCode, nil
}

// upstreamMessage pulls error.message from an OpenAI-style error body, or uses the raw text.
func upstreamMessage(data []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	return strings.TrimSpace(string(data))
}

// redact trims an error message and removes the key if the provider echoed it.
func redact(msg, key string) error {
	if key != "" {
		msg = strings.ReplaceAll(msg, key, "[redacted]")
	}
	if r := []rune(msg); len(r) > maxErrMessage {
		msg = string(r[:maxErrMessage]) + "…"
	}
	return errors.New(msg)
}

type embedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

// Embed sends the texts to the provider's /embeddings endpoint and returns one vector per text,
// in input order. It serves the local llama-server (OpenAI-compatible /v1/embeddings) and any
// hosted provider that offers the same endpoint. Anthropic and Gemini do not speak that
// endpoint, so they report unavailable instead of guessing.
func (r *Remote) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	r.mu.Lock()
	baseURL, model, key, provider := r.baseURL, r.model, r.key, r.provider
	r.mu.Unlock()
	if baseURL == "" || model == "" {
		return nil, ErrUnavailable
	}
	if provider == ProviderAnthropic || provider == ProviderGemini {
		return nil, ErrUnavailable
	}
	if len(texts) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(embedRequest{Model: model, Input: texts})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/embeddings", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, redact(err.Error(), key)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReply))
	if err != nil {
		return nil, redact(err.Error(), key)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, redact(fmt.Sprintf("provider answered %s: %s", resp.Status, upstreamMessage(data)), key)
	}
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &out); err != nil || len(out.Data) != len(texts) {
		return nil, errors.New("provider sent embeddings that do not match the input")
	}
	// Order by the index the provider reports, so a reordering server cannot swap vectors.
	vecs := make([][]float32, len(texts))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(texts) || len(d.Embedding) == 0 {
			return nil, errors.New("provider sent an embedding that is out of range or empty")
		}
		vecs[d.Index] = d.Embedding
	}
	for _, v := range vecs {
		if v == nil {
			return nil, errors.New("provider sent fewer embeddings than inputs")
		}
	}
	return vecs, nil
}

// Suggest asks the provider for one rewrite per target.
func (r *Remote) Suggest(ctx context.Context, req Request) ([]Draft, error) {
	if !r.Ready() {
		return nil, ErrUnavailable
	}
	req.Intel = nil //what was learned about the person stays on the device
	return suggestStreaming(ctx, r.Label, r.Chat, r.ChatStream, req)
}

type chatFunc func(ctx context.Context, msgs []Message, maxTokens int, jsonMode bool) (string, error)

// suggestWith runs one model call per target. Each reply is parsed and checked by the guard; a
// reply that fails is dropped, and the rules engine fills that item later. If every call fails,
// the last error is returned so auto mode can try the next engine.
func suggestWith(ctx context.Context, engine string, chat chatFunc, req Request) ([]Draft, error) {
	return suggestStreaming(ctx, engine, chat, nil, req)
}

// suggestStreaming is suggestWith that, when the request wants progress and a streaming call is available, reads each
// reply as it is written and reports the draft so far. What is stored is unchanged: the whole reply, parsed and checked.
func suggestStreaming(ctx context.Context, engine string, chat chatFunc, stream streamFunc, req Request) ([]Draft, error) {
	var out []Draft
	var lastErr error
	calls, failures := 0, 0
	for _, t := range req.Targets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if strings.TrimSpace(t.Original) == "" {
			continue // nothing to rewrite, and a model asked to write from nothing would invent
		}
		calls++
		var reply string
		var err error
		if stream != nil && req.Progress != nil {
			reply, err = stream(ctx, BuildPrompt(t, req), maxTokensFor(t), true, func(acc string) {
				if p := ProposedPreview(acc); p != "" {
					req.Progress(Progress{Section: t.Section, TargetID: t.TargetID, Label: t.Label, Preview: p})
				}
			})
		} else {
			reply, err = chat(ctx, BuildPrompt(t, req), maxTokensFor(t), true)
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			failures++
			lastErr = err
			slog.Warn("model call failed", "engine", engine)
			continue
		}
		proposed, why, ok := ParseReplyWithReason(reply)
		if !ok {
			logDrop(engine, t, "reply was not the expected JSON")
			continue
		}
		proposed = toResumeText(t, proposed)
		if reason := Check(t, proposed, req); reason != "" {
			logDrop(engine, t, reason)
			continue
		}
		finalReason := verifyReason(req.Language, t.Section, t.Original, proposed, why, matchedSkills(req.Analysis))
		out = append(out, Draft{Section: t.Section, TargetID: t.TargetID, Original: t.Original, Proposed: proposed, Reason: finalReason, Engine: engine})
	}
	if calls > 0 && failures == calls {
		return nil, lastErr
	}
	return out, nil
}

// maxTokensFor allows about twice the original's length (a token is about 4 characters).
func maxTokensFor(t Target) int {
	return min(max(len(t.Original)/2+64, 128), 1024)
}

// logDrop records why a proposal was dropped, never its text.
func logDrop(engine string, t Target, reason string) {
	slog.Info("model proposal dropped", "engine", engine, "target", t.Label, "reason", reason)
}

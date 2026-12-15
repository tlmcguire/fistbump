package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

// Progress is what a round shows while a model is still writing: which part of the resume, and the draft so far.
// It is a preview, not a suggestion. Nothing here has passed the guard, so the page labels it a draft and offers no
// way to accept it; the stored suggestions come only from the finished, checked reply.
type Progress struct {
	Section  string
	TargetID *int64
	Label    string
	Preview  string
}

// streamFunc is chatFunc with a callback that receives the reply text accumulated so far.
type streamFunc func(ctx context.Context, msgs []Message, maxTokens int, jsonMode bool, onText func(acc string)) (string, error)

const maxPreview = 600 // characters of a draft shown while it is written

// ProposedPreview reads the "proposed" text out of a reply that is still arriving. The model answers in JSON
// ({"proposed": "...", "reason": "..."}), so the raw stream is never shown: only the decoded value of "proposed",
// as far as it has come. A reply with no such field (plain text, or the field not started) has no preview.
func ProposedPreview(acc string) string {
	i := strings.Index(acc, `"proposed"`)
	if i < 0 {
		return ""
	}
	rest := strings.TrimLeft(acc[i+len(`"proposed"`):], " \t\r\n")
	if !strings.HasPrefix(rest, ":") {
		return ""
	}
	rest = strings.TrimLeft(rest[1:], " \t\r\n")
	if !strings.HasPrefix(rest, `"`) {
		return ""
	}
	rest = rest[1:]
	var out strings.Builder
	for i := 0; i < len(rest); {
		c := rest[i]
		switch {
		case c == '"':
			return previewTail(out.String())
		case c == '\\':
			if i+1 >= len(rest) {
				return previewTail(out.String()) // an escape cut off by the end of what has arrived
			}
			switch rest[i+1] {
			case 'n':
				out.WriteByte('\n')
			case 't':
				out.WriteByte('\t')
			case 'r':
			case 'u':
				if i+6 > len(rest) {
					return previewTail(out.String())
				}
				var r rune
				if _, err := fmt.Sscanf(rest[i+2:i+6], "%04x", &r); err == nil {
					out.WriteRune(r)
				}
				i += 6
				continue
			default:
				out.WriteByte(rest[i+1])
			}
			i += 2
		default:
			r, size := utf8.DecodeRuneInString(rest[i:])
			if r == utf8.RuneError && size == 1 && !utf8.FullRuneInString(rest[i:]) {
				return previewTail(out.String())
			}
			out.WriteRune(r)
			i += size
		}
	}
	return previewTail(out.String())
}

func previewTail(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxPreview {
		return "…" + string(r[len(r)-maxPreview:])
	}
	return s
}

// ChatStream is Chat with the reply read as it is written. onText gets the text accumulated so far after each chunk.
// The returned reply is the whole text, the same one Chat would return. A provider that ignores stream (it answers
// with a plain completion) still works, and a stream that fails or ends before any text falls back to Chat, so
// streaming never makes a round less reliable.
func (r *Remote) ChatStream(ctx context.Context, msgs []Message, maxTokens int, jsonMode bool, onText func(acc string)) (string, error) {
	r.mu.Lock()
	baseURL, model, key := r.baseURL, r.model, r.key
	r.mu.Unlock()
	if baseURL == "" || model == "" {
		return "", ErrUnavailable
	}
	reply, status, err := r.postStream(ctx, baseURL, model, key, msgs, maxTokens, jsonMode, onText)
	if jsonMode && (status == http.StatusBadRequest || status == http.StatusUnprocessableEntity || status == http.StatusNotImplemented) {
		reply, status, err = r.postStream(ctx, baseURL, model, key, msgs, maxTokens, false, onText)
	}
	if err != nil && ctx.Err() == nil {
		return r.Chat(ctx, msgs, maxTokens, jsonMode) // the stream failed: the ordinary call decides the outcome
	}
	if err == nil && strings.TrimSpace(reply) == "" {
		return r.Chat(ctx, msgs, maxTokens, jsonMode)
	}
	return reply, err
}

func (r *Remote) postStream(ctx context.Context, baseURL, model, key string, msgs []Message, maxTokens int, jsonMode bool, onText func(string)) (string, int, error) {
	body := chatRequest{Model: model, Messages: msgs, MaxTokens: maxTokens, Temperature: 0.2, Stream: true}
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
	req.Header.Set("Accept", "text/event-stream")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return "", 0, redact(err.Error(), key)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, maxReply))
		return "", resp.StatusCode, redact(fmt.Sprintf("provider answered %s: %s", resp.Status, upstreamMessage(data)), key)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		// The provider ignored stream and sent a whole completion.
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxReply))
		if err != nil {
			return "", resp.StatusCode, redact(err.Error(), key)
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

	var acc strings.Builder
	sc := bufio.NewScanner(io.LimitReader(resp.Body, maxReply*4))
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		payload, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue // comments, event names and blank separators
		}
		payload = strings.TrimSpace(payload)
		if payload == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue // a malformed chunk is skipped; the whole text is still checked at the end
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return "", resp.StatusCode, redact("provider stopped the reply: "+chunk.Error.Message, key)
		}
		if len(chunk.Choices) == 0 || chunk.Choices[0].Delta.Content == "" {
			continue
		}
		acc.WriteString(chunk.Choices[0].Delta.Content)
		if onText != nil {
			onText(acc.String())
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return "", resp.StatusCode, ctx.Err()
		}
		return "", resp.StatusCode, redact(err.Error(), key)
	}
	return acc.String(), resp.StatusCode, nil
}

// ChatStream sends one streamed chat completion to the local server, starting it first if needed.
func (l *Local) ChatStream(ctx context.Context, msgs []Message, maxTokens int, jsonMode bool, onText func(acc string)) (string, error) {
	client, err := l.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer l.release()
	return client.ChatStream(ctx, msgs, maxTokens, jsonMode, onText)
}

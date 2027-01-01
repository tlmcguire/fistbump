package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/tlmcguire/fistbump/backend/internal/outbound"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Item 39: webhook / script hooks. A configured local webhook receives one JSON POST
// per whitelisted bus event, fire-and-forget with one retry, so personal automations
// can react without polling. Remote URLs are refused unless the user explicitly
// acknowledges it; payloads carry the event name and its ids only — never resume text
// or pay figures.

// webhookEvents is the whitelist. Every name is a payload-shape commitment; keeping
// the list small is the point.
var webhookEvents = []string{
	"saved-search-run",
	"application-status",
	"follow-up-due",
	"revision-done",
	"model-download-done",
}

func isWhitelistedEvent(name string) bool {
	for _, e := range webhookEvents {
		if e == name {
			return true
		}
	}
	return false
}

const webhookTimeout = 5 * time.Second

// validateWebhookURL accepts an http(s) URL and returns it without a trailing slash.
func validateWebhookURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("enter a full http(s) address")
	}
	if u.User != nil {
		return "", errors.New("the address must not carry user information")
	}
	return strings.TrimSuffix(u.String(), "/"), nil
}

// webhookLoopback reports whether a parsed URL points at this computer.
func webhookLoopback(u *url.URL) bool {
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// webhookConfig is what the dispatcher needs from settings. It never holds a secret.
type webhookConfig struct {
	URL         string
	Events      []string
	AllowRemote bool
	LastError   string
}

// webhookDispatcher owns the outbound POSTs. Events arrive on a small buffered
// channel from the bus; a slow or dead hook never blocks the publisher, and the
// worker drops the event when the channel is full.
type webhookDispatcher struct {
	ch        chan pushedEvent
	client    *http.Client
	base      context.Context
	getConfig func(context.Context) (webhookConfig, error)
	record    func(context.Context, string)
	done      chan struct{}
}

func newWebhookDispatcher(base context.Context, getConfig func(context.Context) (webhookConfig, error), record func(context.Context, string)) *webhookDispatcher {
	return &webhookDispatcher{
		ch:        make(chan pushedEvent, 16),
		client:    &http.Client{Timeout: webhookTimeout, Transport: outbound.Labeled("Webhook", nil)},
		base:      base,
		getConfig: getConfig,
		record:    record,
		done:      make(chan struct{}),
	}
}

// dispatch queues one event without ever blocking the caller.
func (d *webhookDispatcher) dispatch(name string, data json.RawMessage) {
	if !isWhitelistedEvent(name) {
		return
	}
	select {
	case d.ch <- pushedEvent{name: name, data: data}:
	default: // the queue is full: drop rather than slow the bus down
	}
}

// start runs the worker until the base context is canceled.
func (d *webhookDispatcher) start() {
	go func() {
		defer close(d.done)
		for {
			select {
			case <-d.base.Done():
				return
			case ev, ok := <-d.ch:
				if !ok {
					return
				}
				cfg, err := d.getConfig(d.base)
				if err != nil || cfg.URL == "" {
					continue
				}
				if !webhookSelected(cfg, ev.name) {
					continue
				}
				if err := d.send(d.base, cfg, ev.name, ev.data); err != nil {
					if err.Error() != cfg.LastError {
						d.record(d.base, err.Error())
					}
					continue
				}
				if cfg.LastError != "" {
					d.record(d.base, "")
				}
			}
		}
	}()
}

// webhookSelected reports whether the event is in the user's selection. An empty
// selection means every whitelisted event fires.
func webhookSelected(cfg webhookConfig, name string) bool {
	if len(cfg.Events) == 0 {
		return true
	}
	for _, e := range cfg.Events {
		if e == name {
			return true
		}
	}
	return false
}

// send POSTs {event, at, data} with one retry. A remote URL without the
// acknowledgement is refused.
func (d *webhookDispatcher) send(ctx context.Context, cfg webhookConfig, event string, data json.RawMessage) error {
	u, err := url.Parse(cfg.URL)
	if err != nil {
		return fmt.Errorf("webhook address is not valid: %w", err)
	}
	if !webhookLoopback(u) && !cfg.AllowRemote {
		return nil // refused quietly; Settings says why when the user saves it
	}
	payload, err := json.Marshal(map[string]any{
		"event": event,
		"at":    time.Now().UTC().Format(time.RFC3339),
		"data":  data,
	})
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return lastErr
			case <-time.After(250 * time.Millisecond):
			}
		}
		lastErr = d.post(ctx, cfg.URL, payload)
		if lastErr == nil {
			return nil
		}
	}
	return lastErr
}

func (d *webhookDispatcher) post(ctx context.Context, target string, payload []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook did not answer: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook answered %s", resp.Status)
	}
	return nil
}

// webhookSettings reads the webhook settings for the dispatcher.
func (s *Server) webhookSettings(ctx context.Context) (webhookConfig, error) {
	values, err := s.store.GetSettings(ctx)
	if err != nil {
		return webhookConfig{}, err
	}
	cfg := webhookConfig{}
	cfg.URL, _ = values["automation.webhook_url"].(string)
	if list, ok := values["automation.webhook_events"].([]string); ok {
		cfg.Events = list
	}
	cfg.AllowRemote = values["automation.webhook_allow_remote"] == "on"
	cfg.LastError, _ = values["automation.webhook_last_error"].(string)
	return cfg, nil
}

// webhookRecordError stores the last hook error for Settings to show.
func (s *Server) webhookRecordError(ctx context.Context, msg string) {
	if len(msg) > 300 {
		msg = msg[:300]
	}
	_ = s.store.PutSettings(ctx, map[string]json.RawMessage{"automation.webhook_last_error": mustJSON(msg)})
}

// webhookTest handles POST /v1/automation/webhook/test: one synchronous delivery of
// a test event, so the Settings button gets an immediate answer.
func (s *Server) webhookTest(w http.ResponseWriter, r *http.Request) error {
	cfg, err := s.webhookSettings(r.Context())
	if err != nil {
		return err
	}
	if cfg.URL == "" {
		return validationError("webhook_url", "set a webhook address first")
	}
	u, err := url.Parse(cfg.URL)
	if err != nil || !webhookLoopback(u) && !cfg.AllowRemote {
		return validationError("webhook_url", "remote webhook addresses need the acknowledgement")
	}
	if err := s.webhook.send(r.Context(), cfg, "test", json.RawMessage(`{"message":"Fistbump test hook"}`)); err != nil {
		s.webhookRecordError(r.Context(), err.Error())
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return nil
	}
	s.webhookRecordError(r.Context(), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

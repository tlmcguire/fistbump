// events_stream.go — the server-sent-events bus (item 14).
//
// The renderer learns about background work the moment it happens: a hub of
// per-connection channels publishes run results to every open SSE stream, so
// badges and indicators stay fresh by push instead of polling. Events are not
// persisted; a reconnecting renderer receives the startup `state` event and
// re-fetches to recover state.
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

// pushedEvent is one event on its way to a subscriber, already marshalled.
type pushedEvent struct {
	name string
	data []byte
}

// eventSubscriber is one open SSE connection. Its channel is buffered so a
// burst of events never blocks the publisher; a subscriber that falls behind
// far enough has events dropped for that connection only, and resyncs from the
// next `state` event when it reconnects.
type eventSubscriber struct {
	ch chan pushedEvent
}

const eventSubscriberBuffer = 32

// eventHub fans events out to every subscribed connection.
type eventHub struct {
	mu        sync.Mutex
	subs      map[*eventSubscriber]struct{}
	onPublish func(name string, data json.RawMessage)
	closed    bool
}

func newEventHub() *eventHub {
	return &eventHub{subs: make(map[*eventSubscriber]struct{})}
}

// subscribe registers a connection. It returns nil once the hub is closed.
func (h *eventHub) subscribe() *eventSubscriber {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	s := &eventSubscriber{ch: make(chan pushedEvent, eventSubscriberBuffer)}
	h.subs[s] = struct{}{}
	return s
}

// unsubscribe drops a connection and closes its channel so its writer exits.
func (h *eventHub) unsubscribe(s *eventSubscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[s]; !ok {
		return
	}
	delete(h.subs, s)
	close(s.ch)
}

// Publish sends one event to every subscriber. The mutex makes send and
// close mutually exclusive, so a closed channel is never sent on. A slow
// subscriber that cannot keep up has the event dropped for it alone.
func (h *eventHub) Publish(name string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		select {
		case s.ch <- pushedEvent{name: name, data: raw}:
		default:
		}
	}
	// Item 39: the webhook dispatcher (if wired) sees every published event.
	// dispatch is non-blocking, so holding the lock here is safe.
	if h.onPublish != nil {
		h.onPublish(name, raw)
	}
}

// closeAll ends every subscription; late subscribe calls return nil.
func (h *eventHub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for s := range h.subs {
		delete(h.subs, s)
		close(s.ch)
	}
}

// eventsStream serves GET /v1/events/stream. The token check runs before the
// handler (requireToken wraps the mux), so every stream here is authenticated.
//
// The connection ends when the client goes away, when the bus context is
// canceled at shutdown, or when the hub closes. It never blocks a publisher:
// the write loop owns the connection and the hub only hands it buffered events.
func (s *Server) eventsStream(w http.ResponseWriter, r *http.Request) error {
	// The logging middleware wraps the writer in a recorder that does not
	// promote Flush(); the response controller walks the Unwrap chain to find
	// the real flusher underneath.
	rc := http.NewResponseController(w)
	sub := s.events.subscribe()
	if sub == nil {
		return internal()
	}
	defer s.events.unsubscribe(sub)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	// The startup state event tells a (re)connecting renderer to resync by
	// re-fetching; events between disconnects were never persisted.
	if err := writeSSE(w, rc, "state", []byte(`{"resync":true}`)); err != nil {
		return nil
	}

	for {
		select {
		case <-r.Context().Done():
			return nil
		case <-s.busDone:
			return nil
		case ev, ok := <-sub.ch:
			if !ok {
				return nil
			}
			if err := writeSSE(w, rc, ev.name, ev.data); err != nil {
				return nil
			}
		}
	}
}

// writeSSE writes one event frame and flushes it. json.Marshal escapes newlines,
// so the payload is always a single data line. A failed write or flush means
// the connection is gone; the caller ends the stream.
func writeSSE(w http.ResponseWriter, flusher interface{ Flush() error }, name string, data []byte) error {
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return err
	}
	return flusher.Flush()
}

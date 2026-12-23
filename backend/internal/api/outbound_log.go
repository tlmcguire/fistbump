package api

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/outbound"
)

// Item 69: "What left my machine". The backend's own requests are recorded by the outbound package's
// transport; the desktop shell reports its own (community relay, calendar feeds, update checks) with POST.

type outboundLogResponse struct {
	Groups []outbound.Group `json:"groups"`
	Total  int              `json:"total"`
	Limit  int              `json:"limit"`
}

// GET /v1/outbound-log: the log grouped by destination host.
func (s *Server) outboundLogList(w http.ResponseWriter, r *http.Request) error {
	groups, total, err := s.outLog.Groups(r.Context())
	if err != nil {
		return err
	}
	if groups == nil {
		groups = []outbound.Group{}
	}
	writeJSON(w, http.StatusOK, outboundLogResponse{Groups: groups, Total: total, Limit: outbound.MaxEntries})
	return nil
}

// DELETE /v1/outbound-log: empties the log.
func (s *Server) outboundLogClear(w http.ResponseWriter, r *http.Request) error {
	n, err := s.outLog.Clear(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"cleared": n})
	return nil
}

// shellPurposes are the purposes the desktop shell may report. Anything else is stored as "Other".
var shellPurposes = map[string]bool{
	"Community relay": true,
	"Calendar feed":   true,
	"App updates":     true,
}

type outboundReport struct {
	URL      string `json:"url"`
	Purpose  string `json:"purpose"`
	Method   string `json:"method"`
	Status   int    `json:"status"`
	Sent     *int64 `json:"sent"`
	Received *int64 `json:"received"`
	Failed   bool   `json:"failed"`
}

// POST /v1/outbound-log: the desktop shell reports a request it sent. The URL is reduced here, the same
// way the transport reduces its own, so the shell never decides what is kept.
func (s *Server) outboundLogReport(w http.ResponseWriter, r *http.Request) error {
	var in outboundReport
	if err := decodeJSONLimit(w, r, &in, 8<<10); err != nil {
		return err
	}
	u, err := url.Parse(strings.TrimSpace(in.URL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return validationFailed("Report the request's URL.")
	}
	host := outbound.Host(u)
	if outbound.IsLocal(host) {
		writeJSON(w, http.StatusOK, map[string]any{"recorded": false})
		return nil
	}
	purpose := in.Purpose
	if !shellPurposes[purpose] {
		purpose = "Other"
	}
	path := outbound.PathClass(u.EscapedPath())
	if purpose == "Calendar feed" {
		// A published calendar's address is its password: keep the host only.
		path = "/"
	}
	method := strings.ToUpper(in.Method)
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodHead, http.MethodPatch:
	default:
		method = http.MethodGet
	}
	bytes := func(p *int64) int64 {
		if p == nil || *p < 0 {
			return -1
		}
		return *p
	}
	e := outbound.Entry{
		At: time.Now().UTC(), Host: host, Path: path, Purpose: purpose, Method: method,
		Status: in.Status, Sent: bytes(in.Sent), Received: bytes(in.Received), Failed: in.Failed,
	}
	if e.Status < 0 || e.Status > 999 {
		e.Status = 0
	}
	if err := s.outLog.Add(r.Context(), e); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"recorded": true})
	return nil
}

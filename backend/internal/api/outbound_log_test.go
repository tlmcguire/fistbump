package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestOutboundLogRoutes(t *testing.T) {
	s := newTestServer(t, nil)

	// The shell reports a relay call and a calendar fetch. Query strings and calendar paths are dropped.
	for _, body := range []map[string]any{
		{"url": "https://fistbump-relay.tymcg.workers.dev/v1/listings?token=QUERYSECRET", "purpose": "Community relay", "method": "POST", "status": 201, "sent": 120, "received": 40},
		{"url": "https://p01-caldav.icloud.com/published/2/CALSECRETPATH", "purpose": "Calendar feed", "method": "GET", "status": 200, "received": 900},
		{"url": "https://evil.example/x", "purpose": "<b>made up</b>", "method": "TRACE", "failed": true},
	} {
		if rec := apiJSON(t, s, http.MethodPost, "/v1/outbound-log", body); rec.Code != http.StatusOK {
			t.Fatalf("report %v: %d %s", body["url"], rec.Code, rec.Body)
		}
	}
	// A request to this computer is not recorded.
	rec := apiJSON(t, s, http.MethodPost, "/v1/outbound-log", map[string]any{"url": "http://127.0.0.1:8080/x"})
	if !strings.Contains(rec.Body.String(), `"recorded":false`) {
		t.Fatalf("loopback: %s", rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/outbound-log", map[string]any{"url": "file:///etc/passwd"}); rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad url: %d", rec.Code)
	}

	rec = apiJSON(t, s, http.MethodGet, "/v1/outbound-log", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	for _, secret := range []string{"QUERYSECRET", "CALSECRETPATH", "?", "<b>"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("log holds %q: %s", secret, rec.Body)
		}
	}
	var got outboundLogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 3 || len(got.Groups) != 3 {
		t.Fatalf("total %d groups %d", got.Total, len(got.Groups))
	}
	byHost := map[string]int{}
	for i, g := range got.Groups {
		byHost[g.Host] = i
	}
	relay := got.Groups[byHost["fistbump-relay.tymcg.workers.dev"]]
	if relay.Sent != 120 || relay.Received != 40 || relay.Entries[0].Path != "/v1/listings" || relay.Entries[0].Method != "POST" {
		t.Errorf("relay group = %+v", relay)
	}
	if cal := got.Groups[byHost["p01-caldav.icloud.com"]]; cal.Entries[0].Path != "/" || cal.Entries[0].Sent != -1 {
		t.Errorf("calendar group = %+v", cal)
	}
	if other := got.Groups[byHost["evil.example"]]; other.Purposes[0] != "Other" || other.Entries[0].Method != "GET" || other.Failed != 1 {
		t.Errorf("other group = %+v", other)
	}

	rec = apiJSON(t, s, http.MethodDelete, "/v1/outbound-log", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"cleared":3`) {
		t.Fatalf("clear: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/outbound-log", nil)
	if !strings.Contains(rec.Body.String(), `"groups":[]`) {
		t.Fatalf("after clear: %s", rec.Body)
	}
}

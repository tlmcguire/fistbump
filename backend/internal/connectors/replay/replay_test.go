package replay

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type manifest struct {
	Keep     int `json:"keep"`
	Fixtures []struct {
		ID, Kind, URL string
		XMLTag        string `json:"xmlTag"`
		URLFrom       *struct{ Fixture, Path, Template string }
	} `json:"fixtures"`
}

func TestFileName(t *testing.T) {
	cases := map[[2]string]string{
		{"Boards-API.greenhouse.io", "/v1/boards/stripe/jobs"}: "boards-api.greenhouse.io/_v1_boards_stripe_jobs.fixture",
		{"api.lever.co", "/v0/postings/x?mode=json"}:           "api.lever.co/_v0_postings_x_mode_json.fixture",
		{"a.b", ""}: "a.b/_.fixture",
	}
	for in, want := range cases {
		if got := FileName(in[0], in[1]); got != want {
			t.Errorf("FileName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every fixture the manifest lists with a fixed address exists and parses, and nothing
// in testdata is left out of the manifest.
func TestManifestMatchesTestdata(t *testing.T) {
	raw, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.Keep <= 0 {
		t.Fatal("manifest keep must be positive")
	}
	listed := map[string]bool{}
	for _, f := range m.Fixtures {
		if f.Kind != "recorded" && f.Kind != "hand-built" {
			t.Errorf("%s: kind %q", f.ID, f.Kind)
		}
		if f.URL == "" {
			continue // address comes from another fixture at record time
		}
		req, _ := http.NewRequest(http.MethodGet, f.URL, nil)
		pq := req.URL.EscapedPath()
		if req.URL.RawQuery != "" {
			pq += "?" + req.URL.RawQuery
		}
		name := FileName(req.URL.Host, pq)
		listed[name] = true
		body, err := os.ReadFile(filepath.Join(Dir(), filepath.FromSlash(name)))
		if err != nil {
			t.Errorf("%s: %v", f.ID, err)
			continue
		}
		if trimmed := strings.TrimSpace(string(body)); strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			if !json.Valid(body) {
				t.Errorf("%s: fixture is not valid JSON", f.ID)
			}
		}
	}
	_ = filepath.WalkDir(Dir(), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(Dir(), p)
		rel = filepath.ToSlash(rel)
		if listed[rel] {
			return nil
		}
		// urlFrom entries have addresses only known when recording; accept them by host.
		for _, f := range m.Fixtures {
			if f.URLFrom != nil && strings.HasPrefix(rel, strings.ToLower(hostOf(f.URLFrom.Template))+"/") {
				return nil
			}
		}
		t.Errorf("testdata/%s is not described by manifest.json", rel)
		return nil
	})
}

func hostOf(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	if i := strings.IndexByte(u, '/'); i >= 0 {
		return u[:i]
	}
	return u
}

func TestMissingFixtureFailsInsteadOfDialing(t *testing.T) {
	tr := &Transport{}
	req, _ := http.NewRequest(http.MethodGet, "https://example.invalid/never-recorded", nil)
	if _, err := tr.RoundTrip(req); err == nil || !strings.Contains(err.Error(), "no fixture") {
		t.Fatalf("expected a no-fixture error, got %v", err)
	}
	post, _ := http.NewRequest(http.MethodPost, "https://example.invalid/", nil)
	if _, err := tr.RoundTrip(post); err == nil {
		t.Fatal("only GET is replayed")
	}
}

// Package plugins defines the reviewed, declarative Fistbump plugin format.
package plugins

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

const CatalogURL = "https://raw.githubusercontent.com/tlmcguire/fistbump-plugins/main/catalog.json"
const StatsURL = "https://raw.githubusercontent.com/tlmcguire/fistbump-plugins/stats/stats.json"
const CatalogRepo = "https://github.com/tlmcguire/fistbump-plugins"
const MaxCatalogSize = 512 << 10
const MaxManifestSize = 16 << 10

//go:embed official.json
var official []byte

type Catalog struct {
	SchemaVersion int        `json:"schema_version"`
	Plugins       []Manifest `json:"plugins"`
}

type Manifest struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Publisher   string    `json:"publisher"`
	Version     string    `json:"version"`
	Released    string    `json:"released,omitempty"`
	Homepage    string    `json:"homepage,omitempty"`
	Image       string    `json:"image,omitempty"`
	MinApp      string    `json:"min_app_version,omitempty"`
	MaxApp      string    `json:"max_app_version,omitempty"`
	Commands    []Command `json:"commands,omitempty"`
	Widgets     []Widget  `json:"widgets,omitempty"`
}

type Widget struct {
	ID          string       `json:"id"`
	Label       string       `json:"label"`
	Description string       `json:"description,omitempty"`
	Type        string       `json:"type"`
	After       string       `json:"after,omitempty"`
	Text        string       `json:"text,omitempty"`
	Items       []WidgetItem `json:"items,omitempty"`
}

type WidgetItem struct {
	Label string `json:"label"`
	View  string `json:"view,omitempty"`
	Value string `json:"value,omitempty"`
}

type Command struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Keywords []string `json:"keywords,omitempty"`
	View     string   `json:"view,omitempty"`
	Preset   *Preset  `json:"preset,omitempty"`
}

type Preset struct {
	Keywords       []string `json:"keywords,omitempty"`
	Exclude        []string `json:"exclude,omitempty"`
	Location       string   `json:"location,omitempty"`
	WorkMode       string   `json:"work_mode,omitempty"`
	Clearance      string   `json:"clearance,omitempty"`
	EmploymentType string   `json:"employment_type,omitempty"`
	Source         string   `json:"source,omitempty"`
	RequirePay     bool     `json:"require_pay,omitempty"`
	RadiusMiles    int      `json:"radius_miles,omitempty"`
}

var homepage = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_./#?=&%-]*)?$`)
var imagePath = regexp.MustCompile(`^previews/[a-z0-9]+(?:-[a-z0-9]+)*\.(?:png|jpg|webp|svg)$`)
var released = regexp.MustCompile(`^20[0-9]{2}-(?:0[1-9]|1[0-2])-(?:0[1-9]|[12][0-9]|3[01])$`)
var slug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var version = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

// cmp compares two numeric versions; ok is false when either does not parse.
func cmp(a, b string) (int, bool) {
	if !version.MatchString(a) || !version.MatchString(b) {
		return 0, false
	}
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		p, _ := strconv.Atoi(x[i])
		q, _ := strconv.Atoi(y[i])
		if p != q {
			if p < q {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

// Compatible reports whether the app version is inside the plugin's declared range.
// An app version that is not a plain release number, such as a development build, is allowed.
func Compatible(m Manifest, app string) bool {
	app = strings.TrimPrefix(strings.TrimSpace(app), "v")
	if i := strings.IndexAny(app, "-+ "); i >= 0 {
		app = app[:i]
	}
	if c, ok := cmp(app, m.MinApp); m.MinApp != "" && ok && c < 0 {
		return false
	}
	if c, ok := cmp(app, m.MaxApp); m.MaxApp != "" && ok && c > 0 {
		return false
	}
	return true
}

func Newer(candidate, current string) bool {
	if !version.MatchString(candidate) || !version.MatchString(current) {
		return false
	}
	a, b := strings.Split(candidate, "."), strings.Split(current, ".")
	for i := range a {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}

func DecodeManifest(raw []byte) (Manifest, error) {
	var m Manifest
	if len(raw) > MaxManifestSize {
		return m, fmt.Errorf("plugin manifest is larger than 16 KiB")
	}
	if err := strictDecode(raw, &m); err != nil {
		return m, err
	}
	return m, Validate(m)
}

func Validate(m Manifest) error {
	if len(m.ID) > 64 || !slug.MatchString(m.ID) || !version.MatchString(m.Version) {
		return fmt.Errorf("use a lowercase plugin ID and a numeric version such as 1.0.0")
	}
	if !bounded(m.Name, 80) || !bounded(m.Publisher, 80) || !bounded(m.Description, 350) {
		return fmt.Errorf("provide a plugin name, publisher, and short description")
	}
	if m.Released != "" && !released.MatchString(m.Released) {
		return fmt.Errorf("use a release date such as 2026-12-13")
	}
	if m.Homepage != "" && (len(m.Homepage) > 200 || !homepage.MatchString(m.Homepage)) {
		return fmt.Errorf("the plugin page must be a GitHub repository link")
	}
	if m.Image != "" && !imagePath.MatchString(m.Image) {
		return fmt.Errorf("the preview image must be a file in the catalog previews folder")
	}
	for _, v := range []string{m.MinApp, m.MaxApp} {
		if v != "" && !version.MatchString(v) {
			return fmt.Errorf("use numeric Fistbump versions such as 0.8.0")
		}
	}
	if c, ok := cmp(m.MinApp, m.MaxApp); ok && c > 0 {
		return fmt.Errorf("the minimum Fistbump version is above the maximum")
	}
	if len(m.Commands) > 12 || len(m.Widgets) > 12 || (m.Commands != nil && len(m.Commands) == 0) || (m.Widgets != nil && len(m.Widgets) == 0) {
		return fmt.Errorf("provide between one and twelve commands or Home widgets")
	}
	if len(m.Commands) == 0 && len(m.Widgets) == 0 {
		return fmt.Errorf("provide at least one command or Home widget")
	}
	seen := map[string]bool{}
	for _, command := range m.Commands {
		if len(command.ID) > 64 || !slug.MatchString(command.ID) || seen[command.ID] || !bounded(command.Label, 80) || !validTerms(command.Keywords) {
			return fmt.Errorf("each command needs a unique ID and a short label")
		}
		seen[command.ID] = true
		if (command.View == "") == (command.Preset == nil) {
			return fmt.Errorf("command %s must choose one view or one search preset", command.ID)
		}
		if command.Preset != nil {
			if err := validatePreset(*command.Preset); err != nil {
				return fmt.Errorf("command %s: %w", command.ID, err)
			}
		} else {
			switch command.View {
			case "home", "find", "list", "tracker", "calendar", "library", "approvals":
			default:
				return fmt.Errorf("command %s uses an unsupported view", command.ID)
			}
		}
	}
	seenWidgets := map[string]bool{}
	for _, widget := range m.Widgets {
		if len(widget.ID) > 64 || !slug.MatchString(widget.ID) || seenWidgets[widget.ID] || !bounded(widget.Label, 80) || len(widget.Description) > 160 ||
			(widget.After != "" && (len(widget.After) > 64 || !slug.MatchString(widget.After))) {
			return fmt.Errorf("each Home widget needs a unique ID, a short label, and a valid position")
		}
		seenWidgets[widget.ID] = true
		switch widget.Type {
		case "note":
			if !bounded(widget.Text, 500) || len(widget.Items) != 0 {
				return fmt.Errorf("note widget %s needs plain text and no items", widget.ID)
			}
		case "links", "stats":
			if len(widget.Items) < 1 || len(widget.Items) > 6 || widget.Text != "" {
				return fmt.Errorf("widget %s needs between one and six items", widget.ID)
			}
			for _, item := range widget.Items {
				if !bounded(item.Label, 80) || len(item.Value) > 80 {
					return fmt.Errorf("widget %s has an invalid item", widget.ID)
				}
				if widget.Type == "links" {
					if item.Value != "" || !validPluginView(item.View) {
						return fmt.Errorf("link widget %s items need a supported view", widget.ID)
					}
				} else if item.View != "" {
					return fmt.Errorf("stat widget %s items cannot have a view", widget.ID)
				}
			}
		default:
			return fmt.Errorf("widget %s uses an unsupported type", widget.ID)
		}
	}
	return nil
}

func validatePreset(p Preset) error {
	if !validTerms(p.Keywords) || !validTerms(p.Exclude) || len(p.Location) > 120 {
		return fmt.Errorf("use up to ten short terms and a short location")
	}
	switch p.Source {
	case "", "greenhouse", "lever", "ashby", "discovery", "catalog", "community":
	default:
		return fmt.Errorf("choose a supported source")
	}
	q := connectors.Query{Limit: 20, WorkMode: p.WorkMode, RadiusMiles: p.RadiusMiles, Clearance: p.Clearance, EmploymentType: p.EmploymentType}
	if q.WorkMode == "" {
		q.WorkMode = connectors.WorkModeAny
	}
	return q.Validate()
}

func bounded(value string, size int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= size
}

func validPluginView(view string) bool {
	switch view {
	case "home", "find", "list", "tracker", "calendar", "library", "approvals":
		return true
	default:
		return false
	}
}

func validTerms(values []string) bool {
	if len(values) > 10 {
		return false
	}
	for _, value := range values {
		if !bounded(value, 80) || strings.Contains(value, ",") {
			return false
		}
	}
	return true
}

func strictDecode(raw []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	var more any
	if err := decoder.Decode(&more); err != io.EOF {
		return fmt.Errorf("expected a single JSON document")
	}
	return nil
}

func DecodeCatalog(raw []byte) (Catalog, error) {
	var catalog Catalog
	if len(raw) > MaxCatalogSize {
		return catalog, fmt.Errorf("plugin catalog is too large")
	}
	if err := strictDecode(raw, &catalog); err != nil {
		return catalog, err
	}
	if catalog.SchemaVersion != 1 || len(catalog.Plugins) > 150 {
		return catalog, fmt.Errorf("unsupported catalog version or size")
	}
	seen := map[string]bool{}
	for _, m := range catalog.Plugins {
		if err := Validate(m); err != nil {
			return catalog, fmt.Errorf("plugin %q: %w", m.ID, err)
		}
		if seen[m.ID] {
			return catalog, fmt.Errorf("duplicate plugin %q", m.ID)
		}
		seen[m.ID] = true
	}
	return catalog, nil
}

func Official() Catalog {
	out, err := DecodeCatalog(official)
	if err != nil {
		panic(err)
	}
	return out
}

func ReadCatalog(ctx context.Context, client *http.Client) (Catalog, error) {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, CatalogURL, nil)
	if err != nil {
		return Catalog{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return Catalog{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Catalog{}, fmt.Errorf("plugin catalog returned HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, MaxCatalogSize+1))
	if err != nil {
		return Catalog{}, err
	}
	return DecodeCatalog(raw)
}

// Stat is the public popularity of one plugin. A nil count means it is not tracked.
type Stat struct {
	Installs *int `json:"installs,omitempty"`
	Stars    *int `json:"stars,omitempty"`
}

// ReadStats fetches the catalog's separately generated popularity numbers. They are display-only.
func ReadStats(ctx context.Context, client *http.Client) (map[string]Stat, error) {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, StatsURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("plugin stats returned HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, MaxCatalogSize+1))
	if err != nil || len(raw) > MaxCatalogSize {
		return nil, fmt.Errorf("plugin stats are unreadable")
	}
	var doc struct {
		SchemaVersion int             `json:"schema_version"`
		Plugins       map[string]Stat `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.SchemaVersion != 1 {
		return nil, fmt.Errorf("plugin stats are unreadable")
	}
	out := map[string]Stat{}
	for id, st := range doc.Plugins {
		if !slug.MatchString(id) || len(out) >= 150 {
			continue
		}
		for _, n := range []**int{&st.Installs, &st.Stars} {
			if *n != nil && (**n < 0 || **n > 1_000_000_000) {
				*n = nil
			}
		}
		out[id] = st
	}
	return out, nil
}

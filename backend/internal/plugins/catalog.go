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
	Commands    []Command `json:"commands"`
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

var slug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var version = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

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
	if len(m.Commands) < 1 || len(m.Commands) > 12 {
		return fmt.Errorf("provide between one and twelve commands")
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

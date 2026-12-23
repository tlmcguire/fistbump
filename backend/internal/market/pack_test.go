package market

import "testing"

func TestLoadPack(t *testing.T) {
	p, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Occupations) < 10 {
		t.Fatalf("occupations = %d, want >= 10", len(p.Occupations))
	}
	if p.Version == "" {
		t.Fatal("pack version empty")
	}
}

func TestMapDeterministic(t *testing.T) {
	p, _ := Load()
	o := p.Map("Backend Engineer (Go)", "build APIs with go and kubernetes", []string{"go"})
	if o == nil || o.SOC != "15-1252" {
		t.Fatalf("got %+v, want 15-1252", o)
	}
	if got := p.Map("Zookeeper", "feed the lions", nil); got != nil {
		t.Fatalf("unmapped = %+v, want nil", got)
	}
}

func TestLines(t *testing.T) {
	p, _ := Load()
	o := p.OccupationBySOC("25-2021")
	if line := SeasonalityLine(o); line == "" {
		t.Fatal("seasonality line empty")
	}
	if line := CompensationLine(o, "Seattle"); line == "" {
		t.Fatal("compensation line empty")
	}
	if line := DemandLine(130, 100); line == "" {
		t.Fatal("demand line empty")
	}
	if line := DemandLine(10, 0); line != "" {
		t.Fatalf("demand with no prior = %q, want empty", line)
	}
}

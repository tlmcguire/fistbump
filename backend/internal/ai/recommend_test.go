package ai

import (
	"strings"
	"testing"
)

func testCatalog() []Model {
	return []Model{
		{ID: "small", Name: "Small 1.5B", SizeBytes: 1_117_320_736, MinRAMGB: 4},
		{ID: "mid", Name: "Mid 3B", SizeBytes: 2_019_377_696, MinRAMGB: 8},
		{ID: "embed", Name: "Embed", Role: RoleEmbedding, SizeBytes: 146_146_432, MinRAMGB: 2},
	}
}

func TestRecommendByMemory(t *testing.T) {
	gb := func(n uint64) uint64 { return n << 30 }
	cases := []struct {
		total uint64
		want  string
		tight bool
	}{
		{gb(2), "small", true},  // below every model's minimum
		{gb(4), "small", false}, // 1.45 GB of need fits in 60% of 4
		{gb(8), "mid", false},
		{gb(16), "mid", false},
		{gb(32), "mid", false},
		{gb(64), "mid", false},
	}
	for _, c := range cases {
		got, ok := Recommend(c.total, 0, testCatalog())
		if !ok || got.ModelID != c.want || got.Tight != c.tight {
			t.Errorf("%d GB: got %+v, want %s tight=%v", c.total>>30, got, c.want, c.tight)
		}
		if strings.Contains(strings.ToLower(got.Reason), "fast") {
			t.Errorf("a recommendation must not promise speed: %q", got.Reason)
		}
		if got.ModelID == "embed" {
			t.Error("an embedding model is never a writing recommendation")
		}
	}
}

func TestRecommendNamesMemoryAndModel(t *testing.T) {
	got, _ := Recommend(16<<30, 0, testCatalog())
	if !strings.Contains(got.Reason, "16 GB") || !strings.Contains(got.Reason, "Mid 3B") {
		t.Errorf("the reason should name the memory and the model: %q", got.Reason)
	}
}

func TestRecommendLowFreeMemoryAdvisesButKeepsTheModel(t *testing.T) {
	got, _ := Recommend(16<<30, 1<<30, testCatalog())
	if got.ModelID != "mid" || !got.FreeLow || !strings.Contains(got.Note, "close other apps") {
		t.Errorf("low free memory should keep the model and advise closing apps: %+v", got)
	}
	got, _ = Recommend(16<<30, 12<<30, testCatalog())
	if got.FreeLow {
		t.Error("plenty of free memory should not warn")
	}
}

func TestRecommendUnknownMemoryAndNoModels(t *testing.T) {
	got, ok := Recommend(0, 0, testCatalog())
	if !ok || got.ModelID != "small" {
		t.Errorf("unknown memory should suggest the lightest model: %+v", got)
	}
	if _, ok := Recommend(8<<30, 0, []Model{{ID: "e", Role: RoleEmbedding}}); ok {
		t.Error("no writing model, no recommendation")
	}
}

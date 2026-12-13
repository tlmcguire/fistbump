package ai

import (
	"os"
	"testing"
)

func TestCatalogRoles(t *testing.T) {
	embeddings := 0
	for _, m := range Catalog() {
		switch {
		case m.IsEmbedding():
			embeddings++
			// A pinned embedding model must carry the same integrity data as a chat model.
			if m.SHA256 == "" || m.Revision == "" || m.SizeBytes <= 0 {
				t.Errorf("%s: embedding model is not pinned (sha256/revision/size)", m.ID)
			}
		case m.Role != "":
			t.Errorf("%s: unknown role %q", m.ID, m.Role)
		}
	}
	if embeddings == 0 {
		t.Error("catalog has no embedding model")
	}
}

func TestEmbeddingModelSelection(t *testing.T) {
	dir := t.TempDir()
	if _, ok := EmbeddingModel(dir, ""); ok {
		t.Error("empty data dir: no embedding model should be installed")
	}
	// Install only a chat model: still no embedding model.
	chat := Catalog()[0]
	if chat.IsEmbedding() {
		t.Fatal("first catalog model must be a chat model")
	}
	installFake(t, dir, chat)
	if _, ok := EmbeddingModel(dir, ""); ok {
		t.Error("chat model installed: EmbeddingModel must still report none")
	}
	// Now install the embedding model.
	emb := embedModel(t)
	installFake(t, dir, emb)
	got, ok := EmbeddingModel(dir, "")
	if !ok || got.ID != emb.ID {
		t.Errorf("EmbeddingModel = %+v, ok = %v", got, ok)
	}
	// A truncated file is not installed.
	if err := os.Truncate(emb.Path(dir), emb.SizeBytes-1); err != nil {
		t.Fatal(err)
	}
	if _, ok := EmbeddingModel(dir, ""); ok {
		t.Error("truncated embedding file must not count as installed")
	}
}

// TestEmbeddingModelSelectionWithTwoModels covers the catalog offering more than one embedding
// model: the user's choice wins when it names an installed embedding model, the first in catalog
// order wins otherwise, and a stale or non-embedding choice falls back to that order.
func TestEmbeddingModelSelectionWithTwoModels(t *testing.T) {
	dir := t.TempDir()
	var embs []Model
	for _, m := range Catalog() {
		if m.IsEmbedding() {
			embs = append(embs, m)
		}
	}
	if len(embs) < 2 {
		t.Skip("catalog has fewer than two embedding models")
	}
	first, second := embs[0], embs[1]
	installFake(t, dir, first)
	installFake(t, dir, second)
	got, ok := EmbeddingModel(dir, "")
	if !ok || got.ID != first.ID {
		t.Errorf("both installed, no choice: EmbeddingModel = %+v, want %s", got, first.ID)
	}
	// The user's choice wins over catalog order.
	got, ok = EmbeddingModel(dir, second.ID)
	if !ok || got.ID != second.ID {
		t.Errorf("choice %s: EmbeddingModel = %+v", second.ID, got)
	}
	// A choice that is not in the catalog, or is a chat model, falls back to catalog order.
	for _, preferred := range []string{"no-such-model", Catalog()[0].ID} {
		got, ok = EmbeddingModel(dir, preferred)
		if !ok || got.ID != first.ID {
			t.Errorf("stale choice %q: EmbeddingModel = %+v, want %s", preferred, got, first.ID)
		}
	}
	// Removing the chosen model leaves the other one in use.
	if err := os.Remove(second.Path(dir)); err != nil {
		t.Fatal(err)
	}
	got, ok = EmbeddingModel(dir, second.ID)
	if !ok || got.ID != first.ID {
		t.Errorf("choice removed: EmbeddingModel = %+v, want %s", got, first.ID)
	}
	if err := os.Remove(first.Path(dir)); err != nil {
		t.Fatal(err)
	}
	if _, ok := EmbeddingModel(dir, ""); ok {
		t.Error("no embedding model installed: EmbeddingModel must report none")
	}
}

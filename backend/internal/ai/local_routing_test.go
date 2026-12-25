package ai

import (
	"context"
	"testing"
)

func TestARoutedModelThatIsNotInstalledFallsBack(t *testing.T) {
	l := &Local{DataDir: t.TempDir()}
	if got := l.modelFor(WithModel(context.Background(), "missing-model")); got != l.SelectedModel() {
		t.Fatalf("model = %q", got)
	}
}

package connectors

import (
	"context"
	"testing"
)

func TestProgressCountsBoardsAndMatches(t *testing.T) {
	p := &Progress{}
	p.SetTotal(3)
	p.BoardDone(2)
	p.BoardDone(0)
	got := p.Snapshot()
	if !got.Active || got.BoardsDone != 2 || got.BoardsTotal != 3 || got.Matches != 2 {
		t.Fatalf("snapshot = %+v", got)
	}
	p.Finish()
	if p.Snapshot().Active {
		t.Fatal("a finished search still reads as active")
	}
}

func TestProgressIsSafeWhenNobodyWatches(t *testing.T) {
	var p *Progress
	p.SetTotal(5)
	p.BoardDone(1)
	p.Finish()
	if got := p.Snapshot(); got != (ProgressSnapshot{}) {
		t.Fatalf("nil progress = %+v", got)
	}
	if ProgressFrom(context.Background()) != nil {
		t.Fatal("a context with no progress must give nil")
	}
	p2 := &Progress{}
	if ProgressFrom(WithProgress(context.Background(), p2)) != p2 {
		t.Fatal("the progress put on the context was not found")
	}
}

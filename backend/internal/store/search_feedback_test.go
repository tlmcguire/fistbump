package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// Item 45: relevance votes are stored per listing, keyed by the listing's stable identity, and
// clearing a vote removes the row entirely. A vote never hides a listing; it only moves it.
func TestSearchFeedbackSetGetDelete(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	got, err := s.SearchFeedback(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("initial votes = %v, want none", got)
	}

	if err := s.SetSearchFeedback(ctx, "greenhouse/acme/123", 1); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSearchFeedback(ctx, "lever/netflix/abc", -1); err != nil {
		t.Fatal(err)
	}
	got, _ = s.SearchFeedback(ctx)
	if got["greenhouse/acme/123"] != 1 || got["lever/netflix/abc"] != -1 || len(got) != 2 {
		t.Errorf("after two votes: %v", got)
	}

	// Saying it again replaces the earlier answer instead of stacking.
	if err := s.SetSearchFeedback(ctx, "greenhouse/acme/123", -1); err != nil {
		t.Fatal(err)
	}
	got, _ = s.SearchFeedback(ctx)
	if got["greenhouse/acme/123"] != -1 || len(got) != 2 {
		t.Errorf("after replacing a vote: %v", got)
	}

	// Clearing removes the row; the listing ranks as if never voted on.
	if err := s.DeleteSearchFeedback(ctx, "greenhouse/acme/123"); err != nil {
		t.Fatal(err)
	}
	got, _ = s.SearchFeedback(ctx)
	if _, ok := got["greenhouse/acme/123"]; ok {
		t.Errorf("cleared vote still present: %v", got)
	}
	if len(got) != 1 {
		t.Errorf("deleting one vote removed another: %v", got)
	}

	// Clearing a vote that was never cast is not an error: the outcome asked for already holds.
	if err := s.DeleteSearchFeedback(ctx, "greenhouse/acme/999"); err != nil {
		t.Errorf("clearing an absent vote: %v", err)
	}
}

func TestSearchFeedbackRejectsBadInput(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	for name, fn := range map[string]func() error{
		"blank key":     func() error { return s.SetSearchFeedback(ctx, "   ", 1) },
		"long key":      func() error { return s.SetSearchFeedback(ctx, strings.Repeat("k", 201), 1) },
		"polarity zero": func() error { return s.SetSearchFeedback(ctx, "greenhouse/acme/1", 0) },
		"polarity two":  func() error { return s.SetSearchFeedback(ctx, "greenhouse/acme/1", 2) },
	} {
		if err := fn(); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: err = %v, want ErrInvalidInput", name, err)
		}
	}
	if err := s.DeleteSearchFeedback(ctx, ""); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("blank delete key: err = %v, want ErrInvalidInput", err)
	}
	if got, err := s.SearchFeedback(ctx); err != nil || len(got) != 0 {
		t.Errorf("rejected writes left state behind: %v %v", got, err)
	}
}

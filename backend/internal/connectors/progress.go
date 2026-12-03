package connectors

import (
	"context"
	"sync/atomic"
)

// Progress counts how far a search has got: boards read and postings kept so far. It lives in memory only, and
// reading it asks no board for anything, so showing progress costs the boards no extra requests. Every method
// is safe on a nil *Progress, so a search nobody is watching pays nothing.
type Progress struct {
	total   atomic.Int64
	done    atomic.Int64
	matches atomic.Int64
	ended   atomic.Bool
}

// ProgressSnapshot is what the app reads while a search runs.
type ProgressSnapshot struct {
	Active      bool `json:"active"`
	BoardsDone  int  `json:"boards_done"`
	BoardsTotal int  `json:"boards_total"`
	Matches     int  `json:"matches"` // postings that passed the filters so far, before duplicates are folded
}

type progressKey struct{}

// WithProgress returns a context whose search reports into p.
func WithProgress(ctx context.Context, p *Progress) context.Context {
	return context.WithValue(ctx, progressKey{}, p)
}

// ProgressFrom is the Progress the search was given, or nil.
func ProgressFrom(ctx context.Context) *Progress {
	p, _ := ctx.Value(progressKey{}).(*Progress)
	return p
}

// SetTotal says how many boards the search will read.
func (p *Progress) SetTotal(n int) {
	if p != nil {
		p.total.Store(int64(n))
	}
}

// BoardDone records one board finished, with the number of postings it added.
func (p *Progress) BoardDone(matches int) {
	if p != nil {
		p.done.Add(1)
		p.matches.Add(int64(matches))
	}
}

// Finish marks the search over, whether it worked, failed or was canceled.
func (p *Progress) Finish() {
	if p != nil {
		p.ended.Store(true)
	}
}

// Snapshot is the counts now. A nil Progress reads as no search.
func (p *Progress) Snapshot() ProgressSnapshot {
	if p == nil {
		return ProgressSnapshot{}
	}
	return ProgressSnapshot{Active: !p.ended.Load(), BoardsDone: int(p.done.Load()), BoardsTotal: int(p.total.Load()), Matches: int(p.matches.Load())}
}

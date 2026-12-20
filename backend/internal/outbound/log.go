package outbound

import (
	"context"
	"database/sql"
	"log/slog"
	"sync/atomic"
	"time"
)

// MaxEntries bounds the log: the writer keeps the newest rows only.
const MaxEntries = 2000

// queueSize is how many entries wait for the writer before new ones are dropped, so a request never
// waits on the database.
const queueSize = 256

// Log keeps entries in the outbound_log table (migration 043).
type Log struct {
	db      *sql.DB
	queue   chan Entry
	started atomic.Bool
	added   atomic.Int64
}

// NewLog returns a log over db. Record writes at once until Start runs a background writer.
func NewLog(db *sql.DB) *Log {
	return &Log{db: db, queue: make(chan Entry, queueSize)}
}

// Start writes queued entries until ctx ends.
func (l *Log) Start(ctx context.Context) {
	if !l.started.CompareAndSwap(false, true) {
		return
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case e := <-l.queue:
				if err := l.Add(context.Background(), e); err != nil {
					slog.Warn("outbound log: writing an entry", "error", err)
				}
			}
		}
	}()
}

// Record keeps e. It never blocks a request: with the queue full the entry is dropped.
func (l *Log) Record(e Entry) {
	if !l.started.Load() {
		if err := l.Add(context.Background(), e); err != nil {
			slog.Warn("outbound log: writing an entry", "error", err)
		}
		return
	}
	select {
	case l.queue <- e:
	default:
		slog.Warn("outbound log: queue full, entry dropped", "host", e.Host)
	}
}

// Add writes e and trims the log to MaxEntries.
func (l *Log) Add(ctx context.Context, e Entry) error {
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	_, err := l.db.ExecContext(ctx, `INSERT INTO outbound_log (at, host, path, purpose, method, status, sent, received, failed)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.At.UTC().Format(time.RFC3339Nano), e.Host, e.Path, e.Purpose, e.Method, e.Status, e.Sent, e.Received, e.Failed)
	if err != nil {
		return err
	}
	if l.added.Add(1)%50 == 1 {
		return l.trim(ctx)
	}
	return nil
}

func (l *Log) trim(ctx context.Context) error {
	_, err := l.db.ExecContext(ctx, `DELETE FROM outbound_log WHERE id <= (SELECT MAX(id) FROM outbound_log) - ?`, MaxEntries)
	return err
}

// Group sums the entries for one destination host.
type Group struct {
	Host     string    `json:"host"`
	Purposes []string  `json:"purposes"`
	Count    int       `json:"count"`
	Sent     int64     `json:"sent"`
	Received int64     `json:"received"`
	Failed   int       `json:"failed"`
	LastAt   time.Time `json:"last_at"`
	Entries  []Entry   `json:"entries"`
}

// perGroup is how many recent entries each group carries.
const perGroup = 50

// Groups returns the log grouped by destination host, the most recently contacted host first.
// Unknown byte counts (-1) are left out of the sums.
func (l *Log) Groups(ctx context.Context) ([]Group, int, error) {
	if err := l.trim(ctx); err != nil {
		return nil, 0, err
	}
	rows, err := l.db.QueryContext(ctx, `SELECT id, at, host, path, purpose, method, status, sent, received, failed
		FROM outbound_log ORDER BY id DESC`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var groups []Group
	index := map[string]int{}
	purposes := map[string]map[string]bool{}
	total := 0
	for rows.Next() {
		var e Entry
		var at string
		if err := rows.Scan(&e.ID, &at, &e.Host, &e.Path, &e.Purpose, &e.Method, &e.Status, &e.Sent, &e.Received, &e.Failed); err != nil {
			return nil, 0, err
		}
		e.At, _ = time.Parse(time.RFC3339Nano, at)
		total++
		i, ok := index[e.Host]
		if !ok {
			i = len(groups)
			index[e.Host] = i
			groups = append(groups, Group{Host: e.Host, LastAt: e.At, Purposes: []string{}})
			purposes[e.Host] = map[string]bool{}
		}
		g := &groups[i]
		g.Count++
		if e.Sent > 0 {
			g.Sent += e.Sent
		}
		if e.Received > 0 {
			g.Received += e.Received
		}
		if e.Failed {
			g.Failed++
		}
		if e.Purpose != "" && !purposes[e.Host][e.Purpose] {
			purposes[e.Host][e.Purpose] = true
			g.Purposes = append(g.Purposes, e.Purpose)
		}
		if len(g.Entries) < perGroup {
			g.Entries = append(g.Entries, e)
		}
	}
	return groups, total, rows.Err()
}

// Clear removes every entry and returns how many there were.
func (l *Log) Clear(ctx context.Context) (int64, error) {
	res, err := l.db.ExecContext(ctx, `DELETE FROM outbound_log`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

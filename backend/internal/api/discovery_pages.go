package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"sync"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

const discoveryPageTTL = 10 * time.Minute
const discoveryPageLimit = 4
const discoveryPageMaxBytes = 6 << 20

type discoveryPage struct {
	key     [32]byte
	actor   int64
	created time.Time
	result  []byte
}

type discoveryPages struct {
	mu    sync.Mutex
	items map[string]discoveryPage
}

func discoveryQueryKey(q connectors.Query) [32]byte {
	q.Offset, q.DiscoveryToken = 0, ""
	body, _ := json.Marshal(q)
	return sha256.Sum256(body)
}

func discoveryActor(ctx context.Context) int64 {
	id, _ := ctx.Value(agentIdentityKey{}).(int64)
	return id
}

func (p *discoveryPages) keep(ctx context.Context, q connectors.Query, full connectors.SearchResult) string {
	var body bytes.Buffer
	writer, _ := gzip.NewWriterLevel(&body, gzip.BestSpeed)
	err := json.NewEncoder(writer).Encode(full)
	closeErr := writer.Close()
	if err != nil || closeErr != nil || body.Len() > discoveryPageMaxBytes || ctx.Err() != nil {
		return ""
	}
	token := rand.Text()
	now := time.Now()
	entry := discoveryPage{key: discoveryQueryKey(q), actor: discoveryActor(ctx), created: now, result: body.Bytes()}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.items == nil {
		p.items = make(map[string]discoveryPage)
	}
	var oldestToken string
	var oldest time.Time
	for k, v := range p.items {
		if now.Sub(v.created) >= discoveryPageTTL {
			delete(p.items, k)
		} else if oldestToken == "" || v.created.Before(oldest) {
			oldestToken, oldest = k, v.created
		}
	}
	if len(p.items) >= discoveryPageLimit {
		delete(p.items, oldestToken)
	}
	p.items[token] = entry
	return token
}

func (p *discoveryPages) get(ctx context.Context, q connectors.Query) (connectors.SearchResult, error) {
	p.mu.Lock()
	entry, ok := p.items[q.DiscoveryToken]
	p.mu.Unlock()
	if !ok || time.Since(entry.created) >= discoveryPageTTL || entry.key != discoveryQueryKey(q) || entry.actor != discoveryActor(ctx) {
		return connectors.SearchResult{}, conflict("This discovery session expired or the filters changed. Run the search again.")
	}
	reader, err := gzip.NewReader(bytes.NewReader(entry.result))
	if err != nil {
		return connectors.SearchResult{}, err
	}
	defer reader.Close()
	var result connectors.SearchResult
	if err := json.NewDecoder(reader).Decode(&result); err != nil {
		return result, err
	}
	result.DiscoveryToken = q.DiscoveryToken
	return discoveryResultPage(result, q), nil
}

func discoveryResultPage(full connectors.SearchResult, q connectors.Query) connectors.SearchResult {
	start := min(q.Offset, len(full.Postings))
	end := min(start+q.Limit, len(full.Postings))
	full.Postings = append([]connectors.Posting{}, full.Postings[start:end]...)
	full.NextOffset, full.HasMore = end, end < full.Matched
	return full
}

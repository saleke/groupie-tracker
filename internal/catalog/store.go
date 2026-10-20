package catalog

import (
	"context"
	"log"
	"sync"
	"time"

	"groupie-tracker/internal/upstream"
)

// Source describes where currently served data came from.
type Source string

const (
	// SourceLive means data was just fetched from the upstream API.
	SourceLive Source = "live"
	// SourceStale means upstream failed; last good data is served.
	SourceStale Source = "cache"
	// SourceSnapshot means upstream is unavailable; embedded offline
	// snapshot is served.
	SourceSnapshot Source = "snapshot"
	// SourceEmpty means no data at all is available; pages render an
	// error notice. The server still does not crash.
	SourceEmpty Source = "empty"
)

// Snapshot is an immutable combined view of the catalog.
type Snapshot struct {
	Artists   []ArtistView `json:"artists"`
	Source    Source       `json:"source"`
	Stale     bool         `json:"stale"`
	FetchedAt time.Time    `json:"fetchedAt"`
	// Warnings lists non-fatal problems (e.g. a partially failed upstream).
	Warnings []string `json:"warnings,omitempty"`
}

// Store caches combined catalog data and serves it with graceful
// degradation. It is safe for concurrent use.
type Store struct {
	client *upstream.Client
	logger *log.Logger

	// ttl is how long a successful fetch is served without revalidation.
	ttl time.Duration
	// retryBackoff is the minimum time between upstream refresh attempts
	// while upstream is failing.
	retryBackoff time.Duration
	// fetchTimeout bounds a whole refresh.
	fetchTimeout time.Duration

	mu          sync.RWMutex
	current     []ArtistView
	fetchedAt   time.Time
	lastAttempt time.Time
	warnings    []string

	refreshMu sync.Mutex

	// snapshot is the embedded offline fallback (never mutated).
	snapshot []ArtistView
	// snapshotErr remembers a snapshot loading problem, if any.
	snapshotErr error
}

// StoreOption customises a Store.
type StoreOption func(*Store)

// WithTTL sets how long successful data is served without revalidation.
func WithTTL(d time.Duration) StoreOption {
	return func(s *Store) { s.ttl = d }
}

// WithRetryBackoff sets the minimum interval between upstream retries.
func WithRetryBackoff(d time.Duration) StoreOption {
	return func(s *Store) { s.retryBackoff = d }
}

// WithFetchTimeout bounds each full upstream refresh.
func WithFetchTimeout(d time.Duration) StoreOption {
	return func(s *Store) { s.fetchTimeout = d }
}

// WithLogger sets the logger used for non-fatal problems.
func WithLogger(l *log.Logger) StoreOption {
	return func(s *Store) { s.logger = l }
}

// NewStore creates a Store backed by client, with the embedded offline
// snapshot as final fallback.
func NewStore(client *upstream.Client, opts ...StoreOption) *Store {
	s := &Store{
		client:       client,
		logger:       log.Default(),
		ttl:          5 * time.Minute,
		retryBackoff: 10 * time.Second,
		fetchTimeout: 12 * time.Second,
	}
	for _, opt := range opts {
		opt(s)
	}
	s.snapshot, s.snapshotErr = loadEmbeddedSnapshot()
	if s.snapshotErr != nil && s.logger != nil {
		s.logger.Printf("catalog: embedded snapshot unavailable: %v", s.snapshotErr)
	}
	return s
}

func (s *Store) logf(format string, args ...any) {
	if s.logger != nil {
		s.logger.Printf(format, args...)
	}
}

// Client exposes the underlying upstream client (read-only use).
// It never returns nil; a store built with a nil client yields an empty
// client whose BaseURL is "".
func (s *Store) Client() *upstream.Client {
	if s.client == nil {
		return &upstream.Client{BaseURL: ""}
	}
	return s.client
}

// Get returns a consistent snapshot of the catalog. It never returns nil
// artists, never panics, and never blocks longer than the fetch timeout.
func (s *Store) Get(ctx context.Context) Snapshot {
	if ctx == nil {
		ctx = context.Background()
	}

	s.mu.RLock()
	cur := s.current
	fetchedAt := s.fetchedAt
	lastAttempt := s.lastAttempt
	s.mu.RUnlock()

	// Fast path: fresh cache.
	if cur != nil && time.Since(fetchedAt) < s.ttl {
		return Snapshot{Artists: cur, Source: SourceLive, FetchedAt: fetchedAt, Warnings: s.currentWarnings()}
	}

	// Slow path: try to refresh, honouring backoff when upstream is down.
	if time.Since(lastAttempt) >= s.retryBackoff {
		if s.refresh(ctx) {
			s.mu.RLock()
			cur = s.current
			fetchedAt = s.fetchedAt
			s.mu.RUnlock()
			return Snapshot{Artists: cur, Source: SourceLive, FetchedAt: fetchedAt, Warnings: s.currentWarnings()}
		}
		// Re-read after failed attempt.
		s.mu.RLock()
		cur = s.current
		fetchedAt = s.fetchedAt
		s.mu.RUnlock()
	}

	// Serve last good data if we have any.
	if cur != nil {
		return Snapshot{Artists: cur, Source: SourceStale, Stale: true, FetchedAt: fetchedAt, Warnings: s.currentWarnings()}
	}

	// Final fallback: embedded offline snapshot.
	if len(s.snapshot) > 0 {
		return Snapshot{Artists: s.snapshot, Source: SourceSnapshot, Stale: true, FetchedAt: time.Time{}}
	}

	return Snapshot{Artists: []ArtistView{}, Source: SourceEmpty, Stale: true}
}

func (s *Store) currentWarnings() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string{}, s.warnings...)
}

// refresh performs a single-flight fetch; returns true on success.
func (s *Store) refresh(ctx context.Context) bool {
	// Single-flight: if another goroutine is already refreshing, don't pile on.
	if !s.refreshMu.TryLock() {
		return false
	}
	defer s.refreshMu.Unlock()

	s.mu.Lock()
	s.lastAttempt = time.Now()
	s.mu.Unlock()

	if s.client == nil {
		return false
	}

	fetchCtx, cancel := context.WithTimeout(ctx, s.fetchTimeout)
	defer cancel()

	parts, partial, err := s.client.FetchAll(fetchCtx)

	warnings := make([]string, 0, len(partial))
	for _, p := range partial {
		warnings = append(warnings, p.Error())
	}

	if err != nil {
		s.logf("catalog: upstream refresh failed: %v", err)
		s.mu.Lock()
		s.warnings = warnings
		s.mu.Unlock()
		return false
	}

	views := BuildArtistViews(parts.Artists, parts.Locations, parts.Dates, parts.Relation)

	s.mu.Lock()
	s.current = views
	s.fetchedAt = time.Now()
	s.warnings = warnings
	s.mu.Unlock()

	for _, w := range warnings {
		s.logf("catalog: partial upstream failure: %s", w)
	}
	return true
}

// Prime attempts an initial refresh at startup; failure is not fatal.
func (s *Store) Prime(ctx context.Context) {
	if !s.refresh(ctx) {
		s.logf("catalog: starting with degraded data source")
	}
}

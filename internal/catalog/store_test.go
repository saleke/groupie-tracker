package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"groupie-tracker/internal/upstream"
)

const artistsJSON = `[{"id":1,"name":"Queen","members":["Freddie Mercury"],"creationDate":1970,"firstAlbum":"15-10-1973"}]`

// upstreamServer returns a test server serving a minimal valid API.
func upstreamServer(t *testing.T, artists string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/artists", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(artists)) })
	mux.HandleFunc("/locations", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":1,"locations":["london-uk"]}]`))
	})
	mux.HandleFunc("/dates", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":1,"dates":["2023-07-14"]}]`))
	})
	mux.HandleFunc("/relation", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":1,"datesLocations":{"london-uk":["2023-07-14"]}}]`))
	})
	return httptest.NewServer(mux)
}

func TestStoreLiveFetch(t *testing.T) {
	srv := upstreamServer(t, artistsJSON)
	defer srv.Close()

	store := NewStore(upstream.NewClient(srv.URL), WithRetryBackoff(time.Nanosecond))
	snap := store.Get(context.Background())
	if snap.Source != SourceLive {
		t.Fatalf("source %s", snap.Source)
	}
	if len(snap.Artists) != 1 || snap.Artists[0].Name != "Queen" {
		t.Fatalf("artists %+v", snap.Artists)
	}
	if len(snap.Artists[0].ConcertLocations) != 1 {
		t.Fatalf("joined data %+v", snap.Artists[0])
	}
}

func TestStoreFallsBackToEmbeddedSnapshot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer srv.Close()

	store := NewStore(upstream.NewClient(srv.URL), WithRetryBackoff(time.Nanosecond))
	snap := store.Get(context.Background())
	if snap.Source != SourceSnapshot {
		t.Fatalf("source %s", snap.Source)
	}
	if len(snap.Artists) == 0 {
		t.Fatal("embedded snapshot should have artists")
	}
	if snap.Artists == nil {
		t.Fatal("artists must not be nil")
	}
}

func TestStoreServesStaleCacheOnUpstreamFailure(t *testing.T) {
	var fail atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/artists", func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(artistsJSON))
	})
	mux.HandleFunc("/locations", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	mux.HandleFunc("/dates", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	mux.HandleFunc("/relation", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	store := NewStore(upstream.NewClient(srv.URL), WithTTL(time.Nanosecond), WithRetryBackoff(time.Nanosecond))

	first := store.Get(context.Background())
	if first.Source != SourceLive {
		t.Fatalf("first source %s", first.Source)
	}

	fail.Store(true)
	// allow ttl expiry
	time.Sleep(time.Millisecond)

	snap := store.Get(context.Background())
	if snap.Source != SourceStale {
		t.Fatalf("want stale cache, got %s", snap.Source)
	}
	if len(snap.Artists) != 1 {
		t.Fatalf("stale artists %+v", snap.Artists)
	}
	if !snap.Stale {
		t.Fatal("stale flag")
	}
}

func TestStoreSurvivesGarbageUpstream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`this is not json at all {{{`))
	}))
	defer srv.Close()
	store := NewStore(upstream.NewClient(srv.URL), WithRetryBackoff(time.Nanosecond))
	snap := store.Get(context.Background())
	if snap.Source != SourceSnapshot || len(snap.Artists) == 0 {
		t.Fatalf("should fall back to snapshot, got %+v", snap)
	}
}

func TestStoreNilClientDoesNotCrash(t *testing.T) {
	store := NewStore(nil)
	snap := store.Get(context.Background())
	if snap.Source != SourceSnapshot {
		t.Fatalf("nil client -> snapshot, got %s", snap.Source)
	}
	if store.Client() == nil {
		t.Fatal("Client() must never return nil")
	}
	// nil ctx
	if got := store.Get(nil); len(got.Artists) == 0 {
		t.Fatal("nil ctx safe")
	}
}

func TestStoreConcurrentGet(t *testing.T) {
	srv := upstreamServer(t, artistsJSON)
	defer srv.Close()
	store := NewStore(upstream.NewClient(srv.URL), WithTTL(time.Millisecond), WithRetryBackoff(time.Millisecond))

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				snap := store.Get(context.Background())
				if snap.Artists == nil {
					t.Error("nil artists")
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestStorePrime(t *testing.T) {
	srv := upstreamServer(t, artistsJSON)
	defer srv.Close()
	store := NewStore(upstream.NewClient(srv.URL))
	store.Prime(context.Background())
	snap := store.Get(context.Background())
	if snap.Source != SourceLive || len(snap.Artists) != 1 {
		t.Fatalf("primed %+v", snap)
	}
}

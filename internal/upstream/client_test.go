package upstream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetchSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/artists" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept header %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"name":"Queen","members":["Freddie Mercury"],"creationDate":1970,"firstAlbum":"15-10-1973"}]`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/api/")
	artists, err := c.FetchArtists(context.Background())
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(artists) != 1 || artists[0].Name != "Queen" {
		t.Fatalf("bad artists %+v", artists)
	}
	if !strings.HasSuffix(c.Endpoint("artists"), "/api/artists") {
		t.Fatalf("endpoint %s", c.Endpoint("artists"))
	}
}

func TestFetchNon200IsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	if _, err := c.FetchArtists(context.Background()); err == nil {
		t.Fatal("expected error for 500")
	}
}

func TestFetchHTMLBodyIsErrorNotPanic(t *testing.T) {
	// This mimics the currently-down upstream returning an HTML error page.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html><body>No such app</body></html>`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	if _, err := c.FetchArtists(context.Background()); err == nil {
		t.Fatal("expected error for HTML body")
	}
}

func TestFetchUnreachableServer(t *testing.T) {
	c := NewClient("http://127.0.0.1:1") // nothing listening
	c.Timeout = 2 * time.Second
	if _, err := c.FetchArtists(context.Background()); err == nil {
		t.Fatal("expected error for unreachable server")
	}
}

func TestFetchTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.Timeout = 50 * time.Millisecond
	if _, err := c.FetchArtists(context.Background()); err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestFetchNullBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`null`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	artists, err := c.FetchArtists(context.Background())
	if err != nil {
		t.Fatalf("null body should not error: %v", err)
	}
	if artists == nil || len(artists) != 0 {
		t.Fatalf("null body should yield empty slice, got %+v", artists)
	}
}

func TestFetchAllConcurrentAndPartial(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/artists", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":1,"name":"Queen","members":[],"creationDate":1970,"firstAlbum":"15-10-1973"}]`))
	})
	mux.HandleFunc("/locations", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":1,"locations":["london-uk"]}]`))
	})
	mux.HandleFunc("/dates", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError) // optional part fails
	})
	mux.HandleFunc("/relation", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":1,"datesLocations":{"london-uk":["2023-07-14"]}}]`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient(srv.URL)
	parts, partial, err := c.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("artists ok but err: %v", err)
	}
	if len(partial) != 1 {
		t.Fatalf("expected 1 partial error, got %d", len(partial))
	}
	if len(parts.Artists) != 1 || len(parts.Locations) != 1 || len(parts.Relation) != 1 {
		t.Fatalf("bad parts %+v", parts)
	}
	if parts.Dates == nil {
		t.Fatal("dates should be non-nil empty")
	}
}

func TestFetchAllArtistsFailureIsFatal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/artists" {
			http.Error(w, "no", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	if _, _, err := c.FetchAll(context.Background()); err == nil {
		t.Fatal("expected artists failure to fail FetchAll")
	}
}

func TestNewClientDefaults(t *testing.T) {
	c := NewClient("  ")
	if c.BaseURL != DefaultBaseURL {
		t.Fatalf("default base %q", c.BaseURL)
	}
	c2 := NewClient("http://x/api/")
	if c2.BaseURL != "http://x/api" {
		t.Fatalf("trimmed base %q", c2.BaseURL)
	}
}

func TestNilContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	//nolint:staticcheck // intentionally passing nil ctx to verify safety
	if _, err := c.FetchArtists(nil); err != nil {
		t.Fatalf("nil ctx: %v", err)
	}
}

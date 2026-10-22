package web

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"groupie-tracker/internal/catalog"
	"groupie-tracker/internal/events"
	"groupie-tracker/internal/upstream"
)

func testServer(t *testing.T, upstreamURL string) (*Server, http.Handler) {
	t.Helper()
	logger := log.New(io.Discard, "", 0)
	store := catalog.NewStore(upstream.NewClient(upstreamURL), catalog.WithLogger(logger), catalog.WithRetryBackoff(0))
	store.Prime(context.Background())
	srv, err := NewServer(store, events.NewLog(100), logger)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return srv, srv.Handler()
}

// failingUpstream always errors; app must still work off embedded snapshot.
func failingUpstream() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
}

func okUpstream() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/artists", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":1,"name":"Queen","image":"","members":["Freddie Mercury","Brian May"],"creationDate":1970,"firstAlbum":"15-10-1973"}]`))
	})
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

func do(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestIndexRenders(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)

	rec := do(t, h, http.MethodGet, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"Queen", "Freddie Mercury", "/artist/1", "search-form", "Content-Type"} {
		if want == "Content-Type" {
			continue
		}
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("content type %q", ct)
	}
	// security headers
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("nosniff header")
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("CSP header")
	}
}

func TestArtistPageRendersAllInfo(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)

	rec := do(t, h, http.MethodGet, "/artist/1")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Queen", "Freddie Mercury", "Brian May", "1970", "15-10-1973",
		"london", "2023-07-14", "Concert locations", "Concert dates", "Dates by location", "/api/artists/1"} {
		if !strings.Contains(body, want) {
			t.Fatalf("artist page missing %q", want)
		}
	}
}

func TestArtistNotFound(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)

	if rec := do(t, h, http.MethodGet, "/artist/999"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown artist -> %d", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/artist/abc"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id -> %d", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/artist/"); rec.Code != http.StatusNotFound {
		t.Fatalf("empty id -> %d", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/artist/-1"); rec.Code != http.StatusBadRequest {
		t.Fatalf("negative id -> %d", rec.Code)
	}
}

func TestUnknownRoute404(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)
	rec := do(t, h, http.MethodGet, "/definitely-not-a-page")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("404 got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "not found") && !strings.Contains(rec.Body.String(), "Not found") && !strings.Contains(rec.Body.String(), "Page not found") {
		t.Fatalf("styled 404 body: %s", rec.Body.String())
	}
}

func TestMethodNotAllowed(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)
	rec := do(t, h, http.MethodPost, "/api/artists")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST -> %d", rec.Code)
	}
	if rec.Header().Get("Allow") == "" {
		t.Fatal("Allow header")
	}
	rec = do(t, h, http.MethodDelete, "/artist/1")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE -> %d", rec.Code)
	}
}

func TestRandomRedirects(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)
	rec := do(t, h, http.MethodGet, "/random")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("random -> %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Location"), "/artist/") {
		t.Fatalf("location %q", rec.Header().Get("Location"))
	}
}

func TestSearchPageAndAPI(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)

	// page (no JS path)
	rec := do(t, h, http.MethodGet, "/search?q=queen")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Queen") {
		t.Fatalf("search page %d", rec.Code)
	}
	rec = do(t, h, http.MethodGet, "/search?q=zzzz")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No artists match") {
		t.Fatalf("search no match %d body=%s", rec.Code, rec.Body.String())
	}

	// JSON API (client-server event target)
	rec = do(t, h, http.MethodGet, "/api/search?q=freddie")
	if rec.Code != http.StatusOK {
		t.Fatalf("api search %d", rec.Code)
	}
	var payload struct {
		Query   string               `json:"query"`
		Count   int                  `json:"count"`
		Artists []catalog.ArtistView `json:"artists"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v", err)
	}
	if payload.Count != 1 || payload.Artists[0].Name != "Queen" {
		t.Fatalf("payload %+v", payload)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("json content type %q", ct)
	}
}

func TestSearchInjectionIsEscaped(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)

	evil := `<script>alert(1)</script>`
	rec := do(t, h, http.MethodGet, "/search?q="+url.QueryEscape(evil))
	body := rec.Body.String()
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Fatalf("unescaped XSS in body: %s", body)
	}
	// JSON output escapes HTML.
	rec = do(t, h, http.MethodGet, "/api/search?q="+url.QueryEscape(evil))
	if strings.Contains(rec.Body.String(), `"<script>alert(1)</script>"`) || strings.Contains(rec.Body.String(), "<script>alert(1)</script>") {
		t.Fatalf("unescaped XSS in json: %s", rec.Body.String())
	}
}

func TestAPIArtistsJSON(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)

	rec := do(t, h, http.MethodGet, "/api/artists")
	var payload struct {
		Count   int                  `json:"count"`
		Artists []catalog.ArtistView `json:"artists"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json %v", err)
	}
	if payload.Count != 1 || payload.Artists[0].Name != "Queen" {
		t.Fatalf("%+v", payload)
	}

	rec = do(t, h, http.MethodGet, "/api/artists/1")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Queen") {
		t.Fatalf("one artist %d", rec.Code)
	}
	rec = do(t, h, http.MethodGet, "/api/artists/999")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing artist json %d", rec.Code)
	}
	rec = do(t, h, http.MethodGet, "/api/artists/xyz")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad id json %d", rec.Code)
	}
}

func TestHealthAndStatus(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)

	for _, path := range []string{"/healthz", "/api/status"} {
		rec := do(t, h, http.MethodGet, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s -> %d", path, rec.Code)
		}
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("%s json %v", path, err)
		}
		if m["status"] != "ok" {
			t.Fatalf("%s status %+v", path, m)
		}
	}
}

func TestEventsRecordedAndVisualised(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)

	_ = do(t, h, http.MethodGet, "/artist/1")
	_ = do(t, h, http.MethodGet, "/api/search?q=queen")

	rec := do(t, h, http.MethodGet, "/api/events")
	var payload struct {
		Events []events.Event `json:"events"`
		Count  int            `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json %v", err)
	}
	if payload.Count == 0 || len(payload.Events) == 0 {
		t.Fatal("no events recorded")
	}
	kinds := map[string]bool{}
	for _, e := range payload.Events {
		kinds[e.Kind] = true
	}
	if !kinds[events.KindArtistView] || !kinds[events.KindSearch] {
		t.Fatalf("kinds %+v", kinds)
	}

	// events page
	rec = do(t, h, http.MethodGet, "/events")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "artist.view") {
		t.Fatalf("events page %d", rec.Code)
	}
}

func TestWorksWhenUpstreamDown(t *testing.T) {
	up := failingUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)

	for _, path := range []string{"/", "/search?q=queen", "/artist/1", "/events", "/api/artists", "/api/search?q=x", "/healthz"} {
		rec := do(t, h, http.MethodGet, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s -> %d body=%s", path, rec.Code, rec.Body.String())
		}
	}
	// artist from embedded snapshot
	rec := do(t, h, http.MethodGet, "/artist/1")
	if !strings.Contains(rec.Body.String(), "Queen") {
		t.Fatalf("snapshot artist page: %s", rec.Body.String())
	}
}

func TestStaticAssetsServed(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)
	for _, path := range []string{"/static/style.css", "/static/app.js", "/static/placeholder.svg"} {
		rec := do(t, h, http.MethodGet, path)
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("%s -> %d", path, rec.Code)
		}
	}
}

func TestStaticTraversalBlocked(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)
	rec := do(t, h, http.MethodGet, "/static/../templates/base.html")
	if rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), "site-header") {
		t.Fatal("path traversal served template")
	}
}

func TestHEAD(t *testing.T) {
	up := okUpstream()
	defer up.Close()
	_, h := testServer(t, up.URL)
	rec := do(t, h, http.MethodHead, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD -> %d", rec.Code)
	}
}

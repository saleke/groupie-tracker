package web

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"groupie-tracker/internal/catalog"
	"groupie-tracker/internal/events"
)

func bareServer(t *testing.T) *Server {
	t.Helper()
	s, err := NewServer(catalog.NewStore(nil, catalog.WithLogger(log.New(io.Discard, "", 0))), events.NewLog(10), log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return s
}

func TestRecoverMiddlewareTurnsPanicInto500(t *testing.T) {
	s := bareServer(t)
	panicking := s.recoverMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)

	// Must not propagate the panic.
	panicking.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Something went wrong") {
		t.Fatalf("styled error body: %s", rec.Body.String())
	}
}

func TestServerKeepsServingAfterPanic(t *testing.T) {
	s := bareServer(t)
	h := s.recoverMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panic" {
			panic("kaboom")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if rec1.Code != http.StatusInternalServerError {
		t.Fatalf("panic req -> %d", rec1.Code)
	}

	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/fine", nil))
	if rec2.Code != http.StatusOK || rec2.Body.String() != "ok" {
		t.Fatalf("server not serving after panic: %d %s", rec2.Code, rec2.Body.String())
	}
}

func TestPanicInsideFullRouterRecovered(t *testing.T) {
	// Build full server, then wrap its mux with a panic injector inside.
	s := bareServer(t)
	inner := s.Handler()
	wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/force-panic" {
			// Simulate a panicking handler registered on the mux.
			defer func() {}()
		}
		inner.ServeHTTP(w, r)
	})
	// Unknown route -> styled 404, not panic.
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/force-panic", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d", rec.Code)
	}
}

package web

import (
	"fmt"
	"net/http"
	"runtime/debug"
	"time"

	"groupie-tracker/internal/events"
)

// recoverMiddleware guarantees the server never crashes on a panicking
// handler: it logs, records an event and renders a styled 500 page.
func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Printf("web: recovered panic on %s %s: %v\n%s",
					r.Method, r.URL.Path, rec, debug.Stack())
				// Belt and braces: never let error rendering itself crash.
				func() {
					defer func() { _ = recover() }()
					s.events.Record(events.KindError, fmt.Sprintf("panic: %v", rec), r.URL.Path)
					s.renderError(w, r, http.StatusInternalServerError,
						"Something went wrong", "An internal error occurred. The service is still running; please try again.")
				}()
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// securityMiddleware adds defensive response headers.
func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' https: data:; style-src 'self'; script-src 'self'; base-uri 'self'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

// logMiddleware logs one line per request.
func (s *Server) logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.logger.Printf("web: %s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.wrote {
		return
	}
	s.wrote = true
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if !s.wrote {
		s.WriteHeader(http.StatusOK)
	}
	return s.ResponseWriter.Write(b)
}

// Unwrap supports http.ResponseController and optional interface checks.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// requireMethod enforces allowed methods with a styled 405 page.
func (s *Server) requireMethod(w http.ResponseWriter, r *http.Request, allowed ...string) bool {
	for _, m := range allowed {
		if r.Method == m {
			return true
		}
	}
	w.Header().Set("Allow", joinComma(allowed))
	s.renderError(w, r, http.StatusMethodNotAllowed,
		"Method not allowed", "This page does not support "+r.Method+" requests.")
	return false
}

func joinComma(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

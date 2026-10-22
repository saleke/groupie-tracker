// Package web serves the Groupie Tracker website and JSON API.
//
// Handlers are defensive: every route is wrapped with panic recovery,
// security headers and method checks; template errors are logged and
// converted into styled error pages; unknown routes and artists return
// styled 404 pages. The server never crashes on bad input or bad data.
package web

import (
	"embed"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"groupie-tracker/internal/catalog"
	"groupie-tracker/internal/events"
)

//go:embed templates
var templatesFS embed.FS

//go:embed static
var staticFS embed.FS

// Server wires dependencies for HTTP handlers.
type Server struct {
	store  *catalog.Store
	events *events.Log
	logger *log.Logger
	mux    *http.ServeMux

	pages map[string]*template.Template
}

// NewServer builds a Server. store must not be nil; a nil events log is
// replaced with a fresh one; nil logger falls back to log.Default().
func NewServer(store *catalog.Store, eventLog *events.Log, logger *log.Logger) (*Server, error) {
	if store == nil {
		store = catalog.NewStore(nil)
	}
	if eventLog == nil {
		eventLog = events.NewLog(200)
	}
	if logger == nil {
		logger = log.Default()
	}

	s := &Server{
		store:  store,
		events: eventLog,
		logger: logger,
		mux:    http.NewServeMux(),
	}

	pages, err := parseTemplates()
	if err != nil {
		return nil, err
	}
	s.pages = pages

	s.routes()
	return s, nil
}

// Handler returns the root http.Handler with middleware applied.
func (s *Server) Handler() http.Handler {
	// Outermost: panic recovery; then security headers; then logging.
	return s.recoverMiddleware(s.securityMiddleware(s.logMiddleware(s.mux)))
}

func (s *Server) routes() {
	m := s.mux

	// Pages.
	m.HandleFunc("/", s.handleIndex)
	m.HandleFunc("/artist/", s.handleArtist)
	m.HandleFunc("/artists/", s.handleArtist) // alias spelling
	m.HandleFunc("/artists", s.handleArtistsAlias)
	m.HandleFunc("/search", s.handleSearch)
	m.HandleFunc("/events", s.handleEvents)
	m.HandleFunc("/random", s.handleRandom)

	// Client-server API (used by forms and by the browser JS via fetch).
	m.HandleFunc("/api/search", s.handleAPISearch)
	m.HandleFunc("/api/artists", s.handleAPIArtists)
	m.HandleFunc("/api/artists/", s.handleAPIArtist)
	m.HandleFunc("/api/events", s.handleAPIEvents)
	m.HandleFunc("/api/status", s.handleAPIStatus)

	// Ops.
	m.HandleFunc("/healthz", s.handleHealth)

	// Static assets (embedded).
	staticRoot, err := fs.Sub(staticFS, "static")
	if err != nil {
		s.logger.Printf("web: static fs: %v", err)
		staticRoot = staticFS
	}
	fileServer := http.FileServer(http.FS(staticRoot))
	m.Handle("/static/", http.StripPrefix("/static/", cacheControl(fileServer)))

}

func cacheControl(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only cache safe methods; embedded assets never change.
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		next.ServeHTTP(w, r)
	})
}

func parseTemplates() (map[string]*template.Template, error) {
	funcs := template.FuncMap{
		"upper": strings.ToUpper,
		"join":  strings.Join,
		"fmtTime": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.UTC().Format("2006-01-02 15:04:05 UTC")
		},
		"prettyLocation": prettyLocation,
		"artistURL": func(id int64) string {
			return "/artist/" + itoa(id)
		},
	}

	pages := map[string]*template.Template{}
	for _, name := range []string{"index", "artist", "search", "events", "error"} {
		t, err := template.New("base.html").Funcs(funcs).ParseFS(
			templatesFS,
			"templates/base.html",
			"templates/partials.html",
			"templates/"+name+".html",
		)
		if err != nil {
			return nil, err
		}
		pages[name] = t
	}
	return pages, nil
}

// prettyLocation turns "london-uk" into "london, uk" for display.
func prettyLocation(loc string) string {
	return strings.ReplaceAll(loc, "-", ", ")
}

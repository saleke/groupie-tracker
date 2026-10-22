package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"groupie-tracker/internal/catalog"
	"groupie-tracker/internal/events"
)

// ---- shared rendering -------------------------------------------------

// render executes a page template inside the base layout. Output is
// buffered: headers and body are only written if the template succeeds
// completely. Errors are logged and converted to a styled 500 page;
// render never panics.
func (s *Server) render(w http.ResponseWriter, r *http.Request, page string, status int, data any) {
	t, ok := s.pages[page]
	if !ok {
		s.logger.Printf("web: unknown page %q", page)
		s.renderError(w, r, http.StatusInternalServerError, "Something went wrong", "Unknown page.")
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "base.html", data); err != nil {
		s.logger.Printf("web: render %s: %v", page, err)
		s.events.Record(events.KindError, "template: "+err.Error(), r.URL.Path)
		s.renderError(w, r, http.StatusInternalServerError, "Something went wrong", "The page could not be rendered.")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) renderError(w http.ResponseWriter, r *http.Request, status int, title, message string) {
	// Guard against recursion: error page must not itself panic.
	defer func() {
		if rec := recover(); rec != nil {
			s.logger.Printf("web: error page render panic: %v", rec)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(http.StatusText(status)))
		}
	}()

	data := map[string]any{
		"Status":  status,
		"Title":   title,
		"Message": message,
		"Path":    r.URL.Path,
		"Page":    pageData{Title: title, Path: r.URL.Path},
	}
	t, ok := s.pages["error"]
	if !ok {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(title + ": " + message))
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "base.html", data); err != nil {
		s.logger.Printf("web: render error page: %v", err)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(http.StatusText(status)))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	if err := enc.Encode(payload); err != nil {
		s.logger.Printf("web: write json: %v", err)
	}
}

func (s *Server) writeJSONError(w http.ResponseWriter, status int, message string) {
	s.writeJSON(w, status, map[string]any{"error": message, "status": status})
}

// ---- pages ------------------------------------------------------------

// pageData is embedded in every page's template context.
type pageData struct {
	Title     string
	Source    catalog.Source
	Stale     bool
	Warnings  []string
	FetchedAt string
	Path      string
}

func (s *Server) base(page string, r *http.Request, snap catalog.Snapshot) pageData {
	warnings := append([]string{}, snap.Warnings...)
	return pageData{
		Title:     page,
		Source:    snap.Source,
		Stale:     snap.Stale,
		Warnings:  warnings,
		FetchedAt: formatTime(snap.FetchedAt),
		Path:      r.URL.Path,
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	// The mux sends every unmatched path here; only "/" is the index.
	if r.URL.Path != "/" {
		s.handleNotFound(w, r)
		return
	}
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	s.events.Record(events.KindPageView, "index", r.URL.Path)

	snap := s.store.Get(r.Context())

	data := map[string]any{
		"Page":    s.base("Artists", r, snap),
		"Artists": snap.Artists,
		"Query":   "",
	}
	s.render(w, r, "index", http.StatusOK, data)
}

func (s *Server) handleArtist(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	var idStr string
	switch {
	case strings.HasPrefix(r.URL.Path, "/artist/"):
		idStr = strings.TrimPrefix(r.URL.Path, "/artist/")
	case strings.HasPrefix(r.URL.Path, "/artists/"):
		idStr = strings.TrimPrefix(r.URL.Path, "/artists/")
	}
	if idStr == "" || strings.Contains(idStr, "/") {
		s.handleNotFound(w, r)
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id < 0 {
		s.renderError(w, r, http.StatusBadRequest, "Invalid artist", "The artist id must be a number.")
		return
	}

	snap := s.store.Get(r.Context())
	artist := catalog.Find(snap.Artists, id)
	if artist == nil {
		s.events.Record(events.KindError, "unknown artist "+idStr, r.URL.Path)
		s.renderError(w, r, http.StatusNotFound, "Artist not found", "No artist with id "+idStr+" exists.")
		return
	}

	s.events.Record(events.KindArtistView, artist.Name, r.URL.Path)

	data := map[string]any{
		"Page":   s.base(artist.Name, r, snap),
		"Artist": artist,
	}
	s.render(w, r, "artist", http.StatusOK, data)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	query := sanitizeQuery(r.URL.Query().Get("q"))
	snap := s.store.Get(r.Context())
	results := Search(snap.Artists, query)

	s.events.Record(events.KindSearch, query, r.URL.Path)

	data := map[string]any{
		"Page":    s.base("Search", r, snap),
		"Query":   query,
		"Results": results,
		"Total":   len(snap.Artists),
	}
	s.render(w, r, "search", http.StatusOK, data)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	snap := s.store.Get(r.Context())
	data := map[string]any{
		"Page":   s.base("Events", r, snap),
		"Events": s.events.Recent(100),
	}
	s.render(w, r, "events", http.StatusOK, data)
}

func (s *Server) handleRandom(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead, http.MethodPost) {
		return
	}
	snap := s.store.Get(r.Context())
	if len(snap.Artists) == 0 {
		s.renderError(w, r, http.StatusNotFound, "No artists", "There are no artists to pick from.")
		return
	}
	artist := snap.Artists[randIntn(len(snap.Artists))]
	s.events.Record(events.KindRandom, artist.Name, r.URL.Path)
	http.Redirect(w, r, artistURL(artist.ID), http.StatusSeeOther)
}

// handleArtistsAlias redirects /artists to the home page listing.
func (s *Server) handleArtistsAlias(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	s.events.Record(events.KindError, "not found", r.URL.Path)
	s.renderError(w, r, http.StatusNotFound, "Page not found", "The page "+r.URL.Path+" does not exist.")
}

// ---- JSON API (client-server request/response) ------------------------

// handleAPISearch answers a client request with matching artists as JSON.
// This backs the live-search event on the home page and is a standalone
// request-response endpoint.
func (s *Server) handleAPISearch(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	query := sanitizeQuery(r.URL.Query().Get("q"))
	snap := s.store.Get(r.Context())
	results := Search(snap.Artists, query)

	s.events.Record(events.KindSearch, query, r.URL.Path)

	s.writeJSON(w, http.StatusOK, map[string]any{
		"query":   query,
		"count":   len(results),
		"source":  snap.Source,
		"artists": results,
	})
}

func (s *Server) handleAPIArtists(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	snap := s.store.Get(r.Context())
	s.writeJSON(w, http.StatusOK, map[string]any{
		"count":   len(snap.Artists),
		"source":  snap.Source,
		"stale":   snap.Stale,
		"artists": snap.Artists,
	})
}

func (s *Server) handleAPIArtist(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	idStr := strings.TrimPrefix(r.URL.Path, "/api/artists/")
	if idStr == "" || strings.Contains(idStr, "/") {
		s.writeJSONError(w, http.StatusNotFound, "artist not found")
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id < 0 {
		s.writeJSONError(w, http.StatusBadRequest, "artist id must be a number")
		return
	}
	snap := s.store.Get(r.Context())
	artist := catalog.Find(snap.Artists, id)
	if artist == nil {
		s.writeJSONError(w, http.StatusNotFound, "artist not found")
		return
	}
	s.events.Record(events.KindArtistView, artist.Name, r.URL.Path)
	s.writeJSON(w, http.StatusOK, artist)
}

func (s *Server) handleAPIEvents(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"events": s.events.Recent(100),
		"count":  s.events.Len(),
	})
}

func (s *Server) handleAPIStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	s.writeJSON(w, http.StatusOK, s.statusPayload(r))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	s.writeJSON(w, http.StatusOK, s.statusPayload(r))
}

func (s *Server) statusPayload(r *http.Request) map[string]any {
	snap := s.store.Get(r.Context())
	warnings := snap.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	return map[string]any{
		"status":         "ok",
		"source":         snap.Source,
		"stale":          snap.Stale,
		"artistCount":    len(snap.Artists),
		"fetchedAt":      snap.FetchedAt,
		"warnings":       warnings,
		"upstream":       s.store.Client().BaseURL,
		"eventsBuffered": s.events.Len(),
	}
}

// ---- helpers ----------------------------------------------------------

// sanitizeQuery trims, caps length and strips control characters.
func sanitizeQuery(q string) string {
	const maxQuery = 200
	q = strings.TrimSpace(q)
	var b []rune
	for _, r := range q {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b = append(b, r)
		if len(b) >= maxQuery {
			break
		}
	}
	return string(b)
}

func artistURL(id int64) string { return "/artist/" + itoa(id) }

func itoa(id int64) string { return strconv.FormatInt(id, 10) }

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04:05 UTC")
}

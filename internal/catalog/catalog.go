// Package catalog combines the four upstream API parts into per-artist
// views, caches the last good result, and falls back to an embedded
// offline snapshot when the upstream API cannot be reached.
package catalog

import (
	"sort"

	"groupie-tracker/internal/upstream"
)

// ArtistView is one artist with all related concert information joined in.
type ArtistView struct {
	ID               int64               `json:"id"`
	Name             string              `json:"name"`
	Image            string              `json:"image"`
	Members          []string            `json:"members"`
	CreationDate     int64               `json:"creationDate"`
	FirstAlbum       string              `json:"firstAlbum"`
	ConcertLocations []string            `json:"concertLocations"`
	ConcertDates     []string            `json:"concertDates"`
	DatesLocations   map[string][]string `json:"datesLocations"`
}

// BuildArtistViews joins artists, locations, dates and relation by artist ID.
// Inputs may be empty; output is sorted by ID and never nil.
func BuildArtistViews(
	artists []upstream.Artist,
	locations []upstream.Location,
	dates []upstream.Dates,
	relation []upstream.Relation,
) []ArtistView {
	locByID := make(map[int64]upstream.Location, len(locations))
	for _, l := range locations {
		locByID[int64(l.ID)] = l
	}
	datesByID := make(map[int64]upstream.Dates, len(dates))
	for _, d := range dates {
		datesByID[int64(d.ID)] = d
	}
	relByID := make(map[int64]upstream.Relation, len(relation))
	for _, r := range relation {
		relByID[int64(r.ID)] = r
	}

	views := make([]ArtistView, 0, len(artists))
	for _, a := range artists {
		id := int64(a.ID)
		view := ArtistView{
			ID:               id,
			Name:             a.Name,
			Image:            a.Image,
			Members:          nonNil(a.Members),
			CreationDate:     int64(a.CreationDate),
			FirstAlbum:       a.FirstAlbum,
			ConcertLocations: []string{},
			ConcertDates:     []string{},
			DatesLocations:   map[string][]string{},
		}

		// Locations: prefer the `locations` part; otherwise use relation keys.
		if l, ok := locByID[id]; ok {
			view.ConcertLocations = nonNil(l.Locations)
		}

		// Dates: prefer the `dates` part.
		if d, ok := datesByID[id]; ok {
			view.ConcertDates = nonNil(d.Dates)
		}

		// Relation links locations to dates.
		if r, ok := relByID[id]; ok && len(r.DatesLocations) > 0 {
			dl := make(map[string][]string, len(r.DatesLocations))
			for k, v := range r.DatesLocations {
				dl[k] = nonNil(v)
			}
			view.DatesLocations = dl

			if len(view.ConcertLocations) == 0 {
				view.ConcertLocations = sortedKeys(dl)
			}
			if len(view.ConcertDates) == 0 {
				view.ConcertDates = unionValues(dl)
			}
		}

		sort.Strings(view.ConcertLocations)
		sort.Strings(view.ConcertDates)
		views = append(views, view)
	}

	sort.Slice(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	return views
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func unionValues(m map[string][]string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, values := range m {
		for _, v := range values {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Find returns the artist with the given ID, or nil.
func Find(views []ArtistView, id int64) *ArtistView {
	for i := range views {
		if views[i].ID == id {
			return &views[i]
		}
	}
	return nil
}

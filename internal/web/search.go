package web

import (
	"strings"

	"groupie-tracker/internal/catalog"
)

// Search returns artists matching query. Matching is case-insensitive and
// substring-based over: name, members, concert locations, concert dates,
// first album, and creation year. An empty query returns all artists.
// A nil/empty input yields an empty, non-nil slice.
func Search(artists []catalog.ArtistView, query string) []catalog.ArtistView {
	out := []catalog.ArtistView{}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		out = append(out, artists...)
		if out == nil {
			out = []catalog.ArtistView{}
		}
		return out
	}

	for _, a := range artists {
		if matches(a, q) {
			out = append(out, a)
		}
	}
	return out
}

func matches(a catalog.ArtistView, q string) bool {
	if strings.Contains(strings.ToLower(a.Name), q) {
		return true
	}
	if strings.Contains(strings.ToLower(a.FirstAlbum), q) {
		return true
	}
	if strings.Contains(strings.ToLower(itoa(a.CreationDate)), q) {
		return true
	}
	for _, m := range a.Members {
		if strings.Contains(strings.ToLower(m), q) {
			return true
		}
	}
	for _, l := range a.ConcertLocations {
		if strings.Contains(strings.ToLower(l), q) {
			return true
		}
	}
	for _, d := range a.ConcertDates {
		if strings.Contains(strings.ToLower(d), q) {
			return true
		}
	}
	for loc, dates := range a.DatesLocations {
		if strings.Contains(strings.ToLower(loc), q) {
			return true
		}
		for _, d := range dates {
			if strings.Contains(strings.ToLower(d), q) {
				return true
			}
		}
	}
	return false
}

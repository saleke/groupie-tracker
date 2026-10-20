package catalog

import (
	"testing"

	"groupie-tracker/internal/upstream"
)

func sampleArtists() []upstream.Artist {
	return []upstream.Artist{
		{ID: 1, Name: "Queen", Members: upstream.StringList{"Freddie Mercury", "Brian May"}, CreationDate: 1970, FirstAlbum: "15-10-1973"},
		{ID: 2, Name: "Nirvana", Members: upstream.StringList{"Kurt Cobain"}, CreationDate: 1987, FirstAlbum: "15-06-1989"},
	}
}

func TestBuildArtistViewsJoinsAllParts(t *testing.T) {
	locs := []upstream.Location{{ID: 1, Locations: upstream.StringList{"london-uk", "paris-france"}}}
	dates := []upstream.Dates{{ID: 1, Dates: upstream.StringList{"2023-07-14", "2023-08-01"}}}
	rel := []upstream.Relation{{ID: 1, DatesLocations: upstream.StringMap{
		"london-uk":    upstream.StringList{"2023-07-14"},
		"paris-france": upstream.StringList{"2023-08-01"},
	}}}

	views := BuildArtistViews(sampleArtists(), locs, dates, rel)
	if len(views) != 2 {
		t.Fatalf("want 2 views, got %d", len(views))
	}
	q := views[0]
	if q.ID != 1 || q.Name != "Queen" {
		t.Fatalf("bad view %+v", q)
	}
	if len(q.ConcertLocations) != 2 || q.ConcertLocations[0] != "london-uk" {
		t.Fatalf("locations %+v", q.ConcertLocations)
	}
	if len(q.ConcertDates) != 2 {
		t.Fatalf("dates %+v", q.ConcertDates)
	}
	if len(q.DatesLocations) != 2 || len(q.DatesLocations["london-uk"]) != 1 {
		t.Fatalf("relation %+v", q.DatesLocations)
	}
	// Sorted by ID.
	if views[1].Name != "Nirvana" {
		t.Fatalf("sort order %+v", views)
	}
}

func TestBuildArtistViewsWithEmptyOptionalParts(t *testing.T) {
	views := BuildArtistViews(sampleArtists(), nil, nil, nil)
	if len(views) != 2 {
		t.Fatalf("want 2, got %d", len(views))
	}
	for _, v := range views {
		if v.ConcertLocations == nil || v.ConcertDates == nil || v.DatesLocations == nil || v.Members == nil {
			t.Fatalf("nil fields must be empty: %+v", v)
		}
	}
}

func TestBuildArtistViewsSortsUnorderedInput(t *testing.T) {
	in := []upstream.Artist{{ID: 9, Name: "z"}, {ID: 3, Name: "a"}, {ID: 1, Name: "b"}}
	views := BuildArtistViews(in, nil, nil, nil)
	if views[0].ID != 1 || views[1].ID != 3 || views[2].ID != 9 {
		t.Fatalf("not sorted: %+v", views)
	}
}

func TestRelationFallbackWhenLocationsPartMissing(t *testing.T) {
	rel := []upstream.Relation{{ID: 1, DatesLocations: upstream.StringMap{
		"london-uk": upstream.StringList{"2023-07-14"},
	}}}
	views := BuildArtistViews(sampleArtists()[:1], nil, nil, rel)
	if len(views[0].ConcertLocations) != 1 || views[0].ConcertLocations[0] != "london-uk" {
		t.Fatalf("locations from relation: %+v", views[0].ConcertLocations)
	}
	if len(views[0].ConcertDates) != 1 || views[0].ConcertDates[0] != "2023-07-14" {
		t.Fatalf("dates from relation: %+v", views[0].ConcertDates)
	}
}

func TestRelationDoesNotOverrideExplicitParts(t *testing.T) {
	locs := []upstream.Location{{ID: 1, Locations: upstream.StringList{"london-uk"}}}
	rel := []upstream.Relation{{ID: 1, DatesLocations: upstream.StringMap{"paris-france": upstream.StringList{"2023-08-01"}}}}
	views := BuildArtistViews(sampleArtists()[:1], locs, nil, rel)
	if len(views[0].ConcertLocations) != 1 || views[0].ConcertLocations[0] != "london-uk" {
		t.Fatalf("explicit locations should win: %+v", views[0].ConcertLocations)
	}
	if len(views[0].DatesLocations) != 1 {
		t.Fatalf("relation kept: %+v", views[0].DatesLocations)
	}
}

func TestFind(t *testing.T) {
	views := BuildArtistViews(sampleArtists(), nil, nil, nil)
	if Find(views, 2) == nil || Find(views, 2).Name != "Nirvana" {
		t.Fatal("find by id")
	}
	if Find(views, 999) != nil {
		t.Fatal("missing id should be nil")
	}
	if Find(nil, 1) != nil {
		t.Fatal("nil slice should be safe")
	}
}

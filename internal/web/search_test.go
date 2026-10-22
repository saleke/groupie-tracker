package web

import (
	"testing"

	"groupie-tracker/internal/catalog"
)

func testArtists() []catalog.ArtistView {
	return []catalog.ArtistView{
		{ID: 1, Name: "Queen", Members: []string{"Freddie Mercury", "Brian May"}, CreationDate: 1970, FirstAlbum: "15-10-1973",
			ConcertLocations: []string{"london-uk"}, ConcertDates: []string{"2023-07-14"}, DatesLocations: map[string][]string{"london-uk": {"2023-07-14"}}},
		{ID: 2, Name: "Nirvana", Members: []string{"Kurt Cobain"}, CreationDate: 1987, FirstAlbum: "15-06-1989",
			ConcertLocations: []string{"seattle-us"}, ConcertDates: []string{"1991-09-10"}, DatesLocations: map[string][]string{}},
	}
}

func TestSearchEmptyQueryReturnsAll(t *testing.T) {
	got := Search(testArtists(), "")
	if len(got) != 2 {
		t.Fatalf("empty query -> all, got %d", len(got))
	}
	got = Search(testArtists(), "   ")
	if len(got) != 2 {
		t.Fatalf("blank query -> all, got %d", len(got))
	}
}

func TestSearchNilSafe(t *testing.T) {
	if got := Search(nil, "x"); got == nil || len(got) != 0 {
		t.Fatalf("nil artists, got %#v", got)
	}
	if got := Search(nil, ""); got == nil {
		t.Fatal("nil artists + empty query must not return nil")
	}
}

func TestSearchMatching(t *testing.T) {
	artists := testArtists()
	cases := []struct {
		query string
		want  string
	}{
		{"queen", "Queen"},         // name, case-insensitive
		{"QUEEN", "Queen"},         // case
		{"nirv", "Nirvana"},        // prefix
		{"freddie", "Queen"},       // member
		{"kurt cobain", "Nirvana"}, // full member
		{"brian may", "Queen"},
		{"london", "Queen"}, // concert location
		{"seattle-us", "Nirvana"},
		{"2023-07-14", "Queen"}, // concert date
		{"1991-09-10", "Nirvana"},
		{"15-10-1973", "Queen"}, // first album
		{"1970", "Queen"},       // creation year
		{"1987", "Nirvana"},
		{"ercury", "Queen"}, // substring of member
	}
	for _, tc := range cases {
		got := Search(artists, tc.query)
		if len(got) != 1 || got[0].Name != tc.want {
			t.Fatalf("query %q -> %+v, want %s", tc.query, got, tc.want)
		}
	}
}

func TestSearchNoMatch(t *testing.T) {
	if got := Search(testArtists(), "zzzznothing"); len(got) != 0 {
		t.Fatalf("no match, got %+v", got)
	}
}

func TestSanitizeQuery(t *testing.T) {
	if got := sanitizeQuery("  hello\x00world  "); got != "helloworld" {
		t.Fatalf("got %q", got)
	}
	long := make([]rune, 1000)
	for i := range long {
		long[i] = 'a'
	}
	if got := sanitizeQuery(string(long)); len(got) != 200 {
		t.Fatalf("length cap, got %d", len(got))
	}
}

package upstream

import (
	"encoding/json"
	"testing"
)

func TestArtistParsesUpstreamShape(t *testing.T) {
	payload := `{
		"id": 1,
		"image": "https://example.com/images/queen.jpeg",
		"name": "Queen",
		"members": ["Freddie Mercury", "Brian May", "John Deacon", "Roger Taylor"],
		"creationDate": 1970,
		"firstAlbum": "15-10-1973",
		"locations": "https://example.com/api/locations/1",
		"concertDates": "https://example.com/api/dates/1",
		"relation": "https://example.com/api/relation/1",
		"someFutureField": {"nested": true}
	}`
	var a Artist
	if err := json.Unmarshal([]byte(payload), &a); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if a.ID != 1 || a.Name != "Queen" || a.CreationDate != 1970 {
		t.Fatalf("bad parse: %+v", a)
	}
	if len(a.Members) != 4 || a.Members[0] != "Freddie Mercury" {
		t.Fatalf("bad members: %+v", a.Members)
	}
	if a.FirstAlbum != "15-10-1973" {
		t.Fatalf("bad firstAlbum: %q", a.FirstAlbum)
	}
}

func TestTolerantParsing(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{"empty object", `{}`},
		{"nulls", `{"id":null,"name":null,"members":null,"creationDate":null,"firstAlbum":null,"image":null}`},
		{"string id", `{"id":"7","name":"X","members":[],"creationDate":"1969","firstAlbum":"x"}`},
		{"missing members", `{"id":3,"name":"Y"}`},
		{"extra unknown fields", `{"id":3,"name":"Y","members":[],"creationDate":1,"firstAlbum":"","zzz":123}`},
		{"single member string", `{"id":3,"name":"Y","members":"Solo","creationDate":1,"firstAlbum":""}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var a Artist
			if err := json.Unmarshal([]byte(tc.payload), &a); err != nil {
				t.Fatalf("unmarshal %s: %v", tc.name, err)
			}
			// members must never be a problem to range over
			for range a.Members {
			}
		})
	}
}

func TestIDVariants(t *testing.T) {
	var i ID
	for _, s := range []string{"5", `"5"`, ` 5 `, `" 5 "`, "null", `""`} {
		if err := json.Unmarshal([]byte(s), &i); err != nil {
			t.Fatalf("id %s: %v", s, err)
		}
	}
	if err := json.Unmarshal([]byte(`"abc"`), &i); err == nil {
		t.Fatal("expected error for non-numeric id string")
	}
	if err := json.Unmarshal([]byte(`5.5`), &i); err == nil {
		t.Fatal("expected error for fractional id")
	}
}

func TestFlexibleInt(t *testing.T) {
	var f FlexibleInt
	for _, s := range []string{"1970", `"1970"`, "null", `""`, `" "`, "1970.0"} {
		if err := json.Unmarshal([]byte(s), &f); err != nil {
			t.Fatalf("value %s: %v", s, err)
		}
	}
	if err := json.Unmarshal([]byte(`"nope"`), &f); err == nil {
		t.Fatal("expected error for non-numeric string")
	}
}

func TestStringListSkipsNonStrings(t *testing.T) {
	var l StringList
	if err := json.Unmarshal([]byte(`["a", 3, null, "b", true, {"x":1}]`), &l); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(l) != 2 || l[0] != "a" || l[1] != "b" {
		t.Fatalf("bad list: %+v", l)
	}
}

func TestStringMap(t *testing.T) {
	var m StringMap
	if err := json.Unmarshal([]byte(`{"london-uk":["2023-07-14"],"empty":[],"null-val":null}`), &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(m["london-uk"]) != 1 {
		t.Fatalf("bad map: %+v", m)
	}
	if _, ok := m["empty"]; !ok {
		t.Fatal("missing empty key")
	}
	if err := json.Unmarshal([]byte(`null`), &m); err != nil {
		t.Fatalf("null map: %v", err)
	}
	if m == nil {
		t.Fatal("null map should become empty map")
	}
}

func TestInvalidJSONReturnsErrorNotPanic(t *testing.T) {
	var a Artist
	if err := json.Unmarshal([]byte(`{not json`), &a); err == nil {
		t.Fatal("expected error")
	}
	var list []Artist
	if err := json.Unmarshal([]byte(`[{"id":1},`), &list); err == nil {
		t.Fatal("expected error")
	}
}

func TestLocationAndRelationShapes(t *testing.T) {
	locPayload := `{"id":1,"locations":["london-uk","paris-france"],"dates":"https://x/api/dates/1"}`
	var l Location
	if err := json.Unmarshal([]byte(locPayload), &l); err != nil || len(l.Locations) != 2 {
		t.Fatalf("location: %v %+v", err, l)
	}
	datesPayload := `{"id":1,"dates":["2023-07-14","2023-07-15"],"locations":"https://x/api/locations/1"}`
	var d Dates
	if err := json.Unmarshal([]byte(datesPayload), &d); err != nil || len(d.Dates) != 2 {
		t.Fatalf("dates: %v %+v", err, d)
	}
	relPayload := `{"id":1,"datesLocations":{"london-uk":["2023-07-14"],"paris-france":["2023-08-01"]}}`
	var r Relation
	if err := json.Unmarshal([]byte(relPayload), &r); err != nil || len(r.DatesLocations) != 2 {
		t.Fatalf("relation: %v %+v", err, r)
	}
}

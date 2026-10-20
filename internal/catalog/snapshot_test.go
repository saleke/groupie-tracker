package catalog

import "testing"

func TestEmbeddedSnapshotIsValid(t *testing.T) {
	views, err := loadEmbeddedSnapshot()
	if err != nil {
		t.Fatalf("embedded snapshot invalid: %v", err)
	}
	if len(views) == 0 {
		t.Fatal("empty snapshot")
	}
	for _, v := range views {
		if v.Name == "" {
			t.Fatalf("artist without name: %+v", v)
		}
		if v.Members == nil || v.ConcertLocations == nil || v.ConcertDates == nil || v.DatesLocations == nil {
			t.Fatalf("nil fields in snapshot view %+v", v)
		}
	}
}

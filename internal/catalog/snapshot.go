package catalog

import (
	"embed"
	"encoding/json"
	"fmt"

	"groupie-tracker/internal/upstream"
)

// snapshotFS embeds sample records in the upstream data format.
//
//go:embed snapshot/*.json
var snapshotFS embed.FS

// loadEmbeddedSnapshot reads the embedded snapshot and combines it with
// the same code path used for live data.
func loadEmbeddedSnapshot() ([]ArtistView, error) {
	artists, err := readSnapshot[upstream.Artist]("snapshot/artists.json")
	if err != nil {
		return nil, err
	}
	locations, err := readSnapshot[upstream.Location]("snapshot/locations.json")
	if err != nil {
		return nil, err
	}
	dates, err := readSnapshot[upstream.Dates]("snapshot/dates.json")
	if err != nil {
		return nil, err
	}
	relation, err := readSnapshot[upstream.Relation]("snapshot/relation.json")
	if err != nil {
		return nil, err
	}
	views := BuildArtistViews(artists, locations, dates, relation)
	if len(views) == 0 {
		return nil, fmt.Errorf("catalog: embedded snapshot contains no artists")
	}
	return views, nil
}

func readSnapshot[T any](name string) ([]T, error) {
	data, err := snapshotFS.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("catalog: read %s: %w", name, err)
	}
	var out []T
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("catalog: parse %s: %w", name, err)
	}
	if out == nil {
		out = []T{}
	}
	return out, nil
}

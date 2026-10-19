// Package upstream contains types and a client for the Groupie Tracker
// upstream API (artists, locations, dates and relation parts).
//
// Parsing is deliberately tolerant: unknown JSON fields are ignored, missing
// fields keep their zero value, `null` values are accepted, IDs may be JSON
// numbers or strings, and string lists accept `null`, a single string or an
// array. Callers can rely on no panics; malformed payloads surface as errors.
package upstream

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ID is a numeric identifier that can be unmarshalled from a JSON number,
// a JSON string containing a number, `null` or an empty string.
type ID int64

// UnmarshalJSON implements tolerant ID parsing.
func (i *ID) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*i = 0
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return fmt.Errorf("upstream: invalid id %s: %w", s, err)
		}
		s = strings.TrimSpace(str)
		if s == "" {
			*i = 0
			return nil
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("upstream: invalid id %q: %w", s, err)
	}
	*i = ID(n)
	return nil
}

// MarshalJSON emits the ID as a JSON number.
func (i ID) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatInt(int64(i), 10)), nil
}

// FlexibleInt is an integer that tolerates JSON numbers, numeric strings,
// `null` and empty strings.
type FlexibleInt int64

// UnmarshalJSON implements tolerant integer parsing.
func (f *FlexibleInt) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return fmt.Errorf("upstream: invalid number %s: %w", s, err)
		}
		s = strings.TrimSpace(str)
		if s == "" {
			*f = 0
			return nil
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		// Accept integral floats like 1970.0 by parsing as float.
		f64, ferr := strconv.ParseFloat(s, 64)
		if ferr != nil {
			return fmt.Errorf("upstream: invalid number %q: %w", s, err)
		}
		n = int64(f64)
	}
	*f = FlexibleInt(n)
	return nil
}

// MarshalJSON emits the value as a JSON number.
func (f FlexibleInt) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatInt(int64(f), 10)), nil
}

// StringList is a list of strings that tolerates `null`, a single string
// or an array. Non-string array elements are skipped.
type StringList []string

// UnmarshalJSON implements tolerant list parsing.
func (s *StringList) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*s = nil
		return nil
	}
	if strings.HasPrefix(trimmed, `"`) {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return fmt.Errorf("upstream: invalid string list %s: %w", trimmed, err)
		}
		if str == "" {
			*s = StringList{}
			return nil
		}
		*s = StringList{str}
		return nil
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("upstream: invalid string list %s: %w", trimmed, err)
	}
	out := make(StringList, 0, len(raw))
	for _, item := range raw {
		trimmedItem := strings.TrimSpace(string(item))
		if trimmedItem == "null" {
			continue // skip JSON null elements
		}
		var str string
		if err := json.Unmarshal(item, &str); err == nil {
			out = append(out, str)
		}
		// Non-string elements are skipped rather than failing the payload.
	}
	*s = out
	return nil
}

// StringMap is map[string]StringList tolerant of `null`.
type StringMap map[string]StringList

// UnmarshalJSON implements tolerant map parsing.
func (m *StringMap) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*m = StringMap{}
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("upstream: invalid map %s: %w", trimmed, err)
	}
	out := make(StringMap, len(raw))
	for k, v := range raw {
		var list StringList
		// Reuse the tolerant list parsing; ignore per-key errors.
		if err := json.Unmarshal(v, &list); err == nil {
			out[k] = list
		} else {
			out[k] = StringList{}
		}
	}
	*m = out
	return nil
}

// Artist mirrors one entry of the `artists` part.
//
// Upstream also sends `locations`, `concertDates` and `relation` URLs; they
// are accepted but unused — parts are joined by ID instead.
type Artist struct {
	ID           ID          `json:"id"`
	Image        string      `json:"image"`
	Name         string      `json:"name"`
	Members      StringList  `json:"members"`
	CreationDate FlexibleInt `json:"creationDate"`
	FirstAlbum   string      `json:"firstAlbum"`
	LocationsURL string      `json:"locations"`
	ConcertURL   string      `json:"concertDates"`
	RelationURL  string      `json:"relation"`
}

// Location mirrors one entry of the `locations` part.
type Location struct {
	ID        ID         `json:"id"`
	Locations StringList `json:"locations"`
	DatesURL  string     `json:"dates"`
}

// Dates mirrors one entry of the `dates` part.
type Dates struct {
	ID           ID         `json:"id"`
	Dates        StringList `json:"dates"`
	LocationsURL string     `json:"locations"`
}

// Relation mirrors one entry of the `relation` part: it links artists,
// locations and dates together.
type Relation struct {
	ID             ID        `json:"id"`
	DatesLocations StringMap `json:"datesLocations"`
}

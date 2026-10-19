package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is the canonical Groupie Tracker API endpoint.
const DefaultBaseURL = "https://groupietrackers.herokuapp.com/api"

// maxResponseBytes caps any single upstream response to protect memory.
const maxResponseBytes = 16 << 20 // 16 MiB

// Parts holds all four parts of the upstream API.
type Parts struct {
	Artists   []Artist   `json:"artists"`
	Locations []Location `json:"locations"`
	Dates     []Dates    `json:"dates"`
	Relation  []Relation `json:"relation"`
}

// Client fetches data from the upstream API. It is safe for concurrent use.
type Client struct {
	// BaseURL is the API root, e.g. https://groupietrackers.herokuapp.com/api.
	BaseURL string
	// HTTP is the underlying HTTP client; if nil, a safe default is used.
	HTTP *http.Client
	// Timeout bounds each individual request when the caller's context
	// has no earlier deadline. Defaults to 10 seconds.
	Timeout time.Duration
}

// NewClient returns a Client for baseURL. Empty baseURL means DefaultBaseURL.
func NewClient(baseURL string) *Client {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		HTTP: &http.Client{
			Timeout: 15 * time.Second,
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				MaxIdleConns:          16,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   10 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
				ResponseHeaderTimeout: 10 * time.Second,
			},
		},
		Timeout: 10 * time.Second,
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return 10 * time.Second
}

// Endpoint returns the absolute URL for a named part.
func (c *Client) Endpoint(part string) string {
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	return base + "/" + url.PathEscape(part)
}

// Fetch retrieves and decodes one named part ("artists", "locations",
// "dates", "relation"). It never panics; malformed data is an error.
func (c *Client) Fetch(ctx context.Context, part string, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout())
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, c.Endpoint(part), nil)
	if err != nil {
		return fmt.Errorf("upstream: build request for %s: %w", part, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "groupie-tracker/1.0 (+stdlib)")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("upstream: fetch %s: %w", part, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Drain a little for connection reuse, then report.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("upstream: fetch %s: unexpected status %s", part, resp.Status)
	}

	body := io.LimitReader(resp.Body, maxResponseBytes)
	dec := json.NewDecoder(body)
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("upstream: decode %s: %w", part, err)
	}
	return nil
}

// FetchArtists retrieves the artists part.
func (c *Client) FetchArtists(ctx context.Context) ([]Artist, error) {
	var artists []Artist
	if err := c.Fetch(ctx, "artists", &artists); err != nil {
		return nil, err
	}
	if artists == nil {
		artists = []Artist{}
	}
	return artists, nil
}

// FetchLocations retrieves the locations part.
func (c *Client) FetchLocations(ctx context.Context) ([]Location, error) {
	var locations []Location
	if err := c.Fetch(ctx, "locations", &locations); err != nil {
		return nil, err
	}
	if locations == nil {
		locations = []Location{}
	}
	return locations, nil
}

// FetchDates retrieves the dates part.
func (c *Client) FetchDates(ctx context.Context) ([]Dates, error) {
	var dates []Dates
	if err := c.Fetch(ctx, "dates", &dates); err != nil {
		return nil, err
	}
	if dates == nil {
		dates = []Dates{}
	}
	return dates, nil
}

// FetchRelation retrieves the relation part.
func (c *Client) FetchRelation(ctx context.Context) ([]Relation, error) {
	var relation []Relation
	if err := c.Fetch(ctx, "relation", &relation); err != nil {
		return nil, err
	}
	if relation == nil {
		relation = []Relation{}
	}
	return relation, nil
}

// FetchAll retrieves all four parts concurrently.
//
// Artists are mandatory: an error there fails the whole call. The other
// three parts degrade gracefully: on error they are left empty so artists
// can still be rendered. The returned error is non-nil only when artists
// could not be retrieved. partialErrors lists failures of optional parts.
func (c *Client) FetchAll(ctx context.Context) (parts Parts, partialErrors []error, err error) {
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		optErr []error
	)

	wg.Add(4)

	go func() {
		defer wg.Done()
		artists, ferr := c.FetchArtists(ctx)
		mu.Lock()
		defer mu.Unlock()
		if ferr != nil {
			err = ferr
			return
		}
		parts.Artists = artists
	}()

	go func() {
		defer wg.Done()
		locations, ferr := c.FetchLocations(ctx)
		mu.Lock()
		defer mu.Unlock()
		if ferr != nil {
			optErr = append(optErr, ferr)
			return
		}
		parts.Locations = locations
	}()

	go func() {
		defer wg.Done()
		dates, ferr := c.FetchDates(ctx)
		mu.Lock()
		defer mu.Unlock()
		if ferr != nil {
			optErr = append(optErr, ferr)
			return
		}
		parts.Dates = dates
	}()

	go func() {
		defer wg.Done()
		relation, ferr := c.FetchRelation(ctx)
		mu.Lock()
		defer mu.Unlock()
		if ferr != nil {
			optErr = append(optErr, ferr)
			return
		}
		parts.Relation = relation
	}()

	wg.Wait()

	if parts.Artists == nil {
		parts.Artists = []Artist{}
	}
	if parts.Locations == nil {
		parts.Locations = []Location{}
	}
	if parts.Dates == nil {
		parts.Dates = []Dates{}
	}
	if parts.Relation == nil {
		parts.Relation = []Relation{}
	}
	return parts, optErr, err
}

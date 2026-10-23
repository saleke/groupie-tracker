# Groupie Tracker

A user-friendly website built on the **Groupie Tracker API**, written in
**Go using only the standard library** (no third-party packages).

The upstream API has four parts; this app fetches all four and merges them
per artist:

1. **`artists`**: name, image, members, creation date, first album
2. **`locations`**: concert locations
3. **`dates`**: concert dates
4. **`relation`**: which dates happen in which locations

Default upstream: `https://groupietrackers.herokuapp.com/api`.

---

## Requirements

- Go **1.22+**. The project has no third-party dependencies.

## Build, run, test

```sh
go build ./...          # compile everything
go run .                # serve on http://localhost:8080
go test ./...           # run unit tests (add -race to check concurrency)
go vet ./...            # static checks
gofmt -l .              # list unformatted files (should print nothing)
```

Then open <http://localhost:8080>.

### Producing a static binary

```sh
go build -o groupie-tracker .
./groupie-tracker
```

## Configuration (environment variables)

| Variable        | Default                                  | Meaning                                              |
|-----------------|------------------------------------------|------------------------------------------------------|
| `PORT`          | `8080`                                   | listen port                                          |
| `ADDR`          | `:$PORT`                                 | full listen address; overrides `PORT`                 |
| `API_URL`       | `https://groupietrackers.herokuapp.com/api` | upstream API base URL                             |
| `API_BASE_URL`  | Unset                                    | alias for `API_URL`                                  |
| `CACHE_TTL`     | `5m`                                     | how long fetched data is served without revalidation |
| `FETCH_TIMEOUT` | `12s`                                    | timeout for a whole upstream refresh                 |

Example:

```sh
PORT=3000 API_URL=http://127.0.0.1:9999/api go run .
```

## Routes

### Pages

| Route              | Description                                                        |
|--------------------|--------------------------------------------------------------------|
| `GET /`            | home: every artist as a card (name, image, members, dates, counts) |
| `GET /artist/{id}` | one artist: full info + concert locations + concert dates + relation table |
| `GET /search?q=…`  | search results page (works with or without JavaScript)             |
| `GET /random`      | `303` redirect to a random artist                                  |
| `GET /events`      | visualised log of client-triggered events received by the server   |
| `GET /static/…`    | embedded CSS / JS / placeholder image                              |

### JSON API

| Route                  | Description                                         |
|------------------------|-----------------------------------------------------|
| `GET /api/artists`     | all artists (all four upstream parts merged)        |
| `GET /api/artists/{id}`| one artist, or `404` JSON error                     |
| `GET /api/search?q=…`  | matching artists as JSON **(client-server event)**  |
| `GET /api/events`      | recorded events as JSON                             |
| `GET /api/status`      | data source, counts, warnings                       |
| `GET /healthz`         | health check                                        |

### The client-server event

Every interactive feature is a **client call to the server receiving
information back (request-response)**:

- The search box on `/` and `/search` submits `GET /search?q=…`
  (plain HTML form, no JS required).
- With JavaScript enabled, `static/app.js` progressively enhances it: every
  keystroke fires `fetch("/api/search?q=…")`, receives JSON, and renders
  results live (aborting stale requests; output built with `textContent`
  so nothing can inject markup).
- `/random` triggers a server action that picks an artist and responds with
  a redirect.
- Every event the server receives is recorded and **visualised** on
  `/events` and `/api/events`.

## Error handling

- **Panic recovery middleware**: any panic in any handler is logged,
  recorded, and converted to a styled `500` page; serving continues.
- **Styled error pages** (`templates/error.html`) for `400`, `404`, `405`,
  `500`, `503`-style situations; unknown routes, unknown/invalid artist
  ids, wrong methods, malformed URLs and huge inputs are all handled.
- **Tolerant JSON parsing** (`internal/upstream`): unknown fields ignored;
  missing fields keep zero values; `null` accepted; numeric or string IDs;
  `null`/`[]`/single-string lists; non-string list entries skipped; bounded
  response size; invalid JSON is an error, never a panic.
- **Upstream requests** have timeouts, response size limits, and retry backoff.
- **Partial upstream failure**: if `locations` / `dates` / `relation` fail
  but `artists` works, artists are still rendered and the problem is listed
  as a `warning`; concert sections degrade to "No … available".
- **Safe concurrency**: `-race` clean; `sync.RWMutex`, single-flight,
  bounded event ring buffer.
- **HTTP hardening**: read/write/idle timeouts, `MaxHeaderBytes`, security
  headers (`nosniff`, `X-Frame-Options`, `Referrer-Policy`,
  `Content-Security-Policy`), method checks, path-traversal-safe embedded
  static file server, HTML/JSON output escaping, query sanitisation +
  length caps, `HEAD` support, graceful shutdown (`SIGINT`/`SIGTERM`).
- **No `os.Exit`/`panic` in request paths**; `log.Fatal` only before
  serving begins.

## Project layout

```
main.go                         server wiring, config, graceful shutdown
internal/upstream/              upstream API client + tolerant JSON models
internal/catalog/               artist data and merging logic
internal/events/                concurrency-safe event log
internal/web/                   HTTP server, handlers, middleware, search
  templates/                    html/template pages
  static/                       CSS, JS, placeholder SVG
*_test.go                       unit tests (stdlib testing + httptest)
```

## Good practices

This project follows idiomatic Go good practices: `gofmt`, `go vet`,
standard-library-only, clear package separation, small functions, explicit
error returns (never swallowed silently), `context` propagation, timeouts,
defensive `nil`/empty handling, documented exported identifiers, semantic
HTML + accessible labels, progressive enhancement, and unit tests for every
package. The referenced `../good-practices/README.md` is not present in
this checkout.

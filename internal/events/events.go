// Package events provides a small, concurrency-safe, in-memory event log.
//
// Every client-triggered action received by the server (artist views,
// searches, random picks, ...) is recorded and can be visualised on the
// /events page and read as JSON from /api/events. The log is bounded;
// nothing is persisted.
package events

import (
	"sync"
	"time"
)

// Kinds of events recorded by the server.
const (
	KindArtistView = "artist.view"
	KindSearch     = "search"
	KindRandom     = "random"
	KindPageView   = "page.view"
	KindError      = "error"
)

// Event is one recorded action.
type Event struct {
	Seq    uint64    `json:"seq"`
	Time   time.Time `json:"time"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail"`
	Path   string    `json:"path"`
}

// Log is a bounded ring buffer of events. Safe for concurrent use.
type Log struct {
	mu  sync.Mutex
	buf []Event
	cap int
	seq uint64
	now func() time.Time
}

// NewLog returns a Log keeping at most capacity events (min 1).
func NewLog(capacity int) *Log {
	if capacity < 1 {
		capacity = 1
	}
	return &Log{cap: capacity, now: func() time.Time { return time.Now().UTC() }}
}

// Record appends an event, evicting the oldest when full.
func (l *Log) Record(kind, detail, path string) Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	e := Event{
		Seq:    l.seq,
		Time:   l.now(),
		Kind:   kind,
		Detail: sanitize(detail),
		Path:   sanitize(path),
	}
	if len(l.buf) < l.cap {
		l.buf = append(l.buf, e)
	} else {
		copy(l.buf, l.buf[1:])
		l.buf[len(l.buf)-1] = e
	}
	return e
}

// Recent returns up to n most recent events, newest first. n<=0 returns all.
func (l *Log) Recent(n int) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	total := len(l.buf)
	if n <= 0 || n > total {
		n = total
	}
	out := make([]Event, 0, n)
	for i := total - 1; i >= total-n; i-- {
		out = append(out, l.buf[i])
	}
	return out
}

// Len returns the number of buffered events.
func (l *Log) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buf)
}

// sanitize strips control characters and caps length.
func sanitize(s string) string {
	const max = 200
	var b []rune
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			r = ' '
		}
		b = append(b, r)
		if len(b) >= max {
			break
		}
	}
	return string(b)
}

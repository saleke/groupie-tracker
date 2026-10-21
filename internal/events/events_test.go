package events

import (
	"sync"
	"testing"
)

func TestRecordAndRecent(t *testing.T) {
	l := NewLog(3)
	l.Record("a", "1", "/x")
	l.Record("b", "2", "/y")
	l.Record("c", "3", "/z")
	l.Record("d", "4", "/w") // evicts "a"

	got := l.Recent(10)
	if len(got) != 3 {
		t.Fatalf("want 3, got %d", len(got))
	}
	// newest first
	if got[0].Kind != "d" || got[0].Seq != 4 {
		t.Fatalf("newest first: %+v", got[0])
	}
	if got[2].Kind != "b" {
		t.Fatalf("oldest retained should be b: %+v", got)
	}
	if l.Len() != 3 {
		t.Fatalf("len %d", l.Len())
	}
}

func TestRecentN(t *testing.T) {
	l := NewLog(10)
	for i := 0; i < 5; i++ {
		l.Record("k", "d", "/p")
	}
	if n := len(l.Recent(2)); n != 2 {
		t.Fatalf("recent 2 -> %d", n)
	}
	if n := len(l.Recent(0)); n != 5 {
		t.Fatalf("recent 0 -> all, %d", n)
	}
	if n := len(l.Recent(-1)); n != 5 {
		t.Fatalf("recent -1 -> all, %d", n)
	}
}

func TestSanitize(t *testing.T) {
	l := NewLog(5)
	e := l.Record("kind", "hello\x00\x1fworld\x7f", "/path\r\nInjected: x")
	if e.Detail != "hello  world " {
		t.Fatalf("sanitized detail %q", e.Detail)
	}
	for _, r := range e.Path {
		if r < 0x20 || r == 0x7f {
			t.Fatalf("control char in path %q", e.Path)
		}
	}
}

func TestConcurrent(t *testing.T) {
	l := NewLog(100)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				l.Record("k", "d", "/p")
				_ = l.Recent(5)
				_ = l.Len()
			}
		}()
	}
	wg.Wait()
	if l.Len() != 100 {
		t.Fatalf("len %d", l.Len())
	}
}

func TestNewLogMinCapacity(t *testing.T) {
	l := NewLog(0)
	l.Record("a", "", "")
	l.Record("b", "", "")
	if l.Len() != 1 {
		t.Fatalf("capacity min 1, len %d", l.Len())
	}
}

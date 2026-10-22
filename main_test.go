package main

import (
	"testing"
	"time"
)

func TestListenAddr(t *testing.T) {
	cases := []struct {
		name string
		port string
		addr string
		want string
	}{
		{"default", "", "", ":8080"},
		{"port number", "3000", "", ":3000"},
		{"port with colon", ":3000", "", ":3000"},
		{"addr overrides port", "3000", "127.0.0.1:9000", "127.0.0.1:9000"},
		{"addr only", "", "0.0.0.0:9000", "0.0.0.0:9000"},
		{"junk port falls back", "not-a-number", "", ":8080"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PORT", tc.port)
			t.Setenv("ADDR", tc.addr)
			if got := listenAddr(); got != tc.want {
				t.Fatalf("listenAddr() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFirstNonEmpty(t *testing.T) {
	if got := firstNonEmpty("", "", "x"); got != "x" {
		t.Fatalf("got %q", got)
	}
	if got := firstNonEmpty("", ""); got != "" {
		t.Fatalf("got %q", got)
	}
	if got := firstNonEmpty("a", "b"); got != "a" {
		t.Fatalf("got %q", got)
	}
}

func TestDurationEnv(t *testing.T) {
	t.Setenv("X_DUR", "5m")
	if d, ok := durationEnv("X_DUR"); !ok || d != 5*time.Minute {
		t.Fatalf("got %v %v", d, ok)
	}
	t.Setenv("X_DUR", "nonsense")
	if _, ok := durationEnv("X_DUR"); ok {
		t.Fatal("nonsense should not parse")
	}
	t.Setenv("X_DUR", "-5s")
	if _, ok := durationEnv("X_DUR"); ok {
		t.Fatal("negative should not parse")
	}
	if _, ok := durationEnv("X_DUR_MISSING"); ok {
		t.Fatal("missing should not parse")
	}
}

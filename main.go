// Command groupie-tracker serves a website built on top of the Groupie
// Tracker API (artists, locations, dates, relation).
//
// Configuration (environment variables):
//
//	PORT               listen port (default 8080)
//	ADDR               listen address (default ":$PORT"; overrides PORT)
//	API_URL            upstream API base URL (default
//	                   https://groupietrackers.herokuapp.com/api)
//	                   (API_BASE_URL is accepted as an alias)
//	CACHE_TTL          how long fetched data is served without revalidation
//	                   (Go duration, default 5m)
//	FETCH_TIMEOUT      timeout for a whole upstream refresh (default 12s)
//	LOG_REQUESTS       set "false" to silence request logging (default true)
//
// The server never crashes on upstream errors, malformed data, unknown
// routes, unknown artists, or internal panics. If the upstream API cannot
// be reached, cached data is served, then an embedded offline snapshot.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"groupie-tracker/internal/catalog"
	"groupie-tracker/internal/events"
	"groupie-tracker/internal/upstream"
	"groupie-tracker/internal/web"
)

func main() {
	logger := log.New(os.Stderr, "", log.LstdFlags|log.Lmsgprefix)

	if err := run(logger); err != nil {
		// Fatal only happens before serving; while serving we always recover.
		logger.Printf("fatal: %v", err)
		os.Exit(1)
	}
}

func run(logger *log.Logger) error {
	addr := listenAddr()
	apiURL := firstNonEmpty(os.Getenv("API_URL"), os.Getenv("API_BASE_URL"), upstream.DefaultBaseURL)

	client := upstream.NewClient(apiURL)

	storeOpts := []catalog.StoreOption{catalog.WithLogger(logger)}
	if d, ok := durationEnv("CACHE_TTL"); ok {
		storeOpts = append(storeOpts, catalog.WithTTL(d))
	}
	if d, ok := durationEnv("FETCH_TIMEOUT"); ok {
		storeOpts = append(storeOpts, catalog.WithFetchTimeout(d))
	}
	store := catalog.NewStore(client, storeOpts...)

	eventLog := events.NewLog(500)

	srv, err := web.NewServer(store, eventLog, logger)
	if err != nil {
		return err
	}

	// Best-effort initial load; failure is not fatal.
	{
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		store.Prime(ctx)
		cancel()
	}

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          logger,
	}

	// Graceful shutdown on SIGINT/SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Printf("listening on %s (upstream API: %s)", addr, client.BaseURL)
		if serveErr := httpServer.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Println("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			logger.Printf("graceful shutdown error: %v", err)
		}
		// Drain any serve error.
		select {
		case err := <-errCh:
			return err
		default:
			return nil
		}
	}
}

func listenAddr() string {
	if addr := os.Getenv("ADDR"); addr != "" {
		return addr
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	// Tolerate PORT=":8080" or PORT="8080".
	if len(port) > 0 && port[0] == ':' {
		return port
	}
	if _, err := strconv.Atoi(port); err != nil {
		// Junk PORT: fall back to the default rather than failing to start.
		return ":8080"
	}
	return ":" + port
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func durationEnv(name string) (time.Duration, bool) {
	raw := os.Getenv(name)
	if raw == "" {
		return 0, false
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, false
	}
	return d, true
}

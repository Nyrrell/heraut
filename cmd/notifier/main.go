// Command notifier is a self-hosted personal notification hub.
//
// Usage:
//
//	notifier [serve]      start the HTTP server (default)
//	notifier healthcheck  probe the local server; exit 0 when healthy
//	notifier version      print the build version
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nyrrell/notifier/internal/config"
	"github.com/nyrrell/notifier/internal/logging"
	"github.com/nyrrell/notifier/internal/server"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = "usage: notifier [serve|healthcheck|version]"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "serve":
		return serve()
	case "healthcheck":
		return healthcheck()
	case "version":
		fmt.Println(version)
		return 0
	case "help", "-h", "--help":
		fmt.Println(usage)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n%s\n", cmd, usage)
		return 2
	}
}

func serve() int {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid configuration:\n%v\n", err)
		return 1
	}
	logger := logging.New(os.Stderr, cfg.LogLevel)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           server.New(cfg, logger),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// No WriteTimeout: SSE streams stay open for hours.
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.Listen, "public_url", cfg.PublicURL.String(), "version", version)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		logger.Error("server stopped", "error", err)
		return 1
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown", "error", err)
		return 1
	}
	if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped", "error", err)
		return 1
	}
	logger.Info("stopped")
	return 0
}

// healthcheck is run by the container runtime inside the distroless image,
// which has no shell or curl. It only needs NOTIFIER_LISTEN.
func healthcheck() int {
	url, err := config.HealthcheckURL(os.Getenv("NOTIFIER_LISTEN"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "NOTIFIER_LISTEN: %v\n", err)
		return 1
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Fprintf(os.Stderr, "unhealthy: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "unhealthy: HTTP %d\n", resp.StatusCode)
		return 1
	}
	return 0
}

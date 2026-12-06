// Command heraut is a self-hosted personal notification hub.
//
// Usage:
//
//	heraut [serve]      start the HTTP server (default)
//	heraut admin ...    manage channels, categories and ingest tokens
//	heraut healthcheck  probe the local server; exit 0 when healthy
//	heraut version      print the build version
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/nyrrell/heraut/internal/admin"
	"github.com/nyrrell/heraut/internal/api"
	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/delivery"
	"github.com/nyrrell/heraut/internal/hub"
	"github.com/nyrrell/heraut/internal/jobs"
	"github.com/nyrrell/heraut/internal/logging"
	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/server"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/transport/webpush"
	"github.com/nyrrell/heraut/internal/update"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = "usage: heraut [serve|admin|healthcheck|version]"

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
	case "admin":
		env := admin.Env{DataDir: config.DataDir(os.Getenv), PublicURL: os.Getenv("HERAUT_PUBLIC_URL")}
		return admin.Run(context.Background(), args[1:], env, os.Stdout, os.Stderr)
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Opening the store applies pending migrations, and fails early when
	// the data directory is not writable (bind mount permissions).
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		logger.Error("data directory", "path", cfg.DataDir, "error", err)
		return 1
	}
	dbPath := filepath.Join(cfg.DataDir, store.FileName)
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		logger.Error("open database", "path", dbPath, "error", err)
		return 1
	}
	defer st.Close()
	schema, _ := st.SchemaVersion(ctx)
	logger.Info("database ready", "path", dbPath, "schema_version", schema)

	fetcher, err := media.New(st, logger, media.Options{
		Dir: filepath.Join(cfg.DataDir, "blobs"), Allowed: cfg.ImageAllowedNets,
		MaxTotal: cfg.MediaMaxSize,
	})
	if err != nil {
		logger.Error("image cache", "error", err)
		return 1
	}
	warnGotify(ctx, st, logger)

	vapid, err := webpush.LoadVAPID(cfg.DataDir, cfg.VAPIDContact)
	if err != nil {
		logger.Error("VAPID key", "error", err)
		return 1
	}
	sender := webpush.NewSender(vapid, webpush.SenderOptions{})
	presence := delivery.NewPresence()
	worker := delivery.NewWorker(st, logger, presence, webpush.NewTransport(sender, store.TransportWebPush))

	realtime := hub.New()
	go jobs.RunRetention(ctx, st, fetcher, logger, jobs.RetentionEvery)
	var updates *update.Checker
	if cfg.UpdateCheck {
		updates = update.New(version, logger)
		go updates.Run(ctx, update.Every)
	}
	// New messages wake the worker through the hub, like the streams.
	wake, unsubscribe := realtime.Subscribe()
	defer unsubscribe()
	go worker.Run(ctx, wake)

	srv := &http.Server{
		Addr: cfg.Listen,
		Handler: server.New(cfg, logger, st, server.WithHub(realtime), server.WithVersion(version), server.WithUpdates(updates),
			server.WithMedia(fetcher),
			server.WithPush(&api.Push{Sender: sender, Worker: worker, Presence: presence})),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// No WriteTimeout: SSE streams stay open for hours.
	}
	// Shutdown waits for active requests: end the SSE streams first.
	srv.RegisterOnShutdown(realtime.Close)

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

// warnGotify reports what is left of the Gotify compatibility, removed in
// v0.6.0: its setting, and tokens of the Gotify kind, which no longer
// authenticate anywhere (regenerate them as heraut tokens).
func warnGotify(ctx context.Context, st *store.Store, logger *slog.Logger) {
	if os.Getenv("HERAUT_GOTIFY_CLIENT_COMPAT") != "" {
		logger.Warn("HERAUT_GOTIFY_CLIENT_COMPAT is ignored: the Gotify compatibility was removed")
	}
	toks, err := st.Tokens(ctx)
	if err != nil {
		return
	}
	for _, t := range toks {
		if t.Kind == "gotify" && !t.Revoked() {
			logger.Warn("gotify token no longer accepted: regenerate it as a heraut token (Settings, Tokens)",
				"token", t.Name, "prefix", t.Prefix)
		}
	}
}

// healthcheck is run by the container runtime inside the distroless image,
// which has no shell or curl. It only needs HERAUT_LISTEN.
func healthcheck() int {
	url, err := config.HealthcheckURL(os.Getenv("HERAUT_LISTEN"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "HERAUT_LISTEN: %v\n", err)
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

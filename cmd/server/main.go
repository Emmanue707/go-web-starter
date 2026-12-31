package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/auth"
	"github.com/Emmanue707/go-web-starter/internal/cache"
	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/db"
	"github.com/Emmanue707/go-web-starter/internal/httpserver"
	"github.com/Emmanue707/go-web-starter/internal/jobs"
	"github.com/Emmanue707/go-web-starter/internal/logging"
	"github.com/Emmanue707/go-web-starter/internal/notes"
	"github.com/Emmanue707/go-web-starter/internal/ratelimit"
	"github.com/Emmanue707/go-web-starter/internal/session"
	"github.com/Emmanue707/go-web-starter/internal/users"
	"github.com/Emmanue707/go-web-starter/internal/web"
)

var (
	version   = "dev"
	buildTime = "unknown"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "GET /healthz and exit 0 on success")
	showVersion := flag.Bool("version", false, "print version and exit")
	migrateOnly := flag.Bool("migrate", false, "run migrations and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("go-web-starter %s (%s)\n", version, buildTime)
		os.Exit(0)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}

	if *healthcheck {
		os.Exit(runHealthcheck(cfg.HTTPAddr))
	}

	clock.InitLocal()
	log := logging.New(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(log)

	sqlDB, err := db.Open(cfg)
	if err != nil {
		log.Error("database", "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	if err := db.Migrate(context.Background(), sqlDB, cfg.DBDriver, log); err != nil {
		log.Error("migrate", "error", err)
		os.Exit(1)
	}
	if *migrateOnly {
		log.Info("migrations complete")
		return
	}

	c, err := cache.NewFromConfig(cfg)
	if err != nil {
		log.Error("cache", "error", err)
		os.Exit(1)
	}
	defer c.Close()

	notesSvc := notes.NewService(sqlDB, cfg, c)
	jobStore := jobs.NewStore(sqlDB, cfg)
	usersStore := users.NewStore(sqlDB, cfg)
	sessionStore := session.NewStore(sqlDB, cfg)
	limiter := auth.NewConcurrencyLimiter(cfg.PasswordHashConcurrency, cfg.PasswordHashBusyTimeout)
	hasher := auth.NewHasher(auth.DefaultParams(cfg.PasswordArgon2MemoryKiB), limiter)
	rateStore := ratelimit.NewStore(10000, 15*time.Minute)

	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	go session.RunCleanup(bgCtx, sessionStore, time.Hour, log)

	manifest, err := web.NewAssetManifest()
	if err != nil {
		log.Error("assets", "error", err)
		os.Exit(1)
	}
	tmpl, err := web.NewTemplates(manifest)
	if err != nil {
		log.Error("templates", "error", err)
		os.Exit(1)
	}

	ready := func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return db.Ping(ctx, sqlDB) == nil
	}
	h := web.NewHandlers(cfg, tmpl, ready, notesSvc, jobStore, usersStore, sessionStore, hasher, rateStore, log)
	handler := h.Handler(log, manifest)

	srv, err := httpserver.New(httpserver.Options{
		Addr:    cfg.HTTPAddr,
		Handler: handler,
		Logger:  log,
	})
	if err != nil {
		log.Error("server", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			log.Error("server failed", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Error("shutdown", "error", err)
			os.Exit(1)
		}
		log.Info("shutdown complete")
	}
}

func runHealthcheck(addr string) int {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "127.0.0.1"
	}
	url := fmt.Sprintf("http://%s:%s/healthz", host, port)
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

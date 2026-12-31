package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/db"
	"github.com/Emmanue707/go-web-starter/internal/jobs"
	"github.com/Emmanue707/go-web-starter/internal/logging"
	"github.com/Emmanue707/go-web-starter/internal/session"
)

var (
	version   = "dev"
	buildTime = "unknown"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "ping database and exit 0 on success")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("go-web-starter-worker %s (%s)\n", version, buildTime)
		os.Exit(0)
	}

	cfg, err := config.Load()
	if err != nil {
		os.Exit(1)
	}

	if *healthcheck {
		os.Exit(runHealthcheck(cfg))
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

	sessionStore := session.NewStore(sqlDB, cfg)
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	go session.RunCleanup(bgCtx, sessionStore, time.Hour, log)

	store := jobs.NewStore(sqlDB, cfg)
	worker := jobs.NewWorker(store, cfg.WorkerConcurrency, cfg.WorkerPollInterval, cfg.WorkerStaleLock, hostname(), log)
	jobs.RegisterDefaultHandlers(worker, log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Info("worker started", "app", cfg.AppName, "concurrency", cfg.WorkerConcurrency)
	if err := worker.Run(ctx); err != nil && err != context.Canceled {
		log.Error("worker stopped", "error", err)
		os.Exit(1)
	}
	log.Info("worker shutting down")
}

func hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "worker"
	}
	return h + "-" + strconv.Itoa(os.Getpid())
}

func runHealthcheck(cfg *config.Config) int {
	clock.InitLocal()
	sqlDB, err := db.Open(cfg)
	if err != nil {
		return 1
	}
	defer sqlDB.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := db.Ping(ctx, sqlDB); err != nil {
		return 1
	}
	return 0
}

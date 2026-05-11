package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/errgroup"

	"github.com/abioscase/live-esports-go/internal/app"
	"github.com/abioscase/live-esports-go/internal/config"
	abiosInfra "github.com/abioscase/live-esports-go/internal/infra/abios"
	"github.com/abioscase/live-esports-go/internal/infra/postgres"
	"github.com/abioscase/live-esports-go/internal/polling"
	"github.com/abioscase/live-esports-go/internal/port"
	httpTransport "github.com/abioscase/live-esports-go/internal/transport/http"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("fatal error", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	// ── Config ────────────────────────────────────────────────────────────────
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger.Info("configuration loaded",
		"server_port", cfg.Server.Port,
		"db_host", cfg.DB.Host,
		"polling_enabled", cfg.Polling.Enabled,
		"mock_enabled", cfg.Abios.MockEnabled,
	)

	// ── Root context (cancelled on SIGTERM/SIGINT) ────────────────────────────
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// ── Database ──────────────────────────────────────────────────────────────
	pool, err := postgres.NewPool(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer pool.Close()
	logger.Info("database pool established", "host", cfg.DB.Host)

	// Run schema migrations
	migrationsDir := envOrDefault("MIGRATIONS_DIR", "./migrations")
	if err := postgres.RunMigrations(ctx, pool, migrationsDir); err != nil {
		return err
	}
	logger.Info("migrations applied")

	// ── Infrastructure ────────────────────────────────────────────────────────
	repo := postgres.NewRepository(pool)

	var gateway port.AbiosGateway
	if cfg.Abios.MockEnabled {
		gateway = abiosInfra.NewMockGateway()
		logger.Info("using mock Abios gateway")
	} else {
		gateway = abiosInfra.NewResilientGateway(
			cfg.Abios, logger,
			int64(cfg.Polling.MaxConcurrentCalls),
		)
	}

	// ── Application services ──────────────────────────────────────────────────
	liveService := app.NewLiveService(repo)

	// ── Polling engine ────────────────────────────────────────────────────────
	reg := prometheus.DefaultRegisterer
	pollingEngine := polling.NewEngine(*cfg, repo, gateway, reg, logger)

	// ── HTTP server ───────────────────────────────────────────────────────────
	srv := httpTransport.NewServer(*cfg, liveService, logger)

	// ── Coordinated startup/shutdown ──────────────────────────────────────────
	g, gCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return srv.Run(gCtx, cfg.Server.ShutdownTimeout)
	})

	g.Go(func() error {
		return pollingEngine.Run(gCtx)
	})

	logger.Info("service started")
	if err := g.Wait(); err != nil {
		return err
	}
	logger.Info("service stopped gracefully")
	return nil
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

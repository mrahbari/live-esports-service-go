package http

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/abioscase/live-esports-go/internal/config"
	"github.com/abioscase/live-esports-go/internal/transport/http/middleware"
)

// Server wraps the chi router and manages HTTP lifecycle.
type Server struct {
	srv    *http.Server
	logger *slog.Logger
}

// NewServer wires up all routes and middleware, returns a ready-to-run Server.
func NewServer(cfg config.Config, reader liveDataReader, logger *slog.Logger) *Server {
	h := &handlers{reader: reader, logger: logger}

	r := chi.NewRouter()

	// ── Global middleware ──────────────────────────────────────────────────────
	r.Use(chiMiddleware.RealIP)
	r.Use(middleware.RequestID)
	r.Use(middleware.Recovery(logger))
	r.Use(chiMiddleware.Logger)           // structured chi request logger
	r.Use(chiMiddleware.Compress(5, "application/json"))

	// Per-IP rate limiting: convert req/min to req/sec
	rps := float64(cfg.RateLimit.PerIPRequestsPerMinute) / 60.0
	r.Use(middleware.RateLimiter(rps, cfg.RateLimit.PerIPBurst))

	// ── Health probes ──────────────────────────────────────────────────────────
	r.Get("/healthz/live",  h.liveness)
	r.Get("/healthz/ready", h.readiness)
	r.Handle("/metrics", promhttp.Handler())

	// ── V2 API endpoints ───────────────────────────────────────────────────────
	r.Route("/v2", func(r chi.Router) {
		r.Use(requestTimeout(10 * time.Second))
		r.Get("/series/live",      h.getLiveSeries)
		r.Get("/series/upcoming",  h.getUpcomingSeries)
		r.Get("/teams/live",       h.getLiveTeams)
		r.Get("/players/live",     h.getLivePlayers)
	})

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:           r,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
	}

	return &Server{srv: srv, logger: logger}
}

// Run starts the HTTP server and blocks until ctx is cancelled.
func (s *Server) Run(ctx context.Context, shutdownTimeout time.Duration) error {
	serverErr := make(chan error, 1)
	go func() {
		s.logger.Info("HTTP server listening", "addr", s.srv.Addr)
		if err := s.srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("HTTP server failed: %w", err)
	case <-ctx.Done():
		s.logger.Info("shutting down HTTP server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := s.srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("HTTP server shutdown: %w", err)
		}
		return nil
	}
}

// requestTimeout adds a per-route context deadline.
func requestTimeout(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

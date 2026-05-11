package polling

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/abioscase/live-esports-go/internal/config"
	"github.com/abioscase/live-esports-go/internal/port"
)

// pollingMetrics holds all Prometheus metrics for the polling subsystem.
type pollingMetrics struct {
	upsertedVec   *prometheus.CounterVec
	liveEnriched  prometheus.Counter
	durationVec   *prometheus.HistogramVec
	upcomingEnded prometheus.Counter
	isLeader      prometheus.Gauge
}

func newPollingMetrics(reg prometheus.Registerer) *pollingMetrics {
	m := &pollingMetrics{
		upsertedVec: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "live_esports_series_upserted_total",
			Help: "Total series upserted per lifecycle (live/upcoming).",
		}, []string{"lifecycle"}),
		liveEnriched: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "live_esports_series_enriched_total",
			Help: "Total teams+players enriched by the live worker.",
		}),
		durationVec: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "live_esports_poll_duration_seconds",
			Help:    "Poll cycle duration in seconds per lifecycle.",
			Buckets: prometheus.DefBuckets,
		}, []string{"lifecycle"}),
		upcomingEnded: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "live_esports_series_ended_total",
			Help: "Total series marked ended by the upcoming worker.",
		}),
		isLeader: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "live_esports_leader",
			Help: "1 if this pod is the current polling leader.",
		}),
	}

	if reg != nil {
		reg.MustRegister(
			m.upsertedVec, m.liveEnriched, m.durationVec,
			m.upcomingEnded, m.isLeader,
		)
	}
	return m
}

// Engine manages polling worker lifecycle and leader election.
type Engine struct {
	cfg            config.Config
	repo           port.SeriesRepository
	liveWorker     *LiveWorker
	upcomingWorker *UpcomingWorker
	metrics        *pollingMetrics
	logger         *slog.Logger
}

func NewEngine(
	cfg config.Config,
	repo port.SeriesRepository,
	gateway port.AbiosGateway,
	reg prometheus.Registerer,
	logger *slog.Logger,
) *Engine {
	metrics := newPollingMetrics(reg)
	lw := NewLiveWorker(gateway, repo, cfg.Abios, cfg.Polling, cfg.Ingestion, logger, metrics)
	uw := NewUpcomingWorker(gateway, repo, cfg.Abios, cfg.Polling, cfg.Ingestion, logger, metrics)
	return &Engine{
		cfg:            cfg,
		repo:           repo,
		liveWorker:     lw,
		upcomingWorker: uw,
		metrics:        metrics,
		logger:         logger,
	}
}

// Run blocks until ctx is cancelled. It handles leader election and starts polling workers.
func (e *Engine) Run(ctx context.Context) error {
	if !e.cfg.Polling.Enabled {
		e.logger.Info("polling disabled by config")
		<-ctx.Done()
		return nil
	}

	lockID := e.cfg.DB.LeaderLockID
	checkInterval := e.cfg.Polling.LeaderCheckInterval
	e.logger.Info("starting polling engine", "lock_id", lockID)

	for {
		if ctx.Err() != nil {
			return nil
		}

		acquired, err := e.repo.TryAcquireLeaderLock(ctx, lockID)
		if err != nil {
			e.logger.Warn("leader lock check failed", "err", err)
			if err := sleep(ctx, checkInterval); err != nil {
				return nil
			}
			continue
		}

		if acquired {
			e.metrics.isLeader.Set(1)
			e.logger.Info("acquired leader lock — starting poll workers")
			// Run workers until ctx is cancelled or lock is lost
			e.runWorkers(ctx)
			// Workers returned: either ctx cancelled or we need to re-check lock
			e.metrics.isLeader.Set(0)
			if err := e.repo.ReleaseLeaderLock(ctx, lockID); err != nil {
				e.logger.Warn("release leader lock failed", "err", err)
			}
			if ctx.Err() != nil {
				return nil
			}
		} else {
			e.metrics.isLeader.Set(0)
			e.logger.Debug("standby — another pod holds the leader lock")
		}

		if err := sleep(ctx, checkInterval); err != nil {
			return nil
		}
	}
}

// runWorkers starts live and upcoming poll loops concurrently and blocks until ctx is done.
func (e *Engine) runWorkers(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		// Both workers run independently; we don't propagate errors — they log and continue
		liveDone := make(chan struct{})
		upcomingDone := make(chan struct{})

		go func() {
			defer close(liveDone)
			e.runLiveLoop(ctx)
		}()
		go func() {
			defer close(upcomingDone)
			e.runUpcomingLoop(ctx)
		}()

		<-liveDone
		<-upcomingDone
	}()
	<-done
}

func (e *Engine) runLiveLoop(ctx context.Context) {
	ticker := time.NewTicker(e.cfg.Polling.LiveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cycleID := newCycleID()
			cycleCtx, cancel := context.WithTimeout(ctx, e.cfg.Polling.LiveInterval*2)
			if err := e.liveWorker.Poll(cycleCtx, cycleID); err != nil {
				e.logger.Error("live poll failed", "cycle_id", cycleID, "err", err)
			}
			cancel()
		}
	}
}

func (e *Engine) runUpcomingLoop(ctx context.Context) {
	ticker := time.NewTicker(e.cfg.Polling.UpcomingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case t := <-ticker.C:
			cycleID := newCycleID()
			cycleCtx, cancel := context.WithTimeout(ctx, e.cfg.Polling.UpcomingInterval*2)
			if err := e.upcomingWorker.Poll(cycleCtx, cycleID, t); err != nil {
				e.logger.Error("upcoming poll failed", "cycle_id", cycleID, "err", err)
			}
			cancel()
		}
	}
}

func newCycleID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("c-%s", hex.EncodeToString(b))
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

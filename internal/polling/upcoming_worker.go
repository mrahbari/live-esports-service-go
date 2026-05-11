package polling

import (
	"context"
	"log/slog"
	"time"

	"github.com/abioscase/live-esports-go/internal/config"
	"github.com/abioscase/live-esports-go/internal/domain"
	"github.com/abioscase/live-esports-go/internal/port"
)

// UpcomingWorker polls Abios for near-future series and maintains their lifecycle state.
type UpcomingWorker struct {
	gateway  port.AbiosGateway
	repo     upcomingRepo
	cfg      config.AbiosConfig
	polling  config.PollingConfig
	ingestion config.IngestionConfig
	logger   *slog.Logger
	metrics  *pollingMetrics
}

type upcomingRepo interface {
	UpsertSeries(ctx context.Context, s domain.Series) error
	MarkSeriesEnded(ctx context.Context, lifecycle domain.Lifecycle, threshold time.Time) (int, error)
}

func NewUpcomingWorker(
	gateway port.AbiosGateway,
	repo upcomingRepo,
	cfg config.AbiosConfig,
	polling config.PollingConfig,
	ingestion config.IngestionConfig,
	logger *slog.Logger,
	metrics *pollingMetrics,
) *UpcomingWorker {
	return &UpcomingWorker{
		gateway:  gateway,
		repo:     repo,
		cfg:      cfg,
		polling:  polling,
		ingestion: ingestion,
		logger:   logger,
		metrics:  metrics,
	}
}

// Poll runs one upcoming-series ingestion cycle.
func (w *UpcomingWorker) Poll(ctx context.Context, cycleID string, pollStart time.Time) error {
	start := time.Now()
	log := w.logger.With("cycle_id", cycleID, "worker", "upcoming")

	upserted := 0
	skip := 0

	for page := 0; page < w.polling.MaxUpcomingPages; page++ {
		seriesList, err := w.gateway.FetchSeries(ctx, w.cfg.UpcomingQuery, w.cfg.BatchSize, skip)
		if err != nil {
			log.Warn("fetch upcoming series failed", "page", page, "err", err)
			break
		}
		if len(seriesList) == 0 {
			break
		}

		for _, s := range seriesList {
			if s.ID == "" {
				continue
			}
			startedAt := parseOptionalTime(s.StartedAt)
			if !IsUpcomingSeriesInWindow(startedAt, pollStart, w.ingestion.WindowDays) {
				log.Info("skipping upcoming series outside time window", "series_id", s.ID)
				continue
			}

			ds := toDomainSeries(s, startedAt, pollStart)
			if err := w.repo.UpsertSeries(ctx, ds); err != nil {
				log.Warn("upsert upcoming series failed", "series_id", s.ID, "err", err)
				continue
			}
			upserted++
		}

		if len(seriesList) < w.cfg.BatchSize {
			break
		}
		skip += w.cfg.BatchSize
	}

	// Mark as ended if not seen in N polling cycles
	threshold := StaleThreshold(pollStart, w.polling.UpcomingInterval, w.polling.EndedThresholdCycles)
	ended, err := w.repo.MarkSeriesEnded(ctx, domain.LifecycleUpcoming, threshold)
	if err != nil {
		log.Warn("mark ended failed", "err", err)
	}

	elapsed := time.Since(start)
	if upserted > 0 || ended > 0 {
		log.Info("upcoming poll cycle complete",
			"upserted", upserted, "ended", ended, "duration_ms", elapsed.Milliseconds(),
		)
	}

	if w.metrics != nil {
		w.metrics.upsertedVec.WithLabelValues("upcoming").Add(float64(upserted))
		w.metrics.upcomingEnded.Add(float64(ended))
		w.metrics.durationVec.WithLabelValues("upcoming").Observe(elapsed.Seconds())
	}

	return nil
}

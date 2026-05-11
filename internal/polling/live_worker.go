package polling

import (
	"context"
	"log/slog"
	"time"

	"github.com/abioscase/live-esports-go/internal/config"
	"github.com/abioscase/live-esports-go/internal/domain"
	"github.com/abioscase/live-esports-go/internal/port"
)

// LiveWorker polls Abios for live/ongoing series and ingests them into the DB.
type LiveWorker struct {
	gateway  port.AbiosGateway
	repo     liveRepo
	cfg      config.AbiosConfig
	polling  config.PollingConfig
	ingestion config.IngestionConfig
	logger   *slog.Logger
	metrics  *pollingMetrics
}

// liveRepo is the subset of SeriesRepository used by LiveWorker.
type liveRepo interface {
	UpsertSeries(ctx context.Context, s domain.Series) error
	UpsertTeam(ctx context.Context, t domain.Team, seriesIDs []string) error
	UpsertPlayer(ctx context.Context, p domain.Player, seriesIDs []string) error
	LoadSeriesVersions(ctx context.Context) (map[string]int, error)
	PruneStale(ctx context.Context, cutoff time.Time) (int, error)
}

func NewLiveWorker(
	gateway port.AbiosGateway,
	repo liveRepo,
	cfg config.AbiosConfig,
	polling config.PollingConfig,
	ingestion config.IngestionConfig,
	logger *slog.Logger,
	metrics *pollingMetrics,
) *LiveWorker {
	return &LiveWorker{
		gateway:  gateway,
		repo:     repo,
		cfg:      cfg,
		polling:  polling,
		ingestion: ingestion,
		logger:   logger,
		metrics:  metrics,
	}
}

// Poll runs one ingestion cycle. It is called by the polling engine on each tick.
func (w *LiveWorker) Poll(ctx context.Context, cycleID string) error {
	start := time.Now()
	log := w.logger.With("cycle_id", cycleID, "worker", "live")

	storedVersions, err := w.repo.LoadSeriesVersions(ctx)
	if err != nil {
		return err
	}

	// rosterSeries maps rosterID → []seriesID for roster-based enrichment.
	// Atlas API only provides roster IDs in series; we fetch roster details to resolve teams/players.
	rosterSeries := make(map[string][]string)
	teamIDs := make(map[string][]string)   // teamID → []seriesID
	playerIDs := make(map[string][]string) // playerID → []seriesID

	upserted := 0
	skip := 0

	for page := 0; page < w.cfg.MaxSeriesPages; page++ {
		seriesList, err := w.gateway.FetchSeries(ctx, w.cfg.LiveQuery, w.cfg.BatchSize, skip)
		if err != nil {
			log.Warn("fetch series page failed", "page", page, "err", err)
			break
		}
		if len(seriesList) == 0 {
			break
		}

		now := time.Now()
		for _, s := range seriesList {
			if s.ID == "" {
				continue
			}
			startedAt := parseOptionalTime(s.StartedAt)
			if !IsLiveSeriesInWindow(startedAt, now, w.ingestion.WindowDays) {
				log.Info("skipping series outside time window", "series_id", s.ID)
				continue
			}

			ds := toDomainSeries(s, startedAt, now)
			if err := w.repo.UpsertSeries(ctx, ds); err != nil {
				log.Warn("upsert series failed", "series_id", s.ID, "err", err)
				continue
			}
			upserted++

			// Skip enrichment if resource_version unchanged
			if stored, ok := storedVersions[s.ID]; ok && s.ResourceVersion != nil && stored == *s.ResourceVersion {
				log.Debug("series unchanged, skipping enrichment", "series_id", s.ID, "version", stored)
				continue
			}

			// Collect roster IDs; team/player IDs are resolved via FetchRosters below.
			for _, teamRef := range s.Teams {
				if teamRef.RosterID != "" {
					rosterSeries[teamRef.RosterID] = append(rosterSeries[teamRef.RosterID], s.ID)
				}
			}
		}

		if len(seriesList) < w.cfg.BatchSize {
			break
		}
		skip += w.cfg.BatchSize
	}

	// Resolve rosters → team IDs and player IDs.
	rosterIDs := keysOf(rosterSeries)
	for i := 0; i < len(rosterIDs); i += w.cfg.BatchSize {
		chunk := rosterIDs[i:minInt(i+w.cfg.BatchSize, len(rosterIDs))]
		rosters, err := w.gateway.FetchRosters(ctx, chunk)
		if err != nil {
			log.Warn("fetch rosters failed", "err", err)
			continue
		}
		for _, r := range rosters {
			sids := rosterSeries[r.ID]
			if r.TeamID != "" {
				teamIDs[r.TeamID] = append(teamIDs[r.TeamID], sids...)
			}
			for _, p := range r.Players {
				if p.PlayerID != "" {
					playerIDs[p.PlayerID] = append(playerIDs[p.PlayerID], sids...)
				}
			}
		}
	}

	enriched := 0
	enriched += w.enrichTeams(ctx, log, teamIDs)
	enriched += w.enrichPlayers(ctx, log, playerIDs)

	// Prune stale records
	pruned, err := w.repo.PruneStale(ctx, start)
	if err != nil {
		log.Warn("prune stale failed", "err", err)
	}

	elapsed := time.Since(start)
	log.Info("live poll cycle complete",
		"upserted", upserted, "enriched", enriched, "pruned", pruned,
		"duration_ms", elapsed.Milliseconds(),
	)

	if w.metrics != nil {
		w.metrics.upsertedVec.WithLabelValues("live").Add(float64(upserted))
		w.metrics.liveEnriched.Add(float64(enriched))
		w.metrics.durationVec.WithLabelValues("live").Observe(elapsed.Seconds())
	}

	return nil
}

func (w *LiveWorker) enrichTeams(ctx context.Context, log *slog.Logger, teamSeries map[string][]string) int {
	ids := keysOf(teamSeries)
	if len(ids) == 0 {
		return 0
	}
	enriched := 0
	for i := 0; i < len(ids); i += w.cfg.BatchSize {
		chunk := ids[i:minInt(i+w.cfg.BatchSize, len(ids))]
		teams, err := w.gateway.FetchTeams(ctx, chunk)
		if err != nil {
			log.Warn("fetch teams failed", "err", err)
			continue
		}
		for _, t := range teams {
			if t.ID == "" {
				continue
			}
			seriesIDs := teamSeries[t.ID]
			dt := domain.Team{ID: t.ID, Name: t.Name, Abbreviation: t.Abbreviation, UpdatedAt: time.Now()}
			if err := w.repo.UpsertTeam(ctx, dt, seriesIDs); err != nil {
				log.Warn("upsert team failed", "team_id", t.ID, "err", err)
				continue
			}
			enriched++
		}
	}
	return enriched
}

func (w *LiveWorker) enrichPlayers(ctx context.Context, log *slog.Logger, playerSeries map[string][]string) int {
	ids := keysOf(playerSeries)
	if len(ids) == 0 {
		return 0
	}
	enriched := 0
	for i := 0; i < len(ids); i += w.cfg.BatchSize {
		chunk := ids[i:minInt(i+w.cfg.BatchSize, len(ids))]
		players, err := w.gateway.FetchPlayers(ctx, chunk)
		if err != nil {
			log.Warn("fetch players failed", "err", err)
			continue
		}
		for _, p := range players {
			if p.ID == "" {
				continue
			}
			seriesIDs := playerSeries[p.ID]
			dp := domain.Player{
				ID: p.ID, Nickname: p.Nickname,
				FirstName: p.FirstName, LastName: p.LastName,
				Role: p.Role, UpdatedAt: time.Now(),
			}
			if err := w.repo.UpsertPlayer(ctx, dp, seriesIDs); err != nil {
				log.Warn("upsert player failed", "player_id", p.ID, "err", err)
				continue
			}
			enriched++
		}
	}
	return enriched
}

func keysOf(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func toDomainSeries(s port.AbiosSeries, startedAt *time.Time, now time.Time) domain.Series {
	return domain.Series{
		ID:              s.ID,
		Name:            s.Name,
		GameName:        s.GameName,
		State:           domain.Lifecycle(s.State),
		StartedAt:       startedAt,
		Tier:            s.Tier,
		BestOf:          s.BestOf,
		TeamCount:       len(s.Teams),
		ResourceVersion: s.ResourceVersion,
		UpdatedAt:       now,
	}
}

func parseOptionalTime(ts string) *time.Time {
	if ts == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return nil
	}
	return &t
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

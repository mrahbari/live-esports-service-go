package port

import (
	"context"
	"time"

	"github.com/abioscase/live-esports-go/internal/domain"
)

// SeriesRepository is the persistence port — implemented by the postgres adapter.
type SeriesRepository interface {
	// Write operations (used by polling workers)
	UpsertSeries(ctx context.Context, s domain.Series) error
	UpsertTeam(ctx context.Context, t domain.Team, seriesIDs []string) error
	UpsertPlayer(ctx context.Context, p domain.Player, seriesIDs []string) error
	LinkSeriesToTeam(ctx context.Context, seriesID, teamID string) error
	LinkSeriesToPlayer(ctx context.Context, seriesID, playerID string) error
	MarkSeriesEnded(ctx context.Context, lifecycle domain.Lifecycle, threshold time.Time) (int, error)
	PruneStale(ctx context.Context, cutoff time.Time) (int, error)

	// Optimisation: load stored resource versions to skip unchanged series enrichment
	LoadSeriesVersions(ctx context.Context) (map[string]int, error)

	// Read operations (used by HTTP handlers)
	GetLiveSeries(ctx context.Context, cursor string, limit int) ([]domain.Series, string, error)
	GetLiveTeams(ctx context.Context, cursor string, limit int) ([]domain.TeamWithSeries, string, error)
	GetLivePlayers(ctx context.Context, cursor string, limit int) ([]domain.PlayerWithSeries, string, error)
	GetUpcomingSeries(ctx context.Context, cursor string, limit int) ([]domain.Series, string, error)

	// Leader election (advisory lock)
	TryAcquireLeaderLock(ctx context.Context, lockID int64) (bool, error)
	ReleaseLeaderLock(ctx context.Context, lockID int64) error
}

// AbiosGateway is the upstream API port — implemented by the abios HTTP adapter.
type AbiosGateway interface {
	FetchSeries(ctx context.Context, query string, take, skip int) ([]AbiosSeries, error)
	FetchRosters(ctx context.Context, ids []string) ([]AbiosRoster, error)
	FetchTeams(ctx context.Context, ids []string) ([]AbiosTeam, error)
	FetchPlayers(ctx context.Context, ids []string) ([]AbiosPlayer, error)
}

// AbiosSeries is the upstream series data shape returned from the gateway.
type AbiosSeries struct {
	ID              string
	Name            string
	GameName        string
	State           string
	StartedAt       string
	Tier            *int
	BestOf          *int
	ResourceVersion *int
	Teams           []AbiosTeamRef
}

type AbiosTeamRef struct {
	TeamID   string
	RosterID string
	Players  []AbiosPlayerRef
}

type AbiosPlayerRef struct {
	PlayerID string
}

type AbiosRoster struct {
	ID      string
	TeamID  string
	Players []AbiosPlayerRef
}

type AbiosTeam struct {
	ID           string
	Name         string
	Abbreviation string
}

type AbiosPlayer struct {
	ID        string
	Nickname  string
	FirstName string
	LastName  string
	Role      string
}

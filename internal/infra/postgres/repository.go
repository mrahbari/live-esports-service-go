package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/abioscase/live-esports-go/internal/domain"
)

// Repository implements port.SeriesRepository using pgx/v5.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// ─── Write operations ────────────────────────────────────────────────────────

func (r *Repository) UpsertSeries(ctx context.Context, s domain.Series) error {
	const q = `
		INSERT INTO live_series (id, name, game_name, state, started_at, tier, best_of, team_count, resource_version, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (id) DO UPDATE SET
			name             = EXCLUDED.name,
			game_name        = EXCLUDED.game_name,
			state            = EXCLUDED.state,
			started_at       = EXCLUDED.started_at,
			tier             = EXCLUDED.tier,
			best_of          = EXCLUDED.best_of,
			team_count       = EXCLUDED.team_count,
			resource_version = COALESCE(EXCLUDED.resource_version, live_series.resource_version),
			updated_at       = EXCLUDED.updated_at`

	_, err := r.pool.Exec(ctx, q,
		s.ID, nullableStr(s.Name), nullableStr(s.GameName),
		string(s.State), s.StartedAt, s.Tier, s.BestOf, s.TeamCount,
		s.ResourceVersion, s.UpdatedAt,
	)
	return err
}

func (r *Repository) UpsertTeam(ctx context.Context, t domain.Team, seriesIDs []string) error {
	const q = `
		INSERT INTO live_teams (id, name, abbreviation, player_count, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id) DO UPDATE SET
			name         = EXCLUDED.name,
			abbreviation = EXCLUDED.abbreviation,
			player_count = GREATEST(EXCLUDED.player_count, live_teams.player_count),
			updated_at   = EXCLUDED.updated_at`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err = tx.Exec(ctx, q, t.ID, t.Name, t.Abbreviation, t.PlayerCount, t.UpdatedAt); err != nil {
		return err
	}
	if err = r.linkSeriesToTeamTx(ctx, tx, seriesIDs, t.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) UpsertPlayer(ctx context.Context, p domain.Player, seriesIDs []string) error {
	const q = `
		INSERT INTO live_players (id, nickname, first_name, last_name, role, team_id, team_name, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (id) DO UPDATE SET
			nickname   = EXCLUDED.nickname,
			first_name = EXCLUDED.first_name,
			last_name  = EXCLUDED.last_name,
			role       = EXCLUDED.role,
			team_id    = COALESCE(EXCLUDED.team_id, live_players.team_id),
			team_name  = COALESCE(EXCLUDED.team_name, live_players.team_name),
			updated_at = EXCLUDED.updated_at`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err = tx.Exec(ctx, q,
		p.ID, nullableStr(p.Nickname), nullableStr(p.FirstName), nullableStr(p.LastName),
		nullableStr(p.Role), nullableStr(p.TeamID), nullableStr(p.TeamName), p.UpdatedAt,
	); err != nil {
		return err
	}
	if err = r.linkSeriesToPlayerTx(ctx, tx, seriesIDs, p.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) LinkSeriesToTeam(ctx context.Context, seriesID, teamID string) error {
	const q = `INSERT INTO series_teams (series_id, team_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	_, err := r.pool.Exec(ctx, q, seriesID, teamID)
	return err
}

func (r *Repository) LinkSeriesToPlayer(ctx context.Context, seriesID, playerID string) error {
	const q = `INSERT INTO series_players (series_id, player_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	_, err := r.pool.Exec(ctx, q, seriesID, playerID)
	return err
}

func (r *Repository) linkSeriesToTeamTx(ctx context.Context, tx pgx.Tx, seriesIDs []string, teamID string) error {
	for _, sid := range seriesIDs {
		const q = `INSERT INTO series_teams (series_id, team_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
		if _, err := tx.Exec(ctx, q, sid, teamID); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) linkSeriesToPlayerTx(ctx context.Context, tx pgx.Tx, seriesIDs []string, playerID string) error {
	for _, sid := range seriesIDs {
		const q = `INSERT INTO series_players (series_id, player_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
		if _, err := tx.Exec(ctx, q, sid, playerID); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) MarkSeriesEnded(ctx context.Context, lifecycle domain.Lifecycle, threshold time.Time) (int, error) {
	const q = `
		UPDATE live_series SET state = 'ended', updated_at = NOW()
		WHERE state = $1 AND updated_at < $2`
	tag, err := r.pool.Exec(ctx, q, string(lifecycle), threshold)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func (r *Repository) PruneStale(ctx context.Context, cutoff time.Time) (int, error) {
	// ON DELETE CASCADE handles series_teams and series_players automatically
	const q = `DELETE FROM live_series WHERE updated_at < $1 AND state != 'upcoming'`
	tag, err := r.pool.Exec(ctx, q, cutoff)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func (r *Repository) LoadSeriesVersions(ctx context.Context) (map[string]int, error) {
	const q = `SELECT id, resource_version FROM live_series WHERE resource_version IS NOT NULL`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	m := make(map[string]int)
	for rows.Next() {
		var id string
		var version int
		if err := rows.Scan(&id, &version); err != nil {
			return nil, err
		}
		m[id] = version
	}
	return m, rows.Err()
}

// ─── Read operations ──────────────────────────────────────────────────────────

func (r *Repository) GetLiveSeries(ctx context.Context, cursor string, limit int) ([]domain.Series, string, error) {
	limit = clamp(limit, 1, 200, 50)

	var rows pgx.Rows
	var err error

	if cursor == "" {
		const q = `
			SELECT id, COALESCE(name,''), COALESCE(game_name,''), state, started_at, tier, best_of, team_count
			FROM live_series WHERE state = ANY($1)
			ORDER BY id ASC LIMIT $2`
		rows, err = r.pool.Query(ctx, q, liveStates(), limit+1)
	} else {
		const q = `
			SELECT id, COALESCE(name,''), COALESCE(game_name,''), state, started_at, tier, best_of, team_count
			FROM live_series WHERE state = ANY($1) AND id > $2
			ORDER BY id ASC LIMIT $3`
		rows, err = r.pool.Query(ctx, q, liveStates(), cursor, limit+1)
	}

	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	series := make([]domain.Series, 0, limit)
	for rows.Next() {
		var s domain.Series
		var state string
		if err := rows.Scan(&s.ID, &s.Name, &s.GameName, &state,
			&s.StartedAt, &s.Tier, &s.BestOf, &s.TeamCount); err != nil {
			return nil, "", err
		}
		s.State = domain.Lifecycle(state)
		series = append(series, s)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}

	return paginate(series, limit)
}

func (r *Repository) GetLiveTeams(ctx context.Context, cursor string, limit int) ([]domain.TeamWithSeries, string, error) {
	limit = clamp(limit, 1, 200, 50)

	// Join via junction tables — no array overlap needed
	var rows pgx.Rows
	var err error

	if cursor == "" {
		const q = `
			SELECT lt.id, COALESCE(lt.name,''), COALESCE(lt.abbreviation,''), lt.player_count,
			       array_agg(DISTINCT st.series_id) AS series_ids
			FROM live_teams lt
			JOIN series_teams st ON st.team_id = lt.id
			JOIN live_series  ls ON ls.id = st.series_id AND ls.state = ANY($1)
			GROUP BY lt.id, lt.name, lt.abbreviation, lt.player_count
			ORDER BY lt.id ASC LIMIT $2`
		rows, err = r.pool.Query(ctx, q, liveStates(), limit+1)
	} else {
		const q = `
			SELECT lt.id, COALESCE(lt.name,''), COALESCE(lt.abbreviation,''), lt.player_count,
			       array_agg(DISTINCT st.series_id) AS series_ids
			FROM live_teams lt
			JOIN series_teams st ON st.team_id = lt.id
			JOIN live_series  ls ON ls.id = st.series_id AND ls.state = ANY($1)
			WHERE lt.id > $2
			GROUP BY lt.id, lt.name, lt.abbreviation, lt.player_count
			ORDER BY lt.id ASC LIMIT $3`
		rows, err = r.pool.Query(ctx, q, liveStates(), cursor, limit+1)
	}

	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	teams := make([]domain.TeamWithSeries, 0, limit)
	for rows.Next() {
		var t domain.TeamWithSeries
		if err := rows.Scan(&t.ID, &t.Name, &t.Abbreviation, &t.PlayerCount, &t.SeriesIDs); err != nil {
			return nil, "", err
		}
		teams = append(teams, t)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}

	return paginateTeams(teams, limit)
}

func (r *Repository) GetLivePlayers(ctx context.Context, cursor string, limit int) ([]domain.PlayerWithSeries, string, error) {
	limit = clamp(limit, 1, 200, 50)

	var rows pgx.Rows
	var err error

	if cursor == "" {
		const q = `
			SELECT lp.id, COALESCE(lp.nickname,''), COALESCE(lp.first_name,''), COALESCE(lp.last_name,''), COALESCE(lp.role,''),
			       COALESCE(lp.team_id,''), COALESCE(lp.team_name,''), array_agg(DISTINCT sp.series_id) AS series_ids
			FROM live_players lp
			JOIN series_players sp ON sp.player_id = lp.id
			JOIN live_series    ls ON ls.id = sp.series_id AND ls.state = ANY($1)
			GROUP BY lp.id, lp.nickname, lp.first_name, lp.last_name, lp.role, lp.team_id, lp.team_name
			ORDER BY lp.id ASC LIMIT $2`
		rows, err = r.pool.Query(ctx, q, liveStates(), limit+1)
	} else {
		const q = `
			SELECT lp.id, COALESCE(lp.nickname,''), COALESCE(lp.first_name,''), COALESCE(lp.last_name,''), COALESCE(lp.role,''),
			       COALESCE(lp.team_id,''), COALESCE(lp.team_name,''), array_agg(DISTINCT sp.series_id) AS series_ids
			FROM live_players lp
			JOIN series_players sp ON sp.player_id = lp.id
			JOIN live_series    ls ON ls.id = sp.series_id AND ls.state = ANY($1)
			WHERE lp.id > $2
			GROUP BY lp.id, lp.nickname, lp.first_name, lp.last_name, lp.role, lp.team_id, lp.team_name
			ORDER BY lp.id ASC LIMIT $3`
		rows, err = r.pool.Query(ctx, q, liveStates(), cursor, limit+1)
	}

	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	players := make([]domain.PlayerWithSeries, 0, limit)
	for rows.Next() {
		var p domain.PlayerWithSeries
		if err := rows.Scan(&p.ID, &p.Nickname, &p.FirstName, &p.LastName, &p.Role,
			&p.TeamID, &p.TeamName, &p.SeriesIDs); err != nil {
			return nil, "", err
		}
		players = append(players, p)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}

	return paginatePlayers(players, limit)
}

func (r *Repository) GetUpcomingSeries(ctx context.Context, cursor string, limit int) ([]domain.Series, string, error) {
	limit = clamp(limit, 1, 200, 50)

	var rows pgx.Rows
	var err error

	if cursor == "" {
		const q = `
			SELECT id, COALESCE(name,''), COALESCE(game_name,''), state, started_at, tier, best_of, team_count
			FROM live_series WHERE state = 'upcoming'
			ORDER BY id ASC LIMIT $1`
		rows, err = r.pool.Query(ctx, q, limit+1)
	} else {
		const q = `
			SELECT id, COALESCE(name,''), COALESCE(game_name,''), state, started_at, tier, best_of, team_count
			FROM live_series WHERE state = 'upcoming' AND id > $1
			ORDER BY id ASC LIMIT $2`
		rows, err = r.pool.Query(ctx, q, cursor, limit+1)
	}

	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	series := make([]domain.Series, 0, limit)
	for rows.Next() {
		var s domain.Series
		var state string
		if err := rows.Scan(&s.ID, &s.Name, &s.GameName, &state,
			&s.StartedAt, &s.Tier, &s.BestOf, &s.TeamCount); err != nil {
			return nil, "", err
		}
		s.State = domain.Lifecycle(state)
		series = append(series, s)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}

	return paginate(series, limit)
}

// ─── Leader election ──────────────────────────────────────────────────────────

func (r *Repository) TryAcquireLeaderLock(ctx context.Context, lockID int64) (bool, error) {
	var acquired bool
	err := r.pool.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockID).Scan(&acquired)
	return acquired, err
}

func (r *Repository) ReleaseLeaderLock(ctx context.Context, lockID int64) error {
	_, err := r.pool.Exec(ctx, `SELECT pg_advisory_unlock($1)`, lockID)
	return err
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func liveStates() []string {
	return []string{string(domain.LifecycleLive), string(domain.LifecycleOngoing)}
}

func clamp(v, min, max, def int) int {
	if v <= 0 {
		return def
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func nullableStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func paginate(items []domain.Series, limit int) ([]domain.Series, string, error) {
	if len(items) > limit {
		page := items[:limit]
		return page, page[len(page)-1].ID, nil
	}
	return items, "", nil
}

func paginateTeams(items []domain.TeamWithSeries, limit int) ([]domain.TeamWithSeries, string, error) {
	if len(items) > limit {
		page := items[:limit]
		return page, page[len(page)-1].ID, nil
	}
	return items, "", nil
}

func paginatePlayers(items []domain.PlayerWithSeries, limit int) ([]domain.PlayerWithSeries, string, error) {
	if len(items) > limit {
		page := items[:limit]
		return page, page[len(page)-1].ID, nil
	}
	return items, "", nil
}

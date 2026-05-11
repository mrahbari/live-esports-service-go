-- Live esports service schema — Go implementation (V2 polling, junction-table design)

CREATE TABLE IF NOT EXISTS live_series (
    id               TEXT        PRIMARY KEY,
    name             TEXT,
    game_name        TEXT,
    state            TEXT        NOT NULL DEFAULT 'unknown',
    started_at       TIMESTAMPTZ,
    tier             INT,
    best_of          INT,
    team_count       INT         NOT NULL DEFAULT 0,
    resource_version INT,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- For cursor-based pagination by state
CREATE INDEX IF NOT EXISTS idx_series_state_id   ON live_series (state, id);
-- For staleness pruning
CREATE INDEX IF NOT EXISTS idx_series_updated_at ON live_series (updated_at);
-- For upcoming window queries
CREATE INDEX IF NOT EXISTS idx_series_upcoming_started ON live_series (started_at)
    WHERE state = 'upcoming';

-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS live_teams (
    id           TEXT        PRIMARY KEY,
    name         TEXT        NOT NULL DEFAULT '',
    abbreviation TEXT        NOT NULL DEFAULT '',
    player_count INT         NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_teams_updated_at ON live_teams (updated_at);

-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS live_players (
    id         TEXT        PRIMARY KEY,
    nickname   TEXT,
    first_name TEXT,
    last_name  TEXT,
    role       TEXT,
    team_id    TEXT,
    team_name  TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_players_updated_at ON live_players (updated_at);

-- ─────────────────────────────────────────────────────────────────────────────
-- Junction tables replace TEXT[] arrays.
-- ON DELETE CASCADE ensures series removal cleans up relations automatically.
-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS series_teams (
    series_id TEXT NOT NULL REFERENCES live_series(id) ON DELETE CASCADE,
    team_id   TEXT NOT NULL REFERENCES live_teams(id)  ON DELETE CASCADE,
    PRIMARY KEY (series_id, team_id)
);

-- For join from team side (e.g., "which series does this team participate in?")
CREATE INDEX IF NOT EXISTS idx_series_teams_team ON series_teams (team_id);

-- ─────────────────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS series_players (
    series_id TEXT NOT NULL REFERENCES live_series(id)   ON DELETE CASCADE,
    player_id TEXT NOT NULL REFERENCES live_players(id) ON DELETE CASCADE,
    PRIMARY KEY (series_id, player_id)
);

CREATE INDEX IF NOT EXISTS idx_series_players_player ON series_players (player_id);

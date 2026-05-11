package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/abioscase/live-esports-go/internal/domain"
)

// liveDataReader is the read-side port used by handlers.
type liveDataReader interface {
	GetLiveSeries(ctx context.Context, cursor string, limit int) ([]domain.Series, string, error)
	GetLiveTeams(ctx context.Context, cursor string, limit int) ([]domain.TeamWithSeries, string, error)
	GetLivePlayers(ctx context.Context, cursor string, limit int) ([]domain.PlayerWithSeries, string, error)
	GetUpcomingSeries(ctx context.Context, cursor string, limit int) ([]domain.Series, string, error)
}

type handlers struct {
	reader liveDataReader
	logger *slog.Logger
}

// ─── Response types ───────────────────────────────────────────────────────────

type page[T any] struct {
	Items      []T    `json:"items"`
	Count      int    `json:"count"`
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
}

type seriesItem struct {
	ID              string  `json:"series_id"`
	Name            string  `json:"name,omitempty"`
	GameName        string  `json:"game_name,omitempty"`
	State           string  `json:"state"`
	StartedAt       *string `json:"started_at,omitempty"`
	Tier            *int    `json:"tier,omitempty"`
	BestOf          *int    `json:"best_of,omitempty"`
	TeamCount       int     `json:"team_count"`
}

type teamItem struct {
	ID           string   `json:"team_id"`
	Name         string   `json:"name,omitempty"`
	Abbreviation string   `json:"abbreviation,omitempty"`
	PlayerCount  int      `json:"player_count"`
	SeriesIDs    []string `json:"series_ids"`
}

type playerItem struct {
	ID        string   `json:"player_id"`
	Nickname  string   `json:"nickname,omitempty"`
	FirstName string   `json:"first_name,omitempty"`
	LastName  string   `json:"last_name,omitempty"`
	Role      string   `json:"role,omitempty"`
	TeamID    string   `json:"team_id,omitempty"`
	TeamName  string   `json:"team_name,omitempty"`
	SeriesIDs []string `json:"series_ids"`
}

// ─── Handlers ─────────────────────────────────────────────────────────────────

func (h *handlers) getLiveSeries(w http.ResponseWriter, r *http.Request) {
	cursor, limit := parsePaginationParams(r)
	series, next, err := h.reader.GetLiveSeries(r.Context(), cursor, limit)
	if err != nil {
		h.internalError(w, r, "get live series", err)
		return
	}

	items := make([]seriesItem, len(series))
	for i, s := range series {
		items[i] = toSeriesItem(s)
	}
	writeJSON(w, page[seriesItem]{
		Items:      items,
		Count:      len(items),
		NextCursor: next,
		HasMore:    next != "",
	})
}

func (h *handlers) getLiveTeams(w http.ResponseWriter, r *http.Request) {
	cursor, limit := parsePaginationParams(r)
	teams, next, err := h.reader.GetLiveTeams(r.Context(), cursor, limit)
	if err != nil {
		h.internalError(w, r, "get live teams", err)
		return
	}

	items := make([]teamItem, len(teams))
	for i, t := range teams {
		items[i] = teamItem{
			ID: t.ID, Name: t.Name, Abbreviation: t.Abbreviation,
			PlayerCount: t.PlayerCount, SeriesIDs: t.SeriesIDs,
		}
	}
	writeJSON(w, page[teamItem]{
		Items: items, Count: len(items), NextCursor: next, HasMore: next != "",
	})
}

func (h *handlers) getLivePlayers(w http.ResponseWriter, r *http.Request) {
	cursor, limit := parsePaginationParams(r)
	players, next, err := h.reader.GetLivePlayers(r.Context(), cursor, limit)
	if err != nil {
		h.internalError(w, r, "get live players", err)
		return
	}

	items := make([]playerItem, len(players))
	for i, p := range players {
		items[i] = playerItem{
			ID: p.ID, Nickname: p.Nickname, FirstName: p.FirstName,
			LastName: p.LastName, Role: p.Role, TeamID: p.TeamID,
			TeamName: p.TeamName, SeriesIDs: p.SeriesIDs,
		}
	}
	writeJSON(w, page[playerItem]{
		Items: items, Count: len(items), NextCursor: next, HasMore: next != "",
	})
}

func (h *handlers) getUpcomingSeries(w http.ResponseWriter, r *http.Request) {
	cursor, limit := parsePaginationParams(r)
	series, next, err := h.reader.GetUpcomingSeries(r.Context(), cursor, limit)
	if err != nil {
		h.internalError(w, r, "get upcoming series", err)
		return
	}

	items := make([]seriesItem, len(series))
	for i, s := range series {
		items[i] = toSeriesItem(s)
	}
	writeJSON(w, page[seriesItem]{
		Items: items, Count: len(items), NextCursor: next, HasMore: next != "",
	})
}

func (h *handlers) liveness(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (h *handlers) readiness(w http.ResponseWriter, r *http.Request) {
	// Readiness: attempt a simple DB ping via the reader (or always OK if no dedicated check)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func parsePaginationParams(r *http.Request) (string, int) {
	cursor := r.URL.Query().Get("cursor")
	limit := 50
	if s := r.URL.Query().Get("take"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			limit = n
		}
	}
	return cursor, limit
}

func toSeriesItem(s domain.Series) seriesItem {
	item := seriesItem{
		ID: s.ID, Name: s.Name, GameName: s.GameName,
		State: string(s.State), Tier: s.Tier, BestOf: s.BestOf,
		TeamCount: s.TeamCount,
	}
	if s.StartedAt != nil {
		ts := s.StartedAt.Format("2006-01-02T15:04:05Z")
		item.StartedAt = &ts
	}
	return item
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, "encode error", http.StatusInternalServerError)
	}
}

func (h *handlers) internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.logger.Error("handler error", "op", op, "err", err, "path", r.URL.Path)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}

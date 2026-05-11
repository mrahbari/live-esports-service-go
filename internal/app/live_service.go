package app

import (
	"context"

	"github.com/abioscase/live-esports-go/internal/domain"
	"github.com/abioscase/live-esports-go/internal/port"
)

// LiveService is the read-side application service.
// It delegates directly to the repository — no in-memory cache in V2.
// Add a short-TTL cache here if read traffic is high.
type LiveService struct {
	repo port.SeriesRepository
}

func NewLiveService(repo port.SeriesRepository) *LiveService {
	return &LiveService{repo: repo}
}

func (s *LiveService) GetLiveSeries(ctx context.Context, cursor string, limit int) ([]domain.Series, string, error) {
	return s.repo.GetLiveSeries(ctx, cursor, limit)
}

func (s *LiveService) GetLiveTeams(ctx context.Context, cursor string, limit int) ([]domain.TeamWithSeries, string, error) {
	return s.repo.GetLiveTeams(ctx, cursor, limit)
}

func (s *LiveService) GetLivePlayers(ctx context.Context, cursor string, limit int) ([]domain.PlayerWithSeries, string, error) {
	return s.repo.GetLivePlayers(ctx, cursor, limit)
}

func (s *LiveService) GetUpcomingSeries(ctx context.Context, cursor string, limit int) ([]domain.Series, string, error) {
	return s.repo.GetUpcomingSeries(ctx, cursor, limit)
}

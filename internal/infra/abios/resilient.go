package abios

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/sony/gobreaker"
	"golang.org/x/sync/semaphore"
	"golang.org/x/time/rate"

	"github.com/abioscase/live-esports-go/internal/config"
	"github.com/abioscase/live-esports-go/internal/port"
	"github.com/abioscase/live-esports-go/pkg/retry"
)

// ResilientGateway wraps Client with retry, circuit breaker, and rate limiting.
// It implements port.AbiosGateway.
type ResilientGateway struct {
	client  *Client
	cb      *gobreaker.CircuitBreaker
	limiter *rate.Limiter    // outbound rate limit (token bucket)
	sem     *semaphore.Weighted // concurrent call limit
	retryCfg retry.Config
	logger  *slog.Logger
}

func NewResilientGateway(cfg config.AbiosConfig, logger *slog.Logger, maxConcurrent int64) *ResilientGateway {
	cbSettings := gobreaker.Settings{
		Name:        "abios",
		MaxRequests: 1,
		Interval:    0, // never reset in closed state
		Timeout:     30 * time.Second, // open state duration before transitioning to half-open
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			failureRatio := float64(counts.TotalFailures) / float64(counts.Requests)
			return counts.Requests >= 10 && failureRatio >= 0.5
		},
		OnStateChange: func(name string, from, to gobreaker.State) {
			logger.Warn("circuit breaker state changed",
				"name", name, "from", from.String(), "to", to.String())
		},
	}

	// 30 calls per minute outbound limit (1 token every 2 seconds)
	outboundLimiter := rate.NewLimiter(rate.Every(2*time.Second), 30)

	return &ResilientGateway{
		client:   NewClient(cfg, logger),
		cb:       gobreaker.NewCircuitBreaker(cbSettings),
		limiter:  outboundLimiter,
		sem:      semaphore.NewWeighted(maxConcurrent),
		retryCfg: retry.Config{
			MaxAttempts: cfg.MaxRetries,
			BaseDelay:   cfg.RetryBaseDelay,
			MaxDelay:    10_000_000_000, // 10s in nanoseconds
			Multiplier:  2.0,
			JitterFrac:  0.5,
		},
		logger: logger,
	}
}

func (g *ResilientGateway) FetchSeries(ctx context.Context, query string, take, skip int) ([]port.AbiosSeries, error) {
	var result []port.AbiosSeries
	err := g.execute(ctx, fmt.Sprintf("fetchSeries(skip=%d)", skip), func(ctx context.Context) error {
		var err error
		result, err = g.client.FetchSeries(ctx, query, take, skip)
		return err
	})
	return result, err
}

func (g *ResilientGateway) FetchRosters(ctx context.Context, ids []string) ([]port.AbiosRoster, error) {
	var result []port.AbiosRoster
	err := g.execute(ctx, fmt.Sprintf("fetchRosters(%d ids)", len(ids)), func(ctx context.Context) error {
		var err error
		result, err = g.client.FetchRosters(ctx, ids)
		return err
	})
	return result, err
}

func (g *ResilientGateway) FetchTeams(ctx context.Context, ids []string) ([]port.AbiosTeam, error) {
	var result []port.AbiosTeam
	err := g.execute(ctx, fmt.Sprintf("fetchTeams(%d ids)", len(ids)), func(ctx context.Context) error {
		var err error
		result, err = g.client.FetchTeams(ctx, ids)
		return err
	})
	return result, err
}

func (g *ResilientGateway) FetchPlayers(ctx context.Context, ids []string) ([]port.AbiosPlayer, error) {
	var result []port.AbiosPlayer
	err := g.execute(ctx, fmt.Sprintf("fetchPlayers(%d ids)", len(ids)), func(ctx context.Context) error {
		var err error
		result, err = g.client.FetchPlayers(ctx, ids)
		return err
	})
	return result, err
}

// execute applies: semaphore → rate limiter → circuit breaker → retry → fn
func (g *ResilientGateway) execute(ctx context.Context, op string, fn func(context.Context) error) error {
	// 1. Bounded concurrency
	if err := g.sem.Acquire(ctx, 1); err != nil {
		return fmt.Errorf("semaphore acquire for %s: %w", op, err)
	}
	defer g.sem.Release(1)

	// 2. Outbound rate limit
	if err := g.limiter.Wait(ctx); err != nil {
		return fmt.Errorf("rate limiter for %s: %w", op, err)
	}

	// 3. Circuit breaker + retry
	return retry.Do(ctx, g.retryCfg, func(ctx context.Context) error {
		_, err := g.cb.Execute(func() (any, error) {
			return nil, fn(ctx)
		})
		if err == gobreaker.ErrOpenState || err == gobreaker.ErrTooManyRequests {
			return &retry.Error{Class: retry.NotRetryable, Cause: err}
		}
		return err
	})
}

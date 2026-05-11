package retry

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"time"
)

// Class determines whether and how to retry an error.
type Class int

const (
	Transient    Class = iota // retry with exponential backoff
	RateLimited               // retry after Retry-After duration
	Auth                      // do not retry: 401/403
	NotRetryable              // do not retry: non-retriable 4xx
	Permanent                 // do not retry: config/logic error
)

// Error carries upstream error details plus retry classification.
type Error struct {
	Class      Class
	StatusCode int
	RetryAfter time.Duration
	Cause      error
}

func (e *Error) Error() string {
	return fmt.Sprintf("upstream error (class=%d, status=%d): %v", e.Class, e.StatusCode, e.Cause)
}

func (e *Error) Unwrap() error { return e.Cause }

// Config controls retry behaviour.
type Config struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	Multiplier  float64
	JitterFrac  float64 // fraction of computed delay to add as random jitter [0,1]
}

func DefaultConfig() Config {
	return Config{
		MaxAttempts: 3,
		BaseDelay:   200 * time.Millisecond,
		MaxDelay:    10 * time.Second,
		Multiplier:  2.0,
		JitterFrac:  0.5,
	}
}

// Do executes fn up to cfg.MaxAttempts times, backing off on transient/rate-limited errors.
// Permanent, Auth, and NotRetryable errors return immediately without retrying.
func Do(ctx context.Context, cfg Config, fn func(ctx context.Context) error) error {
	var lastErr error
	for attempt := 0; attempt < cfg.MaxAttempts; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		err := fn(ctx)
		if err == nil {
			return nil
		}
		lastErr = err

		var retryErr *Error
		if !errors.As(err, &retryErr) {
			// Unclassified error: treat as permanent
			return err
		}

		switch retryErr.Class {
		case Auth, NotRetryable, Permanent:
			return err
		case RateLimited:
			delay := retryErr.RetryAfter
			if delay <= 0 {
				delay = cfg.BaseDelay
			}
			if delay > cfg.MaxDelay {
				delay = cfg.MaxDelay
			}
			if err := sleep(ctx, delay); err != nil {
				return err
			}
		case Transient:
			delay := computeDelay(cfg, attempt)
			if err := sleep(ctx, delay); err != nil {
				return err
			}
		}
	}
	return fmt.Errorf("max attempts (%d) exceeded: %w", cfg.MaxAttempts, lastErr)
}

func computeDelay(cfg Config, attempt int) time.Duration {
	exp := math.Pow(cfg.Multiplier, float64(attempt))
	delay := time.Duration(float64(cfg.BaseDelay) * exp)
	if delay > cfg.MaxDelay {
		delay = cfg.MaxDelay
	}
	jitter := time.Duration(rand.Float64() * float64(delay) * cfg.JitterFrac)
	return delay + jitter
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

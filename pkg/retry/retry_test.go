package retry_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abioscase/live-esports-go/pkg/retry"
)

func TestDo_SuccessOnFirstAttempt(t *testing.T) {
	calls := 0
	err := retry.Do(context.Background(), retry.DefaultConfig(), func(_ context.Context) error {
		calls++
		return nil
	})
	if err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
	if calls != 1 {
		t.Errorf("expected 1 call, got %d", calls)
	}
}

func TestDo_RetriesOnTransient(t *testing.T) {
	cfg := retry.Config{MaxAttempts: 3, BaseDelay: 1 * time.Millisecond, MaxDelay: 10 * time.Millisecond, Multiplier: 2, JitterFrac: 0}
	calls := 0
	err := retry.Do(context.Background(), cfg, func(_ context.Context) error {
		calls++
		if calls < 3 {
			return &retry.Error{Class: retry.Transient, Cause: errors.New("transient")}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("expected nil after retries, got %v", err)
	}
	if calls != 3 {
		t.Errorf("expected 3 calls, got %d", calls)
	}
}

func TestDo_NoRetryOnAuth(t *testing.T) {
	calls := 0
	err := retry.Do(context.Background(), retry.DefaultConfig(), func(_ context.Context) error {
		calls++
		return &retry.Error{Class: retry.Auth, Cause: errors.New("unauthorized")}
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if calls != 1 {
		t.Errorf("expected 1 call (no retry on auth), got %d", calls)
	}
}

func TestDo_ExceedsMaxAttempts(t *testing.T) {
	cfg := retry.Config{MaxAttempts: 3, BaseDelay: 1 * time.Millisecond, MaxDelay: 10 * time.Millisecond, Multiplier: 2, JitterFrac: 0}
	calls := 0
	err := retry.Do(context.Background(), cfg, func(_ context.Context) error {
		calls++
		return &retry.Error{Class: retry.Transient, Cause: errors.New("always transient")}
	})
	if err == nil {
		t.Fatal("expected error after max attempts")
	}
	if calls != 3 {
		t.Errorf("expected 3 calls, got %d", calls)
	}
}

func TestDo_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately
	err := retry.Do(ctx, retry.DefaultConfig(), func(_ context.Context) error {
		return &retry.Error{Class: retry.Transient, Cause: errors.New("transient")}
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

func TestDo_RateLimitedWithRetryAfter(t *testing.T) {
	cfg := retry.Config{MaxAttempts: 2, BaseDelay: 1 * time.Millisecond, MaxDelay: 10 * time.Millisecond, Multiplier: 2, JitterFrac: 0}
	calls := 0
	err := retry.Do(context.Background(), cfg, func(_ context.Context) error {
		calls++
		if calls == 1 {
			return &retry.Error{Class: retry.RateLimited, RetryAfter: 1 * time.Millisecond, Cause: errors.New("rate limited")}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("expected success after rate-limit retry, got %v", err)
	}
	if calls != 2 {
		t.Errorf("expected 2 calls, got %d", calls)
	}
}

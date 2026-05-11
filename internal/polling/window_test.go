package polling_test

import (
	"testing"
	"time"

	"github.com/abioscase/live-esports-go/internal/polling"
)

func TestIsLiveSeriesInWindow(t *testing.T) {
	now := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	windowDays := 25

	cases := []struct {
		name      string
		startedAt *time.Time
		want      bool
	}{
		{
			name:      "nil start — always in window",
			startedAt: nil,
			want:      true,
		},
		{
			name:      "started today",
			startedAt: ptr(now),
			want:      true,
		},
		{
			name:      "started 30 days in the past — live series: no upper-bound issue",
			startedAt: ptr(now.AddDate(0, 0, -30)),
			want:      true, // live window only checks upper bound
		},
		{
			name:      "starts 24 days in the future — within upper bound",
			startedAt: ptr(now.AddDate(0, 0, 24)),
			want:      true,
		},
		{
			name:      "starts 26 days in the future — beyond upper bound",
			startedAt: ptr(now.AddDate(0, 0, 26)),
			want:      false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := polling.IsLiveSeriesInWindow(tc.startedAt, now, windowDays)
			if got != tc.want {
				t.Errorf("IsLiveSeriesInWindow() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsUpcomingSeriesInWindow(t *testing.T) {
	now := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	windowDays := 25

	cases := []struct {
		name      string
		startedAt *time.Time
		want      bool
	}{
		{
			name:      "nil start — always in window",
			startedAt: nil,
			want:      true,
		},
		{
			name:      "started today",
			startedAt: ptr(now),
			want:      true,
		},
		{
			name:      "started 26 days ago — beyond lower bound",
			startedAt: ptr(now.AddDate(0, 0, -26)),
			want:      false,
		},
		{
			name:      "started 24 days ago — within lower bound",
			startedAt: ptr(now.AddDate(0, 0, -24)),
			want:      true,
		},
		{
			name:      "starts 24 days in future — within upper bound",
			startedAt: ptr(now.AddDate(0, 0, 24)),
			want:      true,
		},
		{
			name:      "starts 26 days in future — beyond upper bound",
			startedAt: ptr(now.AddDate(0, 0, 26)),
			want:      false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := polling.IsUpcomingSeriesInWindow(tc.startedAt, now, windowDays)
			if got != tc.want {
				t.Errorf("IsUpcomingSeriesInWindow() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestStaleThreshold(t *testing.T) {
	now := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	interval := 15 * time.Second
	cycles := 3
	// expected: 15s × 3 = 45s before now
	want := now.Add(-45 * time.Second)
	got := polling.StaleThreshold(now, interval, cycles)
	if !got.Equal(want) {
		t.Errorf("StaleThreshold() = %v, want %v", got, want)
	}
}

func ptr(t time.Time) *time.Time { return &t }

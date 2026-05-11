package polling

import (
	"time"

	"github.com/abioscase/live-esports-go/internal/domain"
)

// IsLiveSeriesInWindow returns true when the series should be included in the live ingestion set.
// Live series have already started, so only an upper-bound check is applied.
func IsLiveSeriesInWindow(startedAt *time.Time, now time.Time, windowDays int) bool {
	return domain.IsWithinWindowLive(startedAt, now, windowDays)
}

// IsUpcomingSeriesInWindow applies a strict ±windowDays check for upcoming series.
func IsUpcomingSeriesInWindow(startedAt *time.Time, now time.Time, windowDays int) bool {
	return domain.IsWithinWindowStrict(startedAt, now, windowDays)
}

// StaleThreshold returns the time before which a series with the given lifecycle is considered stale.
func StaleThreshold(now time.Time, pollInterval time.Duration, thresholdCycles int) time.Time {
	return now.Add(-pollInterval * time.Duration(thresholdCycles))
}

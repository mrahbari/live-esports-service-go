package domain

import "time"

type Lifecycle string

const (
	LifecycleLive     Lifecycle = "live"
	LifecycleOngoing  Lifecycle = "ongoing"
	LifecycleUpcoming Lifecycle = "upcoming"
	LifecycleEnded    Lifecycle = "ended"
)

func (l Lifecycle) IsLive() bool {
	return l == LifecycleLive || l == LifecycleOngoing
}

// LiveLifecycles returns the set of states considered "live" for API queries.
var LiveLifecycles = []Lifecycle{LifecycleLive, LifecycleOngoing}

type Series struct {
	ID              string
	Name            string
	GameName        string
	State           Lifecycle
	StartedAt       *time.Time
	Tier            *int
	BestOf          *int
	TeamCount       int
	ResourceVersion *int
	UpdatedAt       time.Time
}

type SeriesWithRelations struct {
	Series
	TeamIDs   []string
	PlayerIDs []string
}

// IsWithinWindowLive is a lenient check (only upper bound) for live series.
// Live series have already started, so a lower-bound check is irrelevant.
func IsWithinWindowLive(startedAt *time.Time, now time.Time, windowDays int) bool {
	if startedAt == nil {
		return true
	}
	upper := now.AddDate(0, 0, windowDays)
	return !startedAt.After(upper)
}

// IsWithinWindowStrict enforces both lower and upper bounds, used for upcoming series.
func IsWithinWindowStrict(startedAt *time.Time, now time.Time, windowDays int) bool {
	if startedAt == nil {
		return true
	}
	lower := now.AddDate(0, 0, -windowDays)
	upper := now.AddDate(0, 0, windowDays)
	return !startedAt.Before(lower) && !startedAt.After(upper)
}

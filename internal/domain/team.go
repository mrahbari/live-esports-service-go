package domain

import "time"

type Team struct {
	ID          string
	Name        string
	Abbreviation string
	PlayerCount int
	UpdatedAt   time.Time
}

type TeamWithSeries struct {
	Team
	SeriesIDs []string
}

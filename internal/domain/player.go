package domain

import "time"

type Player struct {
	ID        string
	Nickname  string
	FirstName string
	LastName  string
	Role      string
	TeamID    string
	TeamName  string
	UpdatedAt time.Time
}

type PlayerWithSeries struct {
	Player
	SeriesIDs []string
}

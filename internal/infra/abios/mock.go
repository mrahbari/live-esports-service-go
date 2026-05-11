package abios

import (
	"context"

	"github.com/abioscase/live-esports-go/internal/port"
)

// MockGateway implements port.AbiosGateway with static fixture data.
// Used when ABIOS_MOCK_ENABLED=true so the service can run without a real API key.
type MockGateway struct{}

func NewMockGateway() *MockGateway { return &MockGateway{} }

func (m *MockGateway) FetchSeries(_ context.Context, _ string, take, skip int) ([]port.AbiosSeries, error) {
	all := []port.AbiosSeries{
		{
			ID: "1001", Name: "ESL Pro League Season 20", GameName: "CS2",
			State: "live", StartedAt: "2026-05-01T10:00:00Z",
			Tier: intPtr(1), BestOf: intPtr(3),
			ResourceVersion: intPtr(1),
			Teams: []port.AbiosTeamRef{
				{TeamID: "t1", RosterID: "r1", Players: []port.AbiosPlayerRef{{PlayerID: "p1"}, {PlayerID: "p2"}}},
				{TeamID: "t2", RosterID: "r2", Players: []port.AbiosPlayerRef{{PlayerID: "p3"}, {PlayerID: "p4"}}},
			},
		},
		{
			ID: "1002", Name: "BLAST Premier Spring 2026", GameName: "CS2",
			State: "ongoing", StartedAt: "2026-04-20T12:00:00Z",
			Tier: intPtr(1), BestOf: intPtr(1),
			ResourceVersion: intPtr(2),
			Teams: []port.AbiosTeamRef{
				{TeamID: "t3", RosterID: "r3", Players: []port.AbiosPlayerRef{{PlayerID: "p5"}}},
			},
		},
		{
			ID: "1003", Name: "IEM Cologne 2026", GameName: "CS2",
			State: "upcoming", StartedAt: "2026-06-15T09:00:00Z",
			Tier: intPtr(1), BestOf: intPtr(3),
			ResourceVersion: intPtr(1),
		},
	}
	if skip >= len(all) {
		return nil, nil
	}
	end := skip + take
	if end > len(all) {
		end = len(all)
	}
	return all[skip:end], nil
}

func (m *MockGateway) FetchRosters(_ context.Context, ids []string) ([]port.AbiosRoster, error) {
	db := map[string]port.AbiosRoster{
		"r1": {ID: "r1", TeamID: "t1", Players: []port.AbiosPlayerRef{{PlayerID: "p1"}, {PlayerID: "p2"}}},
		"r2": {ID: "r2", TeamID: "t2", Players: []port.AbiosPlayerRef{{PlayerID: "p3"}, {PlayerID: "p4"}}},
		"r3": {ID: "r3", TeamID: "t3", Players: []port.AbiosPlayerRef{{PlayerID: "p5"}}},
	}
	var out []port.AbiosRoster
	for _, id := range ids {
		if r, ok := db[id]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *MockGateway) FetchTeams(_ context.Context, ids []string) ([]port.AbiosTeam, error) {
	db := map[string]port.AbiosTeam{
		"t1": {ID: "t1", Name: "Team Vitality", Abbreviation: "VIT"},
		"t2": {ID: "t2", Name: "Natus Vincere", Abbreviation: "NAVI"},
		"t3": {ID: "t3", Name: "FaZe Clan", Abbreviation: "FaZe"},
	}
	var out []port.AbiosTeam
	for _, id := range ids {
		if t, ok := db[id]; ok {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *MockGateway) FetchPlayers(_ context.Context, ids []string) ([]port.AbiosPlayer, error) {
	db := map[string]port.AbiosPlayer{
		"p1": {ID: "p1", Nickname: "ZywOo", FirstName: "Mathieu", LastName: "Herbaut", Role: "rifler"},
		"p2": {ID: "p2", Nickname: "apEX", FirstName: "Dan", LastName: "Madesclaire", Role: "igl"},
		"p3": {ID: "p3", Nickname: "s1mple", FirstName: "Oleksandr", LastName: "Kostyliev", Role: "awper"},
		"p4": {ID: "p4", Nickname: "electronic", FirstName: "Denis", LastName: "Sharipov", Role: "rifler"},
		"p5": {ID: "p5", Nickname: "karrigan", FirstName: "Finn", LastName: "Andersen", Role: "igl"},
	}
	var out []port.AbiosPlayer
	for _, id := range ids {
		if p, ok := db[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func intPtr(v int) *int { return &v }

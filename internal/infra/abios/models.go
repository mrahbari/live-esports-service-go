package abios

import "strings"

// Raw JSON response shapes from the Abios Atlas API.
// These are kept isolated from domain types — conversion happens in client.go.

// FlexID unmarshals both JSON string ("123") and JSON number (123) as a string.
type FlexID string

func (f *FlexID) UnmarshalJSON(data []byte) error {
	*f = FlexID(strings.Trim(string(data), "\""))
	return nil
}

// SeriesNode matches the Atlas API v3 /series response.
// The API returns a raw JSON array — NOT a {"data":[...]} wrapper.
type SeriesNode struct {
	ID              FlexID            `json:"id"`
	Title           string            `json:"title"`
	Game            *GameNode         `json:"game"`
	Lifecycle       string            `json:"lifecycle"`
	Start           string            `json:"start"`
	Tier            *int              `json:"tier"`
	BestOf          *int              `json:"best_of"`
	ResourceVersion *int              `json:"resource_version"`
	Participants    []ParticipantNode `json:"participants"`
}

type GameNode struct {
	ID FlexID `json:"id"`
}

type ParticipantNode struct {
	Seed   int       `json:"seed"`
	Roster RosterRef `json:"roster"`
}

type RosterRef struct {
	ID FlexID `json:"id"`
}

// RosterDetailNode, TeamDetailNode, PlayerDetailNode are used for batch fetches.
// Those endpoints also return raw JSON arrays.

type RosterDetailNode struct {
	ID     FlexID      `json:"id"`
	Team   *TeamNode   `json:"team"`
	LineUp *LineupNode `json:"line_up"`
}

type TeamNode struct {
	ID           FlexID  `json:"id"`
	Name         *string `json:"name"`
	Abbreviation *string `json:"abbreviation"`
}

type LineupNode struct {
	Players []PlayerRef `json:"players"`
}

// PlayerRef: roster's line_up.players entries are {"id": N} — ID only, no nested player object.
type PlayerRef struct {
	ID FlexID `json:"id"`
}

type TeamDetailNode struct {
	ID           FlexID  `json:"id"`
	Name         *string `json:"name"`
	Abbreviation *string `json:"abbreviation"`
}

type PlayerDetailNode struct {
	ID        FlexID    `json:"id"`
	Nick      *string   `json:"nick_name"` // Atlas API field is nick_name, not nick
	FirstName *string   `json:"first_name"`
	LastName  *string   `json:"last_name"`
	Role      *RoleNode `json:"role"` // Atlas API returns {"id": N}, not a string
}

// RoleNode holds a player role by numeric ID.
type RoleNode struct {
	ID int `json:"id"`
}

// playerRoles maps Abios role IDs to display strings.
var playerRoles = map[int]string{
	1: "rifler",
	2: "awper",
	3: "lurker",
	4: "igl",
	5: "support",
	6: "entry",
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// gameNames maps Abios numeric game IDs to display names.
var gameNames = map[string]string{
	"1":  "Dota 2",
	"2":  "CS2",
	"3":  "League of Legends",
	"5":  "StarCraft II",
	"6":  "Hearthstone",
	"14": "Overwatch",
	"20": "Valorant",
	"22": "PUBG",
	"25": "Rainbow Six Siege",
	"29": "Rocket League",
}

package abios

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/abioscase/live-esports-go/internal/config"
	"github.com/abioscase/live-esports-go/internal/port"
	"github.com/abioscase/live-esports-go/pkg/retry"
)

// Client is the raw HTTP client for the Abios Atlas API.
// Resilience (retry, circuit breaker) is applied in resilient.go.
type Client struct {
	cfg    config.AbiosConfig
	http   *http.Client
	logger *slog.Logger
}

func NewClient(cfg config.AbiosConfig, logger *slog.Logger) *Client {
	transport := &http.Transport{
		MaxIdleConns:        20,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
	}
	return &Client{
		cfg:    cfg,
		logger: logger,
		http: &http.Client{
			Transport: transport,
			Timeout:   cfg.ReadTimeout + cfg.ConnectTimeout,
		},
	}
}

func (c *Client) FetchSeries(ctx context.Context, query string, take, skip int) ([]port.AbiosSeries, error) {
	u, _ := url.Parse(c.cfg.BaseURL + c.cfg.SeriesPath)
	q := u.Query()
	appendQueryString(q, query)
	q.Set("take", strconv.Itoa(take))
	q.Set("skip", strconv.Itoa(skip))
	u.RawQuery = q.Encode()

	body, err := c.doGet(ctx, u.String())
	if err != nil {
		return nil, err
	}
	if c.cfg.LogUpstreamPayload {
		c.logger.Debug("abios raw response", "url", u.String(), "body", string(body))
	}

	// Atlas API returns a raw JSON array, not a {"data":[...]} wrapper.
	var nodes []SeriesNode
	if err := json.Unmarshal(body, &nodes); err != nil {
		return nil, &retry.Error{Class: retry.Transient, Cause: fmt.Errorf("parse series response: %w", err)}
	}
	return convertSeries(nodes), nil
}

func (c *Client) FetchRosters(ctx context.Context, ids []string) ([]port.AbiosRoster, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rawURL := buildBatchURL(c.cfg.BaseURL, c.cfg.RostersPath,
		"include=team&include=line_up.players.player", ids)
	body, err := c.doGet(ctx, rawURL)
	if err != nil {
		return nil, err
	}

	var nodes []RosterDetailNode
	if err := json.Unmarshal(body, &nodes); err != nil {
		return nil, &retry.Error{Class: retry.Transient, Cause: fmt.Errorf("parse rosters: %w", err)}
	}
	return convertRosters(nodes), nil
}

func (c *Client) FetchTeams(ctx context.Context, ids []string) ([]port.AbiosTeam, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rawURL := buildBatchURL(c.cfg.BaseURL, c.cfg.TeamsPath, "", ids)
	body, err := c.doGet(ctx, rawURL)
	if err != nil {
		return nil, err
	}

	var nodes []TeamDetailNode
	if err := json.Unmarshal(body, &nodes); err != nil {
		return nil, &retry.Error{Class: retry.Transient, Cause: fmt.Errorf("parse teams: %w", err)}
	}
	return convertTeams(nodes), nil
}

func (c *Client) FetchPlayers(ctx context.Context, ids []string) ([]port.AbiosPlayer, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rawURL := buildBatchURL(c.cfg.BaseURL, c.cfg.PlayersPath, "", ids)
	body, err := c.doGet(ctx, rawURL)
	if err != nil {
		return nil, err
	}

	var nodes []PlayerDetailNode
	if err := json.Unmarshal(body, &nodes); err != nil {
		return nil, &retry.Error{Class: retry.Transient, Cause: fmt.Errorf("parse players: %w", err)}
	}
	return convertPlayers(nodes), nil
}

func (c *Client) doGet(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, &retry.Error{Class: retry.Permanent, Cause: err}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "live-esports-go/1.0")
	c.setAuth(req)

	c.logger.Info("abios upstream request", "url", rawURL)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &retry.Error{Class: retry.Transient, Cause: err}
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 10<<20)) // 10MB limit

	switch {
	case resp.StatusCode == http.StatusOK:
		return body, nil
	case resp.StatusCode == http.StatusTooManyRequests:
		retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
		return nil, &retry.Error{
			Class: retry.RateLimited, StatusCode: 429, RetryAfter: retryAfter,
			Cause: fmt.Errorf("rate limited by Abios"),
		}
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, &retry.Error{
			Class: retry.Auth, StatusCode: resp.StatusCode,
			Cause: fmt.Errorf("auth error: %d", resp.StatusCode),
		}
	case resp.StatusCode >= 500:
		return nil, &retry.Error{
			Class: retry.Transient, StatusCode: resp.StatusCode,
			Cause: fmt.Errorf("server error: %d", resp.StatusCode),
		}
	case resp.StatusCode >= 400:
		return nil, &retry.Error{
			Class: retry.NotRetryable, StatusCode: resp.StatusCode,
			Cause: fmt.Errorf("client error: %d body=%s", resp.StatusCode, truncate(body, 200)),
		}
	}
	return body, nil
}

func (c *Client) setAuth(req *http.Request) {
	if c.cfg.APIKey == "" {
		return
	}
	value := strings.ReplaceAll(c.cfg.AuthHeaderFormat, "{token}", c.cfg.APIKey)
	req.Header.Set(c.cfg.AuthHeaderName, value)
}

func buildBatchURL(baseURL, path, extraQuery string, ids []string) string {
	// Abios filter: id<={id1,id2,...}
	filter := "filter=id%3C%3D%7B" + strings.Join(ids, "%2C") + "%7D"
	var buf bytes.Buffer
	buf.WriteString(baseURL)
	buf.WriteString(path)
	buf.WriteByte('?')
	buf.WriteString(filter)
	buf.WriteString("&take=")
	buf.WriteString(strconv.Itoa(len(ids)))
	if extraQuery != "" {
		buf.WriteByte('&')
		buf.WriteString(extraQuery)
	}
	return buf.String()
}

func appendQueryString(q url.Values, raw string) {
	for _, part := range strings.Split(raw, "&") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			q.Add(kv[0], kv[1])
		}
	}
}

func parseRetryAfter(header string) time.Duration {
	if header == "" {
		return 0
	}
	if secs, err := strconv.Atoi(header); err == nil {
		return time.Duration(secs) * time.Second
	}
	return 0
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}

// --- Conversion helpers ---

func convertSeries(nodes []SeriesNode) []port.AbiosSeries {
	out := make([]port.AbiosSeries, 0, len(nodes))
	for _, n := range nodes {
		if n.ID == "" {
			continue
		}
		s := port.AbiosSeries{
			ID:              string(n.ID),
			Name:            n.Title,
			State:           n.Lifecycle,
			StartedAt:       n.Start,
			Tier:            n.Tier,
			BestOf:          n.BestOf,
			ResourceVersion: n.ResourceVersion,
		}
		if n.Game != nil {
			s.GameName = gameNames[string(n.Game.ID)]
		}
		for _, p := range n.Participants {
			rosterID := string(p.Roster.ID)
			if rosterID != "" {
				s.Teams = append(s.Teams, port.AbiosTeamRef{RosterID: rosterID})
			}
		}
		out = append(out, s)
	}
	return out
}

func convertRosters(nodes []RosterDetailNode) []port.AbiosRoster {
	out := make([]port.AbiosRoster, 0, len(nodes))
	for _, n := range nodes {
		r := port.AbiosRoster{ID: string(n.ID)}
		if n.Team != nil {
			r.TeamID = string(n.Team.ID)
		}
		if n.LineUp != nil {
			for _, p := range n.LineUp.Players {
				if p.ID != "" {
					r.Players = append(r.Players, port.AbiosPlayerRef{PlayerID: string(p.ID)})
				}
			}
		}
		out = append(out, r)
	}
	return out
}

func convertTeams(nodes []TeamDetailNode) []port.AbiosTeam {
	out := make([]port.AbiosTeam, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, port.AbiosTeam{
			ID:           string(n.ID),
			Name:         derefStr(n.Name),
			Abbreviation: derefStr(n.Abbreviation),
		})
	}
	return out
}

func convertPlayers(nodes []PlayerDetailNode) []port.AbiosPlayer {
	out := make([]port.AbiosPlayer, 0, len(nodes))
	for _, n := range nodes {
		role := ""
		if n.Role != nil {
			role = playerRoles[n.Role.ID]
		}
		out = append(out, port.AbiosPlayer{
			ID:        string(n.ID),
			Nickname:  derefStr(n.Nick),
			FirstName: derefStr(n.FirstName),
			LastName:  derefStr(n.LastName),
			Role:      role,
		})
	}
	return out
}

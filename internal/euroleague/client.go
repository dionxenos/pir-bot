// Package euroleague reads schedules and box scores from the public EuroLeague API.
package euroleague

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"
)

const defaultBaseURL = "https://api-live.euroleague.net/v2/competitions/E"

type Team struct {
	Code string
	Name string
}

type Game struct {
	Code   int
	Round  int
	Date   time.Time
	Played bool
	Home   Team
	Away   Team
}

// Appearance is one player's line in one game. Players who did not play are omitted.
type Appearance struct {
	PlayerCode string
	PlayerName string
	Position   string
	Home       bool
	Seconds    int
	PIR        int
}

// Client sends one request at a time and is not safe for concurrent use.
type Client struct {
	baseURL  string
	http     *http.Client
	backoff  time.Duration
	interval time.Duration
	last     time.Time
}

func New() *Client {
	return &Client{
		baseURL: defaultBaseURL,
		http:    &http.Client{Timeout: 30 * time.Second},
		backoff: time.Second,
		// The API blocks callers for minutes after a burst of about 60 requests.
		interval: 1100 * time.Millisecond,
	}
}

type clubJSON struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	AbbreviatedName string `json:"abbreviatedName"`
}

func (c clubJSON) team() Team {
	name := c.AbbreviatedName
	if name == "" {
		name = c.Name
	}
	return Team{Code: c.Code, Name: name}
}

// Games returns the whole season schedule, played or not.
func (c *Client) Games(ctx context.Context, season string) ([]Game, error) {
	var body struct {
		Data []struct {
			GameCode int       `json:"gameCode"`
			Round    int       `json:"round"`
			Played   bool      `json:"played"`
			UTCDate  time.Time `json:"utcDate"`
			Local    struct {
				Club clubJSON `json:"club"`
			} `json:"local"`
			Road struct {
				Club clubJSON `json:"club"`
			} `json:"road"`
		} `json:"data"`
		Total int `json:"total"`
	}
	if err := c.get(ctx, fmt.Sprintf("/seasons/%s/games?limit=1000", season), &body); err != nil {
		return nil, fmt.Errorf("fetch schedule: %w", err)
	}
	if body.Total > len(body.Data) {
		return nil, fmt.Errorf("fetch schedule: got %d of %d games", len(body.Data), body.Total)
	}
	games := make([]Game, 0, len(body.Data))
	for _, g := range body.Data {
		games = append(games, Game{
			Code: g.GameCode, Round: g.Round, Date: g.UTCDate, Played: g.Played,
			Home: g.Local.Club.team(), Away: g.Road.Club.team(),
		})
	}
	return games, nil
}

type sideJSON struct {
	Players []struct {
		Player struct {
			Person struct {
				Code string `json:"code"`
				Name string `json:"name"`
			} `json:"person"`
			PositionName string `json:"positionName"`
		} `json:"player"`
		Stats struct {
			TimePlayed float64 `json:"timePlayed"`
			Valuation  float64 `json:"valuation"`
		} `json:"stats"`
	} `json:"players"`
}

// Appearances returns everyone who played in a game.
func (c *Client) Appearances(ctx context.Context, season string, gameCode int) ([]Appearance, error) {
	var body struct {
		Local sideJSON `json:"local"`
		Road  sideJSON `json:"road"`
	}
	if err := c.get(ctx, fmt.Sprintf("/seasons/%s/games/%d/stats", season, gameCode), &body); err != nil {
		return nil, fmt.Errorf("fetch game %d: %w", gameCode, err)
	}
	var out []Appearance
	for _, side := range []struct {
		data sideJSON
		home bool
	}{{body.Local, true}, {body.Road, false}} {
		played := 0
		for _, p := range side.data.Players {
			if p.Stats.TimePlayed <= 0 {
				continue
			}
			played++
			switch p.Player.PositionName {
			case "Guard", "Forward", "Center":
			default:
				return nil, fmt.Errorf("game %d: %s has unknown position %q", gameCode, p.Player.Person.Name, p.Player.PositionName)
			}
			out = append(out, Appearance{
				PlayerCode: p.Player.Person.Code, PlayerName: p.Player.Person.Name,
				Position: p.Player.PositionName, Home: side.home,
				Seconds: int(p.Stats.TimePlayed), PIR: int(p.Stats.Valuation),
			})
		}
		// A game can be marked as played before its box score is published.
		if played < 5 {
			return nil, fmt.Errorf("game %d: box score is not complete yet", gameCode)
		}
	}
	return out, nil
}

var errPermanent = errors.New("request rejected")

// rateLimited carries how long the server asked us to wait.
type rateLimited struct{ wait time.Duration }

func (e rateLimited) Error() string { return "rate limited by the EuroLeague API" }

const maxWait = 10 * time.Minute

func (c *Client) get(ctx context.Context, path string, into any) error {
	const attempts = 4
	var err error
	for i := range attempts {
		if i > 0 {
			wait := c.backoff << (i - 1)
			var limited rateLimited
			if errors.As(err, &limited) && limited.wait > wait {
				if limited.wait > maxWait {
					return fmt.Errorf("%w: asked to wait %s", err, limited.wait)
				}
				wait = limited.wait
				fmt.Fprintf(os.Stderr, "The EuroLeague API asked us to slow down; continuing in %s.\n", wait)
			}
			if err := sleep(ctx, wait); err != nil {
				return err
			}
		}
		if err := sleep(ctx, time.Until(c.last.Add(c.interval))); err != nil {
			return err
		}
		c.last = time.Now()
		if err = c.getOnce(ctx, path, into); err == nil || errors.Is(err, errPermanent) {
			return err
		}
	}
	return fmt.Errorf("after %d attempts: %w", attempts, err)
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func (c *Client) getOnce(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK:
		return json.NewDecoder(resp.Body).Decode(into)
	case resp.StatusCode == http.StatusTooManyRequests:
		seconds, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return rateLimited{time.Duration(seconds) * time.Second}
	case resp.StatusCode >= 500:
		return fmt.Errorf("server returned %s", resp.Status)
	default:
		return fmt.Errorf("%w: %s", errPermanent, resp.Status)
	}
}

package analysis

import (
	"math"
	"testing"
)

func app(game int, player string, home bool, minutes, pir int) Appearance {
	return Appearance{Game: game, Player: player, Position: "Guard", DefendingTeam: "MAD",
		DefendingHome: home, Seconds: minutes * 60, PIR: pir}
}

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestAnalyse(t *testing.T) {
	apps := []Appearance{
		app(1, "a", true, 20, 20), // baseline (8+10+12)/3 = 10, swing +10
		app(2, "a", false, 20, 8), // baseline 14, swing -6
		app(3, "a", false, 20, 10),
		app(4, "a", false, 20, 12),
		app(1, "b", true, 20, 4),   // no other games: allowed only
		app(1, "c", true, 4, -100), // too short: ignored
		app(5, "c", true, 4, -100), // too short, but the game still counts
	}
	res := Analyse(apps, Options{MinSeconds: 300, MinOtherGames: 3})

	home := res.Cell("MAD", true, "Guard")
	near(t, "home allowed", home.Allowed.Value(), 12)
	near(t, "home swing", home.Swing.Value(), 10)
	if home.Allowed.N != 2 || home.Swing.N != 1 {
		t.Errorf("home counts = %d, %d; want 2, 1", home.Allowed.N, home.Swing.N)
	}
	away := res.Cell("MAD", false, "Guard")
	near(t, "away allowed", away.Allowed.Value(), 10)
	near(t, "away swing", away.Swing.Value(), (-6-10.0/3-2.0/3)/3)
	near(t, "league average", res.LeagueAverage["Guard"].Value(), 54.0/5)
	if h, a := res.Games("MAD", true), res.Games("MAD", false); h != 2 || a != 3 {
		t.Errorf("games = %d home, %d away; want 2, 3", h, a)
	}
	if c := res.Cell("MAD", true, "Center"); c.Allowed.N != 0 {
		t.Errorf("empty cell has %d appearances", c.Allowed.N)
	}
}

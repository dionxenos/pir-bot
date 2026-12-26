// Package analysis computes PIR Allowed and PIR Swing. Terms are defined in GLOSSARY.md.
package analysis

// Positions in display order.
var Positions = []string{"Guard", "Forward", "Center"}

type Team struct {
	Code string
	Name string
}

// Appearance is one player's game against a defending team.
type Appearance struct {
	Game          int
	Player        string
	Position      string
	DefendingTeam string
	DefendingHome bool
	Seconds       int
	PIR           int
}

type Options struct {
	MinSeconds    int // shorter appearances are ignored everywhere
	MinOtherGames int // other games a player needs before they count towards the swing
}

// Mean is an average that remembers how many values it covers.
type Mean struct {
	sum float64
	N   int
}

func (m *Mean) add(v float64) { m.sum += v; m.N++ }

// Value is only meaningful when N > 0.
func (m Mean) Value() float64 { return m.sum / float64(m.N) }

type Cell struct {
	Allowed Mean // PIR of opposing players
	Swing   Mean // PIR of opposing players minus their own baseline
}

type key struct {
	team     string
	home     bool
	position string
}

type Result struct {
	LeagueAverage map[string]Mean // by position
	cells         map[key]Cell
	games         map[key]map[int]bool
}

func (r Result) Cell(team string, home bool, position string) Cell {
	return r.cells[key{team, home, position}]
}

// Games counts the games a team has played at a venue.
func (r Result) Games(team string, home bool) int {
	return len(r.games[key{team: team, home: home}])
}

func Analyse(apps []Appearance, opt Options) Result {
	res := Result{
		LeagueAverage: map[string]Mean{},
		cells:         map[key]Cell{},
		games:         map[key]map[int]bool{},
	}
	totals := map[string]Mean{}
	for _, a := range apps {
		k := key{team: a.DefendingTeam, home: a.DefendingHome}
		if res.games[k] == nil {
			res.games[k] = map[int]bool{}
		}
		res.games[k][a.Game] = true

		if a.Seconds < opt.MinSeconds {
			continue
		}
		t := totals[a.Player]
		t.add(float64(a.PIR))
		totals[a.Player] = t
		l := res.LeagueAverage[a.Position]
		l.add(float64(a.PIR))
		res.LeagueAverage[a.Position] = l
	}
	for _, a := range apps {
		if a.Seconds < opt.MinSeconds {
			continue
		}
		k := key{a.DefendingTeam, a.DefendingHome, a.Position}
		c := res.cells[k]
		pir := float64(a.PIR)
		c.Allowed.add(pir)
		// The baseline leaves out this game, so a big night does not raise its own expectation.
		t := totals[a.Player]
		if others := t.N - 1; others > 0 && others >= opt.MinOtherGames {
			c.Swing.add(pir - (t.sum-pir)/float64(others))
		}
		res.cells[k] = c
	}
	return res
}

package report

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"

	"pir_bot/internal/analysis"
)

func TestWrite(t *testing.T) {
	// Player x faces MAD at MAD's home, and BAR away from BAR's home.
	apps := []analysis.Appearance{
		{Game: 1, Player: "x", Position: "Guard", DefendingTeam: "MAD", DefendingHome: true, Seconds: 1200, PIR: 14},
		{Game: 2, Player: "x", Position: "Guard", DefendingTeam: "BAR", DefendingHome: false, Seconds: 1200, PIR: 8},
	}
	res := analysis.Analyse(apps, analysis.Options{MinSeconds: 300, MinOtherGames: 1})
	teams := []analysis.Team{{Code: "BAR", Name: "Barcelona"}, {Code: "MAD", Name: "Madrid"}}
	path := filepath.Join(t.TempDir(), "r.xlsx")
	if err := Write(path, teams, res, Info{Season: "E2026", Round: 2, Loaded: 2, Played: 2, MinMinutes: 5}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got := f.GetSheetList(); len(got) != 2 || got[0] != "Home" || got[1] != "Away" {
		t.Fatalf("sheets = %v", got)
	}
	for _, c := range []struct{ sheet, cell, want string }{
		{"Home", "A7", "Madrid"}, {"Home", "B7", "1"},
		{"Home", "C7", "14.0"}, {"Home", "D7", "+3.0"}, {"Home", "E7", "+6.0"}, {"Home", "F7", "1"},
		{"Home", "C6", ""}, // Barcelona has no home data
		{"Away", "C6", "8.0"}, {"Away", "D6", "-3.0"}, {"Away", "E6", "-6.0"},
	} {
		if got, _ := f.GetCellValue(c.sheet, c.cell); got != c.want {
			t.Errorf("%s!%s = %q, want %q", c.sheet, c.cell, got, c.want)
		}
	}
	formats, err := f.GetConditionalFormats("Home")
	if err != nil {
		t.Fatal(err)
	}
	swing := formats["D6:E7"]
	if len(swing) != 1 || swing[0].MidValue != "0.0000" || "#"+swing[0].MinColor != red || "#"+swing[0].MaxColor != green {
		t.Errorf("swing color scale = %+v", swing)
	}
}

// Package report writes the analysis to a styled Excel workbook.
package report

import (
	"fmt"
	"math"

	"github.com/xuri/excelize/v2"

	"pir_bot/internal/analysis"
)

const (
	groupRow  = 4
	headerRow = 5
	firstRow  = 6
	leadCols  = 2 // team, games
	groupCols = 4 // columns per position

	// colorLimit is the distance from zero, in PIR, at which red and green reach full strength.
	// It is fixed so that a shade means the same thing on both sheets and in every report.
	colorLimit = 4.0

	red, white, green = "#E5534B", "#FFFFFF", "#3FA45B"
	navy, slate, pale = "#1F2A44", "#44546A", "#D9DEE7"
)

type Info struct {
	Season     string
	Round      int
	Loaded     int
	Played     int
	MinMinutes int
}

// Write saves a workbook with one sheet per venue of the defending team.
func Write(path string, teams []analysis.Team, res analysis.Result, info Info) error {
	f := excelize.NewFile()
	defer f.Close()
	st, err := newStyles(f)
	if err != nil {
		return err
	}
	for _, s := range []struct {
		name string
		home bool
	}{{"Home", true}, {"Away", false}} {
		if _, err := f.NewSheet(s.name); err != nil {
			return err
		}
		if err := writeSheet(f, st, s.name, s.home, teams, res, info); err != nil {
			return fmt.Errorf("%s sheet: %w", s.name, err)
		}
	}
	if err := f.DeleteSheet("Sheet1"); err != nil {
		return err
	}
	f.SetActiveSheet(0)
	return f.SaveAs(path)
}

type styles struct{ title, note, group, header, team, count, pir, signed int }

func newStyles(f *excelize.File) (styles, error) {
	var s styles
	center := &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}
	bottom := []excelize.Border{{Type: "bottom", Color: pale, Style: 1}}
	fill := func(c string) excelize.Fill {
		return excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{c}}
	}
	plain, signed := "0.0", "+0.0;-0.0;0.0"
	for _, d := range []struct {
		id    *int
		style excelize.Style
	}{
		{&s.title, excelize.Style{Font: &excelize.Font{Bold: true, Size: 16, Color: navy}}},
		{&s.note, excelize.Style{Font: &excelize.Font{Size: 10, Color: "#666666"}}},
		{&s.group, excelize.Style{Font: &excelize.Font{Bold: true, Size: 12, Color: white}, Fill: fill(navy), Alignment: center}},
		{&s.header, excelize.Style{Font: &excelize.Font{Bold: true, Size: 10, Color: white}, Fill: fill(slate), Alignment: center}},
		{&s.team, excelize.Style{Font: &excelize.Font{Bold: true}, Border: bottom}},
		{&s.count, excelize.Style{Font: &excelize.Font{Color: "#7F7F7F"}, Alignment: center, Border: bottom}},
		{&s.pir, excelize.Style{CustomNumFmt: &plain, Alignment: center, Border: bottom}},
		{&s.signed, excelize.Style{CustomNumFmt: &signed, Alignment: center, Border: bottom}},
	} {
		id, err := f.NewStyle(&d.style)
		if err != nil {
			return s, err
		}
		*d.id = id
	}
	return s, nil
}

func writeSheet(f *excelize.File, st styles, sheet string, home bool, teams []analysis.Team, res analysis.Result, info Info) error {
	w := &writer{f: f, sheet: sheet}
	lastRow := firstRow + len(teams) - 1
	lastCol := leadCols + groupCols*len(analysis.Positions)

	where := "at home"
	if !home {
		where = "away"
	}
	w.set(1, 1, "PIR allowed when the team plays "+where, st.title)
	loaded := fmt.Sprintf("%s, through round %d. %d games. Appearances under %d minutes are left out.",
		info.Season, info.Round, info.Loaded, info.MinMinutes)
	if info.Loaded < info.Played {
		loaded = fmt.Sprintf("INCOMPLETE: only %d of %d games are loaded. Run again to fetch the rest. ", info.Loaded, info.Played) + loaded
	}
	w.set(1, 2, loaded, st.note)
	w.set(1, 3, "Green: opposing players do better than usual against this team. Red: worse than usual. Stronger color means further from zero.", st.note)

	w.set(1, groupRow, "", st.group)
	w.set(2, groupRow, "", st.group)
	w.set(1, headerRow, "Team", st.header)
	w.set(2, headerRow, "Games", st.header)
	for r, t := range teams {
		w.set(1, firstRow+r, t.Name, st.team)
		w.set(2, firstRow+r, res.Games(t.Code, home), st.count)
	}

	for i, pos := range analysis.Positions {
		col := leadCols + 1 + i*groupCols
		avg := res.LeagueAverage[pos]
		title := pos + "s"
		if avg.N > 0 {
			title = fmt.Sprintf("%ss (league average %.1f)", pos, avg.Value())
		}
		for c := range groupCols {
			w.set(col+c, groupRow, "", st.group)
		}
		w.set(col, groupRow, title, st.group)
		w.do(func() error { return f.MergeCell(sheet, cell(col, groupRow), cell(col+groupCols-1, groupRow)) })
		for c, h := range []string{"PIR allowed", "vs league average", "Swing vs own average", "Appearances"} {
			w.set(col+c, headerRow, h, st.header)
		}

		for r, t := range teams {
			row := firstRow + r
			c := res.Cell(t.Code, home, pos)
			var allowed, diff, swing any // left blank when there is no data
			if c.Allowed.N > 0 {
				allowed, diff = c.Allowed.Value(), tenths(c.Allowed.Value()-avg.Value())
			}
			if c.Swing.N > 0 {
				swing = tenths(c.Swing.Value())
			}
			w.set(col, row, allowed, st.pir)
			w.set(col+1, row, diff, st.signed)
			w.set(col+2, row, swing, st.signed)
			w.set(col+3, row, c.Allowed.N, st.count)
		}
		if len(teams) > 0 && avg.N > 0 {
			// PIR allowed is never near zero, so its neutral point is the league average.
			w.colorScale(col, col, firstRow, lastRow, avg.Value())
			w.colorScale(col+1, col+2, firstRow, lastRow, 0)
		}
	}

	w.do(func() error { return f.SetColWidth(sheet, "A", "A", 20) })
	w.do(func() error { return f.SetColWidth(sheet, "B", "B", 9) })
	w.do(func() error { return f.SetColWidth(sheet, colName(leadCols+1), colName(lastCol), 13) })
	w.do(func() error { return f.SetRowHeight(sheet, 1, 24) })
	w.do(func() error { return f.SetRowHeight(sheet, groupRow, 22) })
	w.do(func() error { return f.SetRowHeight(sheet, headerRow, 34) })
	w.do(func() error {
		return f.AutoFilter(sheet, cell(1, headerRow)+":"+cell(lastCol, max(lastRow, headerRow)), nil)
	})
	w.do(func() error {
		return f.SetPanes(sheet, &excelize.Panes{Freeze: true, XSplit: 1, YSplit: headerRow,
			TopLeftCell: cell(2, firstRow), ActivePane: "bottomRight"})
	})
	w.do(func() error {
		off := false
		return f.SetSheetView(sheet, 0, &excelize.ViewOptions{ShowGridLines: &off})
	})
	w.do(func() error {
		landscape, one, any := "landscape", 1, 0
		if err := f.SetPageLayout(sheet, &excelize.PageLayoutOptions{Orientation: &landscape, FitToWidth: &one, FitToHeight: &any}); err != nil {
			return err
		}
		fit := true
		return f.SetSheetProps(sheet, &excelize.SheetPropsOptions{FitToPage: &fit})
	})
	return w.err
}

// writer keeps the first error so layout code can stay linear.
type writer struct {
	f     *excelize.File
	sheet string
	err   error
}

func (w *writer) do(fn func() error) {
	if w.err == nil {
		w.err = fn()
	}
}

func (w *writer) set(col, row int, value any, style int) {
	at := cell(col, row)
	w.do(func() error { return w.f.SetCellValue(w.sheet, at, value) })
	w.do(func() error { return w.f.SetCellStyle(w.sheet, at, at, style) })
}

func (w *writer) colorScale(col1, col2, row1, row2 int, mid float64) {
	num := func(v float64) string { return fmt.Sprintf("%.4f", v) }
	w.do(func() error {
		return w.f.SetConditionalFormat(w.sheet, cell(col1, row1)+":"+cell(col2, row2), []excelize.ConditionalFormatOptions{{
			Type: "3_color_scale", Criteria: "=",
			MinType: "num", MidType: "num", MaxType: "num",
			MinValue: num(mid - colorLimit), MidValue: num(mid), MaxValue: num(mid + colorLimit),
			MinColor: red, MidColor: white, MaxColor: green,
		}})
	})
}

// tenths rounds to the precision shown, so that a tiny negative reads 0.0 and not -0.0.
func tenths(v float64) float64 { return math.Round(v*10)/10 + 0 }

func colName(col int) string {
	name, _ := excelize.ColumnNumberToName(col)
	return name
}

func cell(col, row int) string { return fmt.Sprintf("%s%d", colName(col), row) }

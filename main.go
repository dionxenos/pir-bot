// Command pir_bot loads new EuroLeague games into Postgres and writes an Excel
// report of the PIR each team allows by position, split by venue.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/joho/godotenv"

	"pir_bot/internal/analysis"
	"pir_bot/internal/euroleague"
	"pir_bot/internal/report"
	"pir_bot/internal/store"
)

const minOtherGames = 3

func main() {
	season := flag.String("season", currentSeason(time.Now()), "season code, e.g. E2026 for 2026-27")
	minMinutes := flag.Int("min-minutes", 5, "ignore appearances shorter than this")
	reload := flag.Bool("reload", false, "download every played game again, in case stats were corrected")
	outDir := flag.String("out", "output", "folder for the Excel file")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *season, *minMinutes, *reload, *outDir); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// currentSeason names a season after the year it starts in; seasons turn over in July.
func currentSeason(now time.Time) string {
	year := now.Year()
	if now.Month() < time.July {
		year--
	}
	return fmt.Sprintf("E%d", year)
}

func run(ctx context.Context, season string, minMinutes int, reload bool, outDir string) error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read .env: %w", err)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set; copy .env.example to .env and fill it in")
	}
	db, err := store.Open(ctx, url)
	if err != nil {
		return err
	}
	defer db.Close(context.Background())

	api := euroleague.New()
	games, err := api.Games(ctx, season)
	if err != nil {
		return err
	}
	loaded, err := db.LoadedGames(ctx, season)
	if err != nil {
		return err
	}

	var pending []euroleague.Game
	played := 0
	for _, g := range games {
		if !g.Played {
			continue
		}
		played++
		if reload || !loaded[g.Code] {
			pending = append(pending, g)
		}
	}
	if played == 0 {
		return fmt.Errorf("no games have been played in season %s", season)
	}

	failed := 0
	if len(pending) == 0 {
		fmt.Printf("No new games: all %d are already loaded.\n", played)
	} else {
		fmt.Printf("Loading %d of %d played games...\n", len(pending), played)
		if failed, err = load(ctx, api, db, season, pending); err != nil {
			return err
		}
	}

	if loaded, err = db.LoadedGames(ctx, season); err != nil {
		return err
	}
	info := report.Info{Season: season, Played: played, MinMinutes: minMinutes}
	for _, g := range games {
		if g.Played && loaded[g.Code] {
			info.Loaded++
			info.Round = max(info.Round, g.Round)
		}
	}
	if info.Loaded == 0 {
		return errors.New("no games could be loaded")
	}

	teams, apps, err := db.Season(ctx, season)
	if err != nil {
		return err
	}
	res := analysis.Analyse(apps, analysis.Options{MinSeconds: minMinutes * 60, MinOtherGames: minOtherGames})
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(outDir, fmt.Sprintf("pir_%s_%s.xlsx", season, time.Now().Format("2006-01-02")))
	if err := report.Write(path, teams, res, info); err != nil {
		return fmt.Errorf("write %s (is it open in Excel?): %w", path, err)
	}
	fmt.Println("Report written to", path)
	if failed > 0 {
		return fmt.Errorf("%d games failed to load, so the report is missing the newest data; run again to retry them", failed)
	}
	return nil
}

// load downloads and saves games one by one, so an interrupted load resumes
// where it stopped. A game that cannot be downloaded is reported and skipped;
// a database error stops the load.
func load(ctx context.Context, api *euroleague.Client, db *store.Store, season string, games []euroleague.Game) (failed int, err error) {
	for i, g := range games {
		apps, err := api.Appearances(ctx, season, g.Code)
		if ctx.Err() != nil {
			return failed, errors.New("interrupted; run again to load the remaining games")
		}
		if err != nil {
			failed++
			fmt.Fprintln(os.Stderr, "skipped:", err)
			continue
		}
		if err := db.SaveGame(ctx, season, g, apps); err != nil {
			return failed, err
		}
		if done := i + 1; done%25 == 0 {
			fmt.Printf("  %d/%d\n", done, len(games))
		}
	}
	return failed, nil
}

// Package store keeps loaded games in Postgres.
package store

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"pir_bot/internal/analysis"
	"pir_bot/internal/euroleague"
)

//go:embed schema.sql
var schema string

type Store struct{ conn *pgx.Conn }

// Open connects, creating the database and its tables on first use.
func Open(ctx context.Context, url string) (*Store, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, errors.New("DATABASE_URL is not a valid Postgres connection string")
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "3D000" { // database does not exist
		if err = createDatabase(ctx, cfg); err != nil {
			return nil, fmt.Errorf("create database %q: %w", cfg.Database, err)
		}
		conn, err = pgx.ConnectConfig(ctx, cfg)
	}
	if err != nil {
		return nil, fmt.Errorf("connect to Postgres: %w", err)
	}
	if _, err := conn.Exec(ctx, schema); err != nil {
		conn.Close(ctx)
		return nil, fmt.Errorf("create tables: %w", err)
	}
	return &Store{conn}, nil
}

func createDatabase(ctx context.Context, cfg *pgx.ConnConfig) error {
	admin := cfg.Copy()
	admin.Database = "postgres"
	conn, err := pgx.ConnectConfig(ctx, admin)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{cfg.Database}.Sanitize())
	return err
}

func (s *Store) Close(ctx context.Context) error { return s.conn.Close(ctx) }

// LoadedGames returns the codes of the games already stored.
func (s *Store) LoadedGames(ctx context.Context, season string) (map[int]bool, error) {
	rows, _ := s.conn.Query(ctx, `SELECT code FROM games WHERE season = $1`, season)
	codes, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		return nil, fmt.Errorf("read loaded games: %w", err)
	}
	loaded := make(map[int]bool, len(codes))
	for _, c := range codes {
		loaded[c] = true
	}
	return loaded, nil
}

// SaveGame stores a game and its appearances, replacing any earlier copy.
// It is all or nothing, so an interrupted load never leaves half a game behind.
func (s *Store) SaveGame(ctx context.Context, season string, g euroleague.Game, apps []euroleague.Appearance) error {
	err := pgx.BeginFunc(ctx, s.conn, func(tx pgx.Tx) error {
		b := &pgx.Batch{}
		for _, t := range []euroleague.Team{g.Home, g.Away} {
			b.Queue(`INSERT INTO teams (season, code, name) VALUES ($1, $2, $3)
				ON CONFLICT (season, code) DO UPDATE SET name = EXCLUDED.name`, season, t.Code, t.Name)
		}
		b.Queue(`DELETE FROM games WHERE season = $1 AND code = $2`, season, g.Code)
		b.Queue(`INSERT INTO games (season, code, round, played_at, home_team, away_team)
			VALUES ($1, $2, $3, $4, $5, $6)`, season, g.Code, g.Round, g.Date, g.Home.Code, g.Away.Code)
		for _, a := range apps {
			b.Queue(`INSERT INTO players (season, code, name, position) VALUES ($1, $2, $3, $4)
				ON CONFLICT (season, code) DO UPDATE SET name = EXCLUDED.name, position = EXCLUDED.position`,
				season, a.PlayerCode, a.PlayerName, a.Position)
			b.Queue(`INSERT INTO appearances (season, game, player, is_home, seconds, pir)
				VALUES ($1, $2, $3, $4, $5, $6)`, season, g.Code, a.PlayerCode, a.Home, a.Seconds, a.PIR)
		}
		return tx.SendBatch(ctx, b).Close()
	})
	if err != nil {
		return fmt.Errorf("save game %d: %w", g.Code, err)
	}
	return nil
}

// Season returns every stored team and appearance.
func (s *Store) Season(ctx context.Context, season string) ([]analysis.Team, []analysis.Appearance, error) {
	rows, _ := s.conn.Query(ctx, `SELECT code, name FROM teams WHERE season = $1 ORDER BY name`, season)
	teams, err := pgx.CollectRows(rows, pgx.RowToStructByPos[analysis.Team])
	if err != nil {
		return nil, nil, fmt.Errorf("read teams: %w", err)
	}
	// The defending team is the one the player faced; it is home when the player is away.
	rows, _ = s.conn.Query(ctx, `
		SELECT a.game, a.player, p.position,
		       CASE WHEN a.is_home THEN g.away_team ELSE g.home_team END,
		       NOT a.is_home, a.seconds, a.pir
		FROM appearances a
		JOIN games g   ON (g.season, g.code) = (a.season, a.game)
		JOIN players p ON (p.season, p.code) = (a.season, a.player)
		WHERE a.season = $1`, season)
	apps, err := pgx.CollectRows(rows, pgx.RowToStructByPos[analysis.Appearance])
	if err != nil {
		return nil, nil, fmt.Errorf("read appearances: %w", err)
	}
	return teams, apps, nil
}

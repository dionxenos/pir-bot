CREATE TABLE IF NOT EXISTS teams (
    season text NOT NULL,
    code   text NOT NULL,
    name   text NOT NULL,
    PRIMARY KEY (season, code)
);

CREATE TABLE IF NOT EXISTS players (
    season   text NOT NULL,
    code     text NOT NULL,
    name     text NOT NULL,
    position text NOT NULL CHECK (position IN ('Guard', 'Forward', 'Center')),
    PRIMARY KEY (season, code)
);

-- A row here means the game's appearances are fully loaded.
CREATE TABLE IF NOT EXISTS games (
    season    text        NOT NULL,
    code      int         NOT NULL,
    round     int         NOT NULL,
    played_at timestamptz NOT NULL,
    home_team text        NOT NULL,
    away_team text        NOT NULL,
    loaded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (season, code),
    FOREIGN KEY (season, home_team) REFERENCES teams (season, code),
    FOREIGN KEY (season, away_team) REFERENCES teams (season, code)
);

CREATE TABLE IF NOT EXISTS appearances (
    season  text    NOT NULL,
    game    int     NOT NULL,
    player  text    NOT NULL,
    is_home boolean NOT NULL,
    seconds int     NOT NULL,
    pir     int     NOT NULL,
    PRIMARY KEY (season, game, player),
    FOREIGN KEY (season, game) REFERENCES games (season, code) ON DELETE CASCADE,
    FOREIGN KEY (season, player) REFERENCES players (season, code)
);

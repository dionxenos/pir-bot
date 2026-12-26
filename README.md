# PIR Bot

Loads EuroLeague box scores into Postgres and writes an Excel report of the PIR
each team allows to guards, forwards and centers. The **Home** sheet covers games
the team hosts, and the **Away** sheet covers its road games. Terms are defined in
[GLOSSARY.md](GLOSSARY.md).

## Setup

You need Go 1.26.5 or newer and a running Postgres. Copy `.env.example` to `.env` and put in your
password. The database and tables are created on the first run.

## Use

    go run .

Each run checks the schedule and downloads only the played games that are not in
the database yet. The first run takes a few minutes, because the EuroLeague API
blocks callers that send requests too quickly. The report goes to
`output/pir_<season>_<date>.xlsx`.

| Option | Default | Meaning |
|---|---|---|
| `-season` | current season | For example `E2025` for 2025-26 |
| `-min-minutes` | 5 | Ignore appearances shorter than this |
| `-reload` | off | Download every game again, in case stats were corrected |
| `-out` | `output` | Folder for the report |

## Reading the report

For each position:

- **PIR allowed**: average PIR per opposing player.
- **vs league average**: PIR allowed minus the average for that position across the league.
- **Swing vs own average**: how far opposing players finish above or below their own
  average in their other games. A player needs at least 3 other games to count.
- **Appearances**: how many player games the averages cover. Trust small numbers less.

Green means players do better than usual against that team, and red means worse. The
color reaches full strength 4 PIR away from zero. For "PIR allowed", which is never
near zero, it is measured from the league average.

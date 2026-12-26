# PIR Bot

Measures how much PIR each EuroLeague team gives up to opposing guards, forwards and centers, split by venue.

## Language

**PIR**:
The official EuroLeague performance index rating a player earned in one game.
_Avoid_: Valuation, fantasy score, fantasy points

**Position**:
One of Guard, Forward or Center, as registered by EuroLeague.
_Avoid_: Role

**Defending Team**:
The team whose opponents' PIR is being measured.
_Avoid_: Opponent, team against

**PIR Allowed**:
The average PIR per opposing player of a given Position against a Defending Team.
_Avoid_: PIR given up, PIR conceded

**Player Baseline**:
A player's own average PIR, used as the expectation for that player in a game.
_Avoid_: Average, expected PIR

**PIR Swing**:
How far opposing players finish above or below their Player Baseline against a Defending Team; positive means the team gives PIR up.
_Avoid_: Variance, gain/loss, delta

**League Average**:
The average PIR per player of a given Position across all teams.
_Avoid_: Position average

**Home / Away**:
The venue from the Defending Team's point of view, so Home means the Defending Team is the host.

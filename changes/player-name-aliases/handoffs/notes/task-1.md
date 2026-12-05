# Task 1: Parse nflverse player name fields

## Done

- Extended `nflverse.Player` in `internal/ingest/nflverse/players.go` with `FirstName`, `CommonFirstName`,
  `FootballName`, and `LastName`.
- Updated `parsePlayers` to use `parseCSVWithOptional` and `optionalCell` for `first_name`, `common_first_name`,
  `football_name`, and `last_name`.
- Added assertions in `TestPlayersParsesSavedFixture` verifying `Chig Okonkwo` (`00-0037809`) parses `Chigoziem`,
  `Chig`, `Chigoziem`, and `Okonkwo` from `testdata/players.csv`.
- Added `TestPlayersWithoutOptionalNameColumns` in `internal/ingest/nflverse/nflverse_test.go` to verify backward
  compatibility when the optional columns are absent.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`nflverse.Player` now exposes `FirstName`, `CommonFirstName`, `FootballName`, and `LastName` for alias generation in
`internal/refresh/nflverse.go`.

## Commit

feat(nflverse): parse optional player name fields

Sportsbooks sometimes list players under their legal or football first name while ESPN rosters use their common name.
Parsing nflverse's optional name columns from players.csv surfaces those variants for downstream alias matching without
breaking minimal CSV fixtures.

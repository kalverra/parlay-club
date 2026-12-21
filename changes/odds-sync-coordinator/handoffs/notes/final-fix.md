## Commit

fix(oddsync): enforce prefill kickoff guard and align docs

Add the started-game immutability check to `PrefillGameProps`, delegate `replay.BuildMatchGames` to `oddsync.MatchGames`, and move the 550-row chunking test into `internal/oddsync` so it guards `Coordinator.writeOdds` and `Coordinator.writeOddsProps` directly. Update `docs/concepts/data-refresh.md` and the `internal/refresh` package comment to reflect `internal/oddsync` ownership and current method names.

## Done

- Added `DeriveScoreboard` in `internal/sandbox/derive.go` to derive `morning`, `early-loss`, and `all-clear` ESPN scoreboards deterministically from a captured final scoreboard JSON while returning a byte-identical clone for `sunday-complete`.
- Preserved top-level provider metadata, teams, venues, broadcasts, and JSON number formatting via `json.Decoder.UseNumber()`.
- Derived `early-loss` Q3 live scores and truncated `linescores` from periods 1–3, and cleared `winner` flags and `linescores` on scheduled or in-progress games.
- Added unit tests in `internal/sandbox/derive_test.go` covering `sunday-complete` byte identity, `morning` / `early-loss` / `all-clear` status transitions through `espn.Client.Scoreboard`, linescore-derived live scores, determinism, and invalid input handling.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`DeriveScoreboard` classifies `early-loss` and `all-clear` events relative to the supplied `clock` (`kickoff.After(clock)` is scheduled; for `early-loss`, `clock.Sub(kickoff) < 4h` is live at Q3 and older games stay final), so `AllClearTime()` for the real captured week should be set after Sunday Night Football's kickoff and before Monday Night Football's kickoff.

## Commit

refactor(record): deepen season loading into service

Move Record Book season loading, Pick-Em user batching, replay grade lookups, slump nudges, and Process vs. Outcome classification out of web handlers into `record.Service` so handlers only format view models. Share one sole-killer rule between leaderboard stats and member bet history, and replace the duplicated graded-slip translator in `home.go` with `record.BuildFromGradedSlips`.

## Verification

- `TestResearchBetAndPreviewExactLineAltsAndMultiTDs` did not reproduce after re-running; it passed 10/10 under `go test -race -count=10`, passed standalone with `-race -count=1`, and passed inside a full uncached `go test -race -count=1 ./internal/web/...` run (`ok github.com/kalverra/parlay-club/internal/web 11.020s`). The failing package was unrelated to this change's files.
- `good-vibes verify --exec -- go test -race ./...` exited 0 (all packages passed).
- Boundary check `rg "ReplayCache\.GetOrCompute|toRecordSlipsAndLegs|buildRecordBook|soleKillerLeg" internal/web/` returned no matches.
- Confirmed `internal/web/home.go` delegates to `record.BuildFromGradedSlips` and `docs/concepts/record-book.md` and `docs/reference/routes.md` reflect `record.Service`.
- No code files were modified in this turn.

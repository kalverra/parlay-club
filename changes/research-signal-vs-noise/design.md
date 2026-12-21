# Design: Signal vs. Noise context in bet research

## Key decisions

- **Approach:** Add one pure helper `lineContextSignalVsNoise` in `internal/web/research.go` that reads the
  already-loaded `analyzer.PlayerStats.EWMA` (`PlayerEWMAUsage`, populated from `nflverse_player_weeks`) and emits a
  neutral **Signal vs. noise** `LineContextView` row inside `buildBetLineStory`, shared automatically by
  `GET /research/bet/preview` and `GET /research/bet`. Ruled out adding pick-board pills, explorer badges, new SQLite
  queries, or grading modifiers.
- **Touches:** `internal/web/research.go` (and its unit/handler tests) plus `docs/concepts/slips.md` and
  `docs/concepts/analyzer.md`. Must not touch pick-board rows, explorer cards, **Price tag**, **Parlay grade**, SQLite
  schema, or `nflverse` ingest.
- **Done when:** Player prop previews and `/research/bet` pages with 3+ `nflverse` weeks display a neutral
  **Signal vs. noise** driver comparing recent actual production to expected opportunity (plus `CPOE` on QB passing
  props), while unsupported markets and missing-data players omit the row cleanly.

## Context

`internal/analyzer/signals.go` already computes recency-weighted `PlayerEWMAUsage` fields from `nflverse_player_weeks`
(`PassYds`, `RushYds`, `RecYds`, `Receptions`, `PassTDs`, `RushTDs`, `RecTDs`, `ExpPassYds`, `ExpRushYds`, `ExpRecYds`,
`ExpReceptions`, `ExpPassTDs`, `ExpRushTDs`, `ExpRecTDs`, `CPOE`, and `GamesPlayed`) and attaches `EWMA` onto
`analyzer.PlayerStats`.

In `internal/web/research.go`, `resolveBetContext` loads `analyzer.PlayerStats` and passes `signals` directly into
`buildBetLineStory`, which feeds both `GET /research/bet/preview` and `GET /research/bet`. Today `buildBetLineStory`
only reads `signals.Usage` (snaps, target share, carries) and ignores `signals.EWMA` completely.

### Before

```mermaid
flowchart LR
  Stats["analyzer.PlayerStats"] --> Usage["Usage (snaps, targets, carries)"]
  Stats -. "ignored" .-> EWMA["EWMA (actual vs. expected + CPOE)"]
  Usage --> Story["web.buildBetLineStory (max 5 rows)"]
  Story --> Preview["GET /research/bet/preview"]
  Story --> Detail["GET /research/bet"]
```

## Approach

### Pure `lineContextSignalVsNoise` driver

Add `lineContextSignalVsNoise(bet board.Row, signals analyzer.PlayerStats) (LineContextView, bool)` in
`internal/web/research.go`:

- **Sample-size guard:** Require `signals.EWMA != nil && signals.EWMA.GamesPlayed >= 3` so 1- or 2-game samples never
  produce misleading regression copy.
- **Market dispatch** (only markets with a matching `FFOpportunity` expected column; all other markets return `false`):
  - Yardage & receptions (require `exp > 0`):
    - `PASS_YDS`: `PassYds` vs `ExpPassYds` (append `· +X.X% CPOE` when `CPOE != 0`)
    - `RUSH_YDS`: `RushYds` vs `ExpRushYds`
    - `REC_YDS`: `RecYds` vs `ExpRecYds`
    - `RUSH_REC_YDS`: `RushYds + RecYds` vs `ExpRushYds + ExpRecYds`
    - `RECEPTIONS`: `Receptions` vs `ExpReceptions`
  - Touchdowns (require `exp > 0`):
    - `PASS_TDS`: `PassTDs` vs `ExpPassTDs` (append `· +X.X% CPOE` when `CPOE != 0`)
    - `RUSH_TDS`: `RushTDs` vs `ExpRushTDs`
    - `REC_TDS`: `RecTDs` vs `ExpRecTDs`
    - `ANYTIME_TD`: `RushTDs + RecTDs` vs `ExpRushTDs + ExpRecTDs`
- **Neutral classification (`Tone: ""` always):**
  - For yardage/receptions, compute `relDiff = (actual - exp) / exp`:
    - `relDiff >= 0.15`: `"Running above expected opportunity—recent box scores ran hot."`
    - `relDiff <= -0.15`: `"Trailing expected opportunity—volume sits ahead of recent box scores."`
    - Otherwise: `"Tracking expected opportunity closely."`
  - For touchdowns, compute `diff = actual - exp`:
    - `diff >= 0.35`: `"Scoring above expected TD rate—short-term touchdown variance ran hot."`
    - `diff <= -0.35`: `"Scoring below expected TD rate—red-zone volume sits ahead of box scores."`
    - Otherwise: `"Tracking expected TD opportunity closely."`
  - Format `Value` compactly for phones, e.g. `"84 vs 69 exp rec yds/g"`, `"1.2 vs 0.6 exp TD/g"`, or
    `"268 vs 244 exp yds/g · +3.4% CPOE"`.
  - Keep `Label: "Signal vs. noise"` and `Tone: ""` so it never reads as a pick recommendation or edge claim.

### Wiring into `buildBetLineStory`

- Call `lineContextSignalVsNoise(bet, signals)` right after `lineContextRoleAndUsage` for player markets.
- Raise the driver cap in `buildBetLineStory` from `5` to `6` (or omit healthy-status `Injury` when 6 drivers are
  present) so `Signal vs. noise` never crowds out `Matchup` or `Weather` on outdoor games, while keeping the inline
  preview compact at phone width.

### After

```mermaid
flowchart LR
  Stats["analyzer.PlayerStats"] --> Usage["lineContextRoleAndUsage"]
  Stats --> SVN["lineContextSignalVsNoise [new]<br/>EWMA actual vs. expected + CPOE"]
  Usage --> Story["web.buildBetLineStory"]
  SVN --> Story
  Story --> Preview["GET /research/bet/preview"]
  Story --> Detail["GET /research/bet"]
```

## Verification

- Standard verification (`go test -short ./...`, `golangci-lint run ./...`, `good-vibes docs lint`) passes.
- **Unit tests (`research_unit_test.go`):** Cover every supported market (`PASS_YDS` with/without `CPOE`, `RUSH_YDS`,
  `REC_YDS`, `RUSH_REC_YDS`, `RECEPTIONS`, `PASS_TDS`, `RUSH_TDS`, `REC_TDS`, `ANYTIME_TD`), hot/cold/in-line
  thresholds, `< 3` games fail-soft, zero expected value fail-soft, and unsupported markets (`KICKER_PTS`, `SACKS`,
  `SPREAD`).
- **Handler tests (`research_test.go`):** Confirm both `GET /research/bet/preview` and `GET /research/bet` render the
  `Signal vs. noise` row when `nflverse_player_weeks` carries `FFOpportunity` data, omit it when absent, and add zero
  badges to pick-board or explorer cards.

## Risks

- **`FFOpportunity` missing early in a season or on fail-soft sync:** When `nflverse` expected columns are zero,
  `exp <= 0` omits the row silently so no `"0 vs 0"` placeholder ever renders.
- **Preview height on 375 px phones:** Adding one row to `BetLineStory.Drivers` adds ~44 px inside the expanded inline
  `<details>` preview. Keeping `Value` short and omitting `Injury` when status is healthy (if >5 drivers) keeps the
  preview glanceable.

## TODO

### Phase 1: Surface Signal vs. Noise driver in bet research

Complexity: low (local pure helper inside `internal/web/research.go` following the existing `lineContext*` pattern)

Risk: low (read-only display logic with zero schema or grading impact, failing soft when expected data is absent)

- [x] Add `lineContextSignalVsNoise` in `internal/web/research.go` covering yardage, reception, TD, and QB `CPOE`
      markets with neutral hot/cold/in-line copy and fail-soft guards (`GamesPlayed >= 3`, `exp > 0`), with unit tests
      in `internal/web/research_unit_test.go`.
- [x] Wire `lineContextSignalVsNoise` into `buildBetLineStory` so both `GET /research/bet/preview` and
      `GET /research/bet` render it without crowding out matchup/weather drivers, add handler tests in
      `internal/web/research_test.go`, and update `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium

# Design: Live game UX improvements

## Context

Three packages and one template surface collaborate to render the Live Game screen:

- `internal/ingest/espn` fetches `GET /summary?event={eventID}`, decodes `boxscore.players` into `espn.BoxScore`, and
  `internal/refresh` persists it as JSON in `games.boxscore_json`.
- `internal/progress` evaluates each `db.Leg` against `db.Game` and `espn.BoxScore` (`EvaluateLeg`) and rolls them up
  into `SlipProgress` (`EvaluateSlip`).
- `internal/slips.NextStep` returns `StepLive` only when `slip.Status == db.SlipLocked` and `legGamesStarted` is true;
  once any leg is graded `LOST`, `slips.Service` sets `slip.Status = db.SlipGraded`, causing `NextStep` to return
  `StepDone`.
- `internal/web/slips.go` sets `liveMode := next.Step == slips.StepLive`, builds `LiveGameGroup` slices via
  `buildLiveGames`, and renders `web/templates/partials.html` (`#slip-panel` and `slip-share-view`).

## Approach

### 1. Play-by-Play Extraction (`internal/ingest/espn`)

```mermaid
flowchart LR
  API["GET /summary?event=ID"] --> RAW["rawSummaryResponse<br/>(+ drives.previous / drives.current)"]
  RAW --> PARSE["parseBoxScore + parsePlays"]
  PARSE --> BOX["espn.BoxScore<br/>Players + Plays[]"]
  BOX --> DB[("games.boxscore_json")]
```

Extend `espn.BoxScore` with `Plays []Play` (`ID`, `Period`, `Clock`, `Text`, `Type`, `TeamAbbrev`, `Yards`,
`ScoringPlay`, `Turnover`). Decoding `drives.previous` and `drives.current` inside `espn.Client.Summary` piggybacks on
the existing summary call and `games.boxscore_json` column, avoiding new ESPN requests or SQLite migrations.

### 2. Segmented Bars & Notable Play Matching (`internal/progress`)

```mermaid
flowchart TD
  SLIP["EvaluateSlip(legs)"] -->|"1 segment per counting leg"| SBAR["SlipProgress.Segments"]
  LEG["EvaluateLeg"] -->|"OVER: unit chunks<br/>UNDER: budget-used<br/>ML/Spread: 1 bar"| LBAR["LegProgress.Segments"]
  PLAYS["NotablePlaysForLegs"] -->|"match player/team + clock"| NPLAY["NotablePlay{Period, Clock, GamePct}"]
```

- **Parlay bar (`SlipProgress.Segments`)**: One `BarSegment` per counting leg (`Counts == true`). Cashed legs get
  `FillPct: 100, Tone: "won"`; busted legs get `FillPct: 100, Tone: "lost"`; live legs get
  `FillPct: clamp(leg.ProgressPct, 0, 100)` with their live tone; scheduled legs get `FillPct: 0, Tone: "neutral"`.
- **Prop bar (`LegProgress.Segments`)**:
  - `RECEPTIONS`: `ceil(line)` segments of 1 reception.
  - `REC_YDS`, `RUSH_YDS`, `RUSH_REC_YDS`: `ceil(line / 10)` segments of 10 yards.
  - `PASS_YDS`: 25-yard segments (50-yard segments when `line >= 250`).
  - `PASS_TDS`: `ceil(line)` segments of 1 TD; `RUSH_ATT`: 5-attempt segments; `KICKER_PTS`: 3-point segments.
  - `OVER` props fill left-to-right toward the target. `UNDER` props use a "budget used" fill: segments fill as stats
    accumulate, tinted `on_track` while safely under, `trailing` above 75% of the line, and `lost` once at or over the
    line.
  - `SPREAD`, `ML`, and `ANYTIME_TD` emit a single continuous segment.
- **Notable plays (`NotablePlaysForLegs`)**: Deterministic Go matcher using `db.NormalizePlayerName` / `F.LastName` text
  matching for player props (filtering to meaningful gains `>= 10 yds`, receptions, TDs, or kicker scoring plays) and
  `ScoringPlay || Turnover` for team/total legs. Each matched play computes
  `GamePct = (1.0 - RemainingFraction(db.GameLive, &p.Period, &p.Clock)) * 100`.

### 3. Early-Bust Live Mode, Quartered Game Bars, & Clean Probabilities (`internal/web`, `web/templates`)

- **Keep Live View active on early bust**: In `internal/web/slips.go`, compute:

  ```go
  liveMode := next.Step == slips.StepLive ||
      (slip.Status == db.SlipGraded && hasActiveGames(legs, games, now))
  ```

  where `hasActiveGames` is true when at least one leg's game is `LIVE` (or `SCHEDULED` while another leg's game has
  started). `slips.NextStep` stays unchanged so `StepDone` semantics for home cards and grading tests remain intact.

- **Clean probability display**: Unify the live hero card across `LiveMode` and non-`LiveMode` to use the **Before** /
  **Now** 2-column box, and omit `{{.ImpliedChance}} implied`, the `implied-prob` help bubble, and the pre-game
  `Hit chance` pill on live/settled leg rows so only **Before** (starting implied probability) and **Now** (current
  estimated probability + delta) appear.

- **Condense graded top section**: On `GRADED` slips (when `LiveMode` is false), omit the `ui-next-card`
  (`NEXT: Lost / This slip is graded.`), omit the stale `Placed X of Y · N legs per member` subtitle, and replace the
  redundant `GRADED` + `Busted` double-card stack with a single condensed header + result/progress block (keeping
  `Share`, `ProcessOutcome` badge/summary, `Before`/`Now` chances, and the segmented parlay bar). Update
  `internal/web/next_test.go` accordingly.

- **Quartered game bars & play feed**: Show kickoff `<time datetime="...">` in every `LiveGameGroup` header, render the
  game progress bar as 4 equal quarter sections (`Q1`–`Q4`, plus `OT` when `Period >= 5`) with positioned marker dots at
  each notable play's `GamePct`, and list up to 3 recent notable plays below (with `<details>` for overflow).

## Verification

- Automated tests and asset/doc checks: `go generate ./...`,
  `go test ./internal/ingest/espn/... ./internal/progress/... ./internal/web/...`, and `good-vibes docs lint`.
- Behavioral checks:
  - Early-busted slip (`SlipGraded` with 1 `LOST` leg and 1+ `LIVE` or remaining `SCHEDULED` game) renders `LiveMode`
    (`data-live-mode="true"`), while a slip with all games `FINAL` exits `LiveMode`.
  - Live/settled leg rows show only `Before` and `Now` probabilities with no `X% implied` or `Hit chance` pill.
  - Segmented parlay and `OVER`/`UNDER` prop bars render expected segment counts, fills, and tones.
  - Quartered game bars and notable play markers render cleanly at phone width (375px) in `mise run sandbox`.

## Risks

- **ESPN play-text format variance**: Play descriptions use abbreviated names (e.g., `J.Chase`, `D.Jackson`); matching
  by last name + team abbreviation within the game avoids cross-team collisions, and misses gracefully omit markers
  without affecting box-score stats or grading.
- **Phone-width segment density**: High-yardage props (e.g., 300+ passing yards) would create tiny slivers at 10-yard
  granularity; using 25/50-yard chunks for `PASS_YDS` keeps segment widths readable at 375px.

## TODO

### Phase 1: Extract plays from ESPN summary

Complexity: low (local JSON decoding in `internal/ingest/espn` following existing box score parsing patterns)

Risk: low (additive `Plays` slice on `BoxScore` with zero schema changes and fixture-backed unit tests)

- [x] Decode `drives.previous` and `drives.current` from ESPN `/summary` into `BoxScore.Plays` in
      `internal/ingest/espn/boxscore.go` and `internal/ingest/espn/summary.go`, filtering administrative plays and
      verifying against existing `summary_week9_featured.json` and `summary_401873043.json` fixtures.

### Phase 2: Segmented progress bars and notable play matching

Complexity: medium (coordinates `SlipProgress`, `LegProgress` over/under unit segmentation, and deterministic play-text
matching)

Risk: low (pure deterministic package with unit-test coverage and no external or database dependencies)

- [x] Add `BarSegment` to `SlipProgress` (one segment per counting leg) and `LegProgress` (unit-based segments for
      `OVER` props and budget-used segments for `UNDER` props) in `internal/progress/`, with unit tests covering all
      market types and edge cases.
- [x] Add `NotablePlaysForLegs` in `internal/progress/plays.go` to match `BoxScore.Plays` to parlay legs and compute
      each play's `GamePct` on the 4-quarter timeline, with unit tests.

### Phase 3: Early-bust Live View, quartered game bars, and clean probabilities

Complexity: medium (coordinates `slips.go` view models, `partials.html` live and share templates, SSE `data-live-key`
hooks, and Tailwind CSS rebuild)

Risk: medium (template layout and phone-width responsiveness rely on `go generate`, handler unit tests, and sandbox
visual checks)

- [x] Update `liveMode` in `internal/web/slips.go` to stay active when `slip.Status == db.SlipGraded` has active games,
      populate segmented bar views, `Quarters`, `NotablePlays`, and kickoff timestamps on `LiveGameGroup`, and add unit
      tests in `internal/web/slips_unit_test.go`.
- [x] Update `web/templates/partials.html` (`#slip-panel` and `slip-share-view`) to show only `Before` and `Now`
      probabilities on live/settled cards, condense the `GRADED` top section (drop `ui-next-card` and duplicate
      `GRADED`/`Placed` metadata, updating `internal/web/next_test.go`), render segmented parlay/prop bars, render
      4-quarter (`Q1`–`Q4` + `OT`) game bars with notable-play markers and play feed, and rebuild `web/static/app.css`
      via `go generate ./...`.
- [x] Docs: update `docs/concepts/slips.md` to document early-bust Live View persistence, `Before`/`Now` probability
      display, segmented parlay/prop bars, quartered game bars, and notable play indicators.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium

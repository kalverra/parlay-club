# Design: Collapse slip review and live progress assembly out of web handlers

## Key decisions

- **Approach:** Deepen `internal/analyzer` with a store-backed slip review entry point and viewer-scoped filtering, and
  deepen `internal/progress` with game-based slip evaluation, snapshot-to-chart assembly, and live-game grouping
  (including quarter progress and notable plays). Keep existing pure primitives intact for `internal/replay`,
  `internal/eval`, `internal/board`, and `internal/refresh`. Ruled out splitting `internal/web/slips.go` into more web
  helper files (leaves domain orchestration in the HTTP layer) and ruled out a new middle orchestration package (adds
  indirection instead of deepening the packages that already own these models).
- **Touches:** `internal/analyzer`, `internal/progress`, `internal/web` (`slips.go`, `pick.go`, `home.go`, and their
  unit tests). Does not touch database schemas, templates, CSS, JS, external API clients, or `internal/replay` /
  `internal/eval` / `internal/board` / `internal/refresh`.
- **Done when:** `buildSlipPage`, `pickDockData`, and `buildGroupOverviewPage` call the new deep entry points on
  `internal/analyzer` and `internal/progress`; `internal/web` no longer unmarshals `BoxScoreJSON`, groups
  `db.LiveProbSnapshot` rows, computes quarter progress/sort orders, or filters `analyzer.Leg` / `analyzer.SlipReview`
  slices; and all package and web tests pass with identical rendered output.

## Context

Currently, `internal/web/slips.go` (5,461 lines) and `internal/web/pick.go` (2,744 lines) act as orchestrators over
shallow primitives in `internal/analyzer` and `internal/progress`:

- **Slip review orchestration:** Both `buildSlipPage` (`internal/web/slips.go`) and `pickDockData`
  (`internal/web/pick.go`) execute the same four-step pipeline: `analyzer.LoadSlipSignals` -> `analyzerLegsForSlip`
  (`analyzer.LegFromDB`) -> `analyzer.FillPositions` -> `analyzer.ReviewSlip`. `pickDockData` then runs two web-local
  filters (`filterAnalyzerLegsByMine` and `filterRawReviewForBreakdown`) to slice the shared slip's legs and
  Construction linter findings down to the viewer before calling `analyzer.BuildChanceBreakdown`.
- **Live progress evaluation:** `evaluateSlipProgress` (`internal/web/slips.go`, also called by `buildGroupOverviewPage`
  in `internal/web/home.go`) indexes `[]db.Game`, unmarshals `g.BoxScoreJSON` into `espn.BoxScore`, loops
  `progress.EvaluateLegWithOptions`, and aggregates with `progress.EvaluateSlip`.
- **Live chart assembly:** `buildSlipLiveChartData` (`internal/web/slips.go`) partitions `[]db.LiveProbSnapshot` into
  slip and per-leg `progress.ProbPoint` slices in `tz.Eastern`, builds each leg's sparkline via
  `progress.BuildLegSparkline`, constructs `[]progress.LegChartInput`, and calls `progress.BuildSlipChart`.
- **Live-game grouping:** `buildLiveGames`, `gameQuarters`, `gameNotablePlays`, `liveGameStatusOrder`, and
  `legLiveSortOrder` (`internal/web/slips.go`) group legs by game (plus an `UNLINKED` bucket), sort legs by live state,
  compute quarter fill percentages (including `OT` when `Period >= 5`), unmarshal `BoxScoreJSON` a second time to call
  `progress.NotablePlaysForLegs` and reverse to most-recent-first, and sort groups by status and kickoff.

Import graph check (verified via `go list`):

- `internal/analyzer` already imports `internal/db`, `internal/ingest/espn`, `internal/ingest/nflverse`,
  `internal/parlay`, and `internal/tz`. Adding the new review helpers requires no new imports.
- `internal/progress` already imports `internal/db`, `internal/grader`, `internal/ingest/espn`, and `internal/parlay`.
  Adding `cmp`, `encoding/json`, `slices`, and `internal/tz` (which depends only on Go stdlib `fmt`, `time`,
  `time/tzdata`) introduces no import cycles.

### Before

```mermaid
flowchart TD
  SLIP["web/slips.go<br/>buildSlipPage"] --> SIG["analyzer.LoadSlipSignals"]
  SLIP --> CONV["web.analyzerLegsForSlip<br/>+ analyzer.FillPositions"]
  SLIP --> REV["analyzer.ReviewSlip"]
  PICK["web/pick.go<br/>pickDockData"] --> SIG
  PICK --> CONV
  PICK --> REV
  PICK --> FILT["web.filterAnalyzerLegsByMine<br/>+ filterRawReviewForBreakdown"]
  FILT --> BKD["analyzer.BuildChanceBreakdown"]

  SLIP --> EVAL["web.evaluateSlipProgress<br/>(unmarshals BoxScoreJSON)"]
  HOME["web/home.go<br/>buildGroupOverviewPage"] --> EVAL
  EVAL --> PLEG["progress.EvaluateLegWithOptions<br/>+ EvaluateSlip"]

  SLIP --> CHART["web.buildSlipLiveChartData<br/>(groups LiveProbSnapshot)"]
  CHART --> PCHART["progress.BuildSlipChart<br/>+ BuildLegSparkline"]

  SLIP --> LIVE["web.buildLiveGames<br/>(quarters, sort, BoxScoreJSON)"]
  LIVE --> PPLAY["progress.NotablePlaysForLegs"]
```

## Approach

### After

```mermaid
flowchart TD
  SLIP["web/slips.go<br/>buildSlipPage"] --> RSTORE["analyzer.ReviewSlipFromStore"]
  PICK["web/pick.go<br/>pickDockData"] --> RSTORE
  PICK --> FVIEW["ReviewedSlip.ForViewer<br/>+ ChanceBreakdown"]

  SLIP --> PEVAL["progress.EvaluateSlipFromGames"]
  HOME["web/home.go<br/>buildGroupOverviewPage"] --> PEVAL

  SLIP --> PCHARTS["progress.BuildSlipChartsFromSnapshots"]
  SLIP --> PLIVE["progress.GroupLiveGames"]
```

### 1. Deepen `internal/analyzer`

Add a store-backed review result and viewer-scoped filter in `internal/analyzer` (`signals.go` and `parlay.go` /
`breakdown.go`):

```go
// ReviewedSlip pairs the position-enriched analyzer legs with their computed
// SlipReview so callers do not repeat signal loading, conversion, or filtering.
type ReviewedSlip struct {
	Legs   []Leg
	Review SlipReview
}

// ReviewSlipFromStore loads fresh signals for games and legs, converts db.Leg
// values using ownerNames, fills roster positions, and returns the full
// ReviewedSlip. Missing or stale sources fail soft.
func ReviewSlipFromStore(
	ctx context.Context,
	store *db.Store,
	now time.Time,
	weekID int64,
	games []db.Game,
	legs []db.Leg,
	ownerNames map[int64]string,
) ReviewedSlip

// ForViewer returns a ReviewedSlip scoped to viewerLegs: Legs keeps only the
// matching leg IDs in slip order, and Review.Lints keeps findings that mention
// at least one of those legs. Parlay grade, Sweat pacing, and LegReports stay
// attached to the shared slip context. Returns zero ReviewedSlip when no legs
// match.
func (r ReviewedSlip) ForViewer(viewerLegs []db.Leg) ReviewedSlip

// ChanceBreakdown builds the pre-game hit-chance breakdown for this review.
func (r ReviewedSlip) ChanceBreakdown() ChanceBreakdown
```

Details and invariants:

- `ReviewSlipFromStore` calls `LoadSlipSignals`, converts each `db.Leg` with `LegFromDB(leg, ownerNames[leg.UserID])`,
  calls `FillPositions`, and calls `ReviewSlip`.
- `LoadSlipSignals`, `LegFromDB`, `FillPositions`, and `ReviewSlip` remain exported and unchanged for `internal/replay`,
  `internal/eval`, `internal/board`, `internal/web/player.go`, and existing tests.
- In `internal/web/slips.go`, `buildSlipPage` calls `analyzer.ReviewSlipFromStore`, records `AddDBTiming` around the
  call (since `LoadSlipSignals` dominates wall time while `FillPositions` and `ReviewSlip` are sub-millisecond in-memory
  work), and passes `reviewed.Legs` and `reviewed.Review` to `newSlipReviewView`, `FairProbsFromReview`, and
  `attachSlipQuadrant`.
- In `internal/web/pick.go`, `pickDockData` calls `analyzer.ReviewSlipFromStore`, then
  `breakdown := reviewed.ForViewer(mine).ChanceBreakdown()`. `filterAnalyzerLegsByMine` and
  `filterRawReviewForBreakdown` are deleted.
- Note: `reviewForOwner` in `internal/web/review.go` stays in `web` if still needed for `SlipReviewView` (which filters
  rendered `LintView` by `OwnerID`), or `pickDockData` can pass `reviewed.ForViewer(mine).Review` to `newSlipReviewView`
  if `reviewForOwner` has no other callers—verify callers during Phase 1 and keep `newSlipReviewView` receiving the
  shared `Parlay` and `Pacing` with viewer-scoped `Lints`.

### 2. Deepen `internal/progress`

#### Game-based slip evaluation (`internal/progress/slip.go`)

```go
// SlipEvaluation holds per-leg and aggregate live progress for a slip.
type SlipEvaluation struct {
	Legs map[int64]LegProgress
	Slip SlipProgress
}

// EvaluateSlipFromGames indexes games, decodes BoxScoreJSON once per live or
// final game (failing soft on invalid JSON), evaluates each leg with optional
// FairProb overrides, and aggregates slip-level progress.
func EvaluateSlipFromGames(
	legs []db.Leg,
	games []db.Game,
	fairProbs map[int64]float64,
) SlipEvaluation
```

- Replaces `evaluateSlipProgress` in `internal/web/slips.go` and updates both callers (`buildSlipPage` in
  `internal/web/slips.go` and `buildGroupOverviewPage` in `internal/web/home.go`).
- Unmarshals `BoxScoreJSON` inside an unexported `indexGamesAndBoxes(games []db.Game)` helper shared with
  `GroupLiveGames`.

#### Snapshot-to-chart assembly (`internal/progress/chart.go`)

```go
// SlipCharts holds the assembled slip hero chart and per-leg sparklines.
type SlipCharts struct {
	Chart      SlipChart
	Sparklines map[int64]LegSparkline
}

// BuildSlipChartsFromSnapshots partitions recorded snapshots into slip and
// per-leg Eastern-time series, builds each leg's sparkline, and assembles the
// slip hero chart. Returns zero SlipCharts when snapshots is empty.
func BuildSlipChartsFromSnapshots(
	legs []db.Leg,
	eval SlipEvaluation,
	snapshots []db.LiveProbSnapshot,
) SlipCharts
```

- Converts `snap.RecordedAt.In(tz.Eastern)`, preserves the `"Leg %d"` fallback when `strings.TrimSpace(leg.Selection)`
  is empty, and delegates to `BuildLegSparkline` and `BuildSlipChart`.
- Replaces `buildSlipLiveChartData` in `internal/web/slips.go`.

#### Live-game grouping and notable plays (`internal/progress/live_games.go`)

```go
// QuarterProgress holds one quarter (or OT) label and 0..100 fill percentage.
type QuarterProgress struct {
	Label   string
	FillPct int
}

// LiveGameGroup holds one game's live progress summary, sorted leg IDs,
// quarter fills, and most-recent-first notable plays. Unlinked legs share a
// group with GameID == "", Game == nil, and Status == "UNLINKED".
type LiveGameGroup struct {
	GameID          string
	Game            *db.Game
	Status          string
	ClockLabel      string
	GameProgressPct int
	Quarters        []QuarterProgress
	NotablePlays    []NotablePlay // most recent first
	LegIDs          []int64
}

// NotablePlaysForGame decodes a live or final game's BoxScoreJSON (failing
// soft) and returns matching notable plays in most-recent-first order.
func NotablePlaysForGame(game db.Game, legs []db.Leg) []NotablePlay

// GroupLiveGames groups legs by game (plus an UNLINKED bucket for nil or
// unknown GameIDs), sorts legs within each group by live state then LegID,
// computes quarter fills and most-recent-first notable plays, and sorts groups
// by status (LIVE, SCHEDULED, FINAL, UNLINKED), kickoff time, and GameID.
func GroupLiveGames(
	legs []db.Leg,
	games []db.Game,
	legProgs map[int64]LegProgress,
) []LiveGameGroup
```

- Owns `otMaxRemFrac = 0.167`, quarter fill math (`Q1`–`Q4`, plus `OT` when `Period != nil && *Period >= 5` on live or
  final games), status sort order (`LIVE` -> `SCHEDULED` -> `FINAL` -> other), leg state sort order (`LIVE` ->
  `SCHEDULED` -> `UNAVAILABLE` -> `CASHED` -> `BUSTED` -> `PUSH`/`VOID` -> other, defaulting missing entries to
  `SCHEDULED` order), and reverse-chronological ordering of `NotablePlays`.
- In `internal/web/slips.go`, `buildLiveGames` becomes a thin presentation mapper: it calls
  `progress.GroupLiveGames(legs, games, legProgs)`, looks up each `LegID` in `legViewByID`, attaches team logos from
  `media`, formats `ScoreLabel` and `KickoffISO`/`KickoffLabel`, and maps `NotablePlay.Sentiment` to CSS classes via
  `playSentimentStyle`.
- `gameQuarters`, `gameNotablePlays`, `liveGameStatusOrder`, and `legLiveSortOrder` are deleted from
  `internal/web/slips.go`.

## Verification

- Standard suite: `go test ./... && golangci-lint run`
- `internal/analyzer` unit tests:
  - `ReviewSlipFromStore` matches `LoadSlipSignals` + `LegFromDB` + `FillPositions` + `ReviewSlip` on multi-member slips
    with matched and unmatched players, unlinked legs, and sharp quotes.
  - `ReviewedSlip.ForViewer` retains only matching leg IDs in slip order and lint findings mentioning at least one
    viewer leg, keeps shared `Parlay` and `Pacing`, and returns zero `ReviewedSlip` for empty or disjoint subsets.
- `internal/progress` unit tests:
  - `EvaluateSlipFromGames` covers empty legs, nil/unknown `GameID`, malformed `BoxScoreJSON` (fails soft), `FairProb`
    overrides, and pushed/voided/settled legs.
  - `BuildSlipChartsFromSnapshots` covers empty snapshots, slip vs. leg partitioning, `tz.Eastern` timestamps, and blank
    `Selection` fallback (`"Leg <id>"`).
  - `GroupLiveGames` and `NotablePlaysForGame` cover `LIVE`/`SCHEDULED`/`FINAL`/`UNLINKED` group ordering, leg state
    sorting and tie-breaking, regular vs. `OT` (`Period >= 5`) quarter fills, most-recent-first notable plays, and
    malformed `BoxScoreJSON` failing soft.
- `internal/web` tests:
  - Existing slip page, pick dock, home overview, and live-game unit tests (`internal/web/slips_unit_test.go`) pass with
    unchanged rendered output.

## Risks

- **Live-game ordering or quarter-fill drift:** Moving sort orders, `OT` quarter math, and notable-play reversal out of
  `internal/web/slips.go` could subtly alter live slip display. Mitigated by porting the exact assertions from
  `TestBuildLiveGamesQuartersNotablePlaysAndKickoff` and `TestGameNotablePlaysSentimentAndImpacts` into
  `internal/progress` unit tests while keeping `web` handler tests verifying the mapped views.
- **Timing telemetry shift:** Collapsing `LoadSlipSignals` and `ReviewSlip` into `ReviewSlipFromStore` folds the
  in-memory review into the `AddDBTiming` span on `buildSlipPage` and `pickDockData`. Because `ReviewSlip` is pure
  in-memory work taking microseconds, `db_ms` remains accurate; `pickDockData` continues recording `AddBoardTiming`
  around `ForViewer` + `ChanceBreakdown`.
- **Dependency on `unified-market-catalog`:** Both `internal/analyzer` and `internal/progress` inspect market types;
  declaring `depends_on: [unified-market-catalog]` avoids merge conflicts on market constants and helpers.

## TODO

### Phase 1: Deepen slip review in `internal/analyzer`

Complexity: medium (coordinates ReviewedSlip and viewer-scoped filtering across internal/analyzer and two web handlers
while preserving shared-slip grading invariants)

Risk: low (behavior-preserving refactor backed by compiler checks and strong analyzer and web unit tests, with no schema
or external side effects)

- [x] Add `ReviewedSlip`, `ReviewSlipFromStore`, `ReviewedSlip.ForViewer`, and `ReviewedSlip.ChanceBreakdown` in
  `internal/analyzer` with unit tests covering multi-member slips, roster position filling, viewer-scoped filtering,
  and empty or disjoint viewer subsets.
- [x] Rewire `buildSlipPage` in `internal/web/slips.go` and `pickDockData` in `internal/web/pick.go` to call
      `analyzer.ReviewSlipFromStore` and `ForViewer`, remove `filterAnalyzerLegsByMine` and
      `filterRawReviewForBreakdown` from `internal/web/pick.go`, and verify existing web tests pass.

### Phase 2: Deepen slip evaluation and chart assembly in `internal/progress`

Complexity: medium (moves BoxScoreJSON decoding and LiveProbSnapshot grouping across internal/progress and internal/web
while preserving Eastern-time chart geometry and FairProb overrides)

Risk: medium (touches live slip pages, chart rendering, and home spotlight cards across multiple handlers where
regressions surface in cross-package integration)

- [x] Add `SlipEvaluation` and `EvaluateSlipFromGames` in `internal/progress` with unit tests for live/final box-score
      decoding, malformed JSON fail-soft, `FairProb` overrides, and unlinked legs, then replace `evaluateSlipProgress`
      in `internal/web/slips.go` and its caller in `internal/web/home.go`.
- [x] Add `SlipCharts` and `BuildSlipChartsFromSnapshots` in `internal/progress` with unit tests for empty snapshots,
  slip/leg partitioning, Eastern timezone conversion, and blank-selection fallback, then replace
  `buildSlipLiveChartData` in `internal/web/slips.go`.

### Phase 3: Move live-game grouping and notable plays into `internal/progress`

Complexity: medium (extracts game grouping, status and leg sorting, quarter progress, and notable-play decoding out of
internal/web while keeping presentation mapping thin)

Risk: medium (sorting order, overtime quarter math, and reverse-chronological notable plays directly affect live slip
display and rely on handler tests to catch view regressions)

- [x] Add `QuarterProgress`, `LiveGameGroup`, `NotablePlaysForGame`, and `GroupLiveGames` in `internal/progress` with
      unit tests covering status/kickoff/leg sorting, unlinked legs, regular and overtime quarter fills,
      most-recent-first notable plays, and malformed `BoxScoreJSON` fail-soft.
- [x] Rewire `buildLiveGames` in `internal/web/slips.go` to map `progress.GroupLiveGames` into `LiveGameGroup` view
  structs, remove `gameQuarters`, `gameNotablePlays`, `liveGameStatusOrder`, and `legLiveSortOrder` from
  `internal/web/slips.go`, and update `internal/web/slips_unit_test.go`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium

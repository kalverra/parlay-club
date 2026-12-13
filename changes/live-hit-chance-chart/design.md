# Design: Live hit chance chart and leg sparklines

## Key decisions

- **Approach:** Record deduplicated hit chance snapshots in a dedicated SQLite table during existing viewer-driven
  `SyncLive` and `syncGrade` passes, compute all SVG coordinates in pure Go (`internal/progress`), and render an inline
  SVG slip hero chart with per-leg inline sparklines and zero-round-trip tap-to-overlay leg toggles. Ruled out plotting
  all leg curves on the hero chart by default (spaghetti and scale-squashing at 375px width), background cron polling
  (violates free-tier Cloud Run scale-to-zero), and third-party JS charting libraries (unnecessary bundle weight and
  HTMX swap flicker).
- **Touches:** `internal/db` (migration `0034_live_prob_snapshots.sql` and snapshot store methods), `internal/refresh`
  (`syncLive` and `syncGrade` snapshot capture), `internal/progress` (pure SVG chart and sparkline builder),
  `internal/web` + `web/templates/partials.html` + `web/static/app.js` (hero chart, leg sparklines, and swap-safe
  overlay toggle), `internal/sandbox` (seeded progression snapshots), and living docs (`docs/reference/schema.md`,
  `docs/reference/odds-math.md`, `docs/concepts/slips.md`). Must not change `internal/parlay` odds math,
  `EvaluateLeg`/`EvaluateSlip` formulas, SSE stream deadlines, or paid API call budgets.
- **Done when:** Opening a live or settled slip with recorded snapshots shows the slip hit chance curve anchored to its
  pre-game baseline, each live/settled leg shows its inline sparkline, tapping a leg chip or sparkline overlays that
  leg's dashed curve on a 0–100% axis and survives a 25-second HTMX live swap, a slip with fewer than two snapshots
  omits the chart cleanly, and `SyncLive` makes zero additional external API calls.

## Context

Live hit chance is currently stateless: `internal/web/slips.go` calls `evaluateSlipProgress` on every request, which
runs `progress.EvaluateLeg` and `progress.EvaluateSlip` against the current `games` rows and `BoxScoreJSON` and discards
prior values.

```mermaid
flowchart LR
  SSE["SSE 25s tick"] --> SyncLive["refresh.SyncLive<br/>(free ESPN scoreboard + summaries)"]
  SyncLive --> DB[("SQLite: games, legs")]
  DB --> Web["web.evaluateSlipProgress"]
  Web --> Progress["progress.EvaluateLeg / EvaluateSlip"]
  Progress --> Partials["partials.html<br/>slip-live-hero-body + leg-live-progress-block"]
```

Key constraints in the current codebase:

- **Single SQLite instance + Litestream:** `parlay.db` stays small so Cloud Run cold starts and Litestream restores stay
  fast. Unbounded 25-second snapshot writes across all legs would bloat the database unnecessarily; deduplication on
  meaningful probability or state changes keeps each slip to roughly 20–80 points across an entire Sunday.
- **Viewer-driven live ticks only:** `SyncLive` runs only when an authenticated viewer holds an open SSE stream (or
  clicks manual Refresh), plus `syncGrade` when games reach `FINAL`. No background scheduler may be added.
- **Shared partials and semantic themes:** `slip-live-hero-body` and `leg-live-progress-block` in
  `web/templates/partials.html` are shared across the authenticated slip hub and public share pages (and reused by
  future live surfaces). Styling uses CSS custom-property design tokens (`text-ink`, `text-ink-muted`, `bg-surface-2`,
  semantic positive/danger/accent tokens) rather than hardcoded hex colors.
- **HTMX partial swaps:** Live updates swap `#slip-shell` or the slip panel partial in place every ~25 seconds. Any
  client-side UI selection (such as an active leg overlay) must be restored in `htmx:afterSwap`.

## Approach

### 1. Snapshot schema and deduplicated recording

Add migration `0034_live_prob_snapshots.sql`:

```mermaid
erDiagram
  slips ||--o{ live_prob_snapshots : has
  legs ||--o{ live_prob_snapshots : tracks
  live_prob_snapshots {
    INTEGER id PK
    INTEGER slip_id FK
    INTEGER leg_id FK "NULL for combined slip"
    TEXT recorded_at "RFC3339 UTC"
    INTEGER prob_bps "0..10000"
    TEXT state "SCHEDULED|LIVE|CASHED|BUSTED|PUSH|VOID"
    TEXT clock_label "e.g. Q3 4:12 or Final"
  }
```

- Storing `prob_bps` as integer basis points (`int(math.Round(prob * 10000))`) avoids float formatting drift and makes
  threshold comparisons exact.
- `leg_id IS NULL` represents the combined slip hit chance; `leg_id IS NOT NULL` represents an individual counting leg.
  Both foreign keys use `ON DELETE CASCADE` so deleting a slip or leg cleans up its history automatically.
- Index `idx_live_prob_snapshots_slip_time ON live_prob_snapshots (slip_id, recorded_at, id)` serves slip reads in one
  range scan.

**Capture seam and deduplication (`internal/db/live_prob_snapshots.go` + `internal/refresh`):**

```mermaid
sequenceDiagram
  participant Refresh as refresh.syncLive / syncGrade
  participant Eval as progress.EvaluateLeg + EvaluateSlip
  participant Store as db.RecordLiveProbSnapshots
  participant SQLite as live_prob_snapshots

  Refresh->>Eval: evaluate live/newly-graded slips in week
  Refresh->>Store: RecordLiveProbSnapshots(slipID, now, slipSnap, legSnaps)
  Store->>SQLite: SELECT latest row per (slip_id, leg_id)
  alt First live snapshot for slip
    Store->>SQLite: INSERT pre-game anchor (recorded_at = slipStart or now-1s, prob = PreGameProb)
  end
  alt |prob_bps - last_bps| >= 100 OR state != last_state
    Store->>SQLite: INSERT new snapshot row
  else Within 1% deadband and same state
    Store-->>Refresh: skip write (no-op)
  end
```

- When `syncLive` finishes updating scoreboard/summaries (or `syncGrade` settles pending legs), a small helper in
  `internal/refresh/live_snapshots.go` finds active locked/live slips (and any slip just graded in that pass) for the
  refreshed week/slip, evaluates each leg and slip using the exact `progress.EvaluateLeg` and `progress.EvaluateSlip`
  functions, and calls `RecordLiveProbSnapshots`.
- If a slip has no snapshots yet and `sp.Show` is true, `RecordLiveProbSnapshots` writes an initial pre-game anchor
  point (`PreGameProb`, state `SCHEDULED`, timestamp `earliestLiveKickoff` or `now - 1s` clamped before `now`) followed
  by the current point. This guarantees every live chart starts cleanly at the pre-game hit chance even if the first
  viewer opens the app in Q2.
- Deduplication threshold: a new row is inserted for a series only when `abs(probBps - lastBps) >= 100` (1.0 percentage
  point) or `state != lastState`. Terminal settled states (`CASHED`, `BUSTED`, `PUSH`, `VOID`) are written once and
  never duplicated on later ticks.
- Snapshot recording errors are logged as warnings and never fail `SyncLive` or `syncGrade`.

### 2. Pure SVG chart and sparkline builder (`internal/progress/chart.go`)

Keep all coordinate math pure and DB-free in `internal/progress` so it is deterministic and exhaustively unit-testable:

```go
type ProbPoint struct {
    RecordedAt time.Time
    Prob       float64 // 0..1
    State      State
    ClockLabel string
}

type LegChartInput struct {
    LegID       int64
    Label       string // short chip label, e.g. "KC -3.5" or "Kelce O55.5"
    PreGameProb float64
    State       State
    Tone        string
    Points      []ProbPoint
}

type SlipChart struct {
    Show             bool
    AutoMaxPct       int            // e.g. 25, 50, 75, or 100 for slip-only mode
    PreGameAutoY     float64        // Y coord of pre-game dashed line (auto scale)
    PreGameFullY     float64        // Y coord of pre-game dashed line (0..100 scale)
    SlipPathAuto     string         // SVG polyline points in 320x112 viewBox
    SlipAreaAuto     string         // SVG closed polygon for subtle fill
    SlipEndAutoX     float64
    SlipEndAutoY     float64
    SlipPathFull     string         // SVG polyline points on 0..100 scale
    SlipEndFullX     float64
    SlipEndFullY     float64
    WindowBreaks     []ChartBreak   // subtle vertical dividers where >20m gap compressed
    StartLabel       string         // e.g. "1:00p"
    EndLabel         string         // e.g. "Now" or "Final"
    LegOverlays      []LegOverlay   // one per counting leg with >= 2 points
}
```

- **Compressed multi-window X-axis:** Sort the union of timestamps across the slip and its legs. Walk consecutive pairs:
  if `dt <= 20 minutes`, advance virtual X proportionally to `dt`; if `dt > 20 minutes` (a gap between 1:00 PM / 4:05 PM
  / 8:20 PM windows, or a period when nobody was watching), compress that gap to a fixed small virtual span (equivalent
  to 6% of total span, capped cleanly) and emit a `ChartBreak` marker at the midpoint. Normalize virtual X into
  `[8, 312]` inside `viewBox="0 0 320 112"`.
- **Dual precomputed Y-scales (solves scale-squashing):**
  - *Slip-only mode (default):* `AutoMaxPct` picks the smallest ceiling in `{25, 50, 75, 100}` that is
    `>= max(maxSlipProb*100 * 1.15, preGameProb*100 * 1.15)`. A parlay moving from 12% to 34% uses a 0–50% axis so the
    swing fills the card clearly.
  - *Leg-overlay mode:* Uses a fixed 0–100% Y-axis (`SlipPathFull` + selected `LegOverlay.PathFull`) so the slip and leg
    share one honest scale when compared side by side.
- **Per-leg sparklines (`BuildLegSparkline`):** Fixed `viewBox="0 0 56 18"` on a 0–100% Y-axis with a faint horizontal
  baseline at `PreGameProb` and a solid polyline tinted by `LegProgress.Tone` (`on_track`/`won` → positive,
  `trailing`/`lost` → danger, `neutral` → muted). Omitted when a leg has fewer than 2 points (e.g. scheduled upcoming
  games).
- **Minimum threshold:** `SlipChart.Show` is `false` when the slip has fewer than 2 snapshots, so pre-kickoff or legacy
  slips without history render identically to today with no empty box.

### 3. Phone-first UI and HTMX swap-safe leg overlay

```mermaid
flowchart TD
  Hero["slip-live-hero-body<br/>Before · Now · Segmented bar"]
  ChartCard["Hero SVG chart (320x112)<br/>Slip curve (auto scale) + pre-game line"]
  Hero --> ChartCard
  ChartCard --> Chips["Scrollable leg toggle chips<br/>[ Slip only ] [ Bills ML ] [ KC -3.5 ] ..."]
  Legs["leg-live-progress-block"] --> Spark["Inline sparkline button (56x18)"]
  Chips -->|"tap chip"| JS["app.js chart overlay controller"]
  Spark -->|"tap sparkline"| JS
  JS -->|"toggle data-overlay-leg"| ChartCard
  Swap["htmx:afterSwap (25s live tick)"] -->|"re-apply active leg per slipID"| JS
```

- **Templates (`web/templates/partials.html`):**
  - Inside `slip-live-hero-body`, when `.Live.Chart.Show` is true, render the compact SVG chart container
    (`data-slip-chart="{{.SlipID}}"`) below the Before/Now tiles and above or below the segmented bar. Include both the
    auto-scaled slip `<g data-chart-mode="auto">` and the 0–100% `<g data-chart-mode="overlay" hidden>` containing
    `SlipPathFull` and one `<g data-overlay-leg="{{.LegID}}" hidden>` per leg.
  - Beneath the SVG, render a horizontal pill row (`overflow-x-auto`) with `Slip only` (pressed by default) and one chip
    per `LegOverlay` showing the leg's short label and current hit chance.
  - Inside `leg-live-progress-block`, when `.Live.Sparkline.Show` is true, render the compact `56x18` SVG sparkline as a
    button (`data-chart-toggle-leg="{{.LegID}}" data-chart-slip="{{.SlipID}}"`) beside the `Before -> Now` readout so
    tapping it overlays that leg on the hero chart (and scrolls smoothly to the hero if needed only when initiated from
    a chip, or toggles in place cleanly).
  - All SVG colors use `currentColor` and existing theme utility classes (`text-positive-ink`, `text-danger-ink`,
    `text-ink-muted`, `stroke-current`) so every site theme (including dark/light palettes) looks native.
- **Client state (`web/static/app.js`):**
  - Keep a small `Map<slipID, legID|null>` in memory. Clicking a chip or leg sparkline toggles `legID` (clicking the
    active leg returns to `null` / slip-only), toggles `hidden` on the `auto` vs `overlay` SVG groups and the selected
    leg path, updates the Y-axis top tick (`AutoMaxPct%` vs `100%`), and updates `aria-pressed` on chips and sparkline
    buttons.
  - Register an `htmx:afterSwap` listener that re-applies the stored `legID` for any `[data-slip-chart]` in the swapped
    subtree so 25-second live updates never reset a user's active leg comparison.
- **Sandbox (`internal/sandbox`):**
  - When advancing sandbox stages (e.g. kickoff → Q2 → Q4 → final), record snapshots at each stage's simulated timestamp
    so local developers immediately see realistic multi-point curves and sparklines in the offline Sunday sandbox.

## Verification

- **Automated tests & checks:** `go test -short ./...`, `go test -race ./...`, `golangci-lint run ./...`, and
  `go generate ./...` pass with new unit and integration tests in `internal/db/live_prob_snapshots_test.go`,
  `internal/refresh/live_snapshots_test.go`, `internal/progress/chart_test.go`, and `internal/web/slips_test.go`.
- **Snapshot deduplication & cost guardrail:** Verify `SyncLive` records an initial pre-game anchor + live point on
  first live tick, skips writes when hit chance moves by `< 1%` in the same state, writes immediately on `>= 1%`
  movement or `CASHED`/`BUSTED` transitions, and makes zero paid API calls.
- **Multi-window & scale math:** Verify `BuildSlipChart` compresses `> 20m` gaps with `ChartBreak` markers, auto-scales
  low-probability parlays to 25%/50%/75% in slip-only mode, aligns slip and leg overlay paths on the same 0–100% axis,
  and hides cleanly when fewer than 2 points exist.
- **Phone-width UI & swap persistence:** In local sandbox at 375px viewport width, step through Sunday stages and
  confirm the hero chart renders without horizontal overflow, each live/settled leg shows a sparkline, tapping a leg
  chip or sparkline switches to the 0–100% dashed overlay, and triggering an HTMX refresh preserves the active overlay
  selection.
- **Share & settled views:** Verify a settled slip and its public share link render the frozen post-game chart when
  snapshots exist, and a legacy settled slip with no snapshots renders cleanly without an empty chart frame.

## Risks

- **SQLite growth on busy Sundays:** If deduplication were buggy and wrote every 25s for every leg across all groups,
  `parlay.db` could grow noticeably and slow Litestream restores. *Mitigation:* Enforce the 100 bps (`1%`) +
  state-change dedupe in `RecordLiveProbSnapshots`, cap to active live/newly-graded slips, and verify row counts in
  `live_snapshots_test.go`.
- **Write contention during `SyncLive`:** Adding snapshot writes inside the live refresh pass increases SQLite write
  frequency slightly under concurrent SSE viewers. *Mitigation:* `SyncLive` already deduplicates per-source refreshes
  with `liveFastAge` (20s), and snapshot inserts batch one slip in a single short transaction; errors log and degrade
  gracefully without failing the refresh.
- **Multi-viewer or sparse gaps looking misleading:** When nobody views a slip for an hour, the compressed gap connects
  the last seen point to the new point. *Mitigation:* Render a subtle dashed vertical break line (`WindowBreaks`)
  whenever a `> 20m` gap is compressed so the jump is visually honest.
- **HTMX swap resetting leg overlay:** Because `slip-updated` replaces the hero partial, a naive JS toggle would snap
  back to slip-only every 25 seconds. *Mitigation:* Persist the selected leg ID per slip in `app.js` and re-apply in
  `htmx:afterSwap`, matching the existing `data-live-key` pattern.

## TODO

### Phase 1: Snapshot storage and live capture

Complexity: medium (spans SQLite migrations, store deduplication transactions, and live/grade refresh hooks while
respecting zero-paid-call and shutdown invariants)

Risk: medium (adds a persistent SQLite table and writes on the live refresh hot path, mitigated by 1% deduplication and
direct Go store and refresh integration tests)

- [x] Add migration `internal/db/migrations/0034_live_prob_snapshots.sql` and store methods in
      `internal/db/live_prob_snapshots.go` (`RecordLiveProbSnapshots` with pre-game anchor seeding and 100 bps /
      state-change deduplication, plus `LiveProbSnapshotsForSlip`), with unit tests in
      `internal/db/live_prob_snapshots_test.go` and schema documentation in `docs/reference/schema.md`.
- [x] Hook deduplicated snapshot capture into `internal/refresh/live.go` (`syncLive`) and `internal/refresh/grade.go`
      (`syncGrade`) via `internal/refresh/live_snapshots.go` using `progress.EvaluateLeg` and `progress.EvaluateSlip`,
      with tests in `internal/refresh/live_snapshots_test.go` proving deduplication, settlement capture, and zero paid
      API calls.

### Phase 2: Pure SVG chart and sparkline layout

Complexity: low (self-contained deterministic math and SVG path generation in `internal/progress` with no database or
network dependencies)

Risk: low (pure functions with no side effects; coordinate, scaling, and gap-compression bugs fail loudly in unit tests)

- [x] Implement `BuildSlipChart` and `BuildLegSparkline` in `internal/progress/chart.go` supporting compressed
      multi-window X-axes with break markers, auto-scaled slip-only paths, 0–100% leg-overlay paths, and compact per-leg
      sparklines, with comprehensive unit tests in `internal/progress/chart_test.go` and formula/behavior notes in
      `docs/reference/odds-math.md`.

### Phase 3: Hero chart, leg sparklines, and overlay UI

Complexity: medium (coordinates web view models, shared live/share partials, semantic theme tokens, sandbox stage
snapshots, and HTMX swap-safe overlay state)

Risk: medium (modifies shared live slip and share templates plus client-side DOM state across 25-second HTMX swaps,
where server markup is tested in Go and interactive phone-width behavior requires sandbox verification)

- [x] Wire `LiveProbSnapshotsForSlip` and `progress.BuildSlipChart` into `internal/web/slips.go` for live, settled, and
      share views, render the inline SVG hero chart, leg toggle chips, and inline leg sparklines in
      `web/templates/partials.html` using semantic theme tokens, and add handler tests in `internal/web/slips_test.go`.
- [x] Add tap-to-overlay toggle handling and `htmx:afterSwap` selection persistence in `web/static/app.js`, seed
      multi-stage snapshots in `internal/sandbox/` so local Sunday sandbox stages render live curves, and update
      `docs/concepts/slips.md` to document the live hit chance chart and leg sparklines.

## Reviews

- [x] Phase 1 review: agy@gemini-4-neon-medium
- [x] Phase 3 review: agy@gemini-4-neon-medium
- [x] Final review: agy@gemini-4-neon-medium

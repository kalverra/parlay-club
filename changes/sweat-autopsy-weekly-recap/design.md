# Design: Post-Game Sweat Autopsy and Weekly Club Recap

## Key decisions

- **Approach:** Compute **Sweat Autopsies** in a pure `internal/progress` builder from existing `live_prob_snapshots`
  and graded legs, and compute **Weekly Club Recaps** on demand in `internal/record` across settled Co-Op slips, Versus
  slips (from `slip-modes-versus`), and Pick-Em picks. Generalize the browser's existing `html2canvas` share-card
  handler in `web/static/app.js` so settled slip Autopsy cards and Weekly Club Recap cards share one capture path. We
  ruled out a materialized weekly-recap table + Monday scheduled job (violates the zero-extra-scheduled-job guardrail
  and goes stale on manual leg overrides), LLM-written copy (violates the deterministic plain-Go rule), and server-side
  PNG rendering (adds Cloud Run memory overhead).
- **Touches:** `internal/progress` (pure autopsy extractor), `internal/db` (batched snapshot and week-scoped graded read
  queries, zero schema migrations), `internal/record` (pure weekly recap + superlative rules and `Service` loader),
  `internal/web` (autopsy view model on settled slips and share views, `GET /recap` handler, and entry links on week
  overview and Record Book), `web/templates` (`recap.html` and autopsy/share partials), `web/static` (generalized
  `[data-share-card-image]` capture target), and living docs (`GLOSSARY.md`, `docs/concepts/slips.md`,
  `docs/concepts/record-book.md`, `docs/reference/routes.md`). Live probability sampling, Parlay grade formulas, season
  Record Book tags, and public `/s/{token}` access boundaries stay unchanged.
- **Done when:** Settled Co-Op/Single-Player slips render a Sweat Autopsy card (with peak/dip Hit chance, biggest
  probability swing and play note, and deciding leg/owner, degrading cleanly without snapshots), `GET /recap` renders a
  phone-first cross-mode Weekly Club Recap with deterministic superlatives for any settled week, and tapping **Share**
  on either card captures a clean PNG without private personal wagers or admin controls.

## Context

After `slip-modes-versus` lands, every week in a group can produce three settled streams in SQLite: Co-Op slips (with
`live_prob_snapshots` containing `prob_bps`, `state`, `clock_label`, and `event_note`), Versus slips (ranked against
**The House** by `slips.RankVersus`), and straight-up Pick-Em picks (`pickem_picks`). Today those three streams sit on
separate pages with no post-game autopsy or weekly summary.

### Before

```mermaid
flowchart LR
  DB[("SQLite<br/>slips · legs · live_prob_snapshots · pickem_picks")]
  SlipH["internal/web/slips.go<br/>BuildSlipChartsFromSnapshots"]
  RecSvc["internal/record/service.go<br/>LoadSeason · LoadVersusSeason · LoadPickEmSeason"]
  ShareJS["web/static/app.js<br/>shareSlipCardImage (#slip-share-card only)"]
  DB --> SlipH
  DB --> RecSvc
  SlipH --> SlipUI["Settled slip: curve + result badges"]
  SlipUI --> ShareJS
  RecSvc --> RBUI["Season Record Book tabs only"]
```

Key invariants to preserve:

- **Zero metered API spend & zero SSE:** Settled slip autopsy and `GET /recap` read SQLite and `replay.Cache` only. They
  never kick odds/prop syncs or open SSE streams.
- **Strict group isolation:** `GET /recap` requires authentication and active-group membership; it never leaks another
  group's slips, snapshots, or Pick-Em results.
- **Private wager safety:** Neither the public `/s/{token}` autopsy block nor any captured share card
  (`#recap-share-card` or `#slip-autopsy-share-card`) may render personal dollar wagers or admin controls.
- **Deterministic tone:** All headlines and superlative reasons live in plain Go tables using sharp-friend copy—never
  scolding and never using banned jargon.

## Approach

### After

```mermaid
flowchart TD
  DB[("SQLite (batched reads, no migration)")]
  Autopsy["internal/progress/autopsy.go (NEW)<br/>BuildSweatAutopsy"]
  RecapCore["internal/record/recap.go (NEW)<br/>BuildWeeklyRecap + WeeklyAwards"]
  RecSvc["internal/record/service.go<br/>LoadWeeklyRecap (NEW)"]
  SlipW["internal/web/slips.go + share.go<br/>settled slip & public share autopsy"]
  RecapW["internal/web/recap.go (NEW)<br/>GET /recap?week="]
  ShareJS["web/static/app.js<br/>generalized data-share-target capture"]
  DB -->|"LiveProbSnapshotsForSlip"| Autopsy
  DB -->|"LiveProbSnapshotsForSlips + week queries"| RecSvc
  Autopsy --> SlipW
  Autopsy --> RecapCore
  RecSvc --> RecapCore
  RecapCore --> RecapW
  SlipW --> ShareJS
  RecapW --> ShareJS
```

### 1. Pure Sweat Autopsy (`internal/progress/autopsy.go`)

Add a pure, clock-free builder in `internal/progress` so both `internal/web/slips.go` and `internal/record/recap.go`
derive identical autopsy metrics from the same snapshots and graded legs:

```go
type SweatAutopsy struct {
    Show             bool
    Result           parlay.Result // WON or LOST
    Headline         string        // deterministic sharp-friend summary
    HasSnapshots     bool
    PreGamePct       int
    ExtremeLabel     string // "Peak live chance" (LOST) or "Lowest survival dip" (WON)
    ExtremePct       int
    ExtremeClock     string
    HasSwing         bool
    SwingFromPct     int
    SwingToPct       int
    SwingDeltaPct    int // signed, e.g. -54 or +41
    SwingClock       string
    SwingNote        string
    DecidingLabel    string // "Sole killer", "Clutch leg", or "Legs missed"
    DecidingLeg      string
    DecidingOwner    string
    DecidingOdds     string
    SoleKillerUserID int64
}

func BuildSweatAutopsy(
    slip db.Slip,
    legs []db.Leg,
    userNames map[int64]string,
    snapshots []db.LiveProbSnapshot,
) SweatAutopsy
```

Rules:

- **Eligibility:** Returns `Show: true` only when `slip.Status == db.SlipGraded` and `slip.Result` is `WON` or `LOST`
  (omitted for `PUSH`, open/locked slips, Versus slips with per-player tickets, or empty slips).
- **Snapshot scan:** Filters to combined slip rows (`LegID == nil`), sorted chronologically by `(RecordedAt, ID)`. Skips
  the initial `SCHEDULED` anchor when finding live peaks/troughs unless at least one non-`SCHEDULED` snapshot exists
  (`HasSnapshots` requires `>= 2` slip snapshots with at least one non-terminal or terminal live point).
  - `LOST` slips track the highest non-terminal `ProbBps` (`Peak`) and the largest single negative step
    (`delta <= -500 bps`, falling back to largest absolute step).
  - `WON` slips track the lowest non-terminal `ProbBps` (`Trough`) and the largest single positive step
    (`delta >= +500 bps`, falling back to largest absolute step).
- **Deciding leg:**
  - `LOST` with exactly one `LOST` leg -> `DecidingLabel = "Sole killer"`, capturing leg selection, owner, odds, and
    `SoleKillerUserID`.
  - `LOST` with multiple `LOST` legs -> `DecidingLabel = "Legs missed"`, formatting `"X of Y legs missed"`.
  - `WON` -> `DecidingLabel = "Clutch leg"`, picking the longest-odds `WON` leg (highest `AmericanToDecimal`, tiebreak
    by `Leg.ID`).
- **Graceful degradation:** When `HasSnapshots == false` (no viewer was watching live), `BuildSweatAutopsy` still sets
  `Show: true` with the deciding leg and a snapshot-free headline (e.g., *"One leg short."* or *"Clean cash."*), hiding
  peak/dip and swing rows cleanly.

### 2. Batched DB reads & Weekly Club Recap (`internal/db/`, `internal/record/recap.go`)

Add read-only batched queries with zero schema migrations:

- `internal/db/live_prob_snapshots.go`:
  `LiveProbSnapshotsForSlips(ctx, slipIDs []int64) (map[int64][]LiveProbSnapshot, error)` using an `IN (...)` query
  ordered by `(slip_id, recorded_at, id)`.
- `internal/db/record.go`: `SettledWeeksForGroup(ctx, groupID int64) ([]Week, error)` returning weeks (newest first)
  that have at least one `GRADED` slip (Co-Op or Versus) or at least one decided `pickem_picks` row in `groupID`.

Add pure `internal/record/recap.go` +
`Service.LoadWeeklyRecap(ctx, groupID, requestedWeekID int64) (WeeklyRecap, error)`:

```go
type WeeklyAwardCode string

const (
    AwardWeeklyMVP            WeeklyAwardCode = "weekly_mvp"
    AwardCardiologistNightmare WeeklyAwardCode = "cardiologist_nightmare"
    AwardBrutalBeat           WeeklyAwardCode = "brutal_beat"
    AwardWeeklyTerrorist      WeeklyAwardCode = "weekly_terrorist"
    AwardHouseSlayer          WeeklyAwardCode = "house_slayer"
)

type WeeklyAward struct {
    Code       WeeklyAwardCode
    Title      string
    Tone       string // "praise", "wild", or "roast"
    WinnerName string
    StatLine   string // e.g. "Peaked at 89% in Q4, then -61% on 3rd & 8 sack"
    Detail     string
    SlipID     int64  // optional drill-down link
}
```

Mode summaries & deterministic superlatives:

- **Co-Op summary:** Graded Co-Op slips for `(groupID, weekID)`, W-L(-P) record, active-leg Units P/L, Parlay grade +
  Process vs. Outcome pills, and per-slip `SweatAutopsy`.
- **Versus summary:** Graded Versus slips for `(groupID, weekID)` scored via `slips.RankVersus`, showing Club-vs-House
  tally, each match's winner (or `The House`), and winning combined odds.
- **Pick-Em summary:** Graded Pick-Em picks for `(groupID, weekID)`, group W-L accuracy, and top picker(s).
- **Superlatives (omitted when no entry qualifies):**
  1. **Weekly MVP:** Member with highest decided-leg Hit % across that week's graded Co-Op + Versus legs (minimum 2
     decided legs; tiebreak by longest winning leg odds, won legs, then name). Falls back to longest winning leg at
     `+120` or longer if nobody reaches 2 decided legs.
  2. **Cardiologist's Nightmare:** Settled `WON` Co-Op slip with the lowest non-terminal live Hit chance (`<= 35%`,
     requires snapshots), citing the trough % and clock.
  3. **Brutal Beat:** Settled `LOST` Co-Op slip with the highest non-terminal live Hit chance (`>= 50%`, requires
     snapshots), citing the peak % and biggest swing note.
  4. **Terrorist of the Week:** Member with the highest sole-killer count across lost Co-Op slips that week (tiebreak by
     highest lost-slip combined odds; shared when tied), naming the exact leg.
  5. **House Slayer:** Highest-odds winning Versus ticket that beat **The House** that week (only when a Versus match
     had a casher).

### 3. Routes, phone-first UI, and generalized share capture (`internal/web/`, `web/`)

- **Settled slip & public share:** `slipPageData` in `internal/web/slips.go` already loads `LiveProbSnapshotsForSlip`;
  compute `Autopsy` once and attach it to `SlipView`. Render compact `#slip-autopsy` right below the settled hero card
  on `/slips/{id}`, inside `#slip-share-card` (and public `/s/{token}`), plus a compact `#slip-autopsy-share-card`
  capture target triggered by a **Share Autopsy** button.
- **Weekly Club Recap route (`internal/web/recap.go`, `web/templates/recap.html`):**
  - `GET /recap` (authenticated, active-group scoped, optional `?week={id}`). Defaults to the newest settled week from
    `SettledWeeksForGroup`; renders a friendly empty state if no week has settled yet.
  - Phone-first single column: week switcher bar, **Share Recap** button, then `#recap-share-card` containing the club
    header (`Group · Week N Recap`), compact Co-Op / Versus / Pick-Em score strips, **Weekly Superlatives** cards, and
    notable settled slip rows. No personal dollar wagers or admin controls appear inside `#recap-share-card`.
  - Add slim `"Week N Recap →"` links on `/groups/{id}/week` (when the viewed or latest week has settled results) and in
    the `/record` header.
- **Generalized client capture (`web/static/app.js`):**
  - Extend the `[data-share-card-image]` click handler to read `data-share-target` (default `#slip-share-card`),
    `data-share-filename`, `data-share-title`, and optional `data-share-feedback` (default `#slip-share-feedback`).
  - Keep existing `shareSlipCardImage` behavior on `/slips/{id}` unchanged while letting `/recap` and **Share Autopsy**
    reuse the exact same lazy `html2canvas` loader, 2× scale PNG capture, `navigator.share({ files })` check, and
    download fallback.

## Verification

- Standard suite: `go generate ./... && golangci-lint run ./... && go test -short -race ./...`
- **Autopsy unit matrix (`internal/progress/autopsy_test.go`):** Covers `LOST` with high peak and play-note swing, `WON`
  with deep survival dip, wire-to-wire `WON`, sole-killer vs. multi-loser `LOST`, clutch-leg tie-breaking, `PUSH` /
  `OPEN` / `LOCKED` suppression, and zero-snapshot graceful degradation.
- **Weekly Recap & superlatives tests (`internal/record/recap_test.go`, `internal/record/service_test.go`):** Verifies
  batched snapshot loading (`LiveProbSnapshotsForSlips`), cross-mode isolation (Co-Op, Versus, Pick-Em), deterministic
  tie-breaking for every award, omission of unqualified awards, and clean empty-week handling.
- **Web handler & privacy tests (`internal/web/recap_test.go`, `internal/web/share_test.go`):** Confirms `GET /recap`
  enforces auth and group boundaries (404/empty on another group's week), omits personal wagers from `#recap-share-card`
  and `#slip-autopsy-share-card`, renders Autopsy on settled `/slips/{id}` and public `/s/{token}`, and triggers zero
  metered refresh calls.
- **Manual phone check (375 px):** Verify in offline sandbox mode that settled slip Autopsy, `/recap`, and downloaded
  PNGs from both **Share Autopsy** and **Share Recap** fit cleanly with no clipped text, broken theme colors, or leaked
  wager values.

## Risks

- **Sparse live snapshots on quiet Sundays:** If nobody viewed a live slip during games, `live_prob_snapshots` may have
  zero or one row. *Mitigation:* `BuildSweatAutopsy` degrades cleanly to deciding-leg + headline, and snapshot-based
  weekly awards (`Cardiologist's Nightmare`, `Brutal Beat`) omit themselves rather than fabricating fake percentages.
- **Client `html2canvas` rendering quirks with inline SVG or CSS variables:** Some mobile browsers handle SVG elements
  inside `html2canvas` unevenly. *Mitigation:* Reuse the exact `onclone` and computed background handling already proven
  on `#slip-share-card` (which already captures the live SVG curve), and verify downloaded PNGs in sandbox mode.
- **Versus/Co-Op boundary drift after `slip-modes-versus`:** Mixing Versus legs into Co-Op sole-killer counts would
  mislabel awards. *Mitigation:* Explicitly filter Co-Op-only awards (`Terrorist of the Week`, snapshot slip swings) to
  `mode == 'coop'` while keeping `House Slayer` Versus-only and `Weekly MVP` cleanly scoped.

## TODO

### Phase 1: Sweat Autopsy builder and settled slip display

Complexity: medium (pure snapshot swing/peak extraction, deciding-leg attribution, and wiring into settled slip and
public share views without leaking wagers)

Risk: low (read-only over existing `live_prob_snapshots` and legs, with direct Go unit and HTTP handler verification)

- [x] Implement pure `progress.BuildSweatAutopsy` in `internal/progress/autopsy.go` with unit tests covering
      `WON`/`LOST` peak/trough extraction, biggest swing with play notes, sole-killer and clutch-leg attribution,
      snapshot-free degradation, and non-settled/push suppression.
- [x] Wire `Autopsy` into settled Co-Op/Single-Player views in `internal/web/slips.go` and `internal/web/share.go`,
      render the phone-first `#slip-autopsy` card on settled `/slips/{id}`, `#slip-share-card`, and `/s/{token}` with
      handler tests, and document **Sweat Autopsy** in `GLOSSARY.md` and `docs/concepts/slips.md`.

### Phase 2: Cross-mode Weekly Club Recap service, superlatives, and route

Complexity: medium (coordinates batched snapshot/week DB queries, cross-mode Co-Op/Versus/Pick-Em aggregation, and
deterministic superlative tie-breaking across packages)

Risk: medium (touches group-scoped routing across three game modes and relies on `slip-modes-versus` Versus ranking
contracts)

- [x] Add `LiveProbSnapshotsForSlips` in `internal/db/live_prob_snapshots.go` and `SettledWeeksForGroup` in
      `internal/db/record.go` with SQLite tests verifying ordering, empty-slice safety, and strict group scoping.
- [x] Implement pure `record.BuildWeeklyRecap` (Co-Op, Versus, and Pick-Em rollups plus deterministic Weekly
      Superlatives) in `internal/record/recap.go` and `Service.LoadWeeklyRecap` in `internal/record/service.go`, with
      unit and service tests covering award thresholds, ties, missing snapshots, and empty modes.
- [x] Mount authenticated `GET /recap` (`?week=`) in `internal/web/recap.go` and `web/templates/recap.html`, add entry
      links on `/groups/{id}/week` and `/record` when settled weeks exist, verify auth/group isolation and zero metered
      sync in handler tests, and update `docs/concepts/record-book.md`, `docs/reference/routes.md`, and `GLOSSARY.md`.

### Phase 3: Reusable share-card capture for Autopsy and Weekly Recap

Complexity: low (extends existing `html2canvas` click handler with target attributes and adds two static capture
templates)

Risk: medium (client-side `html2canvas` PNG rendering and `navigator.share` fallback on mobile browsers have partial
automated coverage)

- [x] Generalize `[data-share-card-image]` in `web/static/app.js` to accept `data-share-target`, `data-share-filename`,
      `data-share-title`, and `data-share-feedback` while keeping `#slip-share-card` behavior intact.
- [x] Add `#recap-share-card` with **Share Recap** on `web/templates/recap.html` and `#slip-autopsy-share-card` with
      **Share Autopsy** on settled slip partials, verifying via handler tests that private wagers and admin controls are
      absent from both capture targets and updating `docs/concepts/slips.md` and `docs/concepts/record-book.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium

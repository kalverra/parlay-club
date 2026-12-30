# Design: Track and show line movement

## Key decisions

- **Approach:** Persist deduplicated pre-game snapshots for primary markets (`is_alt = 0`) in a new `odds_history` table
  inside existing `Store.UpsertOdds` writes (zero extra paid API calls), and persist per-member placement snapshots in a
  new `leg_placement_snapshots` table whenever a member marks a slip placed or saves a wager. Route all direction math
  through one pure, market-aware, perspective-aware helper (`CompareQuote` / `EvaluateMovement`) and render every badge
  and detail popover through one shared `line-movement` template partial pairing every price with its Hit chance `%`.
  Ruled out storing every duplicate tick (bloats SQLite), storing one slip-wide placement column on `legs` (breaks when
  Co-Op members place at different times or in Versus), and reusing raw numeric `↑`/`↓` arrows without perspective
  separation (inverts favorable vs. unfavorable between buying now and holding an already-placed ticket).
- **Touches:** `internal/db` (migration `0052_line_movement.sql`, `UpsertOdds` history recording, `PruneSettledWeeks`
  pruning, placement snapshot queries), `internal/slips` (`SetPlaced`, `SetWager`, `clearPlacedForEdit`),
  `internal/analyzer` (pure market/perspective movement helper and Hit chance lookup), `internal/board` (attach opening
  snapshots to rows), `internal/web` (shared `LineMovementView`, pick board, open slip, locked/placed slip, tray, share
  redaction), `web/templates/partials.html`, `internal/sandbox/reset.go`, `internal/prodclone/rewind.go`, and living
  docs (`docs/reference/schema.md`, `docs/concepts/slips.md`, `docs/concepts/data-refresh.md`). Must not add new paid
  API calls, scheduled polling jobs, or change how `syncUnplacedLegLines`, Parlay grade, or Price tag are scored.
- **Done when:** A pre-game odds sync records a deduplicated first-seen and changed snapshot in SQLite with zero extra
  paid requests; marking a slip placed (or saving a wager) snapshots each leg's live line, price, and Hit chance for
  that member; pick-board rows show neutral `Opened → Now` movement when a primary line shifts; unplaced open/locked
  legs show whether the live book is better or worse to buy now; placed legs show whether the market moved in the
  member's favor or against their placed ticket; public share pages omit per-member placement snapshots; and all prices
  stay paired with a percent Hit chance.

## Context

Today `odds` (`internal/db/odds.go`) keeps only the newest snapshot per `(game_id, is_prop)` bucket—`oddsync` calls
`Store.UpsertOdds` followed by `Store.PruneSupersededOdds`. `historical_lines` (`0048_historical_lines.sql`) captures
only closing consensus lines when `Store.PruneSettledWeeks` deletes prior-week `odds` rows, with no American price, no
side, and no opening quote. `live_prob_snapshots` runs only after kickoff.

Pre-kickoff drift currently splits across three disconnected paths:

- `refresh.syncUnplacedLegLines` (`internal/refresh/leg_lines.go`) updates `legs.line`, `legs.selection`, `legs.odds`,
  and `legs.original_line` before anyone places (Co-Op) or before the leg owner places (Versus), freezing once placed.
- `board.OverlayMine` (`internal/board/board.go`) produces plain drift text (`Slip -3.5 · now -4.5`) for picked rows on
  the board and tray, with no opening-line history for unpicked rows.
- `buildLegDrift` / `mergeExportDrifts` (`internal/web/slips.go`, `internal/web/export.go`) emit numeric-only `↑` / `↓`
  `LegDriftView` pills rendered only on pre-kickoff locked slips (`web/templates/partials.html`), while open slips omit
  movement entirely.

Key codebase invariants this design must obey:

- **Placement is per-member (`slip_members.placed_at`),** set by `slips.Service.SetPlaced` (`POST /slips/{id}/placed`)
  and implicitly by `slips.Service.SetWager` (`PUT /slips/{id}/wagers/me` on non-`OPEN` slips), and cleared by
  `SetPlaced(false)` or `clearPlacedForEdit`.
- **Every rendered price must show its Hit chance `%`** via `{{template "price-chance" ...}}` or
  `analyzer.FormatOddsWithImplied`; AST and template tests in `internal/web/template_price_guard_test.go` and
  `internal/analyzer/price_guard_test.go` fail on raw `formatOdds` or `parlay.ImpliedProb` outside `internal/analyzer`.
- **SQLite lifecycle hygiene:** `internal/sandbox/reset.go` (`resetStatements`), `internal/prodclone/rewind.go`
  (`dropRowsAfter`, `dropUnsyncedSlate`), and `Store.PruneSettledWeeks` must know about every new table that references
  `games`, `slips`, or `legs`.
- **Versus privacy:** `internal/web` reads legs only via `slips.LoadView` / `LoadViews` / `LoadPicks`, never raw
  `LegsForSlip`. Public `/s/{token}` uses viewer `0` and must never expose per-member placement snapshots.

## Approach

### Before

```mermaid
flowchart TD
  SYNC["oddsync.writeOdds / writeOddsProps"] --> UPSERT["Store.UpsertOdds -> odds"]
  UPSERT --> PRUNE["PruneSupersededOdds (drops old quotes)"]
  UPSERT --> LEGSYNC["syncUnplacedLegLines -> legs.original_line"]
  UPSERT --> BOARD["board.OverlayMine (saved vs now text)"]
  UPSERT --> EXP["export.Plan -> numeric ↑/↓ on locked slips only"]
  OPEN["Open slip template"] -.->|"shows nothing"| NONE["No movement UI"]
```

### After

```mermaid
flowchart TD
  SYNC["oddsync.writeOdds / writeOddsProps"] --> UPSERT["Store.UpsertOdds"]
  UPSERT --> ODDS[("odds (latest)")]
  UPSERT -->|"pre-kickoff, is_alt=0, changed only"| HIST[("odds_history")]
  PLACE["slips.SetPlaced / SetWager"] -->|"snapshot current market or leg"| PSNAP[("leg_placement_snapshots")]
  CLEAR["SetPlaced(false) / clearPlacedForEdit"] -->|"delete member rows"| PSNAP
  ODDS --> EVAL["analyzer.EvaluateMovement<br/>(market + perspective rules)"]
  HIST --> EVAL
  PSNAP --> EVAL
  EVAL --> VIEW["web.LineMovementView + {{template \"line-movement\"}}"]
  VIEW --> PICKUI["Pick board & tray"]
  VIEW --> OPENUI["Open slip legs"]
  VIEW --> LOCKEDUI["Locked / placed slip legs"]
```

### 1. Schema (`internal/db/migrations/0052_line_movement.sql`)

Add two compact tables:

```sql
CREATE TABLE odds_history (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  game_id     TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  book        TEXT NOT NULL,
  market_type TEXT NOT NULL,
  team        TEXT NOT NULL DEFAULT '',
  player_name TEXT NOT NULL DEFAULT '',
  side        TEXT NOT NULL,
  line_key    TEXT NOT NULL DEFAULT '',
  line        REAL,
  price       INTEGER NOT NULL,
  recorded_at TEXT NOT NULL
);
CREATE INDEX idx_odds_history_lookup
  ON odds_history (game_id, book, market_type, team, player_name, side, line_key, id);
CREATE INDEX idx_odds_history_game_time
  ON odds_history (game_id, recorded_at);

CREATE TABLE leg_placement_snapshots (
  slip_id     INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  leg_id      INTEGER NOT NULL REFERENCES legs(id) ON DELETE CASCADE,
  book        TEXT NOT NULL DEFAULT '',
  line        REAL,
  price       INTEGER NOT NULL,
  hit_pct     INTEGER CHECK (hit_pct IS NULL OR (hit_pct BETWEEN 1 AND 99)),
  placed_at   TEXT NOT NULL,
  PRIMARY KEY (slip_id, user_id, leg_id)
);
CREATE INDEX idx_leg_placement_snapshots_user_slip
  ON leg_placement_snapshots (slip_id, user_id);
```

**Why this shape:**

- `odds_history` records only `is_alt = 0` primary rows for pre-kickoff (`status = 'SCHEDULED'` and
  `recorded_at < kickoff_utc`) games inside `Store.UpsertOdds` (in the same chunked write transaction). For each
  incoming primary row, a prepared lookup checks the latest `(line, price)` in `odds_history` for that key (using
  `idx_odds_history_lookup` with `ORDER BY id DESC LIMIT 1`); it inserts a row only when no prior snapshot exists (first
  seen) or `line` or `price` changed. No extra API calls, no duplicate ticks, and `Store.PruneSettledWeeks` deletes
  `odds_history` for settled prior weeks right alongside `odds` so SQLite stays bounded.
- `leg_placement_snapshots` keys by `(slip_id, user_id, leg_id)` so each member gets an exact snapshot of the line,
  price, and Hit chance they personally placed—supporting staggered Co-Op placement, Versus private tickets, and exact
  `is_alt = 1` legs (which compare price-only at the same `line_key` against current `odds`).
- Add `DELETE FROM leg_placement_snapshots;` and `DELETE FROM odds_history;` to `internal/sandbox/reset.go`
  (`resetStatements`), and delete by `recorded_at > cutoff` / `placed_at > cutoff` and dropped `game_id`/`slip_id` in
  `internal/prodclone/rewind.go`.

### 2. Placement snapshot lifecycle (`internal/slips`)

```mermaid
sequenceDiagram
  participant User
  participant Slips as slips.Service
  participant Store as db.Store
  participant Analyzer as analyzer.FairProbResolver

  User->>Slips: SetPlaced(true) or SetWager(non-OPEN)
  Slips->>Store: Load slip legs (viewer's legs for Versus, all legs for Co-Op) + current week odds + user home_book
  Slips->>Analyzer: Resolve Hit chance for each leg's live quote
  Slips->>Store: UpsertLegPlacementSnapshots(slipID, userID, snapshots) in Tx with SetPlacedAt
  User->>Slips: SetPlaced(false) or edit leg (clearPlacedForEdit)
  Slips->>Store: DeleteLegPlacementSnapshots(slipID, userID or all) in Tx
```

- When capturing a placement snapshot for `(slipID, userID)`:
  - For Co-Op / Single-Player: snapshot every leg on the slip.
  - For Versus: snapshot only `userID`'s legs (never reading or snapshotting opponent legs; note also that `SetWager` on
    an `OPEN` Versus slip whose entry is valid should mirror `SetPlaced` if it marks placed, or only snapshot when
    `placed_at` is actually set).
  - Quote resolution per leg (preferring live market at placement time so Member B placing later gets Member B's quote):
    1. Match current `odds` row for `user.HomeBook` (or FanDuel / DraftKings consensus if `HomeBook` is empty) matching
       the leg's canonical selection and `is_alt` / `line_key`.
    2. Fall back to the leg's stored `(leg.Line, leg.Odds)` when no live book quote exists (e.g., `OTHER`, kicked off,
       or unloaded props).
  - Resolve `hit_pct` via `analyzer.NewFairProbResolver(weekOdds).HitChance(snapshotLeg)` (rounded whole percent
    `1..99`, falling back to `HitChanceFromPrice` when unquoted).
- Deleting/clearing placement:
  - `SetPlaced(actorID, slipID, false)` deletes `leg_placement_snapshots` for `(slipID, actorID)`.
  - `clearPlacedForEdit` deletes all snapshots for `slipID` (Co-Op) or `(slipID, actorID)` (Versus).
  - Deleting a leg or slip cascades automatically via foreign keys.
- Expose `PlacementSnapshots map[int64]db.LegPlacementSnapshot` on `slips.ViewerView` (loaded inside `slips.LoadView`
  only for `viewerID > 0`, so viewer `0` on `/s/{token}` always receives `nil`!).

### 3. Market- and perspective-aware direction math (`internal/analyzer/movement.go`)

Define one pure, deterministic comparison seam in `internal/analyzer` (keeping all `parlay.ImpliedProb` /
`parlay.AmericanToDecimal` calls inside `internal/analyzer` to satisfy `TestOnlyTheAnalyzerTurnsPricesIntoChances`):

```go
type MovePerspective string
const (
    MovePerspectiveMarket   MovePerspective = "market"   // Unpicked board row: neutral Opened -> Now
    MovePerspectiveUnplaced MovePerspective = "unplaced" // Saved/open leg before placing: better/worse to buy now
    MovePerspectivePlaced   MovePerspective = "placed"   // Placed leg: moved in your favor / against you
)

type MoveDirection string
const (
    MoveFavorable   MoveDirection = "favorable"
    MoveUnfavorable MoveDirection = "unfavorable"
    MoveNeutral     MoveDirection = "neutral"
)

type QuotePoint struct {
    Line  *float64
    Price int
    Hit   HitChance // computed via analyzer fair reference or implied fallback
}

type LineMovement struct {
    Perspective MovePerspective
    Direction   MoveDirection
    NumericDir  string // "up", "down", or "" (for neutral market shift arrow)
    LineChanged bool
    PriceOnly   bool
    From        QuotePoint
    To          QuotePoint
}
```

**Deterministic direction rules (`CompareQuote` + perspective flip):**

1. Return `MoveNeutral` (no badge) for `market.Other`, missing/zero prices, or when neither threshold clears:
   - Line threshold: `|toLine - fromLine| >= 0.5` (for markets with lines; alt legs `is_alt = true` compare exact-line
     price only and ignore mismatched lines).
   - Price-only threshold (when line is nil or equal within `0.001`):
     `|ImpliedProb(toPrice) - ImpliedProb(fromPrice)| >= 0.015` (1.5 percentage points, scale-invariant across `-300`
     chalk and `+300` longshots; filters out `-110 → -112` vig jitter).
2. Compute `buyDelta` (`+1` if `To` is better for someone buying right now than `From`, `-1` if worse, `0` if flat):
   - **`SPREAD`**: higher numeric line is easier to cover (`-2.5 > -3.5`, `+3.5 > +2.5`) → `toLine > fromLine` is `+1`,
     `toLine < fromLine` is `-1`.
   - **`OVER`** (`TOTAL`, `TEAM_TOTAL`, O/U player props): lower numeric line is easier to hit (`43.5 < 45.5`) →
     `toLine < fromLine` is `+1`, `toLine > fromLine` is `-1`.
   - **`UNDER`** (`TOTAL`, `TEAM_TOTAL`, O/U player props): higher numeric line is easier to hit (`45.5 > 43.5`) →
     `toLine > fromLine` is `+1`, `toLine < fromLine` is `-1`.
   - **Price-only** (`ML`, `ANYTIME_TD`, or equal line on any market): higher decimal payout
     (`AmericanToDecimal(to) > AmericanToDecimal(from)`) is `+1` (better price to buy now), lower decimal payout is
     `-1`.
3. Map `buyDelta` by perspective:
   - `MovePerspectiveMarket`: `Direction = MoveNeutral` (no red/green judgment before choosing a side), `NumericDir` =
     `"up"` / `"down"` from line (or implied chance for price-only).
   - `MovePerspectiveUnplaced`: `buyDelta > 0` → `MoveFavorable` (`"Better now"`), `buyDelta < 0` → `MoveUnfavorable`
     (`"Worse now"`).
   - `MovePerspectivePlaced`: flip the sign (`buyDelta < 0` means the market steamed past your ticket, so your locked
     number/price is better than today's market → `MoveFavorable`, `"In your favor"`; `buyDelta > 0` →
     `MoveUnfavorable`, `"Against you"`).

### 4. One shared display component (`web/templates/partials.html` + `internal/web/movement.go`)

Build one `LineMovementView` in `internal/web/movement.go` rendered by `{{define "line-movement"}}`:

- **Compact pill** (`data-line-movement="{{.Direction}}"`, `data-movement-perspective="{{.Perspective}}"`):
  - Neutral market shift (pick board line header / unpicked single-side row): muted pill
    (`border-line-strong bg-surface-2 text-ink-muted`), e.g., `Opened -2.5 → -3.5` or `43.5 → 45.5`.
  - Unplaced favorable / unfavorable (open slip, tray, unplaced locked slip, picked board row):
    `border-positive bg-positive-soft text-positive-ink` (`Better now · -2.5`) or
    `border-warning bg-warning-soft text-warning-ink` (`Worse now · -3.5`).
  - Placed favorable / unfavorable (placed slip legs): `border-positive bg-positive-soft text-positive-ink`
    (`In your favor`) or `border-danger bg-danger-soft text-danger-ink` (`Against you`).
- **One-tap detail disclosure (`<details>`)** (only when movement exists; zero clutter when steady):
  - Shows a 2-row plain-English comparison using `{{template "price-chance" .FromPriceChance}}` and
    `{{template "price-chance" .ToPriceChance}}` so every price automatically shows its Hit chance `%` and passes
    `TestTemplatesPairEveryPriceWithAChance`!
    - Example (placed): `Placed: Over 43.5  [52% -110]` / `Now: Over 45.5  [50% -110]` + one-line caption
      (`"The line moved up after you placed, so your 43.5 is easier to hit."`).
    - Example (unplaced): `Saved: KC -2.5  [52% -110]` / `Now: KC -3.5  [49% -110]` + caption
      (`"The line moved against buying now; sync to update your slip."`).
    - Example (pick board market shift): `First seen: 43.5  [51% -110]` / `Now: 45.5  [50% -110]`.
- **Surfaces wired through `{{template "line-movement" .}}`:**
  1. **Pick board (`internal/board`, `internal/web/pick.go`):** `board.Loader.LoadWeek` loads first-seen `odds_history`
     for the week (one indexed query per week, cached alongside `OddsVersion`) and attaches `OpeningLine`/`OpeningPrice`
     to primary `board.Row`s. Paired O/U row headers show neutral market line shift when `>= 0.5` moved; single-side
     unpicked rows (ML/ATD) show neutral price shift when `>= 1.5%` moved; picked rows upgrade `pick-drift-strip` and
     tray drift pills to use `LineMovementView` (keeping the 1-tap **Sync line** button!).
  2. **Open slips (`web/templates/partials.html`):** Render `{{template "line-movement" .Movement}}` on each open Co-Op
     and Versus leg row when the current market (or persisted `original_line`) moved meaningfully from the saved leg,
     and include first-seen open in the detail when available.
  3. **Locked & placed slips (`internal/web/slips.go`, `internal/web/export.go`, `web/templates/partials.html`):**
     Replace the raw numeric `LegDriftView` pill on locked leg rows with `{{template "line-movement" .Movement}}`:
     - If the signed-in viewer has a `leg_placement_snapshots` row for that leg: compare
       `PlacedSnapshot → CurrentMarket` (or final pre-kickoff quote once started/live) with `MovePerspectivePlaced`
       (`In your favor` / `Against you`).
     - If the viewer has not placed yet (or on public share `/s/{token}` where viewer is `0`): compare saved/original
       leg against current market with `MovePerspectiveUnplaced` (`Better now` / `Worse now`), preserving
       book-attributed labels (`DK`, `FD`) on split-book disagreements and the quiet `"N lines moved"` footer note.

## Verification

- **Standard checks:** `go generate ./... && golangci-lint run ./... && go test -race ./...` (covers
  `TestTemplatesPairEveryPriceWithAChance`, `TestFormatOddsCallSitesAreListed`,
  `TestOnlyTheAnalyzerTurnsPricesIntoChances`, `TestEngagementTrackNamesAreValid`, and
  `TestVersusHiddenLegLeaksOnNoSlipOrLegRoute`).
- **Direction-math matrix:** Table-driven unit tests in `internal/analyzer/movement_test.go` covering every market
  family (`SPREAD` favorite & underdog, `TOTAL`/`TEAM_TOTAL`/prop `OVER` & `UNDER`, `ML` favorite & underdog,
  `ANYTIME_TD`, same-line price move, alt exact-line price move, `OTHER`) across all three perspectives (`market`,
  `unplaced`, `placed`), plus threshold boundary tests (`0.5` line move, `1.5%` implied-prob move, and sub-threshold
  jitter ignored).
- **Storage & free-tier guard:** Integration tests verifying `Store.UpsertOdds` writes a first-seen snapshot, skips
  identical repeated upserts, appends on real line/price changes, skips `is_alt = 1` and kicked-off/non-`SCHEDULED`
  games, prunes settled prior weeks in `PruneSettledWeeks`, and makes zero extra provider calls during `oddsync`.
- **Placement lifecycle & privacy:** Integration tests verifying `SetPlaced(true)` and `SetWager` create per-member
  `leg_placement_snapshots` (including staggered Co-Op placement by two members at different quotes, and Versus member
  isolation), `SetPlaced(false)` and `clearPlacedForEdit` delete snapshots, and `GET /s/{token}` never leaks placement
  snapshots.
- **Sandbox & prodclone hygiene:** Verify `sandbox.Reset` and `prodclone` rewind tests pass cleanly with populated
  `odds_history` and `leg_placement_snapshots` rows.
- **Visual check (375px phone & desktop):** Inspect pick board, open slip, and locked/placed slip in `SUNDAY_SANDBOX=1`
  across both `paper-turf` and `redzone` themes to verify badge wrapping, tap-to-open detail readability, and Hit chance
  `%` pairing.

## Risks

- **Sign inversion across markets or perspectives:** Reversing Over vs. Under or pre-placement vs. post-placement would
  actively mislead friends. Mitigated by one pure `CompareQuote` function with explicit `MovePerspective` flip and an
  exhaustive table-driven test matrix.
- **SQLite growth from `odds_history`:** Unbounded history would bloat Litestream snapshots. Mitigated by recording only
  pre-kickoff `is_alt = 0` rows, deduplicating unchanged `(line, price)` quotes, and pruning settled prior weeks in
  `PruneSettledWeeks`.
- **Forgotten FK cleanup in sandbox or prodclone:** Foreign keys on `games`/`slips`/`legs` would fail `sandbox.Clear` if
  omitted from `resetStatements`. Mitigated by updating `internal/sandbox/reset.go` and `internal/prodclone/rewind.go`
  in Phase 1 alongside the migration.
- **Template price-guard failures:** Rendering before/after American odds outside `{{template "price-chance" ...}}`
  breaks CI. Mitigated by routing every price in `LineMovementView` through `PriceChanceView` and `newPriceChanceView`.

## TODO

### Phase 1: Schema, pre-game odds history, and placement snapshot storage

Complexity: medium (coordinates SQLite migration, deduplicated writes inside chunked `UpsertOdds`, settled-week pruning,
and sandbox/prodclone cleanup)

Risk: medium (touches core `UpsertOdds` write path and foreign-keyed tables where missed cleanup breaks sandbox reset or
rewind)

- [x] Add migration `0052_line_movement.sql` creating `odds_history` and `leg_placement_snapshots`, wire deduplicated
      pre-kickoff primary-market (`is_alt = 0`) snapshot recording into `Store.UpsertOdds`, add first-seen week history
      queries (`FirstSeenOddsForWeek`) and placement snapshot CRUD on `db.Store`, prune settled-week `odds_history` in
      `Store.PruneSettledWeeks`, update `internal/sandbox/reset.go` and `internal/prodclone/rewind.go`, update
      `docs/reference/schema.md` and `docs/concepts/data-refresh.md`, and add store, prune, sandbox, and rewind tests.

### Phase 2: Per-member placement capture and market-aware movement evaluator

Complexity: medium (spans `internal/slips` placement/wager/edit hooks, `internal/analyzer` perspective math, and Versus
privacy boundaries)

Risk: medium (sign-inversion bugs or missed placement clear hooks would misreport favorable vs. unfavorable moves)

- [x] Add `internal/analyzer/movement.go` (`EvaluateMovement`, `CompareQuote`, noise thresholds, and `HitChance`
      integration) with exhaustive table-driven unit tests across spreads, totals, moneylines, props, alt lines, and all
      three perspectives (`market`, `unplaced`, `placed`).
- [x] Hook `slips.Service.SetPlaced`, `SetWager`, and `clearPlacedForEdit` to capture and clear
      `leg_placement_snapshots` (respecting Co-Op staggered placement and Versus member isolation), attach viewer-only
      `PlacementSnapshots` in `slips.LoadView` (omitted when `viewerID == 0`), and add service and privacy tests.

### Phase 3: Unified movement badge across pick board, open slips, and placed slips

Complexity: medium (integrates cached opening history into `board.Loader` and replaces inconsistent drift displays
across pick board, tray, open slip, and locked/placed slip with one component)

Risk: medium (shared UI partial across multiple screens with `price-chance` and engagement-tracking template guards,
plus phone-width layout verification)

- [x] Attach cached first-seen opening quotes to primary rows in `internal/board/loader.go` and add
      `internal/web/movement.go` + shared `{{template "line-movement" ...}}` partial in `web/templates/partials.html`
      (pairing every before/after price via `price-chance`), wiring it into pick-board rows and tray drift strips while
      keeping **Sync line** intact, with board and pick handler tests.
- [x] Wire `{{template "line-movement" ...}}` into open slip legs and locked/placed slip legs (replacing numeric-only
      `LegDriftView` while preserving split-book attribution, the quiet export drift count, and share-page redaction of
      per-member placement snapshots), update `docs/concepts/slips.md`, and add slip/export/share rendering tests.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [ ] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4

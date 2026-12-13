# Design: Locked slip game view and line drift

## Key decisions

- **Approach:** Populate a dedicated `LockedGames` game-grouped slice on `SlipView` for pre-kickoff locked slips (sorted
  chronologically by kickoff with a trailing `"Other legs"` group for unlinked picks). Persist pre-kickoff book line
  moves into SQLite (`legs.line`, `legs.selection`, `legs.odds`, plus a new nullable `legs.original_line`) when nobody
  has marked the slip placed yet (`Placed == 0`) and DraftKings/FanDuel agree on the new line or only one book quotes
  the market, so Live tracking, auto-grading, combined odds, and Record Book all reflect the line the group actually
  places. Freeze the DB row once anyone marks placed or kickoff begins, and do not mutate the DB on split-book
  disagreements; in those cases, still surface a compact directional indicator (`↑` / `↓`) beside the line from live
  export plans. Ruled out a view-only line swap (would cause Live and auto-grading to grade against the stale line) and
  ruled out mutating legs after someone placed (would corrupt a ticket someone already bought).
- **Touches:** `internal/db` (migration `0035_leg_original_line.sql`, `Leg.OriginalLine`, `SyncLegLine`),
  `internal/refresh` (unplaced leg-line sync after odds upserts), `internal/web` (`slips.go`, `export.go`,
  `protection.go`, and their tests), `web/templates/partials.html`, and living docs (`docs/concepts/slips.md`,
  `docs/concepts/export.md`, `docs/reference/schema.md`). Must not change open-slip picking layout, Live in-game layout,
  public `/s/{token}` share cards, Record Book UI, or `internal/analyzer` math.
- **Done when:** A pre-kickoff locked slip on a 375px phone groups legs by game in kickoff order with matchup and
  kickoff headers and compact picker attribution; unplaced consensus or single-book line moves persist to SQLite so the
  slip, Live screen, and auto-grader all use the live line while showing a compact `↑` / `↓` indicator beside the
  selection; post-placement or split-book moves keep the DB row frozen and show a directional book-attributed indicator;
  the export footer shows a single quiet `N line(s) moved since lock` note (zero duplicated raw drift lines); any voted
  risk vibe folds into a header chip; the header shows `N legs · M members` with `+ New slip` in `⋯` when no sibling
  tabs exist; and the FanDuel and DraftKings buttons lead cleanly above the Placed bar.

## Context

On a pre-kickoff locked slip (`slip.Status == db.SlipLocked && !page.LiveMode`), `#slip-panel` renders one unified
ticket card in `web/templates/partials.html` (lines 763–1036) with `#slip-export` embedded inline at the bottom. Odds
refreshes in `internal/refresh` (`sources.go`, `research.go`) commit via `tx.UpsertOdds` and then call
`s.publishWeek(ctx, weekID)` to emit `slip-updated` over SSE. Three HTTP paths render the slip and export partials:

```mermaid
flowchart LR
  SYNC["refresh UpsertOdds"] --> LINE["syncUnplacedLegLines (Placed == 0)"]
  LINE --> PUB["publishWeek -> SSE slip-updated"]

  GET["GET /slips/{id}"] --> SV["slipView -> buildSlipPage"]
  GET --> EV1["exportView"]
  SV --> PAGE["slip.html (#slip-panel + #slip-export)"]
  EV1 --> PAGE

  PANEL["renderPanel (SSE, finalize, reopen, grade)"] --> SPD["slipPageData -> buildSlipPage"]
  PANEL --> EV2["exportView (when locked pre-kickoff)"]
  SPD --> PART1["slip-panel partial"]
  EV2 --> PART1

  PLACED["POST /slips/{id}/placed & GET /slips/{id}/export"] --> EV3["exportView"]
  EV3 --> PART2["slip-export partial only"]
```

Key constraints and invariants:

- **Zero extra external API calls:** Line syncing reads only cached SQLite `odds` rows already written by `UpsertOdds`.
- **Placement freeze:** Once any slip member has `PlacedAt != nil`, auto-syncing never mutates `legs`, preventing silent
  edits to tickets already placed at a sportsbook.
- **SSE swap safety:** In pre-kickoff inline mode, `#slip-panel` owns `hx-trigger="slip-updated from:body"` while
  `#slip-export` omits that trigger so they never race. `POST /slips/{id}/placed` swaps `#slip-export` alone without
  re-rendering the legs above it.
- **Leg anchor preservation:** **Construction linter** banners link directly to `#slip-leg-{{.ID}}`. Grouping legs by
  game must keep `id="slip-leg-{{.ID}}"` on every leg row.
- **Standalone / fallback export:** Live-mode slips render `#slip-export` non-inline inside a collapsed drawer, and
  slips where any book lacks a combined URL render stacked per-book blocks. Both paths must stay functional and
  readable.

## Approach

### 1. Game-grouped locked legs (`LockedGameGroup`)

Add `LockedGames []LockedGameGroup` and `LegCount int` to `SlipView`, plus `OwnerFirstName string` and
`Drift *LegDriftView` to `LegView` in `internal/web/slips.go`.

```go
type LockedGameGroup struct {
	GameID       string // "" for unlinked OTHER legs
	Matchup      string // e.g. "IND @ PHI" or "Other legs"
	AwayTeam     string
	HomeTeam     string
	AwayLogo     string
	HomeLogo     string
	KickoffISO   string // RFC3339 UTC for <time> formatting
	KickoffLabel string // e.g. "Sun 1:00 PM"
	Legs         []LegView
}
```

Inside `buildSlipPage`, when `slip.Status == db.SlipLocked && !liveMode`, call
`buildLockedGames(legs, allWeekGames, media, legViewByID)`:

- Map each leg to its `db.Game` (or `""` if `GameID == nil` or absent from `allWeekGames`).
- Sort game groups by `Kickoff` ascending (tie-break by `GameID`), placing the unlinked `"Other legs"` group last.
- Within each game group, order game-line markets (`SPREAD`, `TOTAL`, `MONEYLINE`, `TEAM_TOTAL`) ahead of player props
  and tie-break by `Leg.ID` ascending so a game total sits cleanly above player props from the same game.
- Populate `OwnerFirstName` from the first whitespace-delimited token of `Owner.Name` (falling back to `Owner.Name`).
- In `web/templates/partials.html`, replace the `{{range .Slip.Members}}` loop inside the pre-kickoff locked card with
  `{{range .Slip.LockedGames}}`:
  - Section header: matchup team logos (when linked), `Matchup`, and `<time datetime="{{.KickoffISO}}">` kickoff label
    on the right.
  - Leg rows: keep `id="slip-leg-{{.ID}}"`, player portrait or team logo, side badge + selection + compact directional
    drift indicator + odds leading, compact picker avatar (`h-5 w-5`) + `OwnerFirstName` right-aligned on the top line,
    and lighter secondary metadata row (**Hit chance**, **Price tag**, and `bet-research-control` with `"Pill" false`).

### 2. Persisting unplaced book line moves (`original_line` + `syncUnplacedLegLines`)

```mermaid
flowchart TD
  UPSERT["Odds committed in SQLite"] --> CHECK{"Slip non-graded & Placed == 0?"}
  CHECK -- No --> FREEZE["Leave DB row frozen (UI shows live drift only)"]
  CHECK -- Yes --> MATCH["Match FD & DK live lines via export.Plan"]
  MATCH --> AGREE{"Books agree OR single-book quote?"}
  AGREE -- No --> SPLIT["Leave DB row untouched (UI shows split-book indicator)"]
  AGREE -- Yes --> DIFF{"Live line != leg.Line?"}
  DIFF -- No --> DONE["No write"]
  DIFF -- Yes --> WRITE["Store.SyncLegLine: set original_line once, update line/selection/odds"]
  WRITE --> PUB["publishWeek emits SSE slip-updated"]
```

- **Schema (`internal/db/migrations/0035_leg_original_line.sql`):** `ALTER TABLE legs ADD COLUMN original_line REAL;`
- **Store (`internal/db/legs.go`):**
  - Add `OriginalLine *float64` to `db.Leg` and include `original_line` in `legColumns` and `scanLeg`.
  - Add
    `SyncLegLine(ctx context.Context, legID int64, line float64, selection string, odds int, originalLine *float64) error`
    that updates `line`, `selection`, `odds`, and `original_line` without touching `result`, `graded_by`, or votes.
- **Sync rule (`internal/refresh/leg_lines.go`):**
  - Call `s.syncUnplacedLegLines(ctx, weekID)` right after odds upserts commit (before `publishWeek`) in `sources.go`
    and `research.go`. Also run the same sync helper when a slip is finalized (in `slips.Service.Finalize` or via a
    shared helper) if `Placed == 0`, so any pre-lock drift is captured on lock.
  - For each non-graded slip in `weekID` where no member has `PlacedAt != nil`:
    - For each leg with `GameID != nil`, `MarketType != "OTHER"`, `Line != nil`, and a pre-kickoff game
      (`game.Status == db.GameScheduled && now.Before(game.Kickoff)`):
      - Plan DraftKings and FanDuel against cached game odds using `export.Plan` so book matching follows one canonical
        source of truth.
      - Collect matched live links with non-nil `Line`.
      - Proceed only when **all matched books agree** on the live line (`db.SameLine`)—which covers both FD+DK consensus
        and single-book prop quotes—and `!db.SameLine(liveLine, leg.Line)`.
      - Compute `orig := leg.OriginalLine`; if `orig == nil`, set `orig = leg.Line`. If the new `liveLine` moved back to
        match `*orig`, clear `orig = nil`.
      - Update `selection` by replacing the standalone formatted prior line token with the new formatted live line token
        (spreads signed, totals/props bare); update `odds` to the matched book's price.
      - Persist via `SyncLegLine`.

### 3. Directional drift indicator and calmer export footer

```mermaid
flowchart TD
  ORIG["Persisted leg.OriginalLine != leg.Line"] --> MERGE["buildLegDrift + mergeExportDrifts"]
  LIVE["Live export.Plan LineMoved (split-book or post-placed)"] --> MERGE
  MERGE --> LEG["LegView.Drift (↑/↓ pill beside selection)"]
  MERGE --> CNT["ExportView.MovedLegCount -> quiet footer note"]
```

In `internal/web/export.go` and `internal/web/slips.go`:

- Define `LegDriftView`:

  ```go
  type LegDriftView struct {
      Direction string // "up" or "down"
      Arrow     string // "↑" or "↓"
      Label     string // e.g. "↓ 42.5", "↑ 70.5", "DK ↑ 73.5", or "FD ↓ 41.5"
      Title     string // e.g. "Moved down from 42.5" or "DraftKings moved up to 73.5"
  }
  ```

- **Persisted moves (`leg.OriginalLine != nil`):** `buildLegView` immediately builds `LegView.Drift` by comparing
  `*leg.Line` against `*leg.OriginalLine` (`live > orig` → `↑` / `"up"`, `live < orig` → `↓` / `"down"`, label
  `"↓ 42.5"` or `"↑ 70.5"`). Because `legs.line` and `legs.selection` are already updated in SQLite, the leg headline
  already shows `Over 41.5`, and `[↓ 42.5]` sits right next to it.

- **Unsynced live drift (split books or moved after `Placed > 0`):** `exportView` builds
  `LegDrifts map[int64]LegDriftView` from `export.Plan` (`LineMoved == true`) with `FD`, `DK`, or `FD & DK` attribution
  (e.g., `"DK ↑ 73.5"` or `"FD ↓ 41.5 · DK ↓ 42"`). `attachExportDrifts(&slip, export.LegDrifts)` attaches any live book
  drift onto `LockedGames` legs that don't already reflect that move (or appends the post-placement book delta).

- **Footer drift count (`MovedLegCount`):** Count unique legs that either have `leg.OriginalLine != nil` or a live
  `LineMoved` entry across books. In the inline combined `#slip-export` footer (`{{if and .Inline .AllBooksCombined}}`),
  remove the duplicated per-book `Book at X · slip Y` lines and render one quiet muted-amber line
  (`1 line moved since lock` / `N lines moved since lock`, `data-export-drift-summary`) when `MovedLegCount > 0`. Keep
  per-book `.Manual` notes and keep book-labeled drift notes in the stacked / non-inline fallback branch.

### 4. Header, risk-vibe, and protection decluttering

- **Risk vibe:** In the pre-kickoff locked card, remove the full-width `Slip risk vibe` bar and zero-vote pills. When
  `.RiskVotes.Voted` is true, render one compact chip in the header badge row (`data-risk-vote`,
  `data-risk-resolved="{{.RiskVotes.Resolved}}"`, `aria-label="Final slip risk vote"`, showing
  `{{.RiskVotes.ResolvedLabel}}`). Omit it when no one voted.
- **Header subline and `+ New slip`:** Change `2 legs/member` on the locked header to
  `{{.Slip.LegCount}} legs · {{.Slip.MemberCount}} members` (handling singular `1 leg` / `1 member`). Move the
  single-slip `+ New slip` link into the `⋯` overflow menu when `le (len .Siblings) 1` (multi-slip weeks still show
  `+ New slip` in the sibling tab strip).
- **Protection callout:** In inline `#slip-export`, render `.Protection` on a calm neutral surface
  (`border-line bg-surface`) with a compact colored dot/accent matching the verdict (`take`, `borderline`, `skip`) and a
  single-row wrapping layout (`Headline` + muted `Summary`) so the yellow `Open in FanDuel` / `Open in DraftKings`
  buttons stay the primary visual focus.

### Trade-offs and rejected options

- **Persisting unplaced moves vs. display-only drift:** Display-only drift would leave `legs.line` at `42.5` while
  members placed `41.5`, causing the Live screen and auto-grader to misgrade a 42-point finish as a loss. Persisting
  unplaced consensus/single-book moves with `original_line` keeps Live, grading, and Record Book accurate while still
  showing `[↓ 42.5]` on the ticket.
- **Freezing at `Placed > 0` vs. syncing until kickoff:** Once a member marks placed, their real-money ticket is fixed
  at the line they placed; freezing DB writes at `Placed > 0` protects placed tickets while still alerting unplaced
  members via the live directional indicator.

## Verification

- Run `go test ./...` and `good-vibes docs lint` to verify compilation, migrations, unit tests, handler HTML tests, and
  docs.
- **Game grouping & ordering:** Locked slip with legs across 1:00 PM, 4:25 PM, SNF, and an unlinked `OTHER` leg renders
  game headers in kickoff order with `"Other legs"` last, puts same-game legs under one header (game line before prop),
  shows each picker's first name/avatar, keeps `#slip-leg-{id}` anchors, and omits `2/2` and member-header `Placed ✓`.
- **DB line sync & freeze rules:**
  - Pre-kickoff unplaced slip (`Placed == 0`) where both FD and DK move `Over 42.5` → `41.5` persists `line=41.5`,
    `selection="Over 41.5"`, `original_line=42.5` in SQLite; subsequent Live progress and auto-grading evaluate against
    `41.5` (a 42-point final grades `WON`).
  - Single-book prop move (only DK quotes `73.5` vs `70.5`) persists `73.5` with `original_line=70.5`.
  - Split-book disagreement (FD `41.5`, DK `42.5`) does **not** mutate `legs` in SQLite; UI displays the split-book
    directional indicator.
  - Once any member has `PlacedAt != nil` (or after kickoff), odds refresh does **not** mutate `legs` in SQLite; UI
    still shows the directional indicator for the live book move.
  - If an unplaced leg moves from `42.5` → `41.5` → back to `42.5`, `original_line` clears to `NULL`.
- **Directional drift UI & footer:**
  - Persisted move renders `Over 41.5` with `[↓ 42.5]` (`data-leg-drift="down"`) right beside the line, renders
    `1 line moved since lock` once in the footer, and never prints duplicated raw `Book at ... · slip ...` lines.
  - Post-placement or split-book move renders book-attributed directional indicator (`DK ↑ 73.5` / `FD ↓ 41.5`), keeping
    spread signs (`-3`).
  - Both full-page `GET /slips/{id}` and HTMX `GET /slips/{id}/panel` render directional drift indicators;
    `POST /slips/{id}/placed` updates `#slip-export` cleanly without duplicating drift lines.
  - Fallback (non-combined) and Live-mode non-inline `#slip-export` still render per-book drift and manual notes.
- **Header & chrome:** Locked slip shows `N legs · M members`, puts `+ New slip` in `⋯` on single-slip weeks, shows the
  winning risk-vibe chip only when voted (no `0` vote pills), uses the lighter `Research` trigger, and renders the calm
  protection callout.
- **Unchanged views:** Open slips still group by member with the full risk-vote bar, Live slips still use `LiveGames`,
  and `/s/{token}` share cards are unchanged.

## Risks

- **Selection string replacement edge cases:** Replacing `42.5` in `Over 42.5` or `-3.5` in `BUF -3.5` must match a
  standalone line token so it never corrupts player names or unrelated numbers. Mitigated with token-boundary matching
  and unit tests across spreads, totals, and player props.
- **Accidental mutation after placement:** If a sync path forgets to check `PlacedCount == 0` or kickoff time, a late
  move could alter an already-placed ticket. Mitigated by enforcing both guards inside `syncUnplacedLegLines` and adding
  regression tests for placed and live-game slips.
- **Existing test assertions tied to old markup:** `internal/web/export_test.go` and `internal/web/slips_test.go`
  currently assert raw `Book at ... · slip ...` lines in the combined footer and the old risk-vote bar markup. Updating
  those assertions alongside the new behavior keeps coverage tight.
- **Phone-width overflow on leg rows:** Adding a directional drift pill and picker attribution on a 375px screen could
  crowd long player prop names. Wrapping the drift pill cleanly beside the selection and verifying at 375px prevents
  horizontal overflow.

## TODO

### Phase 1: Game-grouped locked legs and header decluttering

Complexity: medium (adds kickoff-sorted game grouping on `SlipView` and reshapes locked `#slip-panel` markup while
keeping open, live, graded, and share surfaces untouched)

Risk: medium (changes the primary locked-slip HTML and risk-vote chip; server HTML tests verify grouping, anchors, and
overflow links, while 375px spacing relies on targeted layout checks)

- [x] Add `LockedGameGroup` (`LockedGames` and `LegCount` on `SlipView`, `OwnerFirstName` on `LegView`) and
      `buildLockedGames` in `internal/web/slips.go` for pre-kickoff locked slips—sorting games by kickoff ascending with
      unlinked picks in a trailing `"Other legs"` group and game-line legs ahead of props—update the locked
      `#slip-panel` card in `web/templates/partials.html` to render game sections with matchup/kickoff headers, compact
      picker attribution, and `#slip-leg-{{.ID}}` anchors, and add unit and handler tests in
      `internal/web/slips_test.go`.
- [x] Trim pre-lock header and leg chrome on the locked `#slip-panel` in `web/templates/partials.html`: fold a voted
      `RiskVotes` result into a compact header badge (`data-risk-vote` / `data-risk-resolved`) and omit when unvoted,
      show `N legs · M members` in the header subline, move single-slip `+ New slip` into the `⋯` overflow menu, switch
      locked `Research` controls to `"Pill" false`, update affected tests in `internal/web/slips_test.go` and
      `internal/web/next_test.go`, and update `docs/concepts/slips.md`.

### Phase 2: Persist unplaced book line moves (`original_line` and sync)

Complexity: medium (adds a SQLite migration, `Store.SyncLegLine`, and pre-kickoff unplaced consensus/single-book sync
wired into `internal/refresh` odds upserts without altering placed tickets or votes)

Risk: medium (mutates `legs` rows on odds refresh; unit and integration tests verify consensus, single-book, split-book
no-op, placed-freeze, kickoff-freeze, round-trip clear, and downstream grading against the synced line)

- [x] Add migration `internal/db/migrations/0035_leg_original_line.sql` (`original_line REAL`), wire `OriginalLine` into
      `db.Leg` queries and `Store.SyncLegLine` in `internal/db/legs.go` with tests in `internal/db/legs_test.go`, and
      update `docs/reference/schema.md`.
- [x] Add `syncUnplacedLegLines` (and token-safe selection line replacement) in `internal/refresh/leg_lines.go`, invoke
      it after odds upserts before `publishWeek` in `internal/refresh/sources.go` and `internal/refresh/research.go`,
      enforcing `Placed == 0`, pre-kickoff, and FD/DK agreement or single-book rules (clearing `original_line` if a line
      returns to its original value), and add tests covering consensus, single-book, split-book, placed freeze, and
      auto-grading against the updated line.

### Phase 3: Directional drift indicator and calmer export footer

Complexity: medium (combines persisted `OriginalLine` and live `export.Plan` drift into `LegDriftView` across full-page
and HTMX panel renders while preserving standalone and fallback export paths)

Risk: medium (alters drift formatting and markup across inline and fallback export paths; server tests cover persisted
and live directional badges, book attribution, and spread/total formatting while visual hierarchy relies on UI checks)

- [x] Add `LegDriftView`, `LegDrifts`, `MovedLegCount`, and `mergeExportDrifts` in `internal/web/export.go` plus
      persisted `OriginalLine` drift construction and `attachExportDrifts` in `internal/web/slips.go` (called in both
      `show` and `renderPanel`), render the compact directional pill (`↑` / `↓`, `data-leg-drift`) right next to the
      leg's selection and a single quiet `N line(s) moved since lock` note in the inline combined `#slip-export` footer
      in `web/templates/partials.html`, and update tests in `internal/web/export_test.go` and
      `internal/web/slips_test.go`.
- [x] Calm the inline injury-protection callout in `#slip-export` (`web/templates/partials.html` and
      `internal/web/protection.go`) to a compact neutral-surface single-line callout with a subtle verdict accent,
      ensure non-inline and fallback export blocks retain book-attributed drift and manual notes, verify with handler
      tests in `internal/web/export_test.go`, and update `docs/concepts/export.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium

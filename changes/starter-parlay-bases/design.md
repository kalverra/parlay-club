# Design: Starter parlay bases by style

## Key decisions

- **Approach:** Build a deterministic `BuildStarterBases` engine in `internal/board` that scores cached dual-book rows
  once (`analyzer.GradeLeg`), partitions `Good Price` (fallback `Fair Price`, never `Rip Off`) rows into small per-style
  pools, and runs bounded template builders for five named styles (`Clean Lines`, `Price Shopper`, `Game-Script Stack`,
  `All-Day Sweat`, `Honest Longshot`). Memoize unconstrained slate and single-game shelves in `board.Loader` keyed by
  `Store.OddsVersion()` and kickoff freshness; run on demand only when constrained by existing slip legs, Co-Op
  open-slot limits, Versus Hit chance rules, or an active Boost goal. Ruled out running `OptimizeParlays` five times per
  request (wastes CPU and produces undifferentiated combos) and ruled out persisting suggestions in SQLite (unnecessary
  schema and stale-line cleanup for deterministic derived data).
- **Touches:** `internal/board` (new `starter_bases.go`, cache seam on `Loader`), `internal/web` (slip hub highlights,
  pick-board slate and game detail, Build screen `/research`, `POST /slips/draft/legs/batch`, `data-track` allowlist),
  `web/templates` (`highlights-strip` upgrade, empty pick-board slate shelf, Build screen top shelf), and living docs
  (`docs/concepts/analyzer.md`, `docs/concepts/slips.md`, `docs/reference/routes.md`, `GLOSSARY.md`). Must not change
  `internal/analyzer` grading/linter math, SQLite schema, external API sync budgets, Versus pre-reveal privacy
  (`slips.LoadView`), or post-pick "Best fits for this slip" single-leg behavior.
- **Done when:** An empty open slip hub, empty pick-board slate, empty single-game detail, and empty-target Build screen
  each render up to 4 deduplicated (`<= 50%` leg overlap) named Starter Bases showing Parlay grade, combined Hit chance
  %, combined odds, and `$10 profits $X`; tapping any base fills only the viewer's open slots (lazily creating a Draft
  slip from Build when solo) and drops the viewer into the tray or pick board for one-tap swaps; Co-Op slot limits,
  Versus per-leg and ticket Hit chance rules, and Boost goals constrain length and eligibility; full-slate generation
  stays under 15 ms uncached and hits the in-memory cache on repeat loads.

## Context

`internal/board` sits between SQLite (`internal/db`) and web handlers (`internal/web`), with `internal/analyzer`
supplying pure-Go `GradeLeg`, `ReviewSlip`, `Lint`, and `SweatPacing`.

- `board.Loader` (`internal/board/loader.go`) already caches viewer-independent dual-book rows per
  `(weekID, homeBook, includeAlts)` keyed by `Store.OddsVersion()`, plus a 5-minute TTL `gameBoardCache` per game.
- `board.Suggestions` (`internal/board/suggestions.go`) dispatches between `SelectHighlights`
  (`internal/board/highlights.go`) and `OptimizeParlays` (`internal/board/optimizer.go`). Both filter out `Rip Off` legs
  and Red Construction linter findings, and `OptimizeParlays` caps its pool at 16 rows and 2,500 leaf evaluations.
- Three web surfaces currently call suggestions:
  1. Slip hub (`internal/web/slips.go`, `#slip-highlights` -> `highlights-strip`) with `Safe / Balanced / Longshot` and
     `Auto | 2 | 3 | 4 | 5 | 6` controls.
  2. Pick board game detail (`internal/web/pick.go`, `#game-highlights` -> `highlights-strip`) with
     `Safe / Balanced / Longshot`. The pick-board slate itself renders no highlights.
  3. Build screen (`internal/web/build_fits.go`, `/research` "Slip Builder") with an `AutoFinish` bar (`RiskChips` +
     `TargetChips` 2–6) backed by `OptimizeParlays`.
- `POST /slips/{id}/legs/batch` already validates open-slot capacity, duplicate selections, slate scope, and Versus
  rules in one transaction. Solo groups also have `POST /slips/draft/legs` for single-leg lazy Draft creation, but no
  batch-add equivalent yet.
- Versus privacy invariant: `internal/web` receives only the viewer's own legs before reveal via `slips.LoadView`. All
  suggestion builders must continue reading only viewer-visible `SlipLegs`.
- Engagement logging invariant: every new button carries a `data-track` name registered in the Go allowlist.

## Approach

### Before

```mermaid
flowchart TD
  Hub["Slip hub (empty)"] -->|"risk + 2..6 legs"| Sug["board.Suggestions"]
  Game["Pick detail (empty)"] -->|"risk"| Sug
  Build["Build screen (/research)"] -->|"risk + 2..6 legs"| Opt["board.OptimizeParlays"]
  Slate["Pick slate (empty)"] -.->|"no suggestions"| None["Cold game list"]
  Sug --> HL["SelectHighlights / OptimizeParlays<br/>(per-request search)"]
  Opt --> HL
```

### After

```mermaid
flowchart TD
  Hub["Slip hub (empty)"] --> Ldr["board.Loader.LoadStarterBases"]
  Slate["Pick slate (empty)"] --> Ldr
  Game["Pick detail (empty)"] --> Ldr
  Build["Build screen (empty / no slip)"] --> Ldr
  Ldr -->|"unconstrained cache hit<br/>(OddsVersion + kickoff)"| Shelf["Up to 4 StarterBase cards"]
  Ldr -->|"cache miss or constrained<br/>(SlipLegs / Versus / Boost)"| Eng["board.BuildStarterBases"]
  Eng --> Score["Single analyzer.GradeLeg pass"]
  Score --> Pools["Style buckets:<br/>Lines, Value, ByGame, ByWindow, Swing"]
  Pools --> Builders["5 bounded style builders +<br/>50% overlap dedupe"]
  Builders --> Shelf
  Shelf -->|"one-tap fill open slots"| Batch["POST /slips/{id}/legs/batch<br/>or POST /slips/draft/legs/batch"]
  Batch --> Tweak["Tray / pick board to swap or remove"]
```

### Starter base engine (`internal/board/starter_bases.go`)

Define five styles with explicit natural lengths and market rules:

```go
type StarterStyle string

const (
	StyleCleanLines      StarterStyle = "clean_lines"
	StylePriceShopper    StarterStyle = "price_shopper"
	StyleGameScriptStack StarterStyle = "game_script_stack"
	StyleAllDaySweat     StarterStyle = "all_day_sweat"
	StyleHonestLongshot  StarterStyle = "honest_longshot"
)

type StarterBaseOptions struct {
	MaxBases        int            // default 4
	MaxLegs         int            // 0 => style natural length (2..3); >0 caps newly added legs (Co-Op remaining slots)
	ExactLegs       int            // >0 locks newly added leg count (Versus remaining slots)
	SameGameOnly    bool           // true on #pick-detail or SGP Boost
	ExcludePicked   bool
	SlipLegs        []analyzer.Leg // existing viewer-visible legs to avoid Red conflicts against
	MinHitPct       int            // Versus per-leg min (0 = unbounded)
	MaxHitPct       int            // Versus per-leg max (0 = unbounded)
	TicketMinHitPct int            // Versus whole-ticket min (0 = unbounded)
	TicketMaxHitPct int            // Versus whole-ticket max (0 = unbounded)
	Boost           *BoostGoal
}

type StarterBase struct {
	Style        StarterStyle
	Name         string               // e.g. "Clean Lines"
	Tagline      string               // one-line plain-English why
	Legs         []LegHighlight       // newly suggested legs only
	Grade        analyzer.ParlayGrade // graded over SlipLegs + Legs
	CombinedOdds int
	CombinedProb float64              // fair/implied joint Hit chance (0..1)
	SGPNote      string               // non-empty when legs share a game (SGP tax heads-up)
	PacingLine   string               // e.g. "1 Early · 1 Late · 1 SNF" for All-Day Sweat
}
```

Execution flow inside `BuildStarterBases`:

1. **Single score pass:** Filter out alt rows (`row.IsAlt`), picked rows, `OTHER` markets, already-on-slip selections,
   rows failing `Boost` min-leg odds, and rows failing Versus per-leg bounds (`MinHitPct`/`MaxHitPct`). Score each
   remaining row once with `analyzer.GradeLeg`, dropping `Rip Off` and ungraded rows. When `SlipLegs` is non-empty, drop
   any candidate that triggers a Red `Lint` finding against `SlipLegs`.
2. **Partition into small pools** (preferring `Good Price`, widening to `Fair Price` only when a pool cannot fill its
   minimum length):
   - `linesPool`: `SPREAD`, `TOTAL`, `ML` only (top 12 by Value score, key-number bonuses first).
   - `valuePool`: all markets sorted by Value score then `+EV` / payout, skipping `ANYTIME_TD` unless its Price tag is
     `Good Price` (top 16, max 3 per game).
   - `byGame`: per-game priced rows grouped by `GameID` (top 10 per game) for direct Green-pattern matching.
   - `byWindow`: top 4 `Good Price` rows per `SweatPacing` window (`TNF`, `Sat`, `Intl`, `Early`, `Late`, `SNF`, `MNF`).
   - `swingPool`: rows with Hit chance in `20%–45%` (widening to `<= 50%` if scarce), sorted by Value score then payout
     (top 12).
3. **Target leg count resolution:**
   - Unconstrained (`ExactLegs == 0 && MaxLegs == 0`, no `Boost`): each style chooses its natural size (2–3 legs;
     `All-Day Sweat` targets 3 distinct windows, falling back to 2 distinct windows if only 2 exist).
   - Co-Op (`MaxLegs > 0`): cap added legs at `min(naturalLen, MaxLegs)`. If `MaxLegs == 1`, return no multi-leg bases
     (surfaces fall back to single-leg Best Fits / clean legs so Co-Op 1-slot views stay sharp).
   - Versus (`ExactLegs > 0`): require exactly `ExactLegs` added legs and verify combined ticket Hit chance against
     `TicketMinHitPct`/`TicketMaxHitPct` when set.
   - Boost goal: raise minimum length to `Boost.MinLegs`, enforce `SGP` (`SameGameOnly`) or `SGP+` (2+ legs in one game
     plus 1+ in another), and validate with `EvaluateBoostGoal`.
4. **Template builders (bounded, zero Red conflicts):**
   - **Clean Lines:** Pick best cross-game 2- or 3-leg tuple from `linesPool` maximizing `ParlayGrade.Score` then lowest
     ticket hold.
   - **Price Shopper:** Pick best cross-game 2- or 3-leg tuple from `valuePool` maximizing `ParlayGrade.Score` and `+EV`
     count.
   - **Game-Script Stack:** For each game in `byGame` (or the locked game when `SameGameOnly`), directly pair rows
     matching Green `Lint` codes (`shootout_stack`, `pass_catch_stack`, `clock_drain_stack`, `dog_passing_stack`,
     `quiet_game_stack`) with zero Red findings, ranking by `ParlayGrade.Score`. Attach the honest SGP-tax note
     (`"Same-game legs pay less than straight math after the book's SGP tax."`).
   - **All-Day Sweat:** Skip when `SameGameOnly` or fewer than 2 kickoff windows exist. Pick 1 leg per distinct window
     (preferring `Early` + `Late` + `SNF`/`MNF`) from `byWindow` with highest `ParlayGrade.Score`.
   - **Honest Longshot:** Pick best cross-game 2- or 3-leg tuple from `swingPool` maximizing `ParlayGrade.Score` then
     combined decimal odds.
5. **Deduplicate and cap:** Sort generated bases in stable style order (`Clean Lines`, `Price Shopper`,
   `Game-Script Stack`, `All-Day Sweat`, `Honest Longshot`), drop any base sharing more than half its legs with an
   already-kept base (`sharesMoreThanHalfLegs`), and keep at most `MaxBases` (4 on slate views, 2 on single-game
   detail).

### In-memory memoization (`internal/board/loader.go`)

Add a small `starterBaseCache` alongside `weekBoardCache` and `gameBoardCache` on `board.Loader`:

```go
type starterCacheKey struct {
	weekID     int64
	scopeKey   string // sorted eligible game IDs hash or single gameID
	homeBook   string
	sameGame   bool
	maxLegs    int
	maxBases   int
}
```

- **Cacheable condition:** Empty `SlipLegs`, zero `ExactLegs`, no Versus Hit chance bounds (`MinHitPct`, `MaxHitPct`,
  `TicketMinHitPct`, `TicketMaxHitPct`), and no active `Boost`.
- **Invalidation:** Stores `version := l.store.OddsVersion()` and `earliestKickoff` of the scoped games; a read misses
  whenever `version != entry.version` or `now >= entry.earliestKickoff` (so started games drop immediately). Capped at
  64 entries with simple clear-on-overflow matching `gameBoardCache`.
- **Non-cacheable requests:** Co-Op partial slips, Versus slips with Hit chance rules, and active Boost goals call
  `BuildStarterBases` directly on the already-loaded `WeekBoard` or `GameBoard` rows.

### Web surfaces and batch-add flow

1. **Shared card partial (`starter-bases-shelf` in `web/templates/partials.html`):**
   - Renders a compact phone-first vertical stack (or 2-column grid at `md+`) of up to 4 cards.
   - Each card shows: style name badge, `Parlay grade` pill, combined `Hit chance` `%` pill, combined odds,
     `$10 profits $X` (or boosted payout when Boost goal is active), one-line tagline, compact leg list (selection,
     matchup, individual Hit chance `%`), optional SGP-tax note, and one primary button (`Load base` /
     `Start draft with base`) tagged with `data-track="starter-base-add"`.
2. **Slip hub (`GET /slips/{id}` and `GET /slips/{id}/highlights`):**
   - When `len(slipLegs) == 0` and `remainingSlots >= 2` (or `remainingSlots == 1` falls back to clean single legs),
     `#slip-highlights` renders `starter-bases-shelf` in place of the old `Safe / Balanced / Longshot` + `2..6`
     leg-count bar and generic combos.
   - When `len(slipLegs) > 0`, `#slip-highlights` keeps **"Best fits for this slip"** (single-leg fits with
     `Safe / Balanced / Longshot` so the slump-nudge `Try Safe highlights` link continues working).
   - `versusRuleBounds` expands to return both per-leg and whole-ticket bounds (`TicketMinHitPct`, `TicketMaxHitPct`) so
     Versus slips with `ticket` rules filter starter bases accurately.
3. **Pick board (`GET /slips/{id}/pick`):**
   - **Empty slate view:** When `slip.Status.IsEditable() && len(slipLegs) == 0 && remainingSlots >= 2`, render
     `starter-bases-shelf` above the game cards (`#pick-slate-bases`). Tapping `Load base` posts to
     `POST /slips/{id}/legs/batch` with `from=board`, adds the legs, and refreshes `#pick-body` + triggers
     `tray-updated` so the player sees their loaded legs in the dock/tray ready to swap or remove.
   - **Game detail (`#pick-detail`):** When `len(slipLegs) == 0`, replace generic game combos inside `#game-highlights`
     with `LoadStarterBases(..., SameGameOnly: true, MaxBases: 2)` (surfacing *Game-Script Stack* plus *Clean Lines* or
     *Price Shopper* for that game).
4. **Build screen (`GET /research`, "Slip Builder"):**
   - When the viewer has an empty target slip (`activeSlip != nil && len(activeSlip.Mine) == 0`) or no active slip yet
     in a solo group, render `starter-bases-shelf` at the top of `research-explore` (above the Best Fits proof cards,
     replacing the empty-slip Auto-Finish 2–6 bar).
   - When the target slip already has legs, keep the existing `AutoFinish` completion strip and Best Fits proof cards.
   - Add `POST /slips/draft/legs/batch` (`internal/web/slips.go`) for solo users with no slip yet: lazily creates or
     reuses the `(group_id, week_id, user_id)` Draft slip via `EnsureDraftSlip`, batch-adds the submitted legs within
     the 20-leg draft cap, and redirects (or HTMX-updates the workbench) straight to the loaded draft so the player can
     immediately tweak legs.

## Verification

- **Unit & benchmark tests:** `go test -short ./...` and `golangci-lint run ./...` pass; `TestBuildStarterBasesStyles`
  verifies each of the 5 styles (low-hold game lines for Clean Lines, TD exclusion unless `Good Price` for Price
  Shopper, Green-pattern matching + SGP-tax note for Game-Script Stack, multi-window selection for All-Day Sweat, 20–45%
  Hit chance band for Honest Longshot), 50% overlap deduplication, Co-Op `MaxLegs` capping, Versus per-leg and
  whole-ticket bounds, Boost goal filtering, and `< 15 ms` latency on a full 14-game slate.
- **Cache tests:** `TestLoaderStarterBaseCache` verifies cache hit on repeated unconstrained loads, invalidation on
  `OddsVersion()` increment, invalidation once a game's kickoff passes, and bypass when `SlipLegs`, Versus bounds, or
  `BoostGoal` are set.
- **Web integration tests:**
  - Empty slip hub renders Starter Bases without the 2–6 leg bar; tapping `Load base` fills only the viewer's open slots
    and switches the hub to Best Fits once legs exist.
  - Co-Op slip with teammate legs never overwrites teammate picks, caps bases to the viewer's remaining slots, and
    rejects Red conflicts against teammates' legs.
  - Versus slip with `per_leg` and `ticket` Hit chance rules shows only rule-compliant bases and never leaks opponent
    picks before reveal.
  - Empty pick-board slate shows `#pick-slate-bases` above games; empty game detail shows single-game styles; batch-add
    updates dock and tray.
  - Build screen (`/research`) shows Starter Bases at the top when empty or with no slip; `POST /slips/draft/legs/batch`
    creates/reuses a solo Draft slip and populates its legs; Build screen with existing legs keeps Best Fits /
    Auto-Finish.
  - Engagement allowlist and route-walk tests pass with the new `data-track` name and POST route.
- **Docs lint:** `good-vibes docs lint` passes with 0 errors after updating concept docs, routes reference, and
  `GLOSSARY.md`.

## Risks

- **Thin slates or missing props:** Early in the week or on a single-game Thursday slate, fewer than 4 styles will
  qualify (e.g., *All-Day Sweat* needs 2+ kickoff windows; *Game-Script Stack* needs loaded props). Mitigation: omit
  styles that have no clean build rather than lowering the bar to `Rip Off` legs, and hide the shelf cleanly when zero
  bases qualify.
- **Stale cache across kickoff boundary:** Caching unconstrained bases by `OddsVersion()` alone could serve a game that
  just kicked off before the next odds sync. Mitigation: store `earliestKickoff` on each cache entry and treat
  `now >= earliestKickoff` as a cache miss.
- **Regression on slump-nudge or Boost goal flows:** Removing the empty-slip risk/leg controls could break the
  slump-nudge `Try Safe highlights` button or Boost goal pick-board tests. Mitigation: keep `risk` query handling on
  `GET /slips/{id}/highlights` for Best Fits and slump nudges, and route active Boost goals through `BuildStarterBases`
  with full Boost validation.

## TODO

### Phase 1: Build the style-based starter parlay engine and cache

Complexity: medium (implements five distinct style builders over one pre-scored pass while honoring Co-Op caps, Versus
per-leg and ticket Hit chance bounds, Boost goals, and overlap deduplication)

Risk: low (pure deterministic Go inside internal/board with thorough unit, cache, and latency tests; no live web routes
change yet)

- [x] Add `StarterStyle`, `StarterBaseOptions`, `StarterBase`, and `BuildStarterBases` in
      `internal/board/starter_bases.go` implementing the five styles (`Clean Lines`, `Price Shopper`,
      `Game-Script Stack`, `All-Day Sweat`, `Honest Longshot`), natural 2–3 leg sizing, Co-Op/Versus/Boost constraints,
      TD hold filtering, SGP-tax notes, and 50% overlap deduplication, with unit tests and a full-slate latency budget
      test.
- [x] Add `Loader.LoadStarterBases` and an `OddsVersion`- and kickoff-invalidated `starterBaseCache` to
      `internal/board/loader.go` for unconstrained shelves (bypassing cache when `SlipLegs`, Versus bounds, or `Boost`
      are active), with cache hit, invalidation, and bypass tests.

### Phase 2: Upgrade empty-slip highlights on the slip hub and pick board

Complexity: medium (coordinates shared template upgrades across the slip hub, pick-board slate, and single-game detail
while preserving Best Fits, Versus privacy, Boost goals, and slump-nudge links)

Risk: medium (changes core picking screens and batch-add forms where template markup and HTMX swaps rely on integration
tests to catch regressions)

- [x] Add the `starter-bases-shelf` partial in `web/templates/partials.html` (with `data-track` allowlist entry) and
      upgrade empty-slip `#slip-highlights` (`internal/web/slips.go`) to serve `Loader.LoadStarterBases`—dropping the
      manual 2–6 leg bar on unconstrained empty slips, enforcing Co-Op open-slot caps and Versus per-leg/ticket Hit
      chance rules, and keeping Best Fits once legs exist—with slip hub integration tests.
- [x] Surface `starter-bases-shelf` at the top of the empty pick-board slate (`GET /slips/{id}/pick`) and upgrade
      empty-slip `#game-highlights` (`internal/web/pick.go`) to single-game starter styles, wiring one-tap batch-add to
      refresh the dock and tray for immediate swapping, with pick-board integration tests.

### Phase 3: Add Starter Bases to the Build screen and update living docs

Complexity: medium (wires empty-target and solo no-slip Build screen flows into `Loader.LoadStarterBases` and a new
lazy-draft batch-add route while keeping Auto-Finish for non-empty slips)

Risk: medium (adds a new solo-draft POST endpoint and updates top-of-page Slip Builder templates and living docs;
verified by web integration tests and docs lint)

- [x] Render `starter-bases-shelf` at the top of the Build screen (`GET /research`, `internal/web/build_fits.go`,
      `web/templates/research.html` / `partials.html`) when the target slip is empty or no slip exists yet, and add
      `POST /slips/draft/legs/batch` (`internal/web/slips.go`) to lazily create or reuse a solo Draft slip and fill its
      legs for tweaking, with Build screen and Draft batch-add integration tests.
- [x] Update `docs/concepts/analyzer.md`, `docs/concepts/slips.md`, and `docs/reference/routes.md` to document Starter
      Bases and `POST /slips/draft/legs/batch`, add **Starter base** to `GLOSSARY.md`, and verify with
      `good-vibes docs lint`.

## Reviews

- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4

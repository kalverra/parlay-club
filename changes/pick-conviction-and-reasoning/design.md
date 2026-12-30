# Design: Pick conviction, reasoning, and calibration

## Key decisions

**Approach:** Store optional, structured pick reasoning directly on `legs` (`0048_leg_reasoning.sql`: `conviction_tier`,
`est_hit_pct`, `vegas_hit_pct`, `reason_tags`, `risk_tag`, `take`) so existing leg loading and Versus pre-reveal privacy
cover it automatically. Fast picking stays one tap on the board; owners can tap a compact "Why?" / "Add take" button on
the slip or pick tray before kickoff to pick an anchored confidence chip (`Pure vibes / Homer`, `-5%` less likely, same
as Vegas, `+5%` slight lean, `+10%` strong lean, or custom `%`), up to three reason chips, a one-tap "Biggest risk"
premortem chip, and an optional 140-character one-line take. Reasoning renders on slip leg rows and adds a single
player-estimate comparison line to the existing **Hit chance by legs** card without duplicating its compounding
staircase. Personal bankroll sizing (from `bankroll-management`) incorporates player conviction safely by shrinking
estimates toward the market Fair reference and capping lifts, while trimming `Pure vibes` picks down. In the Record
Book, three inline SVG charts compare a player's estimates with Vegas's on the same picks: a calibration plot, a weekly
confidence gap, and accuracy over the last 20 rated picks. A group conviction comparison mirrors **Skill vs. Chalk**.

**Touches:** `internal/db` (migration `0048_leg_reasoning.sql`, `db.Leg` columns and reasoning update), `internal/slips`
(`SetLegReasoning`, clearing reasoning when `UpdateLeg` changes the canonical pick), `internal/bankroll` (bounded
conviction adjustment in `SuggestKelly` and vibes trim in `SuggestHorizon`), `internal/record` (calibration plot, weekly
gap, last-20 accuracy, group conviction vs. Vegas scatter, and tier/tag tables), `internal/web` (`GET`/`PUT`
`/legs/{id}/reasoning`, slip/tray/wager/record view models, `engagement.go`), `web/templates` (`partials.html`,
`record_member.html`, `record_group.html`), `web/static/app.js`, and living docs. Must not change: one-tap pick flow,
Versus pre-reveal hiding, public share cards (`/s/{token}` stay uncluttered and omit reasoning), vote preservation on
reasoning edits, or non-blocking picks/wagers.

**Done when:**

- A player adds a leg with one tap, opens its reasoning sheet before kickoff, taps an anchored confidence chip (or
  custom `%`), reason tags, a "Biggest risk" tag, and a one-line take, and sees them immediately on the slip leg row and
  as a player-estimate line on the existing Hit chance by legs card.
- Reasoning cannot be edited after the leg's game kicks off, never clears votes or `placed_at`, and stays strictly
  hidden from opponents on unrevealed Versus slips (returning 404 on `/legs/{id}/reasoning`).
- Personal bankroll suggestions gently nudge upward (capped at `+25%` vs. market-scaled) on high-conviction reads and
  trim downward on `Pure vibes / Homer` picks—never letting an extreme estimate blow up a suggested stake.
- A saved estimate keeps Vegas's Hit chance from the same moment, and both survive the settled week's odds being pruned.
- A player's Record Book page shows how well their chances held up beside Vegas's, which weeks they were too confident,
  and whether they are getting better, with small samples faded or withheld. The group Record Book compares members'
  conviction against Vegas's **Skill vs. Chalk** visual.

## Context

### Current layout

```mermaid
flowchart LR
  Board["Pick board (1-tap add)"] --> Leg["db.Leg (no reasoning fields)"]
  Leg --> Privacy["slips.LoadPicks / LoadView / LegVisible"]
  Privacy --> Slip["Slip leg rows + Hit chance by legs card"]
  Privacy --> Tray["Pick tray + Log wager -> bankroll.Service"]
  Leg --> RB["internal/record/charts.go<br/>Leg Units P/L · Skill vs. Chalk (Vegas)"]
```

Key seams and invariants in the codebase:

- **Single leg schema and privacy gate:** `internal/db/legs.go` scans `legColumns` into `db.Leg` everywhere (`slips`,
  `web`, `record`). `slips.LoadPicks`, `slips.LoadView`, `slips.LoadViews`, and `slips.LegVisible` are the sole privacy
  gates for unrevealed Versus slips, enforced by `versus_call_guard_test.go` and `versus_route_walk_test.go`.
- **Existing Hit chance compounding card:** `slip-compounding-card` (`web/templates/partials.html`) already computes and
  renders the **Hit chance by legs** staircase from `analyzer.ReviewSlip` on open slips, pre-kickoff locked slips, and
  the pick tray. We must extend it with a player-estimate summary line rather than build a second compounding widget.
- **Vote & placement preservation on `UpdateLeg`:** `internal/slips/rules.go` clears votes and `placed_at` only when
  `pickChanged(existing, updated)` is true. Editing reasoning on the same pick is not a pick change, while swapping the
  pick itself should drop stale reasoning.
- **Bankroll sizing seam (`bankroll-management`):** `internal/bankroll` computes deterministic Kelly-inspired scaling
  and horizon pacing from `available`, `fairProb`, `decimalOdds`, and `boostPct` for `wagerView` and `pick-tray`.
- **Inline SVG Record Book charts:** `internal/record/charts.go` builds pure `320`-wide SVG charts (`CurveChart`,
  `ScatterChart`) with semantic theme tokens and `ChartPoint` popovers handled globally by `[data-chart-popover]` in
  `web/static/app.js`.
- **Engagement and route guards:** Every new signed-in `GET` route must register in `nonScreenRoutes` (for partials) or
  `screenNames`, and every new `<button>` or HTMX mutation control needs an allowlisted `data-track` name.

## Approach

### Before

```mermaid
flowchart LR
  P["1-tap leg pick"] --> S["Slip: market Hit chance & Price tag"]
  S --> B["Bankroll sizing: market Hit chance only"]
  S --> R["Record Book: Skill vs. Chalk (Vegas only)"]
```

### After

```mermaid
flowchart LR
  P["1-tap leg pick"] --> RSN["NEW: Pre-kickoff reasoning sheet<br/>(anchored %, chips, 1-line take)"]
  RSN --> S["Slip: market + NEW player estimate & take<br/>(1-line summary on Hit chance card)"]
  RSN --> B["Bankroll sizing: NEW dampened shrinkage + vibes trim"]
  RSN --> R["Record Book: NEW Conviction vs. Vegas SVG<br/>+ group comparison beside Skill vs. Chalk"]
```

### 1. Schema and service rules (`internal/db/migrations/0048_leg_reasoning.sql`)

```mermaid
erDiagram
  legs {
    int id PK
    int slip_id FK
    int user_id FK
    text selection
    int odds
    int pick_hit_pct "existing Versus snapshot"
    text conviction_tier "'' | vibes | less | same | slight | strong | custom"
    int est_hit_pct "nullable 1..99"
    int vegas_hit_pct "nullable 1..99, set and cleared with est_hit_pct"
    text reason_tags "comma-separated codes, max 3"
    text risk_tag "'' | blowout | script | defense | injury_snap | td_variance"
    text take "max 140 runes, single line"
  }
```

- **Allowlisted vocabularies (pure constants in `internal/slips/reasoning.go`):**
  - `ConvictionTier`: `""` (unset), `"vibes"` (`Pure vibes / Homer`), `"less"` (`Less likely`, anchor `-5%`, floored at
    `1%`), `"same"` (`Same as Vegas`, anchor `+0%`), `"slight"` (`Slight lean`, anchor `+5%`), `"strong"`
    (`Strong lean`, anchor `+10%`), `"custom"` (`Custom %`).
  - `ReasonTag` (up to 3, deduplicated in canonical order): `matchup` (`Matchup`), `volume` (`Volume`), `injury`
    (`Injury`), `weather` (`Weather`), `script` (`Game script`), `line_value` (`Line feels off`), `vibes` (`Vibes`).
  - `RiskTag` (at most 1): `blowout` (`Blowout`), `script` (`Wrong script`), `defense` (`Tough defense`), `injury_snap`
    (`Snap / injury`), `td_variance` (`TD luck`).
  - `Take`: whitespace-normalized single line, capped at 140 runes (`ErrReasoningTakeTooLong`).
- **Saved Vegas number (`vegas_hit_pct`):** saving an estimate also saves Vegas's Hit chance for that leg, resolved on
  the server with `FairProbResolver.HitChance` in the same transaction and never read from the form. It is needed
  because `PruneSettledWeeks` deletes a settled week's odds and `pick_hit_pct` is written only for Versus legs, so a
  Co-Op comparison would otherwise fall back to the raw price, whose book cut makes Vegas look worse than it is.
  - Tier chips are recomputed from that fresh number (`less` = Vegas minus 5, `same` = Vegas, and so on, clamped to
    `1..99`), so a line that moved while the sheet was open cannot save a `Same as Vegas` that differs from Vegas.
    `custom` keeps the number the player typed.
  - Re-saving an estimate refreshes both numbers. Line drift changes neither. `Pure vibes` and `Clear` leave both empty.
  - When Vegas's chance cannot be resolved (an unpriced `OTHER` leg), only `Pure vibes`, tags, and the take are offered.
- **Mutation seam (`slips.Service.SetLegReasoning`):**
  - Checks group membership, `existing.UserID == actorID` (`ErrNotOwner`), slip not `GRADED` (`ErrSlipGraded`), and
    `checkKickoff` on `existing.GameID` (`ErrLegKickoffLocked`) so reasoning can be added or edited on `DRAFT`, `OPEN`,
    or pre-kickoff `LOCKED` slips, and freezes permanently at kickoff.
  - Updates only the six reasoning columns via `Store.UpdateLegReasoning`—never touches votes, `placed_at`, or the
    activity feed. Publishes `slip:{id}` after commit so open tabs refresh.
  - In `UpdateLeg`, when `pickChanged(existing, updated)` is true, clears all six reasoning fields so a swapped pick
    starts clean; odds-only or drift sync updates keep existing reasoning intact.
- **Privacy invariant:** `GET /legs/{id}/reasoning` and `PUT /legs/{id}/reasoning` verify group membership,
  `slips.LegVisible`, and `leg.UserID == viewer.ID` (answering 404 to outsiders or opponents). `GET /s/{token}` public
  share pages omit reasoning fields so member takes stay inside the club.

### 2. Phone-first reasoning UI & slip display

```mermaid
sequenceDiagram
  participant U as Player (phone)
  participant W as slipHandlers
  participant S as slips.Service
  participant DB as SQLite

  U->>W: GET /legs/{id}/reasoning (from slip row or pick tray)
  W->>DB: Load leg + Fair reference anchor (M%)
  W-->>U: Compact leg-reasoning dialog (anchored chips + tags + 1-liner)
  U->>W: PUT /legs/{id}/reasoning
  W->>S: SetLegReasoning(actorID, legID, input)
  S->>DB: UpdateLegReasoning (pre-kickoff check, keeps votes)
  S-->>W: Updated leg
  W-->>U: Refreshed slip/tray trigger (Hx-Trigger: slip-updated, tray-updated)
```

- **Reasoning sheet (`leg-reasoning` partial inside `#leg-sheet`):**
  - Header shows the selection and market anchor (`Vegas Hit chance: 52%`), then asks `What chance do you give it?`
    above the chips.
  - The Vegas percentage is always visible: before, during, and after the player answers. Never hide or delay it to get
    a "clean" guess. Every chance in the sheet, slip, and charts is a percent, never "x in y".
  - Six quick-tap confidence chips (`Pure vibes`, `Less likely -5% (47%)`, `Same as Vegas (52%)`, `Slight +5% (57%)`,
    `Strong +10% (62%)`, `Custom %`); tapping `Custom %` reveals a compact `1..99` slider + numeric input initialized to
    the anchor `M%`. Lightweight JS in `app.js` updates the hidden/visible `est_hit_pct` when tapping chips, while plain
    form submit still works if custom `%` is typed directly.
  - **Against-your-own-pick warning:** whenever the player's estimate is below the Vegas Hit chance, from `Less likely`
    or `Custom %`, show an inline heads-up right under the chips as soon as they choose, and again when the sheet
    reopens: `Heads up: you give this 47%. Vegas says 52%. You're betting against yourself.` Offer `Drop this leg`
    through the existing remove action (only when the slip still allows removing it) beside the normal `Save`. Saving
    always works, the warning asks for no confirmation, and it never suggests a different bet. Only the leg's owner sees
    it. The server renders it from the saved estimate and Vegas chance; `app.js` shows the same copy before saving.
  - Multi-select chip row for `Why?` (enforcing max 3) and single-select chip row for `Biggest risk?`.
  - Single-line text input for optional take (`maxlength="140"`), plus `Save` and `Clear` buttons.
- **Slip screen (`slip-panel`) and pick tray (`pick-tray`):**
  - Leg owners see a subtle `Add take` / `Edit take` link on pre-kickoff legs (both open and pre-kickoff locked slips,
    and in the pick tray).
  - Legs with reasoning render a compact inline row under the leg:
    - Estimate badge (`You: 62%` / `Adam: 62%`, plus `+10 pts vs Vegas` when delta `>= 3` pts) or `Pure vibes` badge.
    - Compact reason & risk tags (`Matchup`, `Risk: Blowout`) and the quoted 1-line take.
  - On settled slips, the pre-game estimate and 1-line take remain visible as the receipt.
  - On `slip-compounding-card`: when at least one counting leg has `est_hit_pct != nil`, render one compact comparison
    line beneath the existing staircase: `Your estimates: 19% vs. Vegas 12%` (multiplying `est_hit_pct / 100` for rated
    legs and market Fair/implied Hit chance for unrated legs). No second staircase or separate calculator card.

### 3. Bounded conviction hook in `internal/bankroll`

- Extend `bankroll.SuggestInput` with `Conviction ConvictionInput`:
  - `RatedCount int`, `VibesCount int`, `TotalCount int`
  - `PlayerCombinedProb float64` (product across counting legs using `est_hit_pct / 100` where set and market Hit chance
    otherwise; `0` when no leg has `est_hit_pct`)
- **Kelly-inspired sizing (`SuggestKelly`):**
  - Compute baseline `marketScale` from market Hit chance `pMarket` as defined in `bankroll-management`.
  - When `PlayerCombinedProb > 0` and `RatedCount > 0`:
    - Shrink toward market: `pBlended = clamp(0.75 * pMarket + 0.25 * PlayerCombinedProb, 0.01, 0.99)`.
    - Compute `blendedScale` with the same Kelly-inspired curve and clamp the ratio `blendedScale / marketScale` to
      `[0.75, 1.25]` so conviction can lift or trim a bet by at most `25%`.
  - When `VibesCount > 0` and `RatedCount == 0` (pure vibes / Homer ticket with no higher-conviction legs):
    - Trim by `0.75x` (`scale = max(marketScale * 0.75, 0.15)`), returning a friendly note:
      `"Vibes pick — kept light at $X (market-scaled $Y)."`
  - When conviction shifts the rounded dollar amount from the pure-market suggestion, include both in the helper text
    (`"Suggested: $7 · market $6, nudged for your read"`).
- **Horizon pacing (`SuggestHorizon`):**
  - Never increases the horizon budget for high conviction (preserving runway); trims `0.75x` on pure-vibes tickets.

### 4. Record Book charts (`internal/record/conviction.go`)

```mermaid
flowchart LR
  Bets["MemberBet[]"] --> Rated["ratedLegs: WON or LOST,<br/>est_hit_pct and vegas_hit_pct both set"]
  Rated --> Cal["BuildConvictionCalibration<br/>4 Hit chance bands, two lines"]
  Rated --> Week["BuildConfidenceByWeek<br/>chance given minus hit %"]
  Rated --> Acc["BuildAccuracyTrend<br/>last 20 picks vs. Vegas"]
  Rated --> Rows["BuildConvictionRows<br/>by tier & reason tag"]
  Cal --> Page["/record/members/{id}"]
  Week --> Page
  Acc --> Page
  Rows --> Page
  Group["All members' rated legs"] --> Scatter["BuildGroupConvictionScatter"] --> GroupPage["/record"]
```

All builders are pure Go that emit template-ready coordinates, like `charts.go`. They share one `ratedLegs` filter, so
the player and Vegas are always judged on the same picks. Pushed, voided, pending, and unrated legs never enter. Order
is week, then kickoff, then leg ID. The Co-Op and Versus tabs each use their own legs, and the page's period filter
applies.

- **Calibration plot:** the existing Market-Wide Eval plot with a second line.
  - Move the grid, diagonal, and axis labels from `market_eval.html` into a shared `calibration-axes` partial. The
    Market-Wide Eval page must look the same afterwards.
  - Bands are the existing four (`65%+`, `45–65%`, `25–45%`, `<25%`) through `resolveHitBand`. The player's legs are
    grouped by `est_hit_pct` and Vegas's by `vegas_hit_pct`. X is the band's average chance and Y is its actual hit
    rate.
  - The player is a solid accent line with filled dots; Vegas is a dashed muted line with hollow dots, so color is never
    the only cue. A dot's popover gives the chance, the hit rate, and the pick count.
  - A band with fewer than 5 picks is faded and left out of the connecting line. The plot appears at 10 rated picks;
    before that the card says `4 of 10 rated picks so far`.
  - The summary line reads `You said 61%, Vegas said 52%, they hit 50%.` followed by `Vegas is closer so far.`,
    `You're closer so far.`, or `Too close to call.` (Brier scores within `0.005`).
- **Confidence by week:** one bar per week with a rated pick, from a zero line labeled `spot on`.
  - Height is average `est_hit_pct` minus actual hit rate, in points: up is too confident, down is not confident enough.
    A tick on each bar marks the same gap for Vegas. The axis is fixed at `±60`, and a clamped bar keeps its true number
    in the popover.
  - Popover: `Week 7: you said 62%, Vegas said 51%, they hit 40% (2 of 5 picks).`
  - Weeks under 5 rated picks are faded. The chart appears at 2 weeks and scrolls sideways past 12 bars on a phone.
- **Accuracy vs. Vegas:** is the player getting better?
  - Each pick scores `(chance - result)^2`, with result `1` or `0`, for the player and for Vegas. Each point is Vegas's
    average minus the player's over the 20 most recent rated picks, so up is better and zero is level with Vegas.
  - Nothing draws before 20 rated picks; the card says `12 of 20 rated picks so far`. The Y axis shows only
    `better than Vegas` and `worse than Vegas`, because the raw score means nothing to a reader. The popover translates
    it into both averages: the chance each gave and what hit.
  - The caption compares only the latest window: `Last 20 picks: Vegas is still closer.` or
    `Ahead of Vegas over these 20 picks. That's too few to prove anything.` No caption may say `beating Vegas`, and none
    claims improvement.
- **Rows under the charts:** W-L, `Your avg %`, `Vegas avg %`, and `Actual %` by confidence tier (`Strong`, `Slight`,
  `Same as Vegas`, `Less likely`, `Custom`) and by reason tag with 2 or more decided legs. `Pure vibes` shows W-L and
  actual only, since it has no estimate.
- **Group comparison (`BuildGroupConvictionScatter`):** mirrors `BuildSkillChalkScatter` on `/record` when 2 or more
  members have 5 or more rated decided legs. Each member's solid dot sits at their average estimate and actual hit rate,
  joined by a faint line to a hollow dot at Vegas's average for the same picks.

Every chart uses semantic theme tokens, the existing `[data-chart-popover]` handler, and an `aria-label` that states the
summary line. The Record Book already shows only settled legs, so no hidden Versus pick can appear.

## Verification

- Standard suite and static checks: `go test -race ./... && golangci-lint run ./... && good-vibes docs lint`.
- **Storage & service tests (`internal/db`, `internal/slips`):**
  - Migration `0048_leg_reasoning.sql` applies cleanly on a fresh DB and upgrades an existing `0047` DB without losing
    leg rows.
  - `SetLegReasoning` enforces owner check, rejects `GRADED` slips and post-kickoff games, accepts `DRAFT`/`OPEN`/
    pre-kickoff `LOCKED` slips, validates enums/max-3 tags/140-rune cap, preserves votes and `placed_at`, and clears on
    canonical pick swap via `UpdateLeg`.
- **Versus & share privacy tests (`internal/web`):**
  - Opponent requesting `GET` or `PUT /legs/{id}/reasoning` before kickoff reveal receives `404` and never sees any
    take, tag, or estimate in slip/tray/board HTML; `TestVersusHiddenLegLeaksOnNoSlipOrLegRoute` passes.
  - Public share page `GET /s/{token}` omits player reasoning fields.
- **Below-Vegas warning tests (`internal/web`):**
  - `Less likely` and a below-Vegas `Custom %` render the warning with both percentages; `Same as Vegas`, higher
    estimates, and `Pure vibes` do not.
  - Saving with the warning showing succeeds, `Drop this leg` is absent when the slip no longer allows removal, and
    other members never see the warning.
  - On a leg Vegas gives 3%, `Less likely` saves as `1%`.
- **Bankroll conviction tests (`internal/bankroll`, `internal/web`):**
  - Extreme user estimate (`99%` on a `+500` parlay) is shrunk and capped at `<= 1.25x` market-scaled suggestion.
  - `Pure vibes` ticket trims suggestion to `0.75x` in both Kelly-inspired and Horizon modes.
  - Unrated tickets produce byte-identical suggestions to `bankroll-management`.
- **Saved Vegas number tests (`internal/slips`):**
  - Saving on a Co-Op leg stores the server's Vegas number and ignores one posted in the form.
  - After a line moves with the sheet open, `Same as Vegas` saves two equal numbers and `custom` keeps the typed one.
  - Drift after saving changes neither number, re-saving refreshes both, and `Clear` or a pick swap empties both.
- **Record Book chart tests (`internal/record`, `internal/web`):**
  - After a week settles and `PruneSettledWeeks` runs, every chart shows the same Vegas numbers as before.
  - Calibration: a table test with known legs checks each band's averages and counts, thin-band fading, the 10-pick
    threshold, and all three summary endings. A player who copies Vegas on every pick gets two identical lines.
  - Weekly gap: errors of +20 and -20 in different weeks show as two bars and do not cancel. Clamped bars keep their
    true number in the popover.
  - Accuracy: 19 picks draw nothing and 20 draw one point; copying Vegas gives exactly zero; a player closer than Vegas
    on every pick stays above zero.
  - No rendered caption contains `beating Vegas`, and every chance is a percent.
  - Pushes, voids, and `Pure vibes` legs change no chart. All coordinates stay inside the viewBox.
  - `BuildGroupConvictionScatter` hides below its threshold, and `/docs/market-eval` still renders its plot unchanged.
  - Existing engagement/route guards (`TestScreenTableCoversEverySignedInGETRoute`,
    `TestTemplatesMarkEveryButtonAndSavingControl`) pass with every new route and button tracked.

## Risks

- **Versus leak via reasoning endpoint or template:** Exposing a leg's take or estimate before kickoff reveal would leak
  the opponent's pick. Mitigated by storing reasoning on `db.Leg` (automatically filtered by `slips.LoadPicks` /
  `LoadView`) and gating `GET`/`PUT /legs/{id}/reasoning` with `slips.LegVisible` plus owner check, verified by the
  route-walk test.
- **Overconfident bankroll sizing:** Letting user estimates drive stakes uncapped would defeat smart bankroll
  management. Mitigated by `0.75/0.25` market shrinkage and a strict `[0.75, 1.25]` multiplier cap with unit tests for
  extreme inputs.
- **Slip card clutter at phone width:** Adding too many badges per leg could bloat mobile cards. Mitigated by omitting
  the reasoning row completely when empty, using compact single-line chips, and reusing the existing
  `slip-compounding-card` for the one-line player estimate summary.
- **Luck that looks like skill:** five picks near 50% can miss by about 20 points by chance alone. Fading, the 10 and 20
  pick thresholds, and fixed captions keep the charts from overclaiming. The last-20 windows overlap, so a smooth climb
  can still be luck; that is why the caption judges only the latest window.
- **Some Vegas numbers still include the book's cut:** when a leg has no fair reference, its chance is the raw price's.
  That makes Vegas look a few points too high on those picks. The sheet labels it `implied`, and the number saved is the
  number shown.
- **Players rate only the picks they love:** the charts then describe those picks, not all of them. Each card shows its
  rated-pick count so the gap is visible.

## TODO

### Phase 1: Leg reasoning storage, pre-kickoff edit sheet, and slip display

Complexity: medium (spans SQLite migration `0048_leg_reasoning.sql`, `internal/slips` validation and kickoff/privacy
guards, anchored HTMX reasoning sheet, and slip/tray rendering without duplicating the compounding card)

Risk: medium (touches `db.Leg` across all readers, shared slip leg templates, and Versus pre-reveal privacy boundaries
that rely on handler and route-walk tests)

- [x] Add migration `internal/db/migrations/0048_leg_reasoning.sql`, or the next free number if
  `research-visuals-and-trends` has already taken `0048` (`conviction_tier`, `est_hit_pct`, `vegas_hit_pct`,
      `reason_tags`, `risk_tag`, `take` on `legs`), update `db.Leg` / `legColumns` / `UpdateLegReasoning` in
      `internal/db/legs.go`, add allowlist validation and `slips.Service.SetLegReasoning` (pre-kickoff owner-only,
      vote-preserving, saving Vegas's chance with each estimate, cleared on canonical pick change in `UpdateLeg`) in
      `internal/slips/reasoning.go`, with store and service tests. Update `docs/reference/schema.md`.
- [x] Add `GET /legs/{id}/reasoning` and `PUT /legs/{id}/reasoning` in `internal/web` (guarded by `slips.LegVisible` and
      owner check, registered in `nonScreenRoutes` and `engagementTapNames`), build the compact `leg-reasoning` sheet
      with its below-Vegas warning in `web/templates/partials.html` + chip wiring in `web/static/app.js`, render player
      estimate/tags/take on `slip-panel` and `pick-tray` rows plus the one-line player-estimate comparison on
      `slip-compounding-card` (omitted on `/s/{token}`), and add handler and Versus-privacy tests.

### Phase 2: Bounded conviction nudge in personal bankroll sizing

Complexity: medium (wires leg reasoning into `internal/bankroll` sizing with market shrinkage and caps, and threads slip
reasoning through `wagerView` and `pick-tray`)

Risk: low (pure deterministic math with tight `[0.75, 1.25]` bounds and additive UI copy, fully verified by table-driven
unit and handler tests)

- [x] Extend `internal/bankroll` (`SuggestInput`, `SuggestKelly`, `SuggestHorizon`) with `0.75/0.25` market shrinkage,
  `[0.75, 1.25]` conviction cap, and `0.75x` pure-vibes trim, wire counting legs' reasoning into `wagerView` and
  `pick-tray` in `internal/web`, and add unit and handler tests verifying bounded nudges, vibes trims, and unchanged
  output for unrated tickets. Update `docs/concepts/bankroll.md` and `docs/reference/odds-math.md`.

### Phase 3: Record Book charts

Complexity: medium (new chart geometry and scoring that must keep the player and Vegas on the same legs, following the
existing pure chart builders)

Risk: low (read-only views built from saved numbers, covered by table-driven chart tests and handler tests)

- [x] Add `ratedLegs` and `BuildConvictionCalibration` in `internal/record/conviction.go`, share the plot frame through
      a `calibration-axes` partial used by `web/templates/market_eval.html`, and render the plot, its summary line, and
      the tier and reason rows on `/record/members/{id}` for Co-Op and Versus, with builder and handler tests. Update
      `docs/concepts/record-book.md` and add **Pick conviction** to `GLOSSARY.md`.
- [x] Add `BuildConfidenceByWeek` and `BuildAccuracyTrend`, and render both under the plot with their thresholds, faded
      weeks, popovers, and captions, with builder and handler tests. Update `docs/concepts/record-book.md`.
- [x] Add `BuildGroupConvictionScatter` and render it beside **Skill vs. Chalk** on `/record`, with builder and handler
      tests. Update `docs/concepts/record-book.md` and `docs/concepts/slips.md`.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4

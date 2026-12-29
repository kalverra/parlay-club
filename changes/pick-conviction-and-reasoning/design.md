# Design: Pick conviction, reasoning, and calibration

## Key decisions

**Approach:** Store optional, structured pick reasoning directly on `legs` (`0047_leg_reasoning.sql`: `conviction_tier`,
`est_hit_pct`, `reason_tags`, `risk_tag`, `take`) so existing leg loading and Versus pre-reveal privacy cover it
automatically. Fast picking stays one tap on the board; owners can tap a compact "Why?" / "Add take" button on the slip
or pick tray before kickoff to pick an anchored confidence chip (`Pure vibes / Homer`, `+5%` slight lean, `+10%` strong
lean, or custom `%`), up to three reason chips, a one-tap "Biggest risk" premortem chip, and an optional 140-character
one-line take. Reasoning renders on slip leg rows and adds a single player-estimate comparison line to the existing
**Hit chance by legs** card without duplicating its compounding staircase. Personal bankroll sizing (from
`bankroll-management`) incorporates player conviction safely by shrinking estimates toward the market Fair reference and
capping lifts, while trimming `Pure vibes` picks down. In the Record Book, new inline SVG charts plot a player's
conviction over time alongside Vegas's Hit chance visual and actual hit rate, plus a group conviction comparison
mirroring **Skill vs. Chalk**.

**Touches:** `internal/db` (migration `0047_leg_reasoning.sql`, `db.Leg` columns and reasoning update), `internal/slips`
(`SetLegReasoning`, clearing reasoning when `UpdateLeg` changes the canonical pick), `internal/bankroll` (bounded
conviction adjustment in `SuggestKelly` and vibes trim in `SuggestHorizon`), `internal/record` (conviction-over-time
curve, group conviction vs. Vegas scatter, and tier/tag calibration tables), `internal/web` (`GET`/`PUT`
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
- Once a player has 2+ decided rated legs, their Record Book page renders a **Conviction vs. Vegas over time** inline
  SVG graph (Your Conviction % vs. Vegas Hit chance % vs. Actual Hit %) with tappable popovers and tier/tag calibration
  rows, and the group Record Book compares members' conviction against Vegas's **Skill vs. Chalk** visual.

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

### 1. Schema and service rules (`internal/db/migrations/0047_leg_reasoning.sql`)

```mermaid
erDiagram
  legs {
    int id PK
    int slip_id FK
    int user_id FK
    text selection
    int odds
    int pick_hit_pct "existing Versus snapshot"
    text conviction_tier "'' | vibes | slight | strong | custom"
    int est_hit_pct "nullable 1..99"
    text reason_tags "comma-separated codes, max 3"
    text risk_tag "'' | blowout | script | defense | injury_snap | td_variance"
    text take "max 140 runes, single line"
  }
```

- **Allowlisted vocabularies (pure constants in `internal/slips/reasoning.go`):**
  - `ConvictionTier`: `""` (unset), `"vibes"` (`Pure vibes / Homer`), `"slight"` (`Slight lean`, anchor `+5%`),
    `"strong"` (`Strong lean`, anchor `+10%`), `"custom"` (`Custom %`).
  - `ReasonTag` (up to 3, deduplicated in canonical order): `matchup` (`Matchup`), `volume` (`Volume`), `injury`
    (`Injury`), `weather` (`Weather`), `script` (`Game script`), `line_value` (`Line feels off`), `vibes` (`Vibes`).
  - `RiskTag` (at most 1): `blowout` (`Blowout`), `script` (`Wrong script`), `defense` (`Tough defense`), `injury_snap`
    (`Snap / injury`), `td_variance` (`TD luck`).
  - `Take`: whitespace-normalized single line, capped at 140 runes (`ErrReasoningTakeTooLong`).
- **Mutation seam (`slips.Service.SetLegReasoning`):**
  - Checks group membership, `existing.UserID == actorID` (`ErrNotOwner`), slip not `GRADED` (`ErrSlipGraded`), and
    `checkKickoff` on `existing.GameID` (`ErrLegKickoffLocked`) so reasoning can be added or edited on `DRAFT`, `OPEN`,
    or pre-kickoff `LOCKED` slips, and freezes permanently at kickoff.
  - Updates only the five reasoning columns via `Store.UpdateLegReasoning`—never touches votes, `placed_at`, or the
    activity feed. Publishes `slip:{id}` after commit so open tabs refresh.
  - In `UpdateLeg`, when `pickChanged(existing, updated)` is true, clears all five reasoning fields so a swapped pick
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
  - Header shows the selection and market anchor (`Vegas Hit chance: 52%`).
  - Four quick-tap confidence chips (`Pure vibes`, `Slight +5% (57%)`, `Strong +10% (62%)`, `Custom %`); tapping
    `Custom %` reveals a compact `1..99` slider + numeric input initialized to the anchor `M%`. Lightweight JS in
    `app.js` updates the hidden/visible `est_hit_pct` when tapping chips, while plain form submit still works if custom
    `%` is typed directly.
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

### 4. Conviction vs. Vegas visual graphs (`internal/record/conviction.go`)

```mermaid
flowchart LR
  Bets["MemberBet[] (rated or vibes legs)"]
  Bets --> Curve["BuildConvictionChart<br/>3 running curves (0-100%):<br/>Conviction · Vegas · Actual %"]
  Bets --> Cal["BuildConvictionCalibration<br/>By tier & reason/risk tags"]
  GroupBets["All members' rated legs"]
  GroupBets --> Scatter["BuildGroupConvictionScatter<br/>Vegas anchor -> Conviction vs Actual %"]
  Curve --> MemberPage["/record/members/{id} (Co-Op & Versus)"]
  Cal --> MemberPage
  Scatter --> GroupPage["/record (companion card beside Skill vs. Chalk)"]
```

- **Member visual: Conviction vs. Vegas over time (`BuildConvictionChart`):**
  - Pure Go builder producing `ConvictionChart` (`viewBox="0 0 320 132"`, `0–100%` Y-axis with dashed `50%` reference
    line, semantic theme tokens, zero external JS library).
  - Groups decided legs that have `est_hit_pct != nil` chronologically by week (falling back to per-leg sequence when
    all rated legs sit in a single week), requiring `>= 2` rated decided legs (`Show: false` otherwise).
  - Computes three cumulative running series through each point:
    1. **Your Conviction (`ConvictionPathD`):** solid `--accent` line — running average of `est_hit_pct`.
    2. **Vegas (`VegasPathD`):** dashed `--ink-muted` line — running average of market Hit chance (`FairProb` from
       `PickHitPct` when saved, else `parlay.ImpliedProb(leg.Odds)`).
    3. **Actual Hit % (`ActualPathD`):** solid `--positive` (or high-contrast ink) line — running `WON / decided * 100`.
  - Tappable `Points` reuse the existing `[data-chart-popover]` handler in `web/static/app.js`, showing that week's
    rated legs plus running `You X% · Vegas Y% · Actual Z%`.
  - Summary header line states the calibration gap plainly (e.g.
    `"Avg call 62% vs. Vegas 51% · Actual 54% (Vegas closer by 5 pts)"`).
- **Member calibration breakdown (`BuildConvictionCalibration`):**
  - Compact rows inside the same card grouped by **Confidence tier** (`Strong`, `Slight`, `Custom`, `Pure vibes`) and by
    **Reason tag** (showing tags with `>= 2` decided legs): `W-L`, `Your avg %`, `Vegas avg %`, `Actual %`.
- **Group visual: Conviction vs. Vegas comparison (`BuildGroupConvictionScatter`):**
  - Mirrors `BuildSkillChalkScatter` (`Skill vs. Chalk`, same `320×168` viewBox and break-even diagonal) on `/record`
    whenever 2+ members have `>= 3` decided legs with `est_hit_pct != nil`.
  - For each qualifying member, plots their **Actual Hit %** (Y) at their **Avg Conviction %** (X, solid labeled dot)
    with a faint connecting horizontal segment from their **Vegas Avg Hit %** (hollow ghost dot), so the group can see
    at a glance how each member's conviction shifts left or right relative to Vegas's own visual and the break-even
    diagonal.

## Verification

- Standard suite and static checks: `go test -race ./... && golangci-lint run ./... && good-vibes docs lint`.
- **Storage & service tests (`internal/db`, `internal/slips`):**
  - Migration `0047_leg_reasoning.sql` applies cleanly on a fresh DB and upgrades an existing `0046` DB without losing
    leg rows.
  - `SetLegReasoning` enforces owner check, rejects `GRADED` slips and post-kickoff games, accepts `DRAFT`/`OPEN`/
    pre-kickoff `LOCKED` slips, validates enums/max-3 tags/140-rune cap, preserves votes and `placed_at`, and clears on
    canonical pick swap via `UpdateLeg`.
- **Versus & share privacy tests (`internal/web`):**
  - Opponent requesting `GET` or `PUT /legs/{id}/reasoning` before kickoff reveal receives `404` and never sees any
    take, tag, or estimate in slip/tray/board HTML; `TestVersusHiddenLegLeaksOnNoSlipOrLegRoute` passes.
  - Public share page `GET /s/{token}` omits player reasoning fields.
- **Bankroll conviction tests (`internal/bankroll`, `internal/web`):**
  - Extreme user estimate (`99%` on a `+500` parlay) is shrunk and capped at `<= 1.25x` market-scaled suggestion.
  - `Pure vibes` ticket trims suggestion to `0.75x` in both Kelly-inspired and Horizon modes.
  - Unrated tickets produce byte-identical suggestions to `bankroll-management`.
- **Record Book chart & calibration tests (`internal/record`, `internal/web`):**
  - `BuildConvictionChart` hides with `< 2` rated legs, handles single-week vs. multi-week ordering, computes exact
    running averages for Your Conviction %, Vegas %, and Actual %, and clamps SVG coordinates inside the viewBox.
  - `BuildGroupConvictionScatter` renders ghost-to-conviction segments for qualifying members and hides below threshold.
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
- **Noisy early-season calibration charts:** One or two legs produce `0%` or `100%` hit rates. Mitigated by plotting
  cumulative running averages (with a minimum sample threshold of 2 rated legs on member pages and 3 per member on group
  scatter) and surfacing exact leg counts in every popover.

## TODO

### Phase 1: Leg reasoning storage, pre-kickoff edit sheet, and slip display

Complexity: medium (spans SQLite migration `0047_leg_reasoning.sql`, `internal/slips` validation and kickoff/privacy
guards, anchored HTMX reasoning sheet, and slip/tray rendering without duplicating the compounding card)

Risk: medium (touches `db.Leg` across all readers, shared slip leg templates, and Versus pre-reveal privacy boundaries
that rely on handler and route-walk tests)

- [ ] Add migration `internal/db/migrations/0047_leg_reasoning.sql` (`conviction_tier`, `est_hit_pct`, `reason_tags`,
  `risk_tag`, `take` on `legs`), update `db.Leg` / `legColumns` / `UpdateLegReasoning` in `internal/db/legs.go`, add
  allowlist validation and `slips.Service.SetLegReasoning` (pre-kickoff owner-only, vote-preserving, cleared on
  canonical pick change in `UpdateLeg`) in `internal/slips/reasoning.go`, with store and service tests. Update
  `docs/reference/schema.md`.
- [ ] Add `GET /legs/{id}/reasoning` and `PUT /legs/{id}/reasoning` in `internal/web` (guarded by `slips.LegVisible` and
      owner check, registered in `nonScreenRoutes` and `engagementTapNames`), build the compact `leg-reasoning` sheet in
      `web/templates/partials.html` + chip wiring in `web/static/app.js`, render player estimate/tags/take on
      `slip-panel` and `pick-tray` rows plus the one-line player-estimate comparison on `slip-compounding-card` (omitted
      on `/s/{token}`), and add handler and Versus-privacy tests.

### Phase 2: Bounded conviction nudge in personal bankroll sizing

Complexity: medium (wires leg reasoning into `internal/bankroll` sizing with market shrinkage and caps, and threads slip
reasoning through `wagerView` and `pick-tray`)

Risk: low (pure deterministic math with tight `[0.75, 1.25]` bounds and additive UI copy, fully verified by table-driven
unit and handler tests)

- [ ] Extend `internal/bankroll` (`SuggestInput`, `SuggestKelly`, `SuggestHorizon`) with `0.75/0.25` market shrinkage,
  `[0.75, 1.25]` conviction cap, and `0.75x` pure-vibes trim, wire counting legs' reasoning into `wagerView` and
  `pick-tray` in `internal/web`, and add unit and handler tests verifying bounded nudges, vibes trims, and unchanged
  output for unrated tickets. Update `docs/concepts/bankroll.md` and `docs/reference/odds-math.md`.

### Phase 3: Conviction vs. Vegas visual graphs and calibration in the Record Book

Complexity: medium (builds new multi-curve and ghost-segment inline SVG geometry in `internal/record` matching existing
chart conventions and interactive popovers across Co-Op and Versus member and group pages)

Risk: low (read-only derived Record Book visuals using existing chart popover JS and threshold guards, verified by pure
chart and handler tests)

- [ ] Build `internal/record/conviction.go` (`BuildConvictionChart` chronological 3-line SVG comparing running Your
      Conviction %, Vegas Hit chance %, and Actual Hit %; `BuildConvictionCalibration` by confidence tier and
      reason/risk tag; and `BuildGroupConvictionScatter` mirroring **Skill vs. Chalk** with Vegas-to-Conviction
      segments) with unit tests covering empty states, single-week and multi-week runs, and SVG bounds.
- [ ] Render the **Conviction vs. Vegas** over-time chart and calibration breakdown on `/record/members/{id}` (Co-Op and
      Versus) and the companion group comparison chart on `/record` (`web/templates/record_member.html`,
      `web/templates/record_group.html`, `internal/web/record.go`), with handler tests verifying rendering, threshold
      hiding, and popover metadata. Update `docs/concepts/record-book.md`, `docs/concepts/slips.md`,
      `docs/reference/routes.md`, and `GLOSSARY.md` (adding **Pick conviction**).

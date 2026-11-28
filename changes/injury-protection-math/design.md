# Design: Account for injury protection in slip math

## Context

Slip payout math, personal wager persistence, locked-slip export, and season Dollar P/L sit across four packages with
clean boundaries:

```mermaid
flowchart LR
  Parlay["internal/parlay<br/>CombinedOdds, Payout, Units"] --> WebSlips["internal/web/slips.go<br/>payoutView, wagerView"]
  Parlay --> Record["internal/record/record.go<br/>accumulateWagers -> DollarPL"]
  DB["internal/db/wagers.go<br/>wagers table"] --> SlipsSvc["internal/slips/wagers.go<br/>SetWager, DeleteWager"]
  SlipsSvc --> WebSlips
  DB --> WebRecord["internal/web/record.go"] --> Record
  ExportPkg["internal/export"] --> WebExport["internal/web/export.go<br/>exportView (locked slips)"]
```

- `internal/parlay` is pure Go with zero database or clock dependencies. `CombinedOdds` already drops `PUSH` and `VOID`
  legs, so manually voiding an injured leg reprices the slip automatically.
- `internal/db/wagers.go` stores one row per `(slip_id, user_id)` in `wagers` (`slip_id`, `user_id`, `book`, `stake`,
  `odds`, `boost_pct`). Migrations live in `internal/db/migrations/` (latest is `0023_reminder_checkpoints.sql`).
- `internal/slips/wagers.go` validates `WagerInput` and upserts via `Store.UpsertWager`, publishing `slip:{id}` on the
  live hub.
- `internal/record/record.go` computes personal `DollarPL` in `accumulateWagers` from
  `parlay.Payout(w.Stake, dec, w.BoostPct) - w.Stake` on `WON`, `-w.Stake` on `LOST`, and `0` on `PUSH`. Group `UnitsPL`
  uses `parlay.Units` over active legs only and ignores personal wagers.
- `internal/web/export.go` builds `ExportView` when `slip.Status == db.SlipLocked` (`slips.StepExport`), and
  `web/templates/slip.html` hoists `#slip-export` above the step banner so it leads the hub right when members head to
  FanDuel or DraftKings to place their tickets.
- `web/templates/partials.html` renders `#slip-export`, `#slip-payout` (`GET /slips/{id}/payout`), and `#slip-wager`
  (`PUT /slips/{id}/wagers/me`). All three stay phone-first and use semantic CSS tokens (`ui-card`, `text-ink`,
  `text-ink-muted`, `border-line`, `bg-surface-2`, `text-positive-ink`, `text-warning-ink`).

## Approach

### 1. Pure parlay fee math and protection advice (`internal/parlay`)

Add non-refundable fee helpers and a deterministic protection advisor in a new file `internal/parlay/protection.go`
alongside `internal/parlay/parlay.go`:

```go
const DefaultProtectionFeePct = 3.0

func ProtectionFee(stake, feePct float64) float64
func TotalOutlay(stake, feePct float64) float64
func NetProfit(stake, decimal, boostPct, feePct float64) float64
func EffectiveOdds(decimal, boostPct, feePct float64) float64
func WagerPL(result Result, stake, decimal, boostPct, feePct float64) float64
```

- `ProtectionFee(stake, feePct)` returns `stake * feePct / 100` (clamped to `0` when `stake <= 0` or `feePct <= 0`).
- `TotalOutlay(stake, feePct)` returns `stake + ProtectionFee(stake, feePct)`.
- `NetProfit(stake, decimal, boostPct, feePct)` returns `Payout(stake, decimal, boostPct) - TotalOutlay(stake, feePct)`.
  Gross `Payout` stays untouched because FanDuel and DraftKings pay out on the base stake, not on the 3% surcharge.
- `EffectiveOdds(decimal, boostPct, feePct)` returns `Payout(1, decimal, boostPct) / TotalOutlay(1, feePct)` when
  `decimal > 1` (and `0` otherwise), showing the true return multiple per dollar risked (for example, `+400` / `5.00x`
  with a 3% fee becomes `4.85x` / `+385`).
- `WagerPL` is the single settlement formula for personal Dollar P/L:
  - `Won`: `NetProfit(stake, decimal, boostPct, feePct)`
  - `Lost`: `-TotalOutlay(stake, feePct)`
  - `Push`, `Void`: `-ProtectionFee(stake, feePct)` (base stake returns; the non-refundable surcharge is still spent)
  - `Pending`, `NeedsGrading`, default: `0`

To suggest taking or skipping protection consistently on both the locked export card and the payout calculator, add:

```go
type ProtectionVerdict string

const (
    ProtectionNone       ProtectionVerdict = "none"
    ProtectionSkip       ProtectionVerdict = "skip"
    ProtectionBorderline ProtectionVerdict = "borderline"
    ProtectionTake       ProtectionVerdict = "take"
)

type ProtectionLeg struct {
    Eligible bool
    Position string // optional: "RB", "TE", "WR", "QB", "K"
    Result   Result
}

type ProtectionAdvice struct {
    Verdict       ProtectionVerdict
    EligibleCount int
    TotalCount    int
    FeePct        float64
    EstGainPct    float64
    Headline      string
    Summary       string
}

func EvaluateProtection(legs []ProtectionLeg, feePct float64) ProtectionAdvice
```

Eligibility and heuristic math:

- A counting leg (`Result.Counts()`) is **eligible** when it is a pre-game player-prop Over (`PASS_YDS`, `PASS_TDS`,
  `RUSH_YDS`, `RUSH_ATT`, `REC_YDS`, `RECEPTIONS`, `KICKER_PTS` with `Side == "OVER"`) or `ANYTIME_TD` (`Side == "YES"`
  or empty). Game lines (`SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`), `UNDER` props, `OTHER`, and `PUSH`/`VOID` legs are not
  eligible.
- Each eligible leg carries a conservative uncashed paid-window exit probability `q_i` by position (inferred from the
  leg's market when position is absent): `RB` `0.018`, `TE` `0.016`, `WR` `0.015`, `QB` `0.008`, `K` `0.004`, fallback
  skill player `0.014`.
- Baseline expected return is approximated as `E_0 = clamp(0.95^TotalCount, 0.40, 0.98)` (modeling ~5% standard vig per
  counting leg), and marginal expected gain is `EstGainPct = 100 * E_0 * sum(q_i / 0.95)`.
- Thresholds against `feePct` (default `3.0%`):
  - `EligibleCount == 0` -> `ProtectionNone` (callout omitted, since books do not offer protection on game-line-only
    slips).
  - `EstGainPct >= feePct + 0.5` -> `ProtectionTake` (e.g., 4+ eligible skill props): headline
    `"Consider 3% protection"`, explaining that multiple eligible props share one flat 3% fee.
  - `EstGainPct >= feePct - 0.5` -> `ProtectionBorderline` (e.g., 3 eligible props): headline
    `"Close call on 3% protection"`, noting it is near break-even and stretches further on FanDuel (Q2–Q4) than
    DraftKings (2nd half only, since 1st half is free).
  - Otherwise -> `ProtectionSkip` (1–2 eligible props or a game-line-heavy mixed slip): headline `"Skip 3% protection"`,
    noting that too few eligible props are covered to justify the flat 3% surcharge on the full ticket.
- All copy stays in the app's sharp-friend, never-blocking tone with no raw `+EV %` lectures.

### 2. Persistence and Record Book settlement (`internal/db`, `internal/slips`, `internal/record`)

```mermaid
erDiagram
  WAGERS {
    int64 slip_id PK
    int64 user_id PK
    string book
    float64 stake
    int odds
    float64 boost_pct
    float64 protection_fee_pct "DEFAULT 0 (new)"
  }
```

- Add `internal/db/migrations/0024_wager_protection_fee.sql`:
  `ALTER TABLE wagers ADD COLUMN protection_fee_pct REAL NOT NULL DEFAULT 0;`
- Extend `db.Wager` with `ProtectionFeePct float64` and update `wagerColumns`, `UpsertWager`, `WagersForGroupSeason`,
  and `scanWager`.
- Extend `slips.WagerInput` with `ProtectionFeePct float64` and add `ErrWagerProtectionFeeInvalid` rejecting `NaN`,
  `Inf`, `< 0`, or `> 100`.
- Extend `record.Wager` with `ProtectionFeePct float64`, pass it from `internal/web/record.go`, and replace the inline
  `switch s.Result` arithmetic in `record.accumulateWagers` with
  `parlay.WagerPL(s.Result, w.Stake, dec, w.BoostPct, w.ProtectionFeePct)`. Group `UnitsPL` remains untouched.

### 3. Locked-slip export suggestion, payout calculator, and wager form (`internal/web`, `web/templates`)

```mermaid
sequenceDiagram
  participant User
  participant Export as slip-export (locked)
  participant Payout as slip-payout
  participant Wager as slip-wager

  User->>Export: Locks in slip (StepExport)
  Export->>Export: EvaluateProtection(legs, 3%)
  Export-->>User: Shows "Consider / Close call / Skip 3% protection" card

  User->>Payout: Toggles "Injury protection (+3%)"
  Payout->>Payout: GET /slips/{id}/payout?stake=&boost=&protection=3
  Payout-->>User: Total cost, Return, Net profit, Effective odds & advice

  User->>Wager: Saves wager with protection checked
  Wager->>Wager: PUT /slips/{id}/wagers/me (protection_fee=3)
  Wager-->>User: Saved + Protected (+3%) pill, Total cost, Return, Net profit
```

- **Locked export card (`internal/web/export.go`, `slip-export`):**
  - Add `Protection ProtectionAdviceView` to `ExportView` (`Show`, `Verdict`, `Headline`, `Summary`, `BadgeClass`).
  - Populate it in `exportView` using `parlay.EvaluateProtection(protectionLegs(legs), parlay.DefaultProtectionFeePct)`.
  - Render a compact, phone-first callout box inside `slip-export` right above the sportsbook buttons whenever
    `Protection.Show` is true (`EligibleCount > 0`). Members see the take/close-call/skip recommendation at the exact
    moment they lock in and tap through to FanDuel or DraftKings.
- **Payout calculator (`internal/web/slips.go`, `slip-payout`):**
  - Parse `protection` query param in `payout` (`parseFloatDefault`, clamped to `>= 0`).
  - Update `hx-trigger` on `#slip-payout` to `input changed delay:300ms, change, slip-updated from:body` so toggling the
    `Injury protection (+3%)` checkbox fires immediately without waiting on text input.
  - Extend `PayoutView` with `ProtectionChecked`, `ProtectionFeePct`, `TotalCost`, `EffectiveCombined`,
    `EffectiveAmerican`, and `Protection ProtectionAdviceView`.
  - When protection is checked, display **Total cost** (`$10.30` with `$0.30 fee`), **Effective odds** (`4.85x (+385)`),
    **Return** (`parlay.Payout`), and **Net profit** (`parlay.NetProfit`). When unchecked, keep the existing compact
    layout unchanged.
  - Render the same `ProtectionAdviceView` note when `Protection.Show` is true.
- **Personal wager form (`internal/web/slips.go`, `slip-wager`):**
  - Add an `Injury protection (+3% fee)` checkbox (`name="protection_fee"` with `value="3"`) to `slip-wager`.
  - Parse optional `protection_fee` in `setWager` (defaulting to `0` when unchecked) and pass it into
    `slips.WagerInput.ProtectionFeePct`.
  - Extend `WagerView` with `ProtectionChecked`, `ProtectionFee`, `TotalCost`, and update `Profit` to use
    `parlay.NetProfit`. When saved with a non-zero fee, show a `Protected (+3%)` pill beside `Saved` and show
    **Total cost** alongside **To return** and **Profit**.

### Trade-offs and rejected options

- **Numeric `protection_fee_pct` vs. boolean `protected`:** Storing a numeric percentage (`DEFAULT 0`) with a `3%`
  checkbox in the UI keeps existing rows valid, lets sportsbook fee changes (e.g., 3% to 5%) work without another
  migration, and supports a 0% promo by leaving the box unchecked.
- **Market-inferred position vs. extra DB joins in `exportView`/`payoutView`:** Inferring default position risk from
  `leg.MarketType` (and passing `Position` when readily available) avoids extra roster queries on every payout keystroke
  while keeping the heuristic deterministic and fast.
- **Export card + payout calculator vs. analyzer warnings:** Putting the take/skip suggestion in `slip-export` (for
  locked slips) and `slip-payout` (while sizing stakes) keeps shared Build Grades focused on pick quality rather than
  personal checkout toggles.

## Verification

- Standard suite: `go test ./... && go test -short -race ./... && golangci-lint run ./...`
- **Pure math edge cases (`internal/parlay`):**
  - 0% fee matches existing `Payout` and `Profit` identically.
  - 3% fee on $10 at +400 (5.00x) yields `$0.30` fee, `$10.30` total outlay, `$50.00` return, `$39.70` net profit, and
    `4.85x (+385)` effective odds.
  - Profit boost + 3% fee computes gross return on base stake only and subtracts the fee from net profit.
  - `WagerPL` returns `+$39.70` on `Won`, `-$10.30` on `Lost`, `-$0.30` on `Push`/`Void`, and `0` on `Pending`.
  - `EvaluateProtection` returns `ProtectionNone` for game-line-only/Under slips, `ProtectionSkip` for 1–2 eligible
    props or mixed slips, `ProtectionBorderline` for 3 eligible props, and `ProtectionTake` for 4+ eligible skill props;
    `VOID`/`PUSH` legs drop out of counts.
- **Persistence & Record Book (`internal/db`, `internal/slips`, `internal/record`):**
  - Migration `0024_wager_protection_fee.sql` applies cleanly on a fresh and existing DB; pre-existing wagers read back
    with `ProtectionFeePct == 0`.
  - `SetWager` persists `ProtectionFeePct`, updates it on upsert, and rejects negative, `> 100`, `NaN`, or `Inf` values
    with `ErrWagerProtectionFeeInvalid`.
  - `record.Build` deducts the non-refundable fee on `WON`, `LOST`, and `PUSH` slips in member `DollarPL` while leaving
    group `UnitsPL` unchanged.
- **Web handlers & locked-slip UX (`internal/web`):**
  - `GET /slips/{id}/export` on a locked slip renders `"Skip 3% protection"` for 1–2 eligible props,
    `"Consider 3% protection"` for 4+ eligible props, and omits the callout when no eligible player props are present or
    when the slip is `OPEN`.
  - `GET /slips/{id}/payout?stake=10&boost=0&protection=3` renders `$10.30` total cost, `$39.70` net profit, effective
    odds, and the checked protection box.
  - `PUT /slips/{id}/wagers/me` with `protection_fee=3` saves the fee, renders the `Protected (+3%)` pill and net
    profit, and flows into `GET /record` Dollar P/L.

## Risks

- **Checkbox HTMX trigger drift:** `#slip-payout` previously listened only to `input changed delay:300ms`, which can
  miss checkbox toggles in some browsers. Adding `change` to `hx-trigger` avoids missed updates; handler tests verify
  the rendered form attributes and query handling.
- **Stale personal wager odds after an injury void:** When a leg is later marked `VOID`, `CombinedOdds` reprices
  automatically, but a member's already-saved wager keeps the `odds` they typed at placement until they edit it. This
  matches existing behavior for pushes/voids and is surfaced clearly in the wager form.
- **Heuristic drift if sportsbooks change free windows:** If FanDuel expands free coverage to the 1st half or DraftKings
  changes its fee from 3%, the position exit rates and `DefaultProtectionFeePct` live in one pure file
  (`internal/parlay/protection.go`) for quick adjustment.

## TODO

### Phase 1: Add pure parlay protection math and advice

Complexity: low (self-contained pure math and deterministic heuristic in `internal/parlay` with no I/O or cross-package
state)

Risk: low (additive functions with deterministic table-driven unit tests and zero impact on existing callers)

- [x] Add `internal/parlay/protection.go` with `DefaultProtectionFeePct`, `ProtectionFee`, `TotalOutlay`, `NetProfit`,
      `EffectiveOdds`, `WagerPL`, and `EvaluateProtection` (`ProtectionVerdict`, `ProtectionLeg`, `ProtectionAdvice`),
      plus table-driven tests in `internal/parlay/protection_test.go` covering 0% and 3% fees, boosts,
      `WON`/`LOST`/`PUSH`/`VOID` settlement, voided legs, and take/borderline/skip/none verdicts.
- [x] Docs: update `docs/reference/odds-math.md` with the protection fee, outlay, effective odds, `WagerPL`, and
  `EvaluateProtection` formulas and API table entries.

### Phase 2: Persist protection fee on wagers and settle in Record Book

Complexity: medium (coordinates one additive field across `internal/db`, `internal/slips`, `internal/record`, and
`internal/web/record.go` while preserving 0%-fee backward compatibility)

Risk: medium (adds a SQLite migration on `wagers` and updates settled Record Book Dollar P/L, well covered by storage
and Record Book unit tests)

- [x] Add `internal/db/migrations/0024_wager_protection_fee.sql` (`protection_fee_pct REAL NOT NULL DEFAULT 0`), extend
      `db.Wager` queries and scans in `internal/db/wagers.go`, and add `ProtectionFeePct` +
      `ErrWagerProtectionFeeInvalid` validation in `internal/slips/wagers.go`, with DB and service tests.
- [x] Extend `record.Wager` and `record.accumulateWagers` (`internal/record/record.go`) to compute `DollarPL` via
      `parlay.WagerPL`, pass `ProtectionFeePct` from `internal/web/record.go`, and add Record Book unit and handler
      tests for `WON`, `LOST`, and `PUSH` slips with and without protection fees.
- [x] Docs: update `docs/reference/schema.md`, `docs/concepts/record-book.md`, and `docs/concepts/slips.md` (wagers and
  validation errors) for `protection_fee_pct` and non-refundable fee settlement.

### Phase 3: Wire locked-slip suggestion, payout calculator, and wager form

Complexity: medium (wires three HTMX partials—`slip-export`, `slip-payout`, and `slip-wager`—around shared `parlay`
helpers and phone-first templates)

Risk: medium (changes user-facing locked export, payout, and wager templates where handler tests check rendered HTML and
form round-trips, while live HTMX checkbox interactions rely on trigger attributes)

- [x] Add `ProtectionAdviceView` and leg-eligibility mapping in `internal/web`, surface the take/close-call/skip injury
  protection callout in `exportView` (`internal/web/export.go`) and `slip-export` (`web/templates/partials.html`) on
  locked slips with eligible player props, with export handler tests.
- [x] Wire the `Injury protection (+3%)` toggle (`protection` query param, `change` HTMX trigger, total cost, net
      profit, effective odds, and protection advice) into `payoutView`/`slip-payout`, and wire the
      `Injury protection (+3% fee)` checkbox (`protection_fee` form field, `Protected (+3%)` pill, total cost, and net
      profit) into `setWager`/`wagerView`/`slip-wager`, with web handler tests.
- [x] Docs: update `docs/concepts/slips.md`, `docs/concepts/export.md`, and `docs/reference/routes.md` to document the
  locked-slip protection suggestion, payout `protection` param, and wager `protection_fee` field.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium

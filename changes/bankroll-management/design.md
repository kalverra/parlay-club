# Design: Personal bankroll management

## Key decisions

**Approach:** Add a pure `internal/bankroll` domain package and SQLite tables (`bankroll_settings`, `bankroll_entries`,
plus `wagers.created_at`/`updated_at`) for one strictly private bankroll per signed-in user across all groups. Balances
reconcile manual deposits, withdrawals, and balance adjustments with settled and in-play logged wagers created since the
user started tracking (`tracked_since`). Two deterministic sizing helpers—Kelly-inspired variance scaling and
week/month/season horizon pacing—plus soft, never-blocking spend or loss limits surface on a new `/bankroll` page, in
the top header (replacing the removed Report a bug button), in Log wager, and in the pick tray.

**Touches:** `internal/db` (migration `0046_bankroll.sql` and bankroll/wager store methods), new `internal/bankroll`
package, `internal/web` (shared `Dependencies.buildPage`, new `/bankroll` handlers, `wagerView`, `pick.go` tray,
`render.go`, `engagement.go`, Profile link, and removal of `#bug-report-trigger` / `bug-report-dialog`), `web/templates`
(`layout.html`, `bankroll.html`, `profile.html`, `partials.html`), `web/static/app.js`, and living docs. Must not
change: public share pages (`/s/{token}`), group Record Book / Weekly Club Recap visibility (bankroll stays private),
`POST /bug-reports` / `GET /screenshots/{token}.jpg` backend routes, Versus leg privacy rules, or pick/wager blocking
(every pick and wager stays allowed).

**Done when:**

- A signed-in player sees a Bankroll button in the top header (no Report a bug button anywhere in the layout), taps it
  to open `/bankroll`, logs a deposit, edits their balance directly, and sees the updated balance immediately in the top
  header across screens.
- Logging a wager on an open or locked slip moves that outlay into "in play" and updates available balance immediately;
  when the slip grades (Co-Op or Versus), settled `parlay.WagerPL` replaces the in-play hold automatically without
  double-counting pre-tracking historical wagers.
- Switching between Kelly-inspired scaling (which shrinks suggested stakes smoothly as combined odds lengthen and Hit
  chance drops) and horizon pacing (which budgets remaining bankroll across the week, month, or remaining NFL season)
  produces deterministic tap-to-fill suggestions in Log wager and the pick tray.
- Setting a weekly, monthly, or season spend or loss limit shows friendly heads-ups when nearing or passing the limit
  without blocking any save.
- Another user, group pages, Record Book, Weekly Club Recap, and `/s/{token}` share links never see any bankroll data,
  and Share card PNG export continues to work after removing `#bug-report-trigger`.

## Context

### Current layout

```mermaid
flowchart LR
  subgraph Web["internal/web"]
    Pages["slipHandlers / pickEmHandlers / researchHandlers<br/>(3 separate Page builders)"]
    Layout["layout.html<br/>Theme · #bug-report-trigger (holds data-html2canvas-src) · Avatar"]
    Wager["slip-wager dialog<br/>(last stake or blank)"]
    Tray["pick-tray<br/>($5 / $10 / $25 / $50 chips)"]
  end
  subgraph Store["internal/db"]
    Wagers[("wagers<br/>slip_id, user_id, book, stake, odds, boost_pct, protection_fee_pct")]
    Slips[("slips + legs + weeks")]
  end
  Wager --> Wagers
  Tray --> Wagers
  Wagers --> Record["internal/record<br/>Co-Op & Versus Dollar P/L"]
```

Key seams and constraints in the codebase today:

- **Duplicate `Page` assembly:** `slipHandlers.pageWithTab`, `pickEmHandlers.pageWithTab`, and `researchHandlers.page`
  each assemble `Page` independently (`User`, `Groups`, `PushPublicKey`, `Sandbox`). Public share pages
  (`internal/web/share.go`) leave `Page.User = nil`.
- **Share card `html2canvas` coupling:** `web/static/app.js` currently reads `data-html2canvas-src` off
  `#bug-report-trigger` in `layout.html` inside `loadHtml2Canvas()`. Removing `#bug-report-trigger` without relocating
  that attribute onto `<body>` would silently break Share card PNG capture on slips and Weekly Club Recaps.
- **Engagement and route guard tests:**
  - `TestScreenTableCoversEverySignedInGETRoute` (`internal/web/engagement_test.go`) fails unless every signed-in `GET`
    route is in `screenNames` (`internal/web/engagement.go`) or `nonScreenRoutes`.
  - `TestTemplatesMarkEveryButtonAndSavingControl` (`internal/web/engagement_templates_test.go`) fails unless every
    `<button>` and HTMX mutation control carries a `data-track` in `engagementTapNames`, and every entry in
    `engagementTapNames` is used by at least one template (`bug-report-success` still uses `"bug-close"`, while
    `"report-bug"` and `"bug-submit"` live only in `#bug-report-trigger` and `bug-report-dialog`).
  - `TestVersusHiddenLegLeaksOnNoSlipOrLegRoute` (`internal/web/versus_route_walk_test.go`) walks every registered `GET`
    route as a Versus opponent before kickoff reveal.
- **Co-Op vs. Versus wager results:** `wagers` has no timestamp column today (`created_at`/`updated_at`), and on Versus
  slips `slips.result` reflects the match outcome (whether *any* member beat The House), whereas a user's personal wager
  outcome depends on their own ticket's legs (as `internal/record/versus.go` computes via `slips.RankVersus`).
- **Existing `wager-saved` HTMX trigger:** `PUT` and `DELETE /slips/{id}/wagers/me` already emit
  `Hx-Trigger: {"slip-updated":true,"wager-saved":true}`.

## Approach

### Before

```mermaid
flowchart LR
  H["Header: Theme · Bug button · Avatar"]
  W["Log wager & Pick tray"] -->|"last stake / $10"| WAG[("wagers (no timestamps)")]
  WAG --> RB["Record Book Dollar P/L"]
```

### After

```mermaid
flowchart LR
  H["Header: Theme · Bankroll balance badge · Avatar"] -->|"GET /bankroll"| BP["bankrollHandlers"]
  H -. "HTMX refresh on wager-saved / bankroll-updated" .-> BADGE["GET /bankroll/badge"]
  PROF["/me Profile card"] --> BP
  BP --> SVC["bankroll.Service (internal/bankroll)"]
  W["Log wager & Pick tray"] --> SVC
  SVC --> MATH["Pure math: Balance · Kelly-inspired · Horizon · Limits"]
  SVC --> DB[("SQLite: bankroll_settings, bankroll_entries, wagers (+timestamps), slips, legs, weeks")]
  DB --> RB["Record Book Dollar P/L (isolated; no bankroll reads)"]
```

### 1. Schema and ledger reconciliation (`internal/db/migrations/0046_bankroll.sql`)

```mermaid
erDiagram
  users ||--o| bankroll_settings : configures
  users ||--o{ bankroll_entries : records
  users ||--o{ wagers : places
  slips ||--o{ wagers : has

  bankroll_settings {
    int user_id PK
    text sizing_mode "kelly | horizon"
    real base_unit_pct "default 5.0 (1..25)"
    text horizon_period "week | month | season"
    int bets_per_week "default 2 (1..20)"
    text limit_period "none | week | month | season"
    text limit_kind "spend | loss"
    real limit_amount "nullable > 0"
    text tracked_since "UTC ISO timestamp"
    text updated_at "UTC ISO timestamp"
  }

  bankroll_entries {
    int id PK
    int user_id FK
    text kind "deposit | withdrawal | adjustment"
    real amount "signed: +deposit, -withdrawal, +/-adjustment"
    text note "max 120 runes"
    text created_at "UTC ISO timestamp"
  }

  wagers {
    int slip_id PK
    int user_id PK
    real stake
    int odds
    real boost_pct
    real protection_fee_pct
    text created_at "UTC ISO (empty for pre-0046 rows)"
    text updated_at "UTC ISO"
  }
```

- **`tracked_since` prevents historical surprise:** When a user first saves bankroll settings or records their first
  entry, `bankroll_settings` is created with `tracked_since = now` (UTC ISO). Only wagers with
  `created_at != '' AND created_at >= tracked_since` reconcile into the bankroll balance and limit windows.
  `UpsertWager` sets `created_at` on insert and preserves `created_at` on `ON CONFLICT` updates (updating only
  `updated_at`), so editing an old Week 1 wager never pulls pre-tracking history into today's balance.
- **Exact balance identity:**
  - `ManualTotal = SUM(bankroll_entries.amount)` (`deposit > 0`, `withdrawal < 0`, `adjustment != 0`).
  - `SettledWagerPL = SUM(parlay.WagerPL(personalResult, w.Stake, AmericanToDecimal(w.Odds), w.BoostPct, w.ProtectionFeePct))`
    across all tracked wagers on `GRADED` slips (across all groups). For `coop` slips, `personalResult` is
    `slip.Result`. For `versus` slips, `personalResult` is computed from the user's own legs on that slip (any `LOST`
    leg -> `LOST`; all counting legs `WON` -> `WON`; all `PUSH`/`VOID` -> `PUSH`; zero legs / DNS -> ignored).
  - `InPlay = SUM(parlay.TotalOutlay(w.Stake, w.ProtectionFeePct))` across all tracked wagers on non-`GRADED` (`OPEN` /
    `LOCKED`) slips.
  - `TotalBalance = ManualTotal + SettledWagerPL`
  - `Available = TotalBalance - InPlay`
- **Direct balance edit ("Set balance to $X"):** Computes `delta = targetAvailable - currentAvailable`; if
  `|delta| >= 0.005`, inserts a single `adjustment` entry for `delta` (with optional note, default `"Balance edit"`),
  leaving the ledger auditable and reversible.

### 2. Pure sizing and limit math (`internal/bankroll`)

`internal/bankroll` mirrors `internal/parlay`: pure math in `math.go`, `sizing.go`, and `limits.go` (no DB or HTTP),
plus a thin `Service` (`service.go`) that reads `db.Store` for one `userID` and evaluates state at `now`.

- **Kelly-inspired variance scaling (`SuggestKelly`):**
  - Scales the player's base unit down smoothly as Hit chance drops, without assuming sportsbook mispricing or showing
    `$0` scolds.
  - Inputs: `available`, `baseUnitPct` (default `5%`), `fairProb` (from analyzer Fair reference when in `(0, 1)`, else
    `parlay.DecimalImpliedProb(decimalOdds)`), `decimalOdds`, `boostPct`.
  - Formula:
    - `baseUnit = available * (baseUnitPct / 100)`
    - `qOverP = (1 - p) / p` (equals `D - 1` at fair odds)
    - `scale = clamp(1 / sqrt(max(qOverP, 1.0)), 0.15, 1.0)`
    - If `boostPct > 0`: `scale = min(scale * (1 + min(boostPct, 100)/250), 1.25)`
    - `amount = roundFriendly(min(baseUnit * scale, available))` (rounds to `$0.50` below `$5`, `$1` for `$5..$50`, `$5`
      above `$50`, floored at `min($1, available)` when `available > 0`, `0` when `available <= 0`).
    - `units = amount / baseUnit` (displayed as e.g. `$6 · 0.6u`).
  - Concrete check on `$200` balance (`5%` base = `$10` unit): straight `-110` -> `$10 (1.0u)`; 2-leg `+264` (`27%`) ->
    `$6 (0.6u)`; 3-leg `+600` (`14%`) -> `$4 (0.4u)`; 4-leg `+1200` (`7.7%`) -> `$3 (0.3u)`; 6-leg `+4500` (`2.2%`) ->
    `$1.50 (0.15u)`; 2-leg with `50%` boost -> `$7 (0.7u)`.
- **Horizon pacing (`SuggestHorizon`):**
  - Budgets remaining `available` bankroll across `horizon` (`week`, `month`, or `season`) and `betsPerWeek` (default
    `2`):
    - `week`: `weeksLeft = 1`.
    - `month`: `weeksLeft = clamp(ceil(daysRemainingInETMonth / 7), 1, 5)`.
    - `season`: from the current/latest NFL week in `weeks`: regular season (`season_type == 2`) uses
      `max(18 - week_num + 1, 1)`; postseason (`season_type == 3`) uses `max(4 - week_num + 1, 1)`; offseason/empty
      fallback uses `18`.
    - `remainingBets = max((weeksLeft - 1) * betsPerWeek + max(betsPerWeek - betsPlacedThisWeek, 1), 1)`
    - `weeklyBudget = available / weeksLeft`, `amount = roundFriendly(min(available / remainingBets, available))`.
    - Returns headline copy such as `"$10/bet · $20/wk to last 10 wks"`.
- **Soft limits (`EvaluateLimit`):**
  - Windows in Eastern time (`internal/tz`):
    - `week`: NFL game week (Tuesday 00:00 ET through Monday 23:59:59 ET).
    - `month`: Calendar month in ET.
    - `season`: Current NFL season (`weeks.season`, fallback calendar year in ET).
  - Usage across tracked wagers in the window (excluding an optional `excludeSlipID` when previewing an edit to the
    current slip's wager):
    - `spend`: sum of `parlay.TotalOutlay(w.Stake, w.ProtectionFeePct)` for all tracked wagers in the window.
    - `loss`: `max(0, -SUM(settled WagerPL in window) + SUM(in-play TotalOutlay in window))`.
  - Given a candidate outlay (`stake + fee`), returns status `ok` (`< 80%`), `near` (`80%..100%`), or `over` (`> 100%`)
    plus friendly, non-blocking copy. Never rejects a save.

### 3. Header chrome, `/bankroll` screen, and bet-time surfaces

```mermaid
sequenceDiagram
  participant U as Browser (phone)
  participant H as slipHandlers / bankrollHandlers
  participant B as bankroll.Service
  participant DB as SQLite

  U->>H: GET /slips/{id}/wagers/me
  H->>B: Summary(userID, now) & Suggest(summary, odds, fairProb, boost)
  B->>DB: Read settings, entries, user's tracked wagers & legs
  DB-->>B: User-private rows only
  B-->>H: Suggestion + LimitState + Available
  H-->>U: slip-wager partial (tap-to-fill suggestion + live limit data attrs)
  U->>H: PUT /slips/{id}/wagers/me
  H->>DB: UpsertWager (preserves created_at)
  H-->>U: Updated slip-wager + Hx-Trigger: {"slip-updated":true,"wager-saved":true}
  U->>H: GET /bankroll/badge (auto-triggered by wager-saved)
  H->>B: HeaderBadge(userID, now)
  H-->>U: Updated #header-bankroll-link balance pill
```

- **Shared `Dependencies.buildPage`:** Move the repeated `Page` builder into
  `(d Dependencies) buildPage(r *http.Request, title string, tab Tab) Page` in `internal/web/page.go`, called by
  `slipHandlers`, `pickEmHandlers`, `researchHandlers`, and `bankrollHandlers`. When a signed-in user is present and
  `Store != nil`, it loads a lightweight `BankrollChrome` (`Configured bool`, `BalanceLabel string`, e.g. `"$142"` or
  `"-$12"`, or `"Bankroll"` when unconfigured). Public share pages (`User == nil`) never load or render it.
- **Top header & bug button removal:**
  - Remove `#bug-report-trigger` and `{{template "bug-report-dialog" .}}` from `web/templates/layout.html`, remove
    `bug-report-dialog` from `web/templates/partials.html`, remove bug-modal JS handlers from `web/static/app.js`, and
    remove `"report-bug"` and `"bug-submit"` from `engagementTapNames` (keep `"bug-close"` because `bug-report-success`
    stays behind `POST /bug-reports`).
  - Place `data-html2canvas-src="{{asset "html2canvas-pro.min.js"}}"` on `<body>` when `.User` is set, and update
    `loadHtml2Canvas()` in `web/static/app.js` to read it from `document.body`.
  - Render `#header-bankroll-link` (`href="/bankroll"`, `hx-get="/bankroll/badge"`,
    `hx-trigger="wager-saved from:body, bankroll-updated from:body"`, `hx-swap="outerHTML"`) in the header slot
    immediately before the user avatar.
- **Dedicated `/bankroll` screen (`web/templates/bankroll.html`):**
  - Phone-first single column (`Back: backLink("/")`, no bottom nav change; also linked from a compact Bankroll summary
    card on `/me`).
  - **Balance card:** Available balance (hero number), In play, Total equity, and Net club P/L since tracking started;
    onboarding prompt when unconfigured ("Set your starting balance to track spending and get stake suggestions").
  - **Quick actions:** Compact segmented Deposit / Withdraw / Set Balance form (`POST /bankroll/entries` and
    `POST /bankroll/balance`), emitting `Hx-Trigger: {"bankroll-updated":true}` and swapping `#bankroll-content`.
  - **Sizing & limits card (`PUT /bankroll/settings`):** Toggle between Kelly-inspired scaling (base unit `%` chips:
    `2%`, `5%`, `10%` + custom input, with live sample ladder for `+200`, `+500`, `+1200`) and Horizon pacing (`Week` /
    `Month` / `Season` + bets/week, showing live weekly and per-bet budget), plus optional limit (`Off` / `Week` /
    `Month` / `Season`, `Spend` / `Loss`, dollar amount) with a live progress bar.
  - **Ledger history:** Newest-first list of manual deposits, withdrawals, and adjustments with inline Edit
    (`PUT /bankroll/entries/{id}`) and Delete (`DELETE /bankroll/entries/{id}`), scoped strictly to `user.ID`.
- **Log wager (`slip-wager`) & pick tray (`pick-tray`):**
  - **Log wager:** When bankroll is configured, shows a compact suggestion banner (`Suggested: $6 · 0.6u` or
    `Suggested: $10 · $20/wk for 10 wks`) with a one-tap **Use $6** button (`data-stake-preset`,
    `data-track="bankroll-use-suggested"`), plus a soft non-blocking limit/balance heads-up line that updates live in
    `app.js` as Stake or Boost changes. When unconfigured, shows a subtle link to `/bankroll`.
  - **Pick tray:** When bankroll is configured and the slip has priced legs, shows a **Suggested: $X** preview chip
    (`data-payout-stake`, `data-track="preview-stake"`) alongside `$5`/`$10`/`$25`/`$50` plus a one-line limit headroom
    or heads-up note underneath. Uses analyzer fair combined Hit chance (`breakdown`) when present, falling back to
    combined implied probability.
- **Rejected alternatives:**
  - *Strict Kelly criterion (`f* = (b*p - q)/b`):* Outputs `$0` on nearly every vigged parlay; violates the product's
    non-preachy tone.
  - *Separate per-book or per-group bankrolls:* Multiplies manual reconciliation work for friends who track one weekend
    betting budget; can be layered later if requested.
  - *Keeping a global bottom nav tab:* Six tabs already fill phone widths tightly; the header balance pill keeps
    bankroll one tap away everywhere without crowding navigation.

## Verification

- Standard suite and static checks: `go test -race ./... && golangci-lint run ./... && good-vibes docs lint`.
- **Storage & migration tests (`internal/db`):** Fresh migrate through `0046_bankroll.sql`, idempotent re-migrate,
  `UpsertWager` preserving `created_at` across edits, cross-group `UserWagersForBankroll` filtering strictly by
  `user_id`, and `UpdateBankrollEntry`/`DeleteBankrollEntry` refusing rows owned by another user.
- **Math & reconciliation tests (`internal/bankroll`):**
  - Deposit + open wager (moves to `InPlay`, reduces `Available`) -> Co-Op `WON`, `LOST`, `PUSH` (with 3% injury
    protection fee) -> `Available` matches exact settled P/L with zero double-counting.
  - Versus slip where groupmate cashes (`slip.Result == WON`) while viewer's own ticket busts -> viewer's bankroll
    deducts viewer's lost outlay (not a phantom win).
  - Pre-tracking wagers (`created_at < tracked_since` or empty) are excluded from balance and limits.
  - `SetBalance` adjustment records exact signed delta and lands `Available` on target.
  - Kelly-inspired scaling monotonically decreases stake as odds lengthen, caps favorites at `1.0u`, nudges up for
    profit boosts, and handles `$0`/negative bankroll cleanly.
  - Horizon pacing across `week`, `month`, and `season` (regular season Week 9, Week 18, postseason, offseason fallback,
    and mid-week placed bets).
  - Spend and loss limits across ET week (Tuesday–Monday), month, and season boundaries (`ok`, `near`, `over`).
- **HTTP, UI, and privacy tests (`internal/web`):**
  - Authenticated layout renders `#header-bankroll-link` (showing `"Bankroll"` before setup and `"$200"` after deposit)
    and never renders `#bug-report-trigger` or `#bug-report-dialog`; `<body>` carries `data-html2canvas-src` only when
    signed in; unauthenticated/public share pages omit both.
  - `/bankroll` full flow: setup, deposit, withdrawal, direct balance edit, entry edit/delete, settings save, and
    cross-user isolation (User B gets 404 trying to edit/delete User A's entry, and sees only User B's balance).
  - `slip-wager` renders tap-to-fill suggestion, soft limit heads-up when over limit, and still saves wagers over the
    limit or over balance (never blocks), emitting `wager-saved` so `/bankroll/badge` refreshes.
  - `pick-tray` renders the suggested stake chip and limit note using only visible/own legs.
  - Existing guard suites pass: `TestScreenTableCoversEverySignedInGETRoute`,
    `TestTemplatesMarkEveryButtonAndSavingControl`, and `TestVersusHiddenLegLeaksOnNoSlipOrLegRoute`.

## Risks

- **Share card PNG capture regression:** Removing `#bug-report-trigger` would break `loadHtml2Canvas()` if
  `data-html2canvas-src` is not moved to `<body>`. Mitigated by updating `layout.html`, `app.js`, and asserting the
  attribute and JS lookup in `layout_test.go` and `static_test.go`.
- **Stale or surprising balances for existing users:** Including pre-bankroll Season wagers when a user enters their
  current cash balance would immediately show the wrong number. Mitigated by `tracked_since` initialized on first
  bankroll setup plus `created_at` preservation on `UpsertWager`.
- **Versus wager misattribution:** Reading `slips.result` on a Versus slip would credit a losing ticket when another
  member won. Mitigated by evaluating the user's own legs on Versus slips inside `internal/bankroll` with a dedicated
  regression test.
- **Privacy leak on shared surfaces:** Accidentally attaching bankroll state to shared templates, Record Book, recaps,
  or `/s/{token}`. Mitigated by keeping `BankrollChrome` nil whenever `User == nil`, never querying bankroll in
  `internal/record` or `internal/web/share.go`, and testing cross-user and public-share isolation explicitly.
- **Header crowding at 360px phone width:** Adding a dollar pill next to Theme and Avatar could wrap on narrow screens
  when the group name is long. Mitigated by keeping the balance pill compact (`tabular-nums`, whole dollars over `$100`,
  `shrink-0`) and verifying header layout at phone width.

## TODO

### Phase 1: Bankroll storage, wager reconciliation, and pure sizing math

Complexity: medium (coordinates SQLite migration `0046_bankroll.sql`, cross-group Co-Op and Versus wager attribution,
and a new pure math package covering balance reconciliation, Kelly-inspired scaling, horizon pacing, and ET limit
windows)

Risk: medium (touches persistent user financial state and `wagers` timestamp semantics where Versus ticket resolution
and `tracked_since` cutoffs rely on thorough unit and store tests)

- [x] Add migration `internal/db/migrations/0046_bankroll.sql` (`bankroll_settings`, `bankroll_entries`, and
  `wagers.created_at`/`updated_at` preserving `created_at` on `UpsertWager`) and `internal/db/bankroll.go` CRUD +
  cross-group user wager queries (`UserWagersForBankroll` with slip mode/status/result and the user's own legs for
  Versus slips), with store tests in `internal/db/bankroll_test.go` covering migration, ownership scoping, and
  timestamp preservation. Update `docs/reference/schema.md`.
- [x] Build `internal/bankroll` (`math.go`, `sizing.go`, `limits.go`, `service.go`) for balance reconciliation
  (deposits, withdrawals, balance adjustments, Co-Op/Versus settled P/L, in-play outlay, `tracked_since` cutoff),
  Kelly-inspired variance scaling, week/month/season horizon pacing, and soft ET spend/loss limit evaluation, with
  table-driven tests in `internal/bankroll/bankroll_test.go`. Update `docs/reference/odds-math.md`.

### Phase 2: Header balance button, Report a bug removal, and `/bankroll` screen

Complexity: medium (consolidates shared `Page` construction across handlers, updates the shared layout and `app.js`
without breaking Share card PNG capture, and builds the phone-first `/bankroll` screen and HTMX partials)

Risk: medium (modifies the shared authenticated header, layout script, and engagement allowlists across all screens,
requiring layout, static, route-table, and cross-user privacy tests)

- [x] Extract `Dependencies.buildPage` in `internal/web/page.go` so `slipHandlers`, `pickEmHandlers`, and
      `researchHandlers` populate `Page.Bankroll` (`*BankrollChrome`) from one seam; replace `#bug-report-trigger` and
      `bug-report-dialog` in `web/templates/layout.html` and `web/templates/partials.html` with `#header-bankroll-link`
      (auto-refreshing via `GET /bankroll/badge` on `wager-saved` and `bankroll-updated`), move `data-html2canvas-src`
      onto `<body>` and update `loadHtml2Canvas()` in `web/static/app.js`, remove dead bug-modal JS and unused
      `"report-bug"` / `"bug-submit"` tap names from `internal/web/engagement.go`, and update `layout_test.go` and
      `static_test.go`.
- [x] Add `internal/web/bankroll.go` (`GET /bankroll`, `GET /bankroll/badge`, `POST /bankroll/entries`,
      `PUT /bankroll/entries/{id}`, `DELETE /bankroll/entries/{id}`, `POST /bankroll/balance`,
      `PUT /bankroll/settings`), `web/templates/bankroll.html` (balance overview, quick Deposit/Withdraw/Set Balance,
      Kelly-inspired vs. horizon sizing controls with live preview, soft limit controls with progress bar, and editable
      ledger history), a Bankroll card on `/me` (`web/templates/profile.html`), `screenNames`/`nonScreenRoutes` entries,
      and `internal/web/bankroll_test.go` proving full CRUD flows, cross-user 404 isolation, and public share/group
      non-leakage. Add `docs/concepts/bankroll.md`, update `docs/reference/routes.md`, and add **Bankroll** and
      **Horizon pacing** to `GLOSSARY.md`.

### Phase 3: Bet-time suggestions and soft limit heads-ups in Log wager and the pick tray

Complexity: medium (integrates `bankroll.Service` with analyzer Hit chance and combined odds in both `wagerView` and the
pick tray, plus client-side tap-to-fill and live limit feedback in `app.js`)

Risk: low (additive, non-blocking hints on two existing surfaces; unconfigured users keep existing behavior and handler
tests verify never-blocking saves and privacy)

- [x] Wire `bankroll.Service` into `wagerView` (`internal/web/slips.go`, `slip-wager` in `web/templates/partials.html`,
      and `web/static/app.js`) to show the player's suggested stake with one-tap fill (`data-stake-preset`,
      `data-track="bankroll-use-suggested"`), live non-blocking limit and balance heads-ups, and a subtle setup link
      when unconfigured; add tests in `internal/web/wagers_test.go` verifying suggestions, soft limit warnings,
      never-blocking saves, and `wager-saved` badge updates.
- [x] Wire `bankroll.Service` into `pick.go` and `pick-tray` (`web/templates/partials.html`) to surface the player's
  suggested stake as a tappable preview chip beside `$5`/`$10`/`$25`/`$50` plus any active limit headroom/heads-up
  using only visible/own legs; add tests in `internal/web/pick_test.go` and update `docs/concepts/slips.md` and
  `docs/concepts/bankroll.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-6

---
slug: bankroll-management
status: implementing
created: "2026-12-29"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-29T14:51:37Z"
area: slips
amends:
    - architecture
    - glossary
complexity: medium
risk: medium
---

# Personal bankroll management

## Context

Players can log personal wagers on slips for their Record Book dollar P/L, and payout previews default to their last
stake or $10. Outside of that, the app gives players no way to track how much money they actually have set aside for
betting.

There is nowhere to record deposits, withdrawals, or balance adjustments for bets placed outside the club, no optional
weekly, monthly, or season limits, and no help deciding how much to put on a +900 four-leg parlay versus a +200 two-leg
ticket. Players either eyeball every stake or track their bankroll in a separate note.

At the same time, the top header reserves a prime phone-width icon slot on every authenticated screen for Report a bug,
a control players rarely tap on game day.

## Goals and non-goals

**Why now:** Players already log wagers on slips and check payouts in the pick tray. Putting a personal bankroll and
sizing helper right next to those decisions makes Sunday bet sizing smarter without handling real money or adding a
bottom nav tab.

**Goals:**

- Each player has one private bankroll across all their groups, combining manual ledger entries (deposits, withdrawals,
  and balance edits for outside bets) with settled logged wagers, while showing unsettled logged wagers as money in
  play.
- Players can set optional spend or loss limits by week, month, or season and see friendly, non-blocking heads-ups when
  a stake nears or passes a limit.
- Players get deterministic, plain-Go stake suggestions using two modes: Kelly-inspired variance scaling (scales a base
  unit down as combined odds lengthen and hit chance drops) and horizon pacing (budgets remaining bankroll across the
  week, month, or rest of the NFL season).
- A dedicated Bankroll screen (linked from Profile and the top bar) lets players log deposits, withdrawals, and balance
  adjustments, set limits, and choose their sizing preferences.
- The top header removes the Report a bug button and replaces it with a Bankroll button showing the player's current
  balance (or a setup prompt before first deposit).
- Log wager and the pick tray show the suggested stake with one-tap fill and any limit heads-up while keeping every pick
  and wager allowed.
- Bankroll balances, ledger history, limits, and sizing settings stay strictly private to the signed-in player and never
  appear on group screens, Record Book, recaps, or public share links.

**Non-goals:**

- Holding money, connecting to sportsbooks, or syncing balances automatically.
- Blocking any pick, slip, or wager when a player passes a limit or hits a zero balance.
- Separate per-book or per-group bankrolls in the first version.
- Strict positive-EV Kelly rules that tell players to bet $0 on typical parlays, or LLM-generated advice.
- Adding a seventh destination to the bottom navigation bar.

## Decision

Add a private, per-person bankroll ledger linked to logged wagers, paired with deterministic Kelly-inspired scaling and
horizon pacing, accessible from a top-bar balance button, Profile, Log wager, and the pick tray.

**Before:**

```mermaid
flowchart LR
  HDR["Top header: Theme, Report a bug, Profile"]
  WAG["Log wager & Pick tray: last stake or $10"] --> DB[("Logged wagers")]
  DB --> RB["Record Book dollar P/L"]
```

**After:**

```mermaid
flowchart LR
  HDR["Top header: Theme, NEW Bankroll balance, Profile"] --> BR["NEW: Personal Bankroll page"]
  PROF["Profile"] --> BR
  BR --> LED[("NEW: Private bankroll ledger, limits & sizing prefs")]
  WAG["Log wager & Pick tray"] -->|"tap-to-fill & soft limit heads-up"| SIZE["NEW: Kelly-inspired scaling & horizon pacing"]
  LED --> SIZE
  DB[("Logged wagers")] -->|"settled P/L & in-play stake"| LED
  DB --> RB["Record Book dollar P/L (bankroll stays private)"]
```

Strict Kelly sizing was ruled out because retail parlays carry sportsbook vig, so raw Kelly outputs $0 almost every week
and turns a friendly tool into a +EV lecture. Kelly-inspired variance scaling adjusts a player's base unit smoothly for
longer odds and lower hit chance, while horizon pacing divides remaining bankroll cleanly across the chosen week, month,
or season window.

A purely manual bankroll was ruled out because players already log club wagers here; tying settled and in-play wagers
into the ledger keeps balances current automatically while manual deposits, withdrawals, and balance adjustments cover
outside bets and reloads.

Replacing the rarely used Report a bug button in the top header with the Bankroll balance button beats adding a seventh
bottom nav tab, which would crowd phone screens, while keeping bankroll one tap away everywhere.

Complexity is medium because the change coordinates a new deterministic sizing module, per-user ledger math reconciled
with cross-group wagers, header chrome changes across all authenticated screens, and private UI controls in Log wager
and the pick tray. Risk is medium because mistakes in personal ledger arithmetic, header layout, or privacy scoping
across shared surfaces are not caught by the compiler alone and rely on dedicated handler, math, and privacy tests.

---
id: adr-bankroll-management
title: Personal bankroll management
type: decision
summary: Add a private, per-person bankroll ledger linked to logged wagers, paired with deterministic Kelly-inspired scaling and horizon pacing, accessible from a top-bar balance button, Profile, Log wager, and the pick tray.
area: slips
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - cmd/server
    - internal/bankroll
    - internal/db
    - internal/db/migrations
    - internal/sandbox
    - internal/slips
    - internal/web
    - web/static
    - web/templates
related:
    - architecture
    - bankroll
    - config
    - deploy
    - gcp-setup
    - glossary
    - odds-math
    - routes
    - schema
    - slips
closed: "2026-12-29"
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

## Overview

### Before

```mermaid
flowchart LR
  HDR["Top header: Theme, Report a bug, Avatar"]
  WAG["Log wager & Pick tray: last stake or $10"] --> DB[("Logged wagers, no timestamps")]
  DB --> RB["Record Book dollar P/L"]
```

### After

```mermaid
flowchart LR
  HDR["Top header: Theme, Bankroll balance pill, Avatar"] -->|"GET /bankroll"| BR["/bankroll screen"]
  PROF["/me Bankroll card"] --> BR
  BR --> SVC["bankroll.Service"]
  WAG["Log wager & Pick tray: suggested stake + soft heads-ups"] --> SVC
  SVC --> MATH["Pure Go: reconciliation, sizing, limits"]
  DB[("bankroll_settings, bankroll_entries, wagers + timestamps")] --> SVC
  DB --> RB["Record Book dollar P/L (no bankroll reads)"]
```

## Consequences

- **Easier:** Each player has one private balance across all groups, reconciled automatically from logged wagers; no
  more tracking stakes in a separate note.
- **Easier:** Stake sizing and limit awareness show up right where bets are made (Log wager and pick tray) with one-tap
  fill, and every control is deterministic plain Go with no money handling or blocking.
- **Easier:** Signed-in page assembly goes through one `Dependencies.buildPage` seam, so the header balance pill and
  privacy guard live in one place instead of three page builders.
- **Harder:** Sizing and limit formulas exist in both Go and `web/static/app.js` for live previews; changing one side
  without the other drifts server copy from the preview.
- **Harder:** Header space is tighter at phone width now that the balance pill shares the bar with Theme and Avatar.
- **Revisit:** Whether any of the duplicated preview logic should be server-rendered or fixture-tested for parity.
- **Revisit:** Per-book or per-group bankrolls if players ask; the current model is one bankroll per person.

## Alternatives considered

- **Strict Kelly criterion:** Rejected because vigged retail parlays mostly return `$0`, which reads as a +EV scold
  rather than a friendly suggestion. Kelly-inspired variance scaling gives smooth, nonzero stakes.
- **Purely manual bankroll:** Rejected because players already log club wagers; ignoring settled and in-play wagers
  would make balances stale and double bookkeeping. Manual entries remain for outside bets and reloads.
- **Per-book or per-group bankrolls in v1:** Rejected as extra reconciliation work for friends tracking one weekend
  budget; can be layered on later.
- **A seventh bottom navigation tab:** Rejected because six tabs already crowd phone widths. The header balance pill
  keeps bankroll one tap away everywhere; the rarely used Report a bug button was removed instead.
- **One three-way Deposit/Withdraw/Set Balance form:** Split into a segmented Deposit/Withdraw form and a separate Set
  Balance form because the two actions post to different endpoints.

## Implementation notes

- The NFL season limit window shipped as a league-year boundary (March 1 ET of the latest known `weeks.season` through
  March 1 ET next year, falling back to the ET calendar year), not a week-count window. Horizon pacing still uses the
  week-count math (`18` regular season, `4` postseason), so season pacing and season limits can disagree slightly in
  what they call "the season."
- A graded slip's settled wager is excluded from the in-play loss hold so a winning ticket never triggers a loss-limit
  heads-up; spend limits are unaffected. Editing a slip still previews against usage with that slip's own wager removed.
- Only wagers created at or after `tracked_since` reconcile, and wager timestamps come from wall-clock `time.Now()` in
  `UpsertWager`. Pre-0046 rows have empty timestamps and never enter a balance; editing an old wager preserves its
  original `created_at`.
- `DRAFT` slips are excluded from bankroll wagers, so uncommitted drafts never move balances or limits.
- `data-*` preview attributes are omitted whenever a heads-up cannot apply, so the server copy and JS preview stay
  silent together. Log wager computes fair probability over viewer-visible/own legs only, preserving Versus privacy.
- `data-html2canvas-src` now lives on the signed-in `<body>` because the bug-report trigger that used to carry it is
  gone; share-card PNG capture depends on that attribute staying on the body.
- The bankroll stage renders from `#bankroll-content` on mutations, and the header pill refreshes from
  `wager-saved`/`bankroll-updated` on `/bankroll/badge`; public and signed-out pages keep `Page.Bankroll` nil.

## Follow-ups

- Add shared table-driven fixtures (or move preview math server-side) so Go and `app.js` sizing/limit rounding cannot
  drift when formulas change.
- Align the NFL season horizon and season limit windows if players notice the week-count and March 1 boundary disagree
  late in the season.
- Layer per-book or per-group bankrolls behind the existing per-user ledger if requested; the schema and `Summary`
  currently assume one bankroll per user.

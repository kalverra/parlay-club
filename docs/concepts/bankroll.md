---
id: bankroll
title: Bankroll
type: concept
summary: How one private bankroll per signed-in person reconciles deposits, withdrawals, and club wagers, suggests stakes with Kelly-inspired scaling or horizon pacing, and shows soft spend and loss heads-ups.
tags: [bankroll, kelly, horizon-pacing, soft-limits, balance, deposit, withdrawal, wager, privacy, header, profile, reconciliation]
---

# Bankroll

## Overview

Every signed-in person has one private bankroll that spans all of their groups. It reconciles manual deposits,
withdrawals, and balance adjustments with the wagers they logged since they started tracking, then turns available
balance into a suggested stake and friendly limit heads-ups. The app still tracks bets; people place them. No rule ever
blocks a pick or wager.

```mermaid
flowchart LR
  H["Header balance pill"] -->|"GET /bankroll"| PAGE["/bankroll"]
  PROFILE["/me Bankroll card"] --> PAGE
  PAGE --> LEDGER["manual ledger entries"]
  PAGE --> WAGERS["tracked wagers across groups"]
  LEDGER --> BAL["reconciled balance"]
  WAGERS --> BAL
  BAL --> SUGGEST["suggested stake"]
  BAL --> LIMIT["soft limit heads-up"]
```

## Balance and tracking

The ledger holds manual deposits, withdrawals, and balance adjustments. Settled wagers move into the balance through
their personal result, while open and locked wagers hold their outlay in play until graded; Co-Op uses the slip result
and Versus evaluates the viewer's own legs so a groupmate's win never credits a busted ticket. A graded win logged as
price unknown (`odds = 0`) returns its stake to available balance at `$0` profit (no fee deducted) until the price is
added, and `/bankroll` notes how many wins are waiting on their price under settled P/L. Setting a balance directly
records one auditable adjustment rather than rewriting history.

The first settings save or ledger entry starts tracking. Only wagers logged at or after that point affect balances and
limits, and editing an older wager keeps its original creation time, so pre-tracking history never slips into current
numbers. See [Bankroll math](../reference/odds-math.md#bankroll-math) for the exact reconciliation formulas, the
`tracked_since` cutoff, and balance-edit rounding.

## Screens and controls

- **`/bankroll`** is a phone-first single column with a back arrow to `/` and no new bottom-bar tab. It shows the
  balance overview (Available, In play, Total equity, Net club P/L), quick Deposit / Withdraw and Set Balance forms,
  sizing and soft-limit controls with a live preview, and newest-first ledger history with inline edit and delete.
- **Header pill:** signed-in pages show `#header-bankroll-link` immediately before the avatar. It links to `/bankroll`
  and refreshes when `wager-saved` or `bankroll-updated` fires. Before setup it reads "Bankroll"; after setup it shows
  the available balance, rounded to whole dollars at `$100` and above. Public share pages never render it.
- **`/me` card:** the Profile screen carries a compact Bankroll card linking to `/bankroll` with the available balance
  or the setup prompt.
- **Log wager and pick tray:** `slip-wager` shows a `Suggested:` banner with one-tap **Use $X** fill plus live,
  non-blocking limit and balance heads-ups. `pick-tray` shows a tappable `Suggested: $X` preview chip beside
  `$5`/`$10`/`$25`/`$50` and a one-line soft limit headroom or heads-up that follows the selected preview stake. Both
  use the analyzer fair combined Hit chance when present (falling back to implied odds), the counting legs' saved pick
  conviction, and only the viewer's own/visible legs. Every save still goes through.

## Sizing

`internal/bankroll` is deterministic pure Go, with no LLM calls; the page previews the same math in `web/static/app.js`.

- **Kelly-inspired scaling (default):** starts from a configurable base unit of available balance and shrinks smoothly
  as the hit chance drops, with a small nudge for profit boosts and no `$0` scolds on normal parlays. The settings form
  shows a live sample ladder for `+200`, `+500`, and `+1200`.
- **Horizon pacing:** spreads available balance across the current week, the ET calendar month, or the remaining NFL
  season, divided among the chosen bets per week. The headline reads like `"$10/bet · $20/wk to last 10 wks"`.
- **Pick conviction nudge:** only the viewer's own counting legs with saved estimates count; teammates' legs still use
  market chance. The blended player estimate moves 75/25 toward the market chance and shifts Kelly-inspired sizing by at
  most ±25% of the market-scaled scale, so an extreme read never blows up a stake. A pure-vibes ticket with no own
  estimate trims to 75% in either mode, and horizon pacing never raises the budget for high conviction. Shifts name both
  the suggested and market-scaled amounts in the helper copy.

See [Bankroll math](../reference/odds-math.md#bankroll-math) for the formulas, defaults, bounds, and sample stakes.

## Soft limits

An optional weekly, monthly, or season limit tracks either money spent or money lost over an Eastern-time period. Below
the near-limit threshold the bar stays quiet; nearing the limit shows a friendly heads-up, and passing it says how far
over the wager would go. Limits are informational only and never reject a save. See
[Bankroll math](../reference/odds-math.md#bankroll-math) for the window definitions, thresholds, and usage formulas.

## Privacy and routes

Every signed-in full page loads only the viewer's own bankroll for the header pill, including group pages, Record Book,
and Weekly Club Recap. No page or share link ever shows another person's bankroll, and public share links and signed-out
pages load none at all. Editing or deleting another person's entry answers 404.

All bankroll mutations render `#bankroll-content` with `Hx-Trigger: {"bankroll-updated":true}` so the header pill
follows in place. Sizing, limits, and balance stay soft: every wager and pick remains allowed. See
[Routes](../reference/routes.md#bankroll) for the bankroll endpoints and their responses.

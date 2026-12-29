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
  PAGE --> LEDGER["bankroll_entries: deposit, withdrawal, adjustment"]
  PAGE --> WAGERS["tracked wagers across groups"]
  LEDGER --> BAL["ComputeBalance"]
  WAGERS --> BAL
  BAL --> SUGGEST["SuggestKelly / SuggestHorizon"]
  BAL --> LIMIT["EvaluateLimit (soft)"]
```

## Balance and tracking

- `ManualTotal` sums ledger entries (`deposit > 0`, `withdrawal < 0`, `adjustment != 0`).
- `SettledWagerPL` sums exact `parlay.WagerPL` over tracked wagers on `GRADED` slips. Co-Op uses the slip result; Versus
  evaluates the viewer's own legs so a groupmate's win never credits a busted ticket.
- `InPlay` holds the total outlay of tracked wagers on `OPEN` and `LOCKED` slips.
- `Available = ManualTotal + SettledWagerPL - InPlay`; `Total equity = ManualTotal + SettledWagerPL`.

The first bankroll settings save or ledger entry sets `tracked_since` to now. Only wagers created at or after that
instant affect balances and limits, and editing an older wager keeps its original `created_at`, so pre-tracking history
never slips into current numbers. Setting a balance directly records one adjustment for the signed delta (minimum half a
cent) with a default note of `"Balance edit"`.

## Screens and controls

- **`/bankroll`** is a phone-first single column with a back arrow to `/` and no new bottom-bar tab. It shows the
  balance overview (Available, In play, Total equity, Net club P/L), quick Deposit / Withdraw and Set Balance forms,
  sizing and soft-limit controls with a live preview, and newest-first ledger history with inline edit and delete.
- **Header pill:** signed-in pages show `#header-bankroll-link` immediately before the avatar. It links to `/bankroll`
  and refreshes via `GET /bankroll/badge` when `wager-saved` or `bankroll-updated` fires. Before setup it reads
  "Bankroll"; after setup it shows the available balance, rounded to whole dollars at `$100` and above. Public share
  pages never render it.
- **`/me` card:** the Profile screen carries a compact Bankroll card linking to `/bankroll` with the available balance
  or the setup prompt.
- **Log wager and pick tray:** `slip-wager` shows a `Suggested:` banner with one-tap **Use $X** fill plus live,
  non-blocking limit and balance heads-ups. `pick-tray` shows a tappable `Suggested: $X` preview chip beside
  `$5`/`$10`/`$25`/`$50` and a one-line soft limit headroom or heads-up that follows the selected preview stake. Both
  use the analyzer fair combined Hit chance when present (falling back to implied odds) and only the viewer's
  own/visible legs. Every save still goes through.

## Sizing

`internal/bankroll` is deterministic pure Go, with no LLM calls; the page previews the same math in `web/static/app.js`.

- **Kelly-inspired scaling (default):** starts from `available × base_unit_pct` and shrinks smoothly as the hit chance
  drops, with a `0.15` floor and a small nudge for profit boosts. The base unit defaults to `5%` (range `1%`–`25%`), and
  the page shows a live sample ladder for `+200`, `+500`, and `+1200`.
- **Horizon pacing:** spreads available balance across the current week, the ET calendar month, or the remaining NFL
  season, divided among the chosen bets per week (default `2`). The headline reads like
  `"$10/bet · $20/wk to last 10 wks"`.

## Soft limits

An optional weekly, monthly, or season limit tracks either money spent or money lost. Windows run in Eastern time: the
NFL game week from Tuesday 00:00 through Monday, the calendar month, and the current NFL season (March 1 through March
1). Below 80% the bar is quiet, 80% through 100% is a friendly near-limit heads-up, and above 100% says how far past the
limit the wager would go. Limits never reject a save.

## Privacy and routes

- `GET /bankroll`, `GET /bankroll/badge`, `POST /bankroll/entries`, `PUT /bankroll/entries/{id}`,
  `DELETE /bankroll/entries/{id}`, `POST /bankroll/balance`, and `PUT /bankroll/settings` all read only the signed-in
  person's rows. Editing or deleting another person's entry answers 404.
- Bankroll state is nil whenever `Page.User` is nil, and `internal/web/share.go`, Record Book, Weekly Club Recap, and
  group pages never query it. Other people and `/s/{token}` share links never see a person's balance, entries, or
  suggestions.
- All mutation responses render `#bankroll-content` with `Hx-Trigger: {"bankroll-updated":true}` so the header pill
  follows in place. Sizing, limits, and balance stay soft: every wager and pick remains allowed.

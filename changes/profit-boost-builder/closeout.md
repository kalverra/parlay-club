# Close-out

## Overview

### Before

```mermaid
flowchart LR
  PROMO["Player has DK/FD boost rules in their head"] --> BOARD["Pick board & dock (no promo awareness)"]
  BOARD --> OPT["Cleanest builds (leg count & risk only)"]
  BOARD --> PLACE["My wager dialog (manual book & boost %)"]
```

### After

```mermaid
flowchart LR
  WEEK["Week page (+ Use a profit boost)"] -->|"draft or open slip + boost params"| BAR["3-tap Boost Goal bar (book, %, shape, mins, game)"]
  BAR --> STATE["pickState & #pick-state (bb, bp, bt, bl, bo, blo, bg)"]
  STATE --> EVAL["board.EvaluateBoostGoal (rule chips, boosted return, SGP heads-up)"]
  STATE --> OPT["board.OptimizeParlays & SelectHighlights (boost constraints)"]
  EVAL --> DOCK["Dock & tray (live checklist + boosted payout)"]
  OPT --> HI["Cleanest builds (qualifying Red-conflict-free combos)"]
  DOCK -->|"sessionStorage per slip + ?book=&boost="| WAGER["My wager dialog (prefills unsaved wagers)"]
```

## Consequences

- **Easier:** Players turn a DK or FD promo token into live, book-matched eligibility checks and qualifying Cleanest builds in three taps across both solo Draft slips and open group slips, without leaving the pick board or re-entering book and boost % in My wager.
- **Easier:** Boost state lives in short query parameters and `#pick-state`, so normal pick-board URLs stay clean and no database migrations, promo tables, or extra external API calls were needed.
- **Harder:** The pick board, tray mutations, and highlights endpoints now have to preserve `#pick-state` and sync the Boost Goal bar out-of-band (`boost_sync=1`) so swaps and draft commits do not drop an active goal.
- **Harder:** Allowing multi-leg same-game plus cross-game `SGP+` combinations widens optimizer candidate evaluation and requires keeping `MinLegOdd` pruning and pool caps tight.
- **Revisit:** Revisit whether to add real book-side SGP correlation estimates if sportsbooks ever expose them cleanly; straight combined math still overstates SGP odds, so the UI relies on a cushion heads-up note instead.
- **Revisit:** Revisit URL-only state if players ask to share a Draft slip's promo goal across devices or save recurring promo presets beyond the built-in one-tap options.

## Alternatives considered

- **Dedicated "Boost slip mode" alongside Co-Op and Versus:** Rejected because a profit boost is a personal sportsbook token, not a shared club game mode. Storing it as a slip mode would complicate Versus privacy, recurring schedules, and Record Book grouping.
- **Persistent SQLite promo wallet or live promo scraping:** Rejected to stay free-tier friendly and avoid scraping or managing multi-token user inventories. Players tap their own token parameters once per slip.
- **Blocking picks that violate a Boost Goal:** Rejected to keep the app's never-blocking product rule. Every pick stays allowed; the checklist reports pass/fail status and below-floor leg labels without rejecting picks.
- **Separate `wagers.go` handler file for prefill logic:** Not used because wager handlers already live in `internal/web/slips.go`, so prefill was kept there without splitting the file.

## Implementation notes

- **Cross-phase seam fixed in final review:** Highlights initially did not run full-slate `board.OptimizeParlays` for multi-game or 4+ leg Boost Goals and skipped `DRAFT` slips. Routing those cases through `OptimizeParlays` (for both `OPEN` and `DRAFT` slips) was needed so `SGP+` and 4+ leg boosts return qualifying suggestions on the pick board.
- **Single-book nil-quote guard:** Row-to-boost conversion was unified under exported `board.RowToBoostLeg` after review caught nil-quote panics on rows missing either DK or FD pricing.
- **Tray state persistence:** Tray Sync-line, Remove, and Draft-commit actions needed explicit `#pick-state` inclusion so mutations do not drop the active Boost Goal checklist.
- **Straight math vs. book SGP pricing:** Because the app only caches straight leg prices, SGP and `SGP+` tickets that barely clear `MinCombinedOdd` in straight math may fall short once a sportsbook applies its same-game haircut. The UI warns players to leave cushion.
- **Wager prefill limits:** `sessionStorage` handoff is scoped to the browser session and only prefills `book` and `boost_pct` when the member has no saved wager yet. Opening My wager in a different tab or browser loses the prefill.
- **Out-of-band sync parameter:** Applying or clearing a Boost Goal uses a one-shot `boost_sync=1` parameter to swap `#pick-boost-bar` and `#pick-dock` out-of-band without disturbing normal search/filter swaps or polluting `Hx-Push-Url`.
- **Template escaping:** Go's `html/template` escapes `+` as `&#43;` in rendered boost labels and American odds text.

## Follow-ups

- Add an option for a user-editable preview stake in the dock/tray boosted payout preview (the evaluator already supports `EvaluateBoostGoalWithStake`).
- Consider persisting a player's most recent custom Boost Goal defaults in `sessionStorage` or local preferences if weekly promos repeat the same token shape across slips.
- Add end-to-end browser coverage for the Draft commit to My wager `sessionStorage` handoff, including switching books after commit and verifying saved wagers are never overwritten.

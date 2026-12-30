---
id: adr-line-movement
title: Track and show line movement
type: decision
summary: Persist deduplicated pre-game odds history and per-member placement snapshots from existing fetches, and show clear perspective-aware line movement across pick and slip views.
area: odds-and-refresh
touched:
    - internal/analyzer
    - internal/board
    - internal/db
    - internal/db/migrations
    - internal/prodclone
    - internal/sandbox
    - internal/slips
    - internal/web
    - web/static
    - web/templates
related:
    - data-refresh
    - sandbox-replay
    - schema
    - slips
closed: "2026-12-30"
---

# Track and show line movement

## Context

Today, the odds store keeps only the latest price and line for each market. Historical closing lines are saved only
after games finish, and live probability snapshots start only after kickoff.

While picking or reviewing a slip, people get partial, inconsistent signals: the pick board and tray compare a saved
pick against the latest quote as plain text, open slips show no line movement at all, and pre-kickoff locked slips show
only raw numeric up/down arrows (`↑` / `↓`). A numeric arrow does not tell you whether a move helped or hurt your side
(an Under moving up is easier to hit, while an Over moving up is harder), and nobody can see how a line moved since we
first saw it or how the market shifted after they personally marked a slip placed.

## Goals and non-goals

**Why now:** People want clear context on whether a line is drifting before they pick and after they place a bet,
without burning extra paid odds API credits or adding polling jobs.

**Goals:**

- Record deduplicated pre-game line and price snapshots whenever existing odds syncs write primary markets, spending
  zero extra paid API credits and pruning settled weeks cleanly.
- Capture a per-member placement snapshot of each leg's current line, price, and Hit chance whenever a member marks a
  slip placed (directly or by logging a wager), and clear it when placement is undone or the slip changes.
- Separate pre-placement and post-placement perspectives in one deterministic helper across spreads, totals, moneylines,
  and player props:
  - **Before placing (pick board & unplaced slips):** show neutral market movement from first seen (`Opened → Now`) on
    unpicked rows, and whether the live market is better or worse to buy now than a saved unplaced pick.
  - **After placing (placed slips):** show whether the market moved in your favor or against the number you locked in,
    with before/after lines, prices, and Hit chance as a whole percent beside every price.
- Ignore tiny vig jitter below a meaningful move threshold so badges highlight real shifts instead of noise.
- Render movement through one shared display component across the pick board, open slips, and locked/placed slips
  (keeping public share pages free of per-member placement data).

**Non-goals:**

- Adding new scheduled polling jobs or spending extra Odds API or Parlay API credits.
- Recording tick-by-tick alternate prop ladders or claiming line movement predicts winners or helps beat Vegas.
- Blocking any pick because a line moved, or changing how unplaced consensus lines auto-sync before placement.

## Decision

Record deduplicated pre-game primary-market snapshots inside existing odds writes, and store per-member placement
snapshots when a member marks a slip placed or saves a wager. Feed both into one market-aware, perspective-aware
comparison helper (`better/worse to buy now` before placement; `moved in your favor / against you` after placement), and
render the result with one shared badge-and-detail component across picking and slip views.

### Before

```mermaid
flowchart TD
  FETCH["Existing odds fetch"] --> LATEST["Latest quote only"]
  LATEST --> BOARD["Pick board / tray<br/>(saved-vs-now text only)"]
  LATEST --> OPEN["Open slip<br/>(no movement shown)"]
  LATEST --> LOCKED["Locked slip<br/>(raw numeric ↑ / ↓ only)"]
```

### After

```mermaid
flowchart TD
  FETCH["Existing odds fetch"] --> LATEST["Latest quote"]
  FETCH --> HIST["Pre-game line history<br/>(first seen + deduplicated moves)"]
  PLACE["Member marks placed / logs wager"] --> SNAP["Per-member placement snapshot"]
  LATEST --> CALC["Market & perspective helper<br/>(buy-now vs locked-ticket)"]
  HIST --> CALC
  SNAP --> CALC
  CALC --> UI["One shared movement badge + detail<br/>(pick board, open slip, placed slip)"]
```

**Why this beats alternatives:** Storing every repeated sync tick would bloat SQLite without adding insight, and polling
APIs more often would break free-tier credit guardrails. Storing a single slip-wide placement column would break when
group members place at different times in Co-Op or on private Versus entries. Separating pre-placement and
post-placement perspectives prevents inverted labels where a line moving against a buyer is actually favorable for
someone who already placed earlier.

**Complexity (`medium`):** Coordinating deduplicated pre-game history writes, per-member placement lifecycle hooks
(place, wager save, unplace, edit clear), market-aware perspective math, and one shared UI component across pick and
slip surfaces spans storage, refresh, slips, board, and templates without crossing external API boundaries.

**Risk (`medium`):** Sign-inversion bugs across spreads, overs, unders, and price-only markets—or missed snapshot
cleanup on sandbox reset, rewind, or slip edits—could mislabel moves; table-driven unit tests across every market type
and both perspectives catch logic regressions, while visual readability on narrow phones needs a quick UI check.

**Philosophy check:** It helps friends understand how market prices shifted before and after they bet, framed honestly
around odds and Hit chance rather than predictions. It never nudges bigger bets, explains every move in plain English
with a percent Hit chance beside every price, and never blocks a pick.

## Overview

### Before

```mermaid
flowchart TD
  FETCH["Existing odds fetch"] --> LATEST["Latest quote only"]
  LATEST --> BOARD["Pick board / tray<br/>(saved-vs-now text only)"]
  LATEST --> OPEN["Open slip<br/>(no movement shown)"]
  LATEST --> LOCKED["Locked slip<br/>(raw numeric ↑ / ↓ only)"]
```

### After

```mermaid
flowchart TD
  FETCH["Existing odds fetch"] --> LATEST["Latest quote"]
  FETCH -->|"pre-kickoff primary, changed only"| HIST["odds_history"]
  PLACE["Member marks placed / logs wager"] --> SNAP["leg_placement_snapshots<br/>(per member, per leg)"]
  LATEST --> CALC["analyzer.EvaluateMovement<br/>(market, unplaced, placed)"]
  HIST --> CALC
  SNAP --> CALC
  CALC --> UI["Shared line-movement badge + detail<br/>every price paired with Hit %"]
  UI --> PICK["Pick board & tray<br/>(Opened → Now / Better or Worse now)"]
  UI --> OPENUI["Open slip legs<br/>(unplaced or opening context)"]
  UI --> LOCKUI["Locked / placed legs<br/>(In your favor / Against you)"]
```

## Consequences

- **Easier:** Friends can read whether a move helped or hurt their side without translating raw arrows, because one
  helper owns spread, total, prop, moneyline, and anytime-TD direction rules for both pre- and post-placement views.
- **Easier:** Pre-game history and placement quotes cost zero extra paid API calls and no new polling jobs; they ride
  existing `Store.UpsertOdds` writes and slip write transactions.
- **Easier:** Public share pages and the authenticated share-card preview stay free of per-member placement data by
  construction (snapshots are viewer-only and dropped before building movement).
- **Harder:** `odds_history` and `leg_placement_snapshots` are now part of every lifecycle path (`sandbox.Reset`,
  prodclone rewind, `PruneSettledWeeks`, slip edits/deletes), so any new table or clear hook must keep up.
- **Harder:** Every rendered movement price must flow through `price-chance`; future template work can trip the price
  guard if it renders a raw quote.
- **Revisit:** Whether placed placement snapshots should be pruned on settled non-draft slips; currently only
  settled-week `odds_history` is pruned, and placed snapshots stay with graded tickets.
- **Revisit:** Whether placement snapshots should store the source of their Hit chance, since `hit_pct` alone forces
  every placed chance to render as implied.

## Alternatives considered

- **Store every repeated sync tick in history.** Rejected because duplicate quotes bloat SQLite and Litestream snapshots
  without adding insight; deduplication compares against the newest snapshot per selection and ignores `line_key` so a
  line reverting to an earlier number is still recorded.
- **One slip-wide placement column on `legs`.** Rejected because Co-Op members place at different times and Versus
  tickets are private per member; snapshots key by `(slip_id, user_id, leg_id)`.
- **Reuse numeric `↑`/`↓` arrows without perspective separation.** Rejected because the same line move is favorable to a
  holder and unfavorable to a new buyer; one perspective-aware evaluator flips the sign and labels each side.
- **Add polling or extra provider calls for history/placement quotes.** Rejected to stay inside Odds API and Parlay API
  credit guardrails; placement quotes read current `odds` with a stored-leg fallback.
- **Show price-only moves on paired O/U headers.** Rejected because a side-specific price shift would be duplicated or
  hidden by the header; headers show line shifts and option rows carry their own price moves.
- **Keep `savedLegQuotePoint` built from `original_line` + current price.** Rejected because re-synced legs paired an
  old line with a new price; movement now compares stored `(leg.Line, leg.Odds)` against a real candidate book quote.

## Implementation notes

- `SetWager` snapshots only on the nil-to-set transition of `placed_at`; later wager edits on a placed slip leave the
  original placement quote final, matching `SetPlaced`.
- Placement snapshots live on `slips.View` (not a separate `ViewerView`), and `LoadView` skips loading them for viewer
  `0`; `LoadViews` does not load them yet, so batched surfaces need an explicit load or query.
- There is no separate final pre-kickoff quote table; once a game starts, the last stored `odds` rows stand in for the
  final market, with the stored leg quote as fallback.
- Placement snapshot Hit chances render as `N% implied`, because `hit_pct` does not record whether it came from the fair
  resolver or the implied fallback. Pick-board neutral movement also uses the raw implied fallback since no fair
  resolver is loaded on that path.
- `original_line` is now only used for the export footer's quiet moved-leg count, not as a movement baseline.
  `LegDriftView` and `mergeExportDrifts` remain for that count only.
- Live and graded slip templates still do not render movement badges; locked/live movement is computed only for
  `OPEN`/`LOCKED` statuses and the live branch omits it. First-seen opening context appears on open slips, not
  locked/placed rows.
- A line move with no directional side (for example a paired total header) reports the market-perspective numeric shift
  while unplaced/placed perspectives stay neutral instead of guessing a direction. `YES`/`NO` sides follow
  `OVER`/`UNDER` rules, and alt legs with mismatched lines report no movement.
- Re-synced legs no longer show a stale "sync to update your slip" caption when they already match the market, and a
  split-book move stays attributed (`FD`/`DK`) even when one book still sits at the baseline or has no export link.

## Follow-ups

- **Batch placement snapshot loading for home/live surfaces:** extend `LoadViews` (or add a batched store query) so
  multi-slip home and live views can show placed movement without per-slip snapshot queries.
- **Add a Hit-chance source column to `leg_placement_snapshots`:** record whether a placement chance was de-vigged or
  implied so placed detail rows stop labeling every chance as implied.
- **Render movement on live and graded slips:** decide whether the shared badge should appear on live legs (against the
  placed snapshot) and on graded tickets after settlement, and wire the live template branch that currently omits it.
- **Clean up legacy drift plumbing:** once `MovedLegCount` no longer needs `ExportView.LegDrifts` / `mergeExportDrifts`,
  remove `LegDriftView` and its dead builder path.
- **Consider fair-reference chances on pick-board neutral movement:** load a fair resolver on the board path if neutral
  `Opened → Now` chances should match the de-vigged chances shown on slip detail rows.

# Close-out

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

- **Easier:** Friends can read whether a move helped or hurt their side without translating raw arrows, because one helper owns spread, total, prop, moneyline, and anytime-TD direction rules for both pre- and post-placement views.
- **Easier:** Pre-game history and placement quotes cost zero extra paid API calls and no new polling jobs; they ride existing `Store.UpsertOdds` writes and slip write transactions.
- **Easier:** Public share pages and the authenticated share-card preview stay free of per-member placement data by construction (snapshots are viewer-only and dropped before building movement).
- **Harder:** `odds_history` and `leg_placement_snapshots` are now part of every lifecycle path (`sandbox.Reset`, prodclone rewind, `PruneSettledWeeks`, slip edits/deletes), so any new table or clear hook must keep up.
- **Harder:** Every rendered movement price must flow through `price-chance`; future template work can trip the price guard if it renders a raw quote.
- **Revisit:** Whether placed placement snapshots should be pruned on settled non-draft slips; currently only settled-week `odds_history` is pruned, and placed snapshots stay with graded tickets.
- **Revisit:** Whether placement snapshots should store the source of their Hit chance, since `hit_pct` alone forces every placed chance to render as implied.

## Alternatives considered

- **Store every repeated sync tick in history.** Rejected because duplicate quotes bloat SQLite and Litestream snapshots without adding insight; deduplication compares against the newest snapshot per selection and ignores `line_key` so a line reverting to an earlier number is still recorded.
- **One slip-wide placement column on `legs`.** Rejected because Co-Op members place at different times and Versus tickets are private per member; snapshots key by `(slip_id, user_id, leg_id)`.
- **Reuse numeric `↑`/`↓` arrows without perspective separation.** Rejected because the same line move is favorable to a holder and unfavorable to a new buyer; one perspective-aware evaluator flips the sign and labels each side.
- **Add polling or extra provider calls for history/placement quotes.** Rejected to stay inside Odds API and Parlay API credit guardrails; placement quotes read current `odds` with a stored-leg fallback.
- **Show price-only moves on paired O/U headers.** Rejected because a side-specific price shift would be duplicated or hidden by the header; headers show line shifts and option rows carry their own price moves.
- **Keep `savedLegQuotePoint` built from `original_line` + current price.** Rejected because re-synced legs paired an old line with a new price; movement now compares stored `(leg.Line, leg.Odds)` against a real candidate book quote.

## Implementation notes

- `SetWager` snapshots only on the nil-to-set transition of `placed_at`; later wager edits on a placed slip leave the original placement quote final, matching `SetPlaced`.
- Placement snapshots live on `slips.View` (not a separate `ViewerView`), and `LoadView` skips loading them for viewer `0`; `LoadViews` does not load them yet, so batched surfaces need an explicit load or query.
- There is no separate final pre-kickoff quote table; once a game starts, the last stored `odds` rows stand in for the final market, with the stored leg quote as fallback.
- Placement snapshot Hit chances render as `N% implied`, because `hit_pct` does not record whether it came from the fair resolver or the implied fallback. Pick-board neutral movement also uses the raw implied fallback since no fair resolver is loaded on that path.
- `original_line` is now only used for the export footer's quiet moved-leg count, not as a movement baseline. `LegDriftView` and `mergeExportDrifts` remain for that count only.
- Live and graded slip templates still do not render movement badges; locked/live movement is computed only for `OPEN`/`LOCKED` statuses and the live branch omits it. First-seen opening context appears on open slips, not locked/placed rows.
- A line move with no directional side (for example a paired total header) reports the market-perspective numeric shift while unplaced/placed perspectives stay neutral instead of guessing a direction. `YES`/`NO` sides follow `OVER`/`UNDER` rules, and alt legs with mismatched lines report no movement.
- Re-synced legs no longer show a stale "sync to update your slip" caption when they already match the market, and a split-book move stays attributed (`FD`/`DK`) even when one book still sits at the baseline or has no export link.

## Follow-ups

- **Batch placement snapshot loading for home/live surfaces:** extend `LoadViews` (or add a batched store query) so multi-slip home and live views can show placed movement without per-slip snapshot queries.
- **Add a Hit-chance source column to `leg_placement_snapshots`:** record whether a placement chance was de-vigged or implied so placed detail rows stop labeling every chance as implied.
- **Render movement on live and graded slips:** decide whether the shared badge should appear on live legs (against the placed snapshot) and on graded tickets after settlement, and wire the live template branch that currently omits it.
- **Clean up legacy drift plumbing:** once `MovedLegCount` no longer needs `ExportView.LegDrifts` / `mergeExportDrifts`, remove `LegDriftView` and its dead builder path.
- **Consider fair-reference chances on pick-board neutral movement:** load a fair resolver on the board path if neutral `Opened → Now` chances should match the de-vigged chances shown on slip detail rows.

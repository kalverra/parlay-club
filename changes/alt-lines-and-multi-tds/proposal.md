---
slug: alt-lines-and-multi-tds
status: implementing
created: "2026-12-18"
summary: Store alternate player prop lines and 2+/3+ touchdown markets from the Parlay API feed, tuck exact-line DK/FD matches behind primary rows, and keep alt legs exact-line bound across sync, review, and export.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-18T18:56:26Z"
area: odds-and-refresh
complexity: high
risk: high
---

# Alternate player prop lines and multiple touchdown markets

## Context

The Parlay API maintainer expanded FanDuel coverage to include multiple touchdown markets, additional alternate lines,
first touchdown scorers, and quarter markets, and turned on DraftKings deep links (team totals are already part of our
ten-market feed). Because Parlay API's flat `/props` endpoint bills a fixed 3 credits per game regardless of how many
markets are returned, we can keep alternate lines that already arrive on our existing markets—and request multiple
touchdown markets in the same call—at zero extra Parlay API credit cost.

Today, ingest requests ten fixed full-game markets, drops every non-full-game period and DFS `goblin`/`demon`/`alt`
projection, and collapses each book's ladder of lines down to one primary line per player and market. Stored odds hold
at most one row per game, book, market, player, and side, and selection matching ignores the line so primary picks track
half-point drift automatically. That design kept DFS projections from corrupting consensus pricing, but it leaves
friends unable to lower a player's yardage or reception threshold for a safer leg, raise it for a bigger sweat, or pick
a 2+ or 3+ touchdown milestone on a high-usage scorer.

## Goals and non-goals

**Why now:** Parlay API already delivers alternate lines in our existing 3-credit per-game call and covers multiple
touchdown markets under the same flat call, giving friends richer parlay-building options without increasing paid API
spend.

**Goals:**

- Store each book's primary line alongside its alternate lines for existing numeric full-game player prop markets
  (passing yards, passing TDs, rushing yards, rushing attempts, rushing+receiving yards, receiving yards, receptions,
  and kicker points), while still dropping DFS `goblin`/`demon` projections, non-full-game periods, and noisy lottery
  markets.
- Request and ingest 2+ and 3+ non-passing touchdown scorer markets (graded on rushing + receiving + return TDs,
  matching anytime touchdowns) in the same flat-cost `/props` call.
- Preserve the DraftKings ∩ FanDuel dual-book invariant on pickable surfaces: alternate lines and multiple touchdown
  milestones appear only when both DraftKings and FanDuel quote that exact line or milestone, with no cross-book line
  averaging or mismatched rung pairing.
- Keep the default pick board, Grade grouping, Cleanest Builds / Best Fits highlights, Combo Optimizer, and Research
  Explorer clean and primary-line focused. Tuck each player's alternate ladder behind their primary prop row on the pick
  board (and 2+/3+ touchdowns alongside anytime touchdown), surface them on the Player Lines page, and clearly mark any
  picked alternate or multi-TD leg on the board so friends can see, swap, or remove it.
- Keep dynamic line-drift tracking for primary legs, but match alternate legs by **exact line** across board pick
  binding, vote preservation (switching rungs clears votes), unplaced-line auto-sync (never silently rewriting an
  intentional alternate leg to the primary line or another rung), and sportsbook export (if a book stops quoting that
  exact alt line, fall back to manual entry rather than deep-linking a different rung).
- Keep alternate lines and multiple touchdown legs on Parlay API's native DraftKings and FanDuel deep links without
  triggering paid The Odds API lock-time enrichment calls for alternate markets, and ensure lock-time enrichment of a
  primary prop never overwrites stored alternate rows.
- Support alternate lines and 2+/3+ touchdowns end to end across auto-grading (using existing full-game box-score
  stats), live progress (multi-segment bars and live hit probability for 2+ and 3+ TDs), injury protection eligibility
  (Over alts and multi-TDs), Bet Research previews/charts (at the leg's exact target line), and analyzer review
  (exact-line fair references and market quotes when present, falling back cleanly to implied probability and market
  hold baselines for one-sided alts and multi-TDs, plus construction linter rules covering multi-TDs and same-player
  duplicate milestones).

**Non-goals:**

- Adding first touchdown scorer or last touchdown scorer markets (high-vig lottery legs requiring play-by-play grading).
- Adding quarter or half markets (thinner liquidity, higher vig, and new period-scoped grading).
- Adding alternate game lines (alternate spreads, alternate game totals) or alternate team totals.
- Adding passing volume or longest-play markets (still incomplete on FanDuel).
- Showing single-book (FanDuel-only or DraftKings-only) alternate lines or multi-TDs that cannot export on both books.
- Surfacing alternate lines or multi-TDs in Cleanest Builds / Best Fits highlights, the Combo Optimizer, or the default
  Research Explorer list.
- Spending The Odds API lock-time enrichment credits to backfill or upgrade alternate-line or multi-TD deep links.
- Changing analyzer scoring rules (heavy chalk tax on heavily juiced safe alts stays intentional so the app still warns
  about expensive insurance without blocking picks).
- Changing how DraftKings deep links or existing cross-book market aliases work, or changing API credit budgets, refresh
  intervals, or background job schedules.

## Decision

Key stored prop odds by line while marking each book's primary line, ingest alternate player prop ladders and 2+/3+
non-passing touchdown markets from the same flat-cost Parlay API `/props` call, surface only exact-line DraftKings ∩
FanDuel alternates tucked behind each player's primary row, and keep alternate legs strictly exact-line bound across
unplaced-line sync, export, and analyzer review while leaving highlights, Research Explorer, and The Odds API enrichment
anchored to primary lines.

### Before

```mermaid
flowchart LR
  API["Parlay API /props<br/>10 markets, flat 3 credits"] --> FILTER["Ingest filter<br/>FULL only, standard only"]
  FILTER --> COLLAPSE["Collapse ladder<br/>1 row per book/player/side"]
  COLLAPSE --> BOARD["Board, Highlights &amp; Explorer<br/>primary lines + anytime TD"]
  COLLAPSE --> SYNC["Line-agnostic sync &amp; export<br/>tracks primary drift + TOA enrich"]
  COLLAPSE --> REVIEW["Analyzer, progress &amp; grader<br/>primary props + 1+ TD"]
```

### After

```mermaid
flowchart LR
  API["Parlay API /props<br/>same flat 3 credits, +multi-TD [NEW]"]
  FILTER["Ingest filter<br/>FULL only, drop DFS goblin/demon"]
  STORE["Store primary + alt ladder [NEW]<br/>keyed by line, primary flagged"]
  CORE["Default board, Highlights,<br/>Explorer &amp; TOA lock enrich"]
  TUCK["Tucked alt drawer, 2+/3+ TD<br/>&amp; Player Lines page [NEW]"]
  SYNC["Sync &amp; export [CHANGED]<br/>alts never drift-rewritten; Parlay links"]
  REVIEW["Analyzer, progress &amp; grader [CHANGED]<br/>multi-TD stats, segments &amp; lint"]

  API --> FILTER --> STORE
  STORE -->|"primary only"| CORE
  STORE -->|"exact-line DK ∩ FD [NEW]"| TUCK
  STORE -->|"exact-line for alts [NEW]"| SYNC
  STORE -->|"exact line + 2+/3+ TD [NEW]"| REVIEW
```

Keeping alternate lines tucked behind each player's primary row—and keeping Grade grouping, highlights, the optimizer,
and the default Research Explorer primary-only—beats listing every rung flat on the board because a flat ladder would
flood phone screens, bury other players, and crowd recommendations with thin one-sided lines.

Enforcing an exact-line DraftKings ∩ FanDuel intersection for alternate lines and multi-TDs beats surfacing FanDuel-only
rungs or pairing differing lines across books, because every pickable row stays exportable on both books at the exact
milestone the friend chose.

Matching alternate legs strictly by exact line—rather than reusing primary lines' line-agnostic drift matcher—beats a
uniform matcher because a disappearing alt rung would otherwise let unplaced-line auto-sync silently rewrite an
intentional alt pick to the primary line, or let export deep-link the wrong rung on the ladder.

Relying on Parlay API's native DraftKings and FanDuel deep links for alternate lines and multi-TDs beats triggering The
Odds API lock-time enrichment on alternate markets, because The Odds API bills alternate markets separately against a
500-credit monthly cap and its standard prop endpoints do not return alternate rungs anyway; if a FanDuel alt link uses
a non-US jurisdiction prefix beside an enriched primary leg, FanDuel's combiner already falls back cleanly to per-leg
taps.

Grading 2+ and 3+ touchdowns from existing full-game box-score non-passing TD totals—and keeping one-sided alts and
multi-TDs on the existing exact-line fair-reference fallback without fabricating sharp benchmarks—beats adding new data
feeds or special-case probability models, while skipping first-touchdown and quarter markets avoids thin, high-vig bets
that need play-by-play or period grading.

**Complexity:** `high` — relaxing the one-row-per-selection invariant in stored odds while preserving primary-line drift
tracking, exact-line alternate identity, dual-book exact-line pairing, lock-time merge safety, exact-line analyzer
quotes, and multi-TD grading/progress/linting spans nearly every core seam, and a surface fix hides subtle regressions.

**Risk:** `high` — the change touches persistent SQLite storage (re-keying stored odds and guarding unplaced-leg line
sync), external odds integrations (Parlay API multi-line/multi-TD payloads and The Odds API enrichment boundaries), and
phone-first UI/DOM interactions (tucked alt drawers and picked-state indicators) that unit tests only partially cover.

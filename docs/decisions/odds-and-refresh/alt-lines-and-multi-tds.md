---
id: adr-alt-lines-and-multi-tds
title: Alternate player prop lines and multiple touchdown markets
type: decision
summary: Store alternate player prop lines and 2+/3+ touchdown markets from the Parlay API feed, tuck exact-line DK/FD matches behind primary rows, and keep alt legs exact-line bound across sync, review, and export.
area: odds-and-refresh
touched:
    - internal/analyzer
    - internal/board
    - internal/db
    - internal/db/migrations
    - internal/export
    - internal/grader
    - internal/ingest/odds
    - internal/progress
    - internal/refresh
    - internal/replay
    - internal/sandbox
    - internal/slips
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer-rules
    - data-sources
    - export
    - odds-math
    - routes
    - schema
    - slips
closed: "2026-12-18"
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

## Overview

### Before

```mermaid
flowchart LR
  API["Parlay API /props<br/>10 markets, flat 3 credits"] --> FILTER["Ingest filter<br/>FULL only, standard only"]
  FILTER --> COLLAPSE["Collapse ladder<br/>1 odds row per book/player/side"]
  COLLAPSE --> BOARD["Board, Highlights &amp; Explorer<br/>primary lines + 1+ TD"]
  COLLAPSE --> SYNC["Line-agnostic match<br/>sync, export &amp; TOA enrich follow drift"]
  COLLAPSE --> REVIEW["Analyzer, progress &amp; grader<br/>primary props + 1+ TD only"]
```

### After

```mermaid
flowchart LR
  API["Parlay API /props<br/>same 3 credits, + player_touchdowns_scored"]
  FILTER["Ingest filter<br/>FULL only, drop DFS goblin/demon"]
  STORE["odds PK adds line_key<br/>is_alt on odds + legs"]
  CORE["Default board, Grade, Highlights,<br/>Optimizer, Explorer, TOA enrich<br/>primary rows only"]
  TUCK["Tucked alt drawer + picked-alt bar<br/>pick board &amp; Player Lines<br/>exact-line DK ∩ FD"]
  EXACT["Alt legs bind by exact line<br/>no sync rewrite, no TOA enrich,<br/>export or manual 'no line'"]
  REVIEW["Grader, progress, analyzer<br/>2+/3+ TD targets, exact-line refs"]

  API --> FILTER --> STORE
  STORE -->|"is_alt = 0"| CORE
  STORE -->|"BuildDualBookWithAlts"| TUCK
  STORE -->|"MatchBookOdds, pickChanged"| EXACT
  STORE -->|"TDTarget, line_key"| REVIEW
```

## Consequences

- Easier: Friends can lower or raise a yardage or reception line, or pick a 2+/3+ TD leg, at no extra Parlay API cost. Every pickable rung is quoted by both DraftKings and FanDuel at that exact line, so it exports on both.
- Easier: Default surfaces (Grade, highlights, optimizer, Explorer) stay primary-only for free. `Build` and `BuildDualBook` filter `!IsAlt`, and only `BuildDualBookWithAlts` opts in.
- Easier: The zero-value `IsAlt = false` means every old caller and fixture is primary with no churn.
- Easier: Multi-TD legs always store as alt. `db.NormalizeLegAlt` runs inside `CreateLeg` and `UpdateLeg`, so no handler has to remember it. Sync and export guards rely on that.
- Harder: The `odds` table now holds whole ladders, so stored prop rows grow, and `OddsForWeek` and board builds do more work. No prod-scale benchmark was run.
- Harder: Every new reader of `odds` or `legs` must decide whether it means primary or exact-line matching. Reusing `SameSelection` alone is now a bug for alt legs.
- Harder: A slip that mixes an enriched `42.*` primary FanDuel leg with a Parlay-native `734.*` alt leg will not combine into one FanDuel link. It falls back to per-leg taps.
- Revisit: 2+/3+ TD live probability uses a Poisson tail fitted to the anytime price. Compare it with real outcomes after a few game weeks.
- Revisit: If stored-row growth hurts latency, cap alts from thin or non-traditional books at ingest.

## Alternatives considered

- Flat ladder on the board. Rejected: it floods the phone screen, buries other players, and crowds recommendations with thin one-sided lines. A tucked drawer plus an always-visible picked-alt bar keeps both.
- Show FanDuel-only or DraftKings-only rungs, or pair different lines across books. Rejected: a pick must export on both books at the exact milestone.
- Reuse the line-agnostic drift matcher for alt legs. Rejected: a pulled rung would silently rewrite the pick to the primary line, or export a different rung. Alt legs match exactly, and a missing rung gives manual `no line` export.
- Nullable `line REAL` in the primary key. Rejected: SQLite allows many NULLs in a unique key, which breaks `ON CONFLICT` for `ML` and primary `ANYTIME_TD`. A canonical `line_key TEXT` also avoids `-0.0` drift.
- `is_primary` defaulting to `1`. Rejected: Go zero values would make every existing literal an alt. `is_alt` defaulting to `0` keeps old code correct.
- Separate market types for 2+/3+ TDs. Rejected: modeling them as `ANYTIME_TD` with `Side = YES`, `Line = 1.5/2.5`, `IsAlt = true` reuses grading, progress, charts, and lint rules.
- The Odds API lock-time enrichment for alts. Rejected: it bills alt markets against the 500-credit cap and its standard endpoints do not return alt rungs. Parlay-native links are used.
- First-TD, last-TD, quarter and half markets, alt game lines, alt team totals, 4+ TDs. Rejected as out of scope: high vig, thin liquidity, or play-by-play and period grading.
- Fabricate a sharp benchmark or a 12% hold estimate for one-sided alts and 2+/3+ TDs. Rejected: they fall back to implied probability. Primary `ANYTIME_TD` keeps the 12% estimate (`leg.Line == nil` scope).

## Implementation notes

- `UpsertOdds` conflicts on `line_key`, so moving to a new line inserts a new row and does not inherit `event_sid` from the old line. The plan assumed it would carry over.
- Migration `0013_canonical_players.sql` runs before `0038` on fresh databases, so `backfillOdds` checks `pragma_table_info('odds')` for `line_key` before using it.
- `oddsRowKey` in `internal/refresh/sources.go` also needed `is_alt` and `line_key`. Without them, lock-time primary enrichment would merge into stored alt rows.
- The sandbox registry's `week9PropMarkets` had to mirror `propsMarkets`. Replay URLs would not match otherwise.
- Segment helpers live in `internal/progress/props.go`, not a `segments.go` file.
- The live multi-TD market key was confirmed through Parlay API `/v1/meta/markets` as `player_touchdowns_scored`. It was not checked against a live payload. Aliases for fixed-threshold keys are a guess. The Odds API fallback `EventProps` stays on the 10 old markets.
- Limits:
  - 4+ TDs, first/last TD, and quarter rows are dropped.
  - `TEAM_TOTAL` stays primary-only.
  - A `2+ TDs` leg and an `Anytime TD` leg on the same player give a Yellow `book_may_refuse` finding.
  - Heavy chalk tax on juiced safe alts is intentional.
  - Alt legs never auto-follow line moves. If a book pulls the rung, export falls back to manual and the user must repick.

## Follow-ups

- Benchmark `OddsForWeek` and `BuildDualBookWithAlts` at prod scale (about 14 games of full ladders). If latency regresses, add an ingest cap on alts from thin or non-traditional books.
- Capture one live Parlay API `/props` payload for a game day and confirm the multi-TD key and line values (`1.5`, `2.5`) match the parser's dispatch. Trim the guessed fixed-threshold aliases if unused.
- Check the tucked alt drawer and picked-alt bar by hand at 375px width on a real slip. Unit tests only cover markup and swap IDs.
- Compare 2+/3+ TD live probabilities with actual outcomes after a few weeks, and tune the Poisson tail if it drifts.

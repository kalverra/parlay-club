# Close-out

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

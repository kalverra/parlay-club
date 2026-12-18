---
id: adr-context-aware-warnings
title: Context-aware slip warnings
type: decision
summary: Derive slip scope from the existing eligible game map, recalibrate linter rules and stacks from archived 2026 prod data, add pre-kickoff weather/injury and Over/receiver checks, and fix eval team backfill and marginal lift bias.
area: analyzer
touched:
    - GLOSSARY.md
    - internal/analyzer
    - internal/board
    - internal/eval
    - internal/web
related:
    - analyzer
    - analyzer-rules
    - glossary
closed: "2026-12-18"
---

# Context-aware slip warnings

## Context

Today, the construction linter and sweat pacing ignore the eligible game map they already receive, so warnings fight
what the group deliberately built (9 of 15 real slips in Weeks 10–15 were custom 1-game slips, plus a 3-game
Thanksgiving slate):

- A 3-leg Thursday night or custom 1-game slip triggers Yellow "Everything in one game", even though only one game is
  eligible.
- A multi-game slip with three legs in one game and other legs elsewhere still says "Everything in one game".
- A custom slip scoped only to 1 PM Sunday games still triggers the "All eggs in the 1 PM basket" pacing note, even
  though no later kickoff is eligible.
- When multiple Green stacks fire in the same game (such as a pass-catch stack inside a shootout stack), every Green
  banner repeats the same-game payout note verbatim.

An empirical audit over the 2026 production archive (68 final games with pre-kickoff odds and boxscores, 20,111 settled
legs, plus 14 weeks / 415 team-games of nflverse player stats) also exposed misfiring rules and severity mismatches:

- **Pass and run on one team** currently charges a Red `-8` penalty, even though QB passing yards and RB rushing show no
  negative correlation (`r = -0.019` yards and `-0.020` carries across 415 nflverse team-games; `+4.8%` to `+5.3%`
  marginal-adjusted lift in archived odds). Good offenses run more plays and can feed both.
- **Trailing back** triggers on any positive moneyline (even `+105`, where small-dog RBs hit Overs 49.4% with `+7.1%`
  expected lift), while spreads wait until `+4.5` (and `+175+` underdogs drop RB Overs to 30.1%).
- **Dog points and the favorite's moneyline** charges Red `-8` for a wide intentional middle (`+7.5+`, `-5.6%` corr
  lift) the same as a tight needle (`+0.5` to `+3.5`, `-19.4%` corr lift).
- **Blowout and passing volume** fires Red at `-7.0`, flagging routine single-touchdown favorites and pass-catch stacks
  as blowouts, while empirical negative correlation deepens at `-9.5` and bigger (`-4.4%` corr lift).
- **Favorite and his back** fires Green on any negative moneyline (including `-110` on both sides of a pick'em), while
  real favorites (`-140` or shorter) carry the positive `+3.1%` corr lift.
- Pairing a game-total Under with a `-6.5` favorite spread and two passing or touchdown Overs fires both
  favorite-and-under and total-contradiction Red rules on the same Under leg, taking `-16` off the Parlay grade and
  showing two overlapping Red banners.

Meanwhile, the linter misses six high-value, non-blocking findings backed by the archive and real group slips:

- The mirror of the Under contradiction: a game-total Over paired with two or more same-game passing, receiving, or
  team-total Unders (without double-firing on mutually exclusive team totals the books already refuse).
- Same-team receiver clusters (two or more distinct receivers' Overs without a same-team quarterback passing Over):
  archive (`+2.5%` corr lift) and nflverse (`r = +0.10` to `+0.14`) show teammates move together on passing volume, so
  the real risk is shared single-QB exposure rather than target cannibalization.
- Quiet-game Under stacks (a passing Under paired with a same-team receiving Under, plus an optional game-total Under):
  the group already builds these (Slips #23 and #24), and the archive shows `+5.1%` 2-leg and `+4.2%` 3-leg corr lift,
  matching shootout stacks (`+5.5%`).
- Underdog air-attack stacks (a `+6.5` or bigger underdog spread paired with a same-team passing or receiving Over):
  shows `+8.0%` corr lift in the archive because big underdogs usually cover through the air.
- Props on players listed Out or Doubtful before kickoff, which frequently change between early-week picks and game day.
- Extreme outdoor wind or precipitation paired with passing, receiving, kicking, or total Overs before kickoff: in the
  archive, severe outdoor weather dropped game/team total Overs to 26.9% vs. 52.6% expected (`-25.7%`), and hit real
  slip #14 in a 46 mph gust game.

Finally, running `cmd/eval` against the archive surfaced two bugs in the offline eval pipeline that hid real signal:
41%–59% of archived player props lack a team code and were duplicated or dumped into `game` pairs instead of `same_team`
or `opp`, and pair discovery compared joint hits to implied odds rather than empirical marginals, letting seasonal
Over/Under hit-rate skew manufacture false `Z = +45` Under stacks.

## Goals and non-goals

**Why now:** Focused 1-game and custom slips are now the group's most common build, and real 2026 archive data shows
exactly where thresholds misfire, which stacks carry real lift, and why offline eval needs marginal-adjusted lift to
audit them honestly.

**Goals:**

- Derive slip scope directly from the eligible game map already passed into slip review—no new slip-context input
  required.
- Suppress "Everything in one game" when only one game is eligible (while still warning on multi-game slates such as a
  3-game Thanksgiving Thursday), distinguish all-legs-in-one-game from partial crowding on multi-game slips, and show
  the same-game payout note at most once per game across Green findings.
- Suppress "All eggs in the 1 PM basket" when every eligible game with a kickoff sits in the early Sunday window.
- Recalibrate existing rules from the audit: downgrade pass-and-run from Red to Yellow, align trailing-back moneylines
  with `+4.5` (`+175` or longer), split dog-spread plus favorite-moneyline at `+3.5` into Red (tight) and Yellow (wide),
  raise blowout passing to `-9.5`, and require a clear favorite for favorite-and-his-back.
- Fold overlapping favorite-and-under and Under-contradiction Red findings on the same game-total Under into one Red
  banner so the `-8` per Red finding rule stays exact and honest without double-charging.
- Add six deterministic, non-blocking findings: Red game-total Over contradiction, Yellow same-passing-game receiver
  cluster, Green quiet-game Under stack, Green underdog air-attack stack, and pre-kickoff-only Yellow heads-ups for
  Out/Doubtful player props and severe outdoor weather on passing/receiving/kicking/total Overs.
- Fix the offline eval loader to backfill missing player teams from the roster and switch pair discovery and linter
  correlation lift to compare against empirical marginals (`HitA * HitB`), auditing Yellow rules alongside Red and
  Green.
- Keep the in-app grading guide, reference docs, and glossary aligned from the same catalog codes.

**Non-goals:**

- Blocking any pick or losing the sharp-friend, non-lecturing tone.
- Adding LLM calls, new paid API fetches, new database tables, or new parameters to slip review entry points.
- Auto-generating runtime linter rules from eval output (rules stay small, human-curated plain Go).
- Changing how Price tags or Parlay grades score (weather and injuries remain non-scoring Yellow heads-ups, never Price
  tag modifiers, and the `-8` per Red finding Parlay grade rule stays unchanged).
- Adding a Yellow heavy-chalk banner on short slips (Price tags already flag heavy chalk with a `Rip Off` pill, chalk
  tax, and payout share) or a standalone 1-game SGP reminder when no Green stack fires.
- Adding combined rushing-and-receiving yards to pass-vs-rush (`r = +0.128` positive correlation on dump-offs).
- Firing live-roster injury or weather heads-ups on live or settled games, or leaking current roster injuries onto
  historical slips or Record Book replays.

## Decision

Read slate scope from the eligible game map already passed to slip review, recalibrate the misfiring rules and Under
overlap inside the construction linter, add the six data-backed deterministic checks to the same linter and catalog, and
fix the offline eval loader and marginal correlation baseline so `cmd/eval` audits every rule accurately.

```mermaid
flowchart LR
  subgraph Before
    I1["Legs + Eligible game map"] --> R1["Slip review"]
    R1 --> L1["Scope-blind linter<br/>misfiring thresholds · Red pass-vs-rush<br/>stacked Under Reds · repeated SGP notes"]
    R1 --> P1["Scope-blind pacing<br/>1 PM note on Early-only slates"]
    L1 --> G1["Parlay grade<br/>-8 per Red"]
    E1["Offline eval<br/>missing prop teams · raw odds lift"]
  end
  subgraph After
    I2["Legs + Eligible game map"] --> R2["Slip review"]
    R2 --> L2["Context-aware linter<br/>reads map count · calibrated rules<br/>folded Under Red · 6 new findings"]
    R2 --> P2["Context-aware pacing<br/>reads map windows"]
    L2 --> G2["Parlay grade<br/>-8 per Red (unchanged)"]
    E2["Offline eval<br/>roster team backfill · marginal lift"]
  end
```

Reading eligible game count and kickoff windows from the existing game map beats adding a new slip-context parameter:
every live slip surface already filters the map to the slip's eligible games, so there is zero signature churn, no risk
of callers letting a second parameter drift from the game map, and multi-game Thursday slates work automatically.
Filtering warnings in the web layer is also ruled out because the slip panel, pick tray, highlights, combo optimizer,
and Record Book replay all read the analyzer directly.

Folding overlapping Under conflicts inside the linter beats deduplicating Under penalties inside the Parlay grade: the
user sees one clear Red banner instead of two stacked ones, and the simple `-8` per Red finding invariant holds across
the grade receipt, the combo optimizer, and the grading guide without special-case math.

Downgrading pass-vs-rush to Yellow, reframing receiver clusters around shared QB exposure, and adding quiet-game Under
and underdog air-attack stacks beats keeping hand-guessed rules that contradict the 2026 archive and nflverse data,
while keeping every check human-curated and explainable instead of auto-enabling eval output.

Surfacing Out/Doubtful injuries and severe outdoor weather as pre-kickoff Yellow heads-ups beats leaving them only on
research screens, because friends rarely reopen research pages after picking early in the week, while keeping them
non-scoring preserves the market-grounded Price tag boundary.

This change amends `glossary` because the **Construction linter** definition currently limits Yellow findings to crowded
or book-restricted builds and states that every Green finding in one game carries the same-game payout note, both of
which this change revises.

**Complexity:** `medium` — the logic stays pure and deterministic inside the analyzer and offline eval, but it
coordinates rule recalibration, Under-overlap folding, pre-kickoff gating for weather and injuries, single-leg Yellow
and new Green-stack accounting in the combo optimizer, and roster-backfilled marginal lift in `internal/eval`.

**Risk:** `medium` — unit, optimizer, eval, and replay tests cover the core math well, yet changing Red severities and
thresholds (`pass_vs_rush`, `blowout_passing`, `dog_spread_fav_ml`, `trailing_rb`, `total_over_contradiction`) shifts
historical Record Book grades and highlight filtering, and pre-kickoff gating for live roster injuries needs careful
regression checks.

## Overview

```mermaid
flowchart LR
  subgraph Before["Before"]
    I1["Legs + Eligible game map"] --> R1["Slip review"]
    R1 --> L1["Scope-blind linter<br/>misfiring thresholds · Red pass-vs-rush<br/>stacked Under Reds · repeated SGP notes"]
    R1 --> P1["Scope-blind pacing<br/>1 PM note on Early-only slates"]
    L1 --> G1["Parlay grade<br/>-8 per Red"]
    L1 --> O1["Optimizer<br/>multi-leg Yellows only"]
    E1["Offline eval<br/>missing prop teams · raw odds lift"]
  end
  subgraph After["After"]
    I2["Legs + Eligible game map"] --> R2["Slip review"]
    R2 --> L2["Context-aware linter<br/>map count · calibrated rules · folded Under Red<br/>6 new findings · pre-kickoff gating"]
    R2 --> P2["Context-aware pacing<br/>map kickoff windows"]
    L2 --> G2["Parlay grade<br/>-8 per Red (unchanged)"]
    L2 --> O2["Optimizer<br/>new Green stacks · single-leg Yellows"]
    E2["Offline eval<br/>roster team backfill · HitA * HitB lift<br/>Red, Yellow & Green pairs"]
  end
```

## Consequences

- **Easier:** Deriving slate scope from the eligible `games` map preserves `ReviewSlip`, `Lint`, and `ScoreParlay` signatures across every caller and prevents drift between the game map and a second scope argument.
- **Easier:** Folding overlapping favorite-spread conflicts into `total_contradiction` keeps the `-8` per Red finding invariant intact across `gradeParlay`, the combo optimizer, and `/docs/grading`.
- **Easier:** Roster team backfill and empirical marginal baselines (`HitA * HitB`) let `cmd/eval` measure real correlation lift without seasonal Over/Under hit-rate skew or duplicated teamless props.
- **Harder:** Pre-kickoff gating (`Game.Started`) and single-leg Yellow findings (`injured_player`, `weather_over`) add state boundaries that must stay aligned across signal loading, linting, and `board.OptimizeParlays`'s per-item Yellow accounting.
- **Harder:** Changing Red severities and thresholds shifts replayed Record Book grades and highlight filtering for older slips that hit those edges.
- **Revisit:** Thresholds for `blowout_passing` (`-9.5`), `trailing_rb` (`+175` ML), `dog_spread_fav_ml_middle` (`+3.5`), `dog_passing_stack` (`+6.5`), and severe outdoor weather if a larger settled-game archive shifts the empirical curves.

## Alternatives considered

- **Explicit `SlipContext` parameter on `ReviewSlip` / `Lint`:** Rejected because every live caller already filters `games map[string]Game` to the slip's eligible games; a second parameter adds signature churn and drift risk.
- **Filtering warnings in the web layer:** Rejected because the slip panel, pick tray, highlights, combo optimizer, and Record Book replay all read the analyzer directly.
- **Deduplicating Under penalties inside `gradeParlay`:** Rejected because it breaks the `-8` per Red finding rule across receipts, the optimizer, and `/docs/grading`.
- **Single `dog_spread_fav_ml` code with mixed Red/Yellow severities:** Rejected because `CatalogEntry`, `/docs/grading`, replay, and eval assume one severity per lint code.
- **Keeping `pass_vs_rush` as Red (`-8`):** Rejected after the 2026 archive (`+4.8%` to `+5.3%` marginal-adjusted lift) and 14-week nflverse data (`r = -0.019` yards, `-0.020` carries) showed no negative correlation; Yellow keeps the heads-up without docking grades or blocking highlights.
- **Splitting `quiet_game_stack` into separate 2-leg and 3-leg codes:** Rejected to avoid redundant stacked Green banners on the same Under ticket.
- **Auto-generating linter rules from `cmd/eval`:** Rejected to keep runtime rules small, human-curated, and explainable.
- **Adding combined rushing-and-receiving yards to `pass_vs_rush` or a heavy-chalk Yellow banner:** Rejected because dump-offs correlate positively (`r = +0.128`), and Price tags already flag heavy chalk with `Rip Off`, chalk tax, and payout share.

## Implementation notes

- `buildLinterCorrelations` initially passed single-leg Yellow findings (`injured_player`, `weather_over`) into pair correlation stats; final review fixed it to skip findings with `len(f.LegIDs) < 2` while keeping JSON schemas unchanged.
- `pairAccum` and `buildLinterCorrelations` align `wonA` and `wonB` using `pairArchetype`'s canonical swap bit, falling back to `expectedSum / n` when `HitA * HitB` is `0` or `1` (degenerate all-win or all-loss samples).
- `board.OptimizeParlays` subtracts per-item `itemYellow` counts from pairwise and slip-level counts so single-leg Yellows penalize DFS candidates once per leg.
- `lookupQuoteHold` retries with `Team: ""` when a roster-backfilled leg misses an exact team lookup, preserving hold resolution for quotes originally keyed without a team.
- A false-positive `good-vibes check` `high-level` error on `GLOSSARY.md` cleared once the updated `good-vibes` binary was installed.

## Follow-ups

- `[Docs]` `GLOSSARY.md` terms under `Construction linter` changed or removed; an accepted change must list `glossary` in `amends`. Confirm the proposal front matter includes `glossary` before closing or address the mismatch in a follow-up docs change.
- Run `cmd/eval` against a fresh production archive snapshot to review the roster-backfilled pair discovery, marginal `HitA * HitB` lift, and Yellow-rule audit output end to end.

---
id: external-picks
title: External picks backtest
type: reference
summary: CLI flags, CSV schema, proxy mapping, payout tables, dual grading, CLV formulas, and report output for backtesting external picks with cmd/eval --picks.
tags: [eval, picks, csv, backtest, prizepicks, start_of_week, clv, cli]
---

# External picks backtest

## Summary

`cmd/eval --picks <csv>` runs an offline, read-only backtest of external picks imported from CSV against the SQLite
database's archived pre-kickoff odds, rosters, and ESPN box scores, falling back to `nflverse_player_weeks` when no
archived ESPN summary exists. It never writes to SQLite and leaves the default market-wide `cmd/eval` mode unchanged.

## CLI usage

```sh
go run ./cmd/eval --db ./data/parlay.db --picks ./picks.csv \
  [--source SLUG] [--picker NAME] [--pick-format KEY] [--format text|json]
```

| Flag | Required | Description |
| --- | --- | --- |
| `--db` | yes | Path to the SQLite database (opened read-only). |
| `--picks` | no | Path to the external picks CSV. Enables backtest mode instead of market-wide eval. |
| `--source` | no | Case-insensitive filter on `source` (requires `--picks`). |
| `--picker` | no | Case-insensitive filter on `picker` (requires `--picks`). |
| `--pick-format` | no | Case-insensitive filter on `format` (requires `--picks`). |
| `--format` | no | Output format: `text` (default) or `json`. |

## CSV format

The CSV is header-driven. Column order does not matter, `#` comment lines and blank lines are skipped, and unknown or
duplicate columns return an error with the 1-based line number.

| Column | Required | Values / Notes |
| --- | --- | --- |
| `source` | yes | Origin slug, e.g. `ffballers`, `action_network`, `club`. |
| `picker` | yes | Analyst or person name. |
| `format` | yes | Registered format key: `start_of_week`, `prizepicks`, `straight`, `parlay`. |
| `season` | yes | NFL season year, e.g. `2025`. |
| `week` | yes | Week number (`1`–`22`). |
| `player` | conditional | Player name (required for player props and line-less player calls). |
| `team` | conditional | Uppercase ESPN team abbreviation (player disambiguator; required for `SPREAD`, `ML`, `TEAM_TOTAL`). |
| `season_type` | no | `2` regular (default) or `3` postseason. |
| `position` | no | `QB`, `RB`, `WR`, `TE`, `K`, `DE`, `DT`, `DL`, `EDGE`, `LB`, `ILB`, `OLB`, `CB`, `S`, `FS`, `SS`, `DB`, or `NT` (inferred from roster or `nflverse_player_weeks` when blank). |
| `market` | conditional | Canonical market code: `PASS_YDS`, `PASS_TDS`, `PASS_COMP`, `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS`, `RUSH_YDS`, `RUSH_ATT`, `RUSH_REC_YDS`, `LONGEST_RUSH`, `RUSH_TDS`, `REC_YDS`, `RECEPTIONS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `ANYTIME_TD`, `KICKER_PTS`, `FG_MADE`, `XP_MADE`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`, `SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`. Blank for line-less formats. |
| `side` | conditional | `OVER`, `UNDER`, `YES`, `NO`, or `TEAM`. Aliases `MORE` → `OVER` and `LESS` → `UNDER`. |
| `line` | conditional | Numeric line at post time. Blank for `ML`, primary `ANYTIME_TD`, or line-less formats. |
| `odds` | no | American odds for sportsbook formats, e.g. `-110`, `+145`. |
| `modifier` | no | `standard` (default), `goblin`, `demon`, `promo`, or `alt`. |
| `slip_id` | no | Groups legs into one ticket (required for multi-leg `prizepicks` or `parlay` slips). |
| `slip_type` | no | Lowercase payout tier key: `power_2`–`power_6`, `flex_3`–`flex_6`, `straight`, or `parlay`. |
| `posted_at` | no | Optional `YYYY-MM-DD` or RFC 3339 timestamp. |
| `notes` | no | Free-text memo ignored by evaluation math. |

## Built-in proxy mapping (`start_of_week`)

Line-less `start_of_week` calls resolve to a primary (`IsAlt == false`) pre-kickoff `OVER` prop on the archived game
slate using the player's normalized position:

| Position | Primary proxy market | Fallback proxy market |
| --- | --- | --- |
| `QB` | `PASS_YDS` `OVER` | `PASS_TDS` `OVER` |
| `RB` | `RUSH_REC_YDS` `OVER` | `RUSH_YDS` `OVER` |
| `WR` | `REC_YDS` `OVER` | `RECEPTIONS` `OVER` |
| `TE` | `REC_YDS` `OVER` | `RECEPTIONS` `OVER` |
| `K` | `KICKER_PTS` `OVER` | — |

When no archived primary prop exists for that player and game (for example on an older season without archived odds),
the row is counted under `UnmatchedProxy` and never fabricated.

## Built-in payout models

- **`prizepicks`:** 1-unit stake against standard multiplier tables:
  - Power: `power_2` (`3.0x`), `power_3` (`5.0x`), `power_4` (`10.0x`), `power_5` (`20.0x`), `power_6` (`37.5x`).
  - Flex: `flex_3` (`2.25x`/`1.25x`), `flex_4` (`5.0x`/`1.5x`), `flex_5` (`10.0x`/`2.0x`/`0.4x`), `flex_6`
    (`25.0x`/`2.0x`/`0.4x`).
  - Any `Void` or `Push` leg steps the slip down one active leg count (a `power_2` with one void refunds `1.0x`).
  - Rows with `goblin`, `demon`, or `promo` modifiers are excluded from hit-rate and ROI aggregates and counted in
    `excluded_modifiers`. Any slip containing an excluded modifier is also counted in `excluded_slips` and omitted from
    slip ROI so partial tickets do not skew payouts.
- **`straight` (and `start_of_week` singles):** 1-unit stake settled at the pick's American `odds`, or the archived
  pre-kickoff canonical median odds for proxies (defaulting to `-110` only when unpriced and counted in
  `unpriced_fallback`).
- **`parlay`:** Multiplies decimal odds across active (`Won`/`Lost`) legs; `Void` and `Push` legs drop out, and an
  all-void slip refunds `1.0x`.

## Grading, CLV, and report sections

1. **Dual grading:** Players are matched against archived pre-kickoff rosters and `nflverse_player_aliases`. Legs on
   games with an archived ESPN summary are graded via `grader.GradeLeg` for all 23 player prop markets; older
   archive-free weeks fall back to `nflverse_player_weeks` for the 14 markets backed by its columns (`PASS_YDS`,
   `PASS_TDS`, `PASS_ATT`, `PASS_RUSH_YDS`, `RUSH_YDS`, `RUSH_ATT`, `RUSH_TDS`, `REC_YDS`, `RECEPTIONS`, `TARGETS`,
   `REC_TDS`, `RUSH_REC_YDS`, `KICKER_PTS`, and `ANYTIME_TD` using rushing and receiving TDs only, excluding return
   TDs). The remaining 9 player markets (`PASS_COMP`, `PASS_INT`, `LONGEST_RUSH`, `LONGEST_REC`, `FG_MADE`, `XP_MADE`,
   `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`) have no column in `nflverse_player_weeks` (`LONGEST_RUSH` and
   `LONGEST_REC` are absent from nflverse weekly CSVs too) and report `NeedsGrading` on archive-free weeks.
2. **Line CLV:** `closingLine - pickLine` for `OVER`, `pickLine - closingLine` for `UNDER`. Positive values mean the
   market moved in favor of the pick after posting.
3. **Fair-probability CLV:** `fairProb - breakEvenProb`, using the archived leg's de-vigged fair probability and the
   payout model's implied break-even probability (or implied probability of pick odds for sportsbook bets).
4. **Uncertainty:** Every leg summary row reports a 95% Wilson score confidence interval (`hit_ci_low_pct` to
   `hit_ci_high_pct`).

Both `text` and `json` outputs report the same sections:

- `coverage` — rows parsed, archive vs. nflverse graded counts, excluded modifiers/slips, unmatched proxies/players,
  unpriced fallbacks, pending/needs-grading counts, and CLV sample counts.
- `overall`, `by_source_format`, `by_source_picker_format`, `by_market` — leg hit rate, 95% Wilson CI, average line and
  probability CLV, flat 1u P/L, and ROI%.
- `slips_by_source_format_type`, `slips_by_source_picker_type` — ticket counts (won, partial, lost, refund), average
  return multiplier, break-even vs. actual leg hit rate, units P/L, and payout-adjusted ROI%.

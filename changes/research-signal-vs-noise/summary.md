---
slug: research-signal-vs-noise
run: 20261221-195029-research-signal-vs-noise
outcome: done
generated: 2026-12-21T19:57:12Z
---

# Run summary: research-signal-vs-noise

## Outcome

- Status: done
- Branch: research-signal-vs-noise
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 3
- Duration: 5m50s
- Cost: $—
- Fresh input tokens: 566268
- Cache read tokens: 3029684
- Cache write tokens: 0
- Output tokens: 37276

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 2008390 | $— |
| gemini-4-neon-medium | 1624838 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 2m54s | 50% |
| Gate checks | 23s | 7% |
| Review | 1m17s | 22% |
| Other | 1m16s | 22% |

## Phases

### Phase 1: Surface Signal vs. Noise driver in bet research

Tasks:

- [x] Add `lineContextSignalVsNoise` in `internal/web/research.go` covering yardage, reception, TD, and QB `CPOE` markets with neutral hot/cold/in-line copy and fail-soft guards (`GamesPlayed >= 3`, `exp > 0`), with unit tests in `internal/web/research_unit_test.go`.
- [x] Wire `lineContextSignalVsNoise` into `buildBetLineStory` so both `GET /research/bet/preview` and `GET /research/bet` render it without crowding out matchup/weather drivers, add handler tests in `internal/web/research_test.go`, and update `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.

Phase totals: 3 checkpoints, 5m24s, $—, 3463766 input / 34571 output / 2931045 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `lineContextSignalVsNoise` in `internal/web/research.go` covering yardage…

- Added `EWMA *PlayerEWMAUsage` to `analyzer.PlayerStats` in `internal/analyzer/analyzer.go` and populated it in `loadSignals` (`internal/analyzer/signals.go`) from the already-loaded `ordered` `nflverse_player_weeks` rows.
- Added `lineContextSignalVsNoise(bet board.Row, signals analyzer.PlayerStats) (LineContextView, bool)` in `internal/web/research.go` covering `PASS_YDS`, `RUSH_YDS`, `REC_YDS`, `RUSH_REC_YDS`, `RECEPTIONS`, `PASS_TDS`, `RUSH_TDS`, `REC_TDS`, and `ANYTIME_TD`, with `CPOE` appended on QB passing markets when non-zero.
- Added fail-soft guards (`EWMA != nil`, `GamesPlayed >= 3`, `exp > 0`, and unsupported markets returning `false`) and neutral copy (`Tone: ""`, `Label: "Signal vs. noise"`) using `±0.15` relative thresholds for yardage/receptions and `±0.35` absolute thresholds for TDs.
- Added `TestLineContextSignalVsNoise` in `internal/web/research_unit_test.go` covering every supported market, `CPOE` with/without, hot/cold/in-line thresholds, fail-soft cases, and unsupported markets.

### Task 2: Wire `lineContextSignalVsNoise` into `buildBetLineStory` so both…

- Wired `lineContextSignalVsNoise(bet, signals)` into `buildBetLineStory` in `internal/web/research.go` right after `lineContextRoleAndUsage` for player markets so both `GET /research/bet/preview` and `GET /research/bet` emit the neutral **Signal vs. noise** driver.
- Omitted healthy-status `Injury report` rows (`"No designation"`) when `len(drivers) > 5` and raised the driver cap from 5 to 6 so `Signal vs. noise` never crowds out `Matchup rank` or `Weather` on outdoor games.
- Added `TestResearchBetAndPreviewSignalVsNoise` in `internal/web/research_test.go` covering missing `nflverse` data, 3+ weeks with `FFOpportunity` and `CPOE` on both preview and detail endpoints, healthy injury omission, injured 6-driver preservation, and zero badges added to `/research` explorer cards.
- Updated `docs/concepts/slips.md` and `docs/concepts/analyzer.md` to document the **Signal vs. noise** driver within both docs' line budgets (`good-vibes docs lint`: 0 errors).

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

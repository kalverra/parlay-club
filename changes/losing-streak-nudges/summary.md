---
slug: losing-streak-nudges
run: 20261210-194007-losing-streak-nudges
outcome: done
generated: 2026-12-10T19:55:46Z
---

# Run summary: losing-streak-nudges

## Outcome

- Status: done
- Branch: losing-streak-nudges
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 2
- Checkpoints: 3
- Duration: 14m38s
- Cost: $—
- Fresh input tokens: 557566
- Cache read tokens: 6138851
- Cache write tokens: 0
- Output tokens: 73155

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 4756853 | $— |
| gemini-4-neon-medium | 2012719 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 8m55s | 61% |
| Gate checks | 26s | 3% |
| Review | 3m24s | 23% |
| Other | 1m52s | 13% |

## Phases

### Phase 1: Build deterministic slump-nudge evaluator in analyzer

Tasks:

- [x] Implement `SlumpSlipInput`, `SlumpNudge`, and `BuildSlumpNudge` in `internal/analyzer/slump.go` (handling streak counting, `PUSH` resets, `Tough Beat` vs. `Book Donation` / Red-conflict / high-leg / high-hold diagnostics, and replay-absent fail-soft) with unit and tone tests in `internal/analyzer/slump_test.go`.

Phase totals: 1 checkpoints, 1m53s, $—, 530366 input / 12744 output / 463921 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Implement `SlumpSlipInput`, `SlumpNudge`, and `BuildSlumpNudge` in…

- Added `MinSlumpStreak`, `SlumpSlipInput`, `SlumpNudge`, and `BuildSlumpNudge` in `internal/analyzer/slump.go`.
- Implemented active losing-streak counting that resets on `parlay.Won` or `parlay.Push` and tracks winless (`0-N`) season framing.
- Added diagnostic classification over the trailing streak: `Tough Beat` (`A`/`B` majority with zero Red conflicts), fixable construction habits (Red conflicts, `>= 5` average or open-slip legs, bloat / high-hold props, or `C`–`F` fallback), and replay-absent fail-soft.
- Added unit and tone tests in `internal/analyzer/slump_test.go` covering streak resets, winless framing, all habit diagnostics, replay-absent fail-soft, and `assertValueCopy` lecture-word checks.

### Phase 2: Render slump heads-up on open slips with Safe-mode shortcut

Tasks:

- [x] Wire `BuildSlumpNudge` into `slipPageData` in `internal/web/slips.go` (open slips only, skipping replay lookup when `currentLoss < MinSlumpStreak`), render the phone-first slump banner with the HTMX Safe-highlights button in `web/templates/partials.html`, add handler tests in `internal/web/slips_test.go`, and document the slump heads-up in `docs/concepts/analyzer.md`.

Phase totals: 2 checkpoints, 12m13s, $—, 6030592 input / 56915 output / 5572951 cache read / 0 cache write tokens

Checkpoints: task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Wire `BuildSlumpNudge` into `slipPageData` in `internal/web/slips.go` (open slips only…

- Wired `analyzer.BuildSlumpNudge` into `slipPageData` (`internal/web/slips.go`) via `loadSlumpNudge` for open slips only, skipping `LegsForSlips` and `loadRecordGrades` when the active `LOST` streak is below `analyzer.MinSlumpStreak`.
- Added `SlumpNudgeView` to `SlipPage` and rendered a compact phone-first `data-slump-nudge` card in `web/templates/partials.html` above `#slip-highlights` with a one-tap **Try Safe highlights** HTMX button (`hx-get="/slips/{{.Slip.ID}}/highlights?risk=safe"`).
- Added handler tests (`TestSlipSlumpNudge`) in `internal/web/slips_test.go` covering 3+ straight losses, locked/graded suppression, and `WON`/`PUSH` streak resets.
- Documented the slump heads-up in `docs/concepts/analyzer.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

---
slug: slip-builder-game-cards
run: 20261231-154941-slip-builder-game-cards
outcome: done
generated: 2026-12-31T16:11:09Z
---

# Run summary: slip-builder-game-cards

## Outcome

- Status: done
- Branch: slip-builder-game-cards
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 6
- Duration: 19m8s
- Cost: $1.09
- Fresh input tokens: 979561
- Cache read tokens: 14802918
- Cache write tokens: 0
- Output tokens: 122499

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 9023853 | $0.95 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 6881125 | $0.14 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 6m45s | 35% |
| Worker commands | 2m55s | 15% |
| Worker other | 56s | 5% |
| Gate checks | 49s | 4% |
| Review | 6m7s | 32% |
| Other | 1m35s | 8% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 1 | 1m3s |
| `mise run phone-audit` | other | 1 | 15s |
| `golangci-lint run ./internal/web/...` | lint | 2 | 15s |
| `go test -short ./... -count=1` | test | 1 | 11s |
| `go test ./internal/web -run TestZZWriteBothSplitPickHTML -count=1` | test | 2 | 7s |

## Phases

### Phase 1: The card leads with lines and signal counts

Tasks:

- [x] Strip the price calls from the slate card: lines-only spread and books-disagree badge, no moneyline, no Price tag counts, no top-props row, kickoff beside the matchup, and the prop count as text; delete the card's price fields and the insight code with no caller left; update the pick board tests to assert the lines render and that no moneyline, parenthesized price, price-chance markup, or removed data hook remains.
- [x] Add the signal row: build each card's non-zero `+EV` and `Promising Picks` links through `signalsState` with that game selected, render them beside the card anchor instead of inside it, and cover the hrefs, counts, zero-count omission, no `good_price` chip, the count matching the Signals list, and the no-nested-anchor guard in tests.
- [x] Update the slate card paragraphs in `docs/concepts/slips.md` and `docs/reference/routes.md`.

Phase totals: 4 checkpoints, 9m17s, $0.52, 7813458 input / 58313 output / 7234266 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Strip the price calls from the slate card: lines-only spread and books-disagree badge…

- Slate cards now show the spread and total as lines only, with the prop count as text, kickoff beside the matchup, and no moneyline, price parentheses, price-chance markup, grade-count pills, or top-props row.
- Added a card-only `card-split-line-badge` partial in `web/templates/media.html` and `cardSplitLineBadge` so DK/FD split lines keep their logos and lines without prices or chances; the shared badge still carries prices and chances elsewhere.
- Deleted the card's price and insight fields plus the now-unused helpers (`GameGradeBadge`, `Moneyline`, `GradeBadges`, `TopPlayersSummary`, `gameCardInsights`, `gameCardInsightsByGame`, `abbreviatePlayerName`, `moneylineSummary`, `withNonStandardPrice`, and `SplitLineParts.PlainChance`).
- Updated the pick board tests to assert the lines render and that no moneyline, parenthesized price, price-chance markup, or removed data hook remains on a card.

### Task 2: Add the signal row: build each card's non-zero `+EV` and `Promising Picks` links…

- Added `gameSignalChips` in `internal/web/pick.go`, building plain Signals links per card for non-zero `+EV` and `Promising Picks` counts through `signalsState.WithGame`, and carried them on `PickGameCardView.Signals`.
- Render the signal row in `pick-slate` as a sibling footer beside the card anchor, with `data-game-signals`, `data-game-signal-chip`, accessible labels, and no client script.
- Added `TestPickGameCardsShowSignalCountsAndLinkToTheGameSignals` covering hrefs (`sig`, `gm`, window, risk, boost), counts, the absence of a `good_price` chip, zero-count omission on empty and picked rows, counts matching `/pick/signals/list`, and the no-nested-anchor guard.

### Task 3: Update the slate card paragraphs in `docs/concepts/slips.md` and…

- Updated the slate card paragraph in `docs/concepts/slips.md` to describe the card's four rows: matchup and kickoff, venue and weather, lines-only spread/total with the lines-only DK/FD badge, prop count as text, and the sibling signal footer linking to the Signals screen.
- Updated the split-line badge paragraph in `docs/concepts/slips.md` so slate cards keep logos and lines without prices or chances, while the tray, legs, Grade-view picks, and highlights keep the price-chance pair.
- Updated the slate card paragraph in `docs/reference/routes.md` to match: no moneyline, parenthesized price, price-chance pair, Price tag count, or top-props line, plus the per-game `+EV` and `Promising Picks` footer links.

### Phase review fix

- Rewrote the pick-slate card bullet in `docs/concepts/phone-ui.md` to match the lines-only card and sibling signal footer.
- Scoped the no-moneyline assertion in `TestPickBoardLinksGameCardsWithHTMXAndHrefFallback` to the card anchor so the open detail's Moneyline label cannot break it.
- Removed the unused `$parts` assignment from `card-split-line-badge` in `web/templates/media.html`.

### Phase 2: Trim the price-tag explainer's game-card coverage

Tasks:

- [x] Remove the game-card count-badge references from `changes/price-tag-badge-explainer/design.md`, in its Context, Approach, Verification, and the Phase 2 absence assertion, so its implementer does not build for badges this change removed.

Phase totals: 2 checkpoints, 9m31s, $0.57, 7845430 input / 61698 output / 7473992 cache read / 0 cache write tokens

Checkpoints: task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Remove the game-card count-badge references from…

- Removed the game-card count-badge references from `changes/price-tag-badge-explainer/design.md` in its Context, Approach, Verification, and Phase 2 absence assertion.
- Also dropped the related game-card mentions from the Done-when bullet and the manual pass so the design no longer expects triggers or tags on slate cards.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

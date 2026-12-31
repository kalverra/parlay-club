# Close-out

## Overview

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    CARD["Slate game card"] --> INFO["Matchup + props pill,<br/>kickoff, venue, weather"]
    CARD --> PRICE["Spread and total with prices,<br/>moneyline prices"]
    CARD --> TAGS["Good / Fair / Rip Off counts"]
    CARD --> TOP["Top props by price score"]
    CARD -->|"whole card"| DETAIL["Open game detail"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    CARD["Slate game card"] --> INFO["Matchup + kickoff,<br/>venue, weather"]
    CARD --> LINES["Spread and total as numbers,<br/>prop count as text, one lines-only<br/>DK/FD badge (spread when both split)"]
    CARD -->|"whole card"| DETAIL["Open game detail"]
    CARD --> FOOT["Signal footer: +EV n,<br/>Promising Picks n"]
    FOOT -->|"plain link, gm set"| SIGNALS["Signals screen,<br/>this game and signal"]
    GONE["Prices, moneyline, Price tag counts,<br/>top props (removed from the card)"]
  end
```

## Consequences

- **Easier:** A slate card now fits in four text rows, so more games fit on a Pixel 8 and the card reads as a door into a game rather than a price sheet.
- **Easier:** A game's `+EV` and `Promising Picks` counts are one tap from the Signals screen filtered to that game and signal, carrying the board's window and boost state.
- **Easier:** Price calls and chances live only on surfaces that show a chance beside them; the card cannot show a price without its chance because it shows no price.
- **Harder:** The card's four-row height is checked by a manual pass, not by the phone audit, which only fails on horizontal overflow. A future card change could grow it back and still pass CI.
- **Revisit:** Showing the total's split badge is lost when the spread also splits, because the card renders only one badge to keep the lines row on one line.
- **Revisit:** Signal counts help people find games, so the kickoff-order and quiet non-zero-only rules matter. If the card starts nudging people toward more betting, revisit whether counts belong on the list at all.

## Alternatives considered

- **Keep the prices and add the signal counts.** Rejected: the card grows, and each price drags a Hit chance percent along with it.
- **Drop the prices but keep the Price tag counts.** Rejected: the three counts read like a grade for the game, and they are still a price call.
- **Show the counts without links.** Rejected: a count invites a tap, and a dead end sends people hunting game by game for legs the Signals screen already lists with reasons.
- **Filter the game list by signal again.** Rejected: the Signals screen replaced that on purpose, because one list of matching legs beats a narrowed list of games that hides them.
- **Sort games by signal count.** Rejected: it ranks games by how much the app likes their legs, which pushes toward betting more of them.
- **Put the players behind the signals on the card.** Rejected for now: names without reasons are noise, and the count already leads to the reasons.

## Implementation notes

- The design's `gameSignalChips` snippet assigned `card.EVCount` to every non-Stats signal, which would have rendered a `Good Price` chip. The implementation switches on `SignalEV` and `SignalStats` and skips the rest, matching the rule that `Good Price` never appears on a card.
- The design's template snippet used `{{$.Matchup}}` inside `{{range .Signals}}`, which resolves to the slate rather than the card. The template captures the card per range so the accessible label names the right matchup.
- When both the spread and the total split, rendering two badges with their duplicated prefixes wrapped the lines row to 53px across two rows at 412px. The fix keeps one prefix-free badge per card, preferring the spread's, with a comment in `buildPickSlate` and a test fixture where both lines split. The manual pass then measured the lines row at 29px on one row at 412px, with `scrollWidth` equal to the viewport at 360, 412, and 448.
- The card-only `card-split-line-badge` partial leaves the shared split-line badge unchanged, so the tray, legs, Grade-view picks, and highlights keep their price and chance pair.
- A `gm` whose game has no match in the current window falls back to every game, which is the Signals screen's existing behavior rather than a wrong empty list.
- The card's height goal remains unautomated: `mise run phone-audit` checks horizontal overflow only, and the four-row check is a recorded manual pass.

## Follow-ups

- Add a slate card height or row-count budget to the phone audit so a card that grows past four rows fails automatically instead of relying on a manual pass.
- If people ask who is behind a game's signals rather than how many, consider showing the player names on the card, as the proposal left open.
- When both the spread and total split, evaluate whether the hidden total split can surface elsewhere on the card without adding a row.

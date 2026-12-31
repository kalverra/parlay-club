---
id: adr-signals-screen
title: Dedicated Signals screen
type: decision
summary: Give +EV, Good Price, and Promising Picks their own screen that lists every match, says why each leg matched, and lets friends filter, sort, and add legs without leaving the list.
area: board-and-research
touched:
    - GLOSSARY.md
    - cmd/server
    - internal/analyzer
    - internal/board
    - internal/web
    - scripts
    - web/static
    - web/templates
related:
    - docs-hub
    - glossary
    - phone-ui
    - routes
    - slips
closed: "2026-12-31"
---

# Dedicated Signals screen

## Context

The pick board has three signal chips: `+EV`, `Good Price`, and `Promising Picks`. Tapping one does two things. It
narrows the game list to games with a match, and it drops a preview of matching legs above that list.

The preview fails in two ways:

- **It stops at 8 legs.** A normal NFL slate has far more, for example 25 `Promising Picks` or 248 `Good Price` legs.
  The preview then tells friends to open each game to find the rest.
- **It never says why a leg matched.** A row shows the leg, matchup, Hit chance, price, and `+ Add`. The app worked out
  the edge, the market comparison, or the stats cues to pick that leg, then threw the reason away. There is no sort, no
  market filter, and no link to the leg's research.

The one line of copy above the preview is also wrong for `Good Price`. It says the price beats the market median. The
tag really means nothing about the price is bad: many `Good Price` legs only match the median, and some have too few
books to compare at all.

Anyone browsing for a leg on a phone hits this on the first tap.

## Goals and non-goals

**Why now:** The app already computes every signal from cached data. Only the list and the reasons are missing.

**Goals:**

- Friends can browse every unpicked match for a signal on one phone-first screen. It loads in batches so 248 legs stay
  quick, and its count always equals the count on the chip they tapped.
- Every row says why it matched in one short line, using only what the app knows:
  - `+EV`: how far the price beats the fair odds, and whose fair odds.
  - `Good Price`: how the price compares with the median book, plus the hold when known. When the price only matches the
    median, or too few books priced it, the row says that instead of implying a bargain.
  - `Promising Picks`: which stats cues agreed.
- Every price keeps its Hit chance beside it as a percent. Each signal's name is one tap from plain English, and the
  screen says plainly that good signals still lose often and small samples lie.
- Friends can filter by market, game, and kickoff window, and sort by signal strength, Hit chance, or kickoff.
- Friends can add a leg to the slip they came from and keep their place in the list. Tapping a leg opens its research,
  and Back returns to the same tab, filters, and sort.
- The pick board keeps its chips and live counts. Tapping one opens the Signals screen on that tab.
- The guardrails hold: no paid API calls of its own, plain rules only, kickoff locks and Versus rules and privacy
  enforced. Rows stay at most 64px tall at 412 × 915 and 448 × 997, and nothing scrolls sideways at 360px.

**Non-goals:**

- Changing the math, thresholds, or cue rules behind any signal, or what earns a `Good Price` tag.
- New data sources, scheduled jobs, background refreshes, or database tables.
- Adding several legs at once, or suggesting how many to add.
- Selling signals as locks, tout picks, or a way to beat Vegas.
- Replacing game-first browsing, or adding a tab to the main navigation.
- Alternate lines. The list covers the same main lines the chips count today.

## Decision

Give signals their own screen for the current slip, opened from the chips on the pick board and built from the board
data the app already loads, with the reason for each match kept instead of dropped.

The chips stop filtering the game list. The Signals screen's game filter does that job better, because it shows the
matching legs rather than the games that hide them. Keeping both would leave two answers to "show me the `+EV` legs".

### Before

```mermaid
flowchart LR
  SIGNALS["Signal checks"] -->|"yes or no (reason dropped)"| PICK["Pick board"]
  PICK -->|"tap signal chip"| PREVIEW["8-leg preview<br/>+ narrowed game list"]
  PREVIEW -->|"the rest"| DEADEND["Open each game"]
```

### After

```mermaid
flowchart LR
  SIGNALS["Signal checks<br/>(reason kept)"] -->|"counts"| PICK["Pick board<br/>(chips + every game)"]
  SIGNALS -->|"legs and reasons"| SCREEN["NEW: Signals screen<br/>(tabs, filters, sort)"]
  PICK -->|"tap signal chip"| SCREEN
  SCREEN -->|"+ Add, stay in the list"| SLIP["Current slip"]
  SCREEN -->|"tap leg"| RESEARCH["Leg research"]
  RESEARCH -->|"Back"| SCREEN
```

This beats the obvious alternatives:

- **Show the full list inside the pick board.** No new screen, but tabs, filters, and sorts would crowd a board built
  for browsing by game.
- **Keep the 8-leg preview and add a reason line.** Friends would still hunt game by game for the other 17
  `Promising Picks` or 240 `Good Price` legs.

**Ratings:**

- **Complexity (`medium`):** The work crosses the signal rules, the board data, a new slip screen, and the old chip
  filter it replaces, and each must keep the same counts, Versus rules, and kickoff locks.
- **Risk (`medium`):** A mistake can mislead with a wrong reason or break a main path into adding legs, but it cannot
  lose data. Unit and route tests cover the rules and privacy; layout and tap behavior lean on the phone audit and a
  manual pass.

**Philosophy check:**

- **Better understood:** Each leg shows why it stood out, beside its Hit chance.
- **No push to bet more or chase:** One leg at a time, the slip's leg limit still applies, and no row urges anyone on.
  An empty tab is a fine answer and says so.
- **No claim to beat Vegas:** Results are "worth a closer look", never winners. A `Good Price` that only matches the
  market says so.
- **Five seconds on a phone:** One leg, one chance, one price, one reason per row.
- **Warn, never block:** Signals are advice. Every other leg stays available on the pick board.

## Overview

Signals now have their own slip-scoped screen. The pick board keeps its signal chips and counts, but each chip links to the Signals screen instead of filtering games and showing an 8-leg preview. The screen lists every unpicked match for a signal, explains why each leg matched, and lets friends filter, sort, add a leg, and open research without losing their place. The old `sig` filter and preview are gone.

### Before

```mermaid
flowchart LR
  LW["Loader.LoadWeek"] --> ROWS["Scored rows<br/>reason discarded"]
  ROWS --> PICK["Pick board<br/>signal chips + game list"]
  PICK -->|"tap signal chip"| PREV["Narrow games to matches<br/>+ 8-leg preview"]
  PREV -->|"those 8 legs"| ADD["Add a leg"]
  PREV -->|"every remaining leg"| HUNT["Open each game to find it"]
```

### After

```mermaid
flowchart LR
  LW["Loader.LoadWeek<br/>rows + games + stats"] --> SLATE["BuildSlate<br/>counts"]
  SLATE --> PICK["Pick board<br/>chips + every game"]
  PICK -->|"tap signal chip"| SCREEN["Signals screen<br/>tabs, filters, sort"]
  LW --> LIST["BuildSignalList<br/>filter, sort, limit, reasons"]
  READ["analyzer.ReadMarket"] --> LIST
  CUES["board.RowStatsCues"] --> LIST
  LIST --> SCREEN
  SCREEN -->|"Add leg"| SLIP["Current slip<br/>row stays in place"]
  SCREEN -->|"tap leg"| RESEARCH["Leg research"]
  RESEARCH -->|"Back"| SCREEN
  TRAY["Tray removal"] -->|"board-updated refetch"| SCREEN
```

## Consequences

- **Easier:** Every match for a signal is reachable on one screen, with a true reason beside the price and Hit chance. Counts match the chip because the screen and chips share `countSignals` and the same window.
- **Easier:** Adding a leg no longer leaves the list. The row is marked added, and research links return to the same tab, filters, and sort, including Build visits.
- **Easier:** The pick board and Build are simpler. Their game list is no longer narrowed by a signal, and the old filter, preview, and explainer code are removed.
- **Harder:** Reason wording must stay truthful as analyzer and cue rules change. `Good Price` allows legs that only match the market or have no market read, so the wording has to keep choosing the unflattering case when it is true.
- **Harder:** The screen carries three-line rows, tabs, a filters disclosure, and a note within strict phone height budgets. The audit catches row height and starting position, but reason clipping and the disclosure layout need manual checks.
- **Harder:** Friends who used a chip to narrow the pick board to matching games now land on a separate list. The Signals game filter covers the need, but the board no longer narrows itself.
- **Revisit:** Whether Show more and tray-triggered refetches should preserve scroll position when added or removed rows drop out.
- **Revisit:** Whether a game needs a direct link into Signals with that game already selected, if friends miss the old board narrowing.

## Alternatives considered

- **Show the full signal list inside the pick board.** Rejected because tabs, filters, and sorts would crowd a screen built for browsing by game, and the board would carry two jobs.
- **Keep the 8-leg preview and add reason lines.** Rejected because friends would still have to open games one by one for the other matches, such as most of a 248-leg `Good Price` list.
- **Store reason text on `board.Row`.** Rejected because every pick page would build reasons for every row, including rows nobody opens on the Signals screen.
- **Add a second loader or cache for the screen.** Rejected because counts could drift from the chips and the extra path would duplicate the existing week load.
- **Use offset paging for Show more.** Rejected because adding a leg changes the offsets and can skip or repeat rows. The shipped list redraws a larger slice instead, accepting movement when added rows leave.
- **Use a live stream on the Signals screen.** Rejected because an idle open stream keeps the instance billed, and a list that reorders under a thumb invites a wrong tap. Tray changes refetch the list; other updates arrive on the next load.
- **Keep the board's `sig` filter alongside the new screen.** Rejected because two screens would answer "show me the `+EV` legs" differently and keep duplicate filter code.

## Implementation notes

- `signalsState` could not give every parameter a name outside `pickFields`: `sig` was already owned by `pickState`. The screen keeps `sig` as designed and clears the wrapped `pickState.Signal`, so the retired board filter cannot leak into Signals state or URLs.
- `ReadMarket.Compared` is false when odds are missing or invalid as well as when fewer than the minimum books priced the leg. That preserves the existing nil-row behavior. `HoldPct` is in percentage points, and unknown hold never falls back to the baseline estimate.
- `BuildSignalList` treats a missing or unknown signal as `+EV`, a non-positive limit as no limit, and an unknown sort as strength. The good-side key-number check reuses the board's existing `isStarterKeyNumber`; the analyzer helper stayed unexported.
- `Good Price` wording is deliberately asymmetric. Better-than-median and median-match rows show the numeric hold, while `, low hold` appears only on worse-than-median rows when hold is known and at or under 5%. Unknown hold is omitted.
- The no-lines state appears only while a game in the slip's scope is still upcoming. All-kicked-off and empty scopes fall through to the signal's empty state.
- `#signals-body` skips `HX-Push-Url` on its own `board-updated` refetch so tray changes do not add history entries.
- The Signals screen hides the shared tray's Boost bar because that form swaps `#pick-body`. The active Boost goal still rides along in `#pick-state`.
- Show more redraws from the top. Rows marked added disappear on the next redraw, so the list can move up by that many rows.
- The list covers main lines only, matching what the chips count. Alternate lines remain out of scope, and legs are added one at a time.
- The note markup needed a flex `<div>` rather than a `<p>` around `term-tip`: `<details>` is invalid inside a paragraph and pushed the first row past its top budget. The phone audit now checks Signals row heights and first-row position, but not reason clipping or the Filters disclosure at 360px.
- A `term-tip` inside paragraph markup is a repeat hazard for future compact rows. Keep disclosures outside `<p>`.

## Follow-ups

- Extend `scripts/phone-audit.mjs` to check that Signal reason text is not clipped and that the Filters disclosure fits and opens inside the viewport at 360px, 412px, and 448px.
- If friends miss the old game narrowing, add a link from a game on the pick board or detail to Signals with that game's `gm` already selected, and test the return path with the game filter intact.
- Improve Show more and removal refetches so the list keeps its scroll position when added or removed rows drop out, using a stable cursor or scroll anchoring without reintroducing skipped rows.
- Revisit whether the Signals screen needs a cheap refresh when returning to a stale tab, without adding an SSE stream or a new scheduled job.

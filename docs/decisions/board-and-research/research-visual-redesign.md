---
id: adr-research-visual-redesign
title: Streamline research pages and visual previews
type: decision
summary: Consolidate player and team research pages and in-page previews so the most useful chart and price comparison sit at the top of a phone screen without repeating facts.
area: board-and-research
touched:
    - internal/db
    - internal/research
    - internal/web
    - web/static
    - web/tailwind
    - web/templates
related:
    - analyzer
    - docs-hub
    - routes
    - slips
closed: "2026-12-30"
---

# Streamline research pages and visual previews

## Context

Every time a friend taps a player prop or team line to check if it makes sense, the research screen makes them scroll
past repeated cards before seeing a chart. On a phone, the player bet research page prints the player portrait, matchup,
and kickoff twice (once in the bet header, again inside the embedded player card), repeats book prices across three
separate blocks, and lists last-5 hit rates and medians across four different widgets before the game-log bar chart
appears roughly two screens down.

Team line research has the same problem. It repeats the matchup and market line in a one-tile grid below the header,
stacks two separate team EPA rank cards instead of pairing each offense against the defense it actually faces, and
offers no recent game-by-game margin or total visual.

In-page research dropdowns are also split across two inconsistent layouts. Board previews use a one-dimensional dot bar
plus four text boxes and repeat the bet's own price, while live slip leg previews show a mini bar chart for players and
a dense six-column text table for team EPA. Both make a casual bettor read prose and tables before seeing the picture.

## Goals and non-goals

**Why now:** Research pages and inline previews are the main place friends check a pick on Sunday before locking a slip.
Tightening the hierarchy and replacing repeated text with direct visuals makes every check readable in five seconds on a
phone.

**Goals:**

- **One top card per research page:** Combine the bet summary, Hit chance beside every price, FanDuel vs. DraftKings
  comparison, Fair reference estimate, and add-to-slip action into one non-repeating header, with all-book prices behind
  a single disclosure.
- **Hero visual above the fold:** Place the primary chart directly under the header—an interactive game-log bar chart
  with correlated-stat overlay toggles and tap-to-inspect details for players, and a head-to-head EPA matchup chart plus
  recent game margin/total bars for team lines.
- **Visual-first usage and shape:** Pair player range and actual-vs-expected bars with compact usage tiles that include
  L5 trend sparklines.
- **Unified visual dropdowns:** Use one consistent, visual-first in-page preview layout across both the pick board and
  slip legs—mini L5 bar chart for players, head-to-head EPA matchup bars for team lines—without repeating the tapped
  row's own price or name.
- **Philosophy alignment:** Every price keeps its Hit chance as a percent (`%`), every betting or stat term stays one
  tap from a plain-English explainer, and nothing nudges anyone to bet more or claims to beat Vegas.

**Non-goals:**

- **Interactive alt-line scrubber:** Dragging the chart line across alternate lines is niche and adds ongoing state
  complexity, so it stays out of scope.
- **New paid data sources or schema changes:** Every chart, sparkline, and recent team margin/total view builds strictly
  from data already cached in SQLite.
- **Analyzer or grading rule changes:** Hit chance, Price tag, Fair reference, and construction linter logic stay
  unchanged.

## Decision

Rebuild the player and team research pages and their in-page dropdowns around a single top summary card, an
above-the-fold hero visual, and collapsible detail sections, while unifying the board and slip-leg preview dropdowns
onto the same visual-first layout.

### Before

```mermaid
flowchart TD
  subgraph Page["Research Page (Before)"]
    H1["Bet Summary Card (Name, Odds, Matchup)"]
    P1["FD vs DK Snapshot Card"]
    S1["Why This Line Is Here (Prose + List)"]
    E1["Orphan Actual vs Expected Card"]
    H2["Duplicate Player/Team Header + Matchup"]
    K1["L5 Hit + Season Hit + Beat Line + Range Cards"]
    U1["Static Usage Tiles / Separate Team EPA Boxes"]
    C1["Game Log Bar Chart (Below the Fold)"]
    P2["All Books Disclosure (Repeats 3 Summary Cards)"]
    H1 --> P1 --> S1 --> E1 --> H2 --> K1 --> U1 --> C1 --> P2
  end

  subgraph Previews["In-Page Dropdowns (Before)"]
    BP["Board Preview: 1D Dot Bar + 4 Text Tiles + Repeated Odds"]
    LP["Slip Leg Preview: Mini Bars (Player) / 6-Col EPA Table (Team)"]
  end
```

### After

```mermaid
flowchart TD
  subgraph Page["Research Page (After)"]
    H["Unified Header: Selection, Hit Chance %, FD vs DK, Fair Ref, + Add, All-Books Toggle"]
    HERO["Hero Visual (Above the Fold): Interactive Game Log + Overlay (Player) / Head-to-Head EPA + L5 Margins (Team)"]
    READ["One-Line Plain-English Takeaway"]
    SHAPE["Shape & Usage Sparklines (Player) / Conditions & Key Injuries (Team)"]
    OPP["Opponent Defense Chart (Player)"]
    MORE["Collapsed Disclosures: Drivers, All Books List, More in Game"]
    H --> HERO --> READ --> SHAPE --> OPP --> MORE
  end

  subgraph Previews["Unified In-Page Dropdown (After)"]
    PP["Player Dropdown: 1-Line Read + Mini L5 Bars + Usage Strip + FD/DK/Fair"]
    TP["Team Dropdown: 1-Line Read + Head-to-Head EPA Bars + Weather/Injuries + FD/DK/Fair"]
  end
```

**Why this beats the alternatives:**

- **Trimming text in place without reordering** would still leave the main chart below two screens of summary boxes and
  keep the board and slip-leg dropdowns out of sync.
- **Adding a client-side charting library** would add bundle weight and break the server-rendered Go/HTMX architecture;
  inline SVG overlays, sparklines, and lightweight tap/toggle handlers keep pages fast and deterministic.

**Ratings:**

- **Complexity is `medium`** because the change coordinates data shaping across the research service, web view models,
  shared HTML templates, and lightweight client-side chart interactions while preserving existing HTMX swaps,
  `price-chance` invariants, and Versus privacy rules.
- **Risk is `medium`** because it restructures high-traffic research templates and interactive DOM controls where visual
  layout and client-side toggles are only partially exercised by Go template and unit tests, though no persistent state
  or grading math changes.

## Overview

### Before

```mermaid
flowchart TD
  subgraph PageBefore["Research Pages (Before)"]
    B1["Bet Summary Card"] --> B2["FD vs DK Snapshot Card"]
    B2 --> B3["Why This Line Is Here (open prose)"]
    B3 --> B4["Orphan Actual vs Expected Card"]
    B4 --> B5["Duplicate Player/Team Header + Matchup"]
    B5 --> B6["L5 / Season / Range / Usage Cards"]
    B6 --> B7["Game Log Bar Chart (below the fold)"]
    B7 --> B8["All Books Disclosure (repeats 3 summary cards)"]
  end

  subgraph PreviewsBefore["In-Page Dropdowns (Before)"]
    PB1["Board Preview: dot bar, 4 text tiles, repeated own price"]
    PB2["Slip Leg Preview: mini bars (player) / 6-column EPA table (team)"]
  end
```

### After

```mermaid
flowchart TD
  subgraph PageAfter["Research Pages (After)"]
    A1["Unified Top Card: selection, Hit chance %, FD vs DK, Fair reference, + Add, All Books"] --> A2["Hero Visual: Game Log bars + tap strip + overlay toggles (player)<br/>or Head-to-Head EPA + L5 Margin/Total bars (team)"]
    A2 --> A3["Shape and Usage Card with sparklines (player)<br/>or Conditions and Key Injuries (team)"]
    A3 --> A4["Opponent Defense Chart (player)"]
    A4 --> A5["Collapsed Disclosures: Drivers, Overall EPA ranks, More in Game"]
  end

  subgraph PreviewsAfter["Unified In-Page Dropdowns (After)"]
    PA1["Shared visual-first preview: 1-line read, mini L5 bars or EPA matchup bars,<br/>context strip, FD/DK/Fair pricing (board), filtered driver rows"]
  end
```

## Consequences

- Easier: checking a pick on a phone. The unified top card and hero chart sit above the fold on both player and team research pages, and every price still carries its Hit chance as a percent.
- Easier: keeping board and slip-leg previews in step. Both now render the same shared player-chart, EPA-matchup, and pricing partials, and story drivers are filtered by stable keys instead of display labels.
- Easier: extending research visuals. Team EPA pairings, recent-form bars, usage sparklines, and correlated-stat overlays are computed in read-only research models from cached SQLite data, with no new API calls or schema changes.
- Harder: changing research templates safely. The pages now carry many `data-*` hooks and delegated client-side bar, overlay, and view-toggle handlers that Go template tests only partly exercise, so layout or interaction edits need a real phone-width check.
- Harder: reasoning about team-total charts. Total bars for a team-total bet plot the focus team's own score under a `Team totals` heading, while game-total bets still plot combined points, so the same chart model serves two different definitions.
- Revisit: live slip-leg previews still omit pricing and keep the older `Full player research` / `Full game research` link labels, so the board and slip-leg dropdowns are not yet identical.
- Revisit: team-total recent-form bars have no closing-line O/U pill because cached historical totals are combined game lines, and preview injury pills intentionally stop at two designations with no `+N more`.

## Alternatives considered

- **Trimming text in place without reordering.** Rejected because the main chart would stay below two screens of summary boxes and the board and slip-leg dropdowns would remain out of sync.
- **A client-side charting library.** Rejected to avoid bundle weight and keep the server-rendered Go/HTMX architecture; inline SVG and lightweight vanilla JS cover the same interactions deterministically.
- **An interactive alt-line scrubber.** Left out as a non-goal: dragging the chart line across alternate lines is niche and adds state complexity.
- **Plotting combined game points on team-total bars against the team-total line.** Initially plausible since the chart data already had combined totals, but rejected in the final fix: the line, O/U outcome, bar heights, and summary must all describe the same number, so team-total bars now use the focus team's own score and drop the combined closing-total pill.
- **Separate preview layouts per surface.** Rejected in favor of shared partials and a single visual-first hierarchy, with `PropBar` kept only as a one-line fallback when no player chart exists.
- **Server-side label-string matching for redundant preview drivers.** Replaced with stable driver keys so copy changes cannot silently break the filtering.

## Implementation notes

- `db.Store.SettledGamesBeforeWeek` did not actually select final scores despite the design assuming it did; `home_score` and `away_score` were added to the read query with no schema change.
- `embedded=1` on the player research route is honored only for HTMX requests. A plain visit to a swap link still renders the self-contained page with its header and matchup strip, while embedded mode keeps a compact metadata line for injuries, games played, spread/O-U, and weather.
- Charts degrade to absent rather than empty: the team form chart needs at least two settled games with scores, EPA matchups need fresh EPA data, and sparklines and correlated overlays skip missing, short, or flat series.
- On the team form chart, only margin and total bars open the detail strip; EPA matchup bars are static. The `Overall EPA ranks` disclosure stays collapsed and reuses the existing rank spectrum.
- Preview injury pills show at most two key designations, the preview player chart is always the default L5 window, and previews omit the tapped row's own price.

## Follow-ups

- Bring live slip-leg previews onto the board preview's pricing row and `Full breakdown & charts` link label by building `BetPricing` for leg preview loaders, so both dropdowns share one layout.
- Add historical closing team-total lines to the team form chart so team-total bars can show O/U closing pills without reusing the combined game total.
- Decide whether preview injury pills should carry a `+N more` affordance, then add it to the shared partial and tests if so.
- Add a browser-level test for the bar-tap strip, overlay toggles, and team chart switches so phone-width interaction regressions are caught outside manual checks.

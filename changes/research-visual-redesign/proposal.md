---
slug: research-visual-redesign
status: implementing
created: "2026-12-29"
summary: Consolidate player and team research pages and in-page previews so the most useful chart and price comparison sit at the top of a phone screen without repeating facts.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-30T03:48:38Z"
area: board-and-research
complexity: medium
risk: medium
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

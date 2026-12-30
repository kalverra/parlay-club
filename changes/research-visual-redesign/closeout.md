# Close-out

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

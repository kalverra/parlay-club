# Close-out

## Overview

```mermaid
flowchart LR
  subgraph Pick["Pick Board"]
    ROW["Leg Row: line, odds, Hit chance, Price tag, ComboWarning\n(no priced-in pills or ? badges bubble)"]
  end

  subgraph Research["Consolidated Research"]
    CARD["Explorer Card\n(+ Add + native <details> toggle)"]
    PREVIEW["GET /research/bet/preview\n(click once, inline thesis + <=5 drivers + FD/DK strip)"]
    DETAIL["GET /research/bet\n(shared thesis + expanded drivers above charts)"]
    CARD -->|"1st tap (lazy HTMX)"| PREVIEW
    PREVIEW -->|"2nd tap (Full breakdown & charts)"| DETAIL
  end

  subgraph Shared["Zero-Credit SQLite Seam"]
    CTX["resolveBetContext + buildBetLineStory"]
  end

  PREVIEW --> CTX
  DETAIL --> CTX
  ROW -->|"Research link"| Research
```

## Consequences

- **Easier:** Evaluating a leg on mobile without losing scroll position, because the native `<details>` disclosure lazy-loads the line thesis, drivers, and FD vs. DK snapshot inline.
- **Easier:** Keeping the inline preview and detailed breakdown in sync, because `resolveBetContext` and `buildBetLineStory` share one zero-credit SQLite path.
- **Easier:** Maintaining `ApplySignals` and matchup sorting, because priced-in badge scoring and explorer `SignalCounts` filtering are gone while `Row.ComboWarning` and opposing defense EPA sorting remain.
- **Harder:** Filtering the Research explorer by qualitative traits like *Role bump* or *High volume*, since the `Signals` chip bar and `?signal=` filtering were removed.
- **Revisit:** Whether standalone `/research/games/{id}` and `/research/players/{espnID}` routes can be retired or folded in once unmatched-player repair and fallback links for kicked-off or `OTHER` legs have another home.

## Alternatives considered

- **Renaming priced-in pills instead of removing them:** Rejected because even softer labels on pick buttons imply a hidden edge; moving role, usage, injury, and matchup facts into a neutral *"Why this line is here"* preview gives honest context.
- **Jumping straight from explorer cards to `/research/bet`:** Rejected because full-page navigation on a phone loses scroll position and slows browsing; a two-tier inline preview then detailed view keeps the list light while preserving one-tap access to charts and all-book tables.
- **Pre-rendering previews on every explorer card:** Rejected because loading up to 50 player game logs and injury reports per filter click would bloat phone HTML and slow renders; lazy-loading on first tap via `hx-trigger="click once"` keeps initial renders light and re-toggles instant.
- **Custom JS accordion instead of native `<details>`:** Rejected because `<details>` works with HTMX out of the box, preserves keyboard and screen-reader semantics, and avoids new client-side state.
- **Keeping `Fits slip` as a row pill:** Rejected because *Best fits for this slip* and the Construction linter already surface slip correlation with full context, so dropping all four row pills eliminated the mixed badge pipeline in `internal/board/signals.go`.
- **Keeping *Full player sheet* and *Full game sheet* links on cards and `research_bet.html`:** Rejected because three competing links split single-leg evaluation across separate sheets; removing them from cards and `research_bet.html` while keeping the standalone routes mounted avoids collateral regressions.

## Implementation notes

- Removing `Row.Badge`, `PlayerGroup.Tags`, and explorer `Signal*` symbols from `internal/board` broke compilation in `internal/web/pick.go` and `internal/web/research.go` and invalidated `sys-badges` and `badges` assertions in the docs tests, so those minimal compile and test updates landed in Phase 1 alongside the board changes.
- `BetLineStory` and `GET /research/bet/preview` read strictly from cached SQLite tables and cap preview drivers at up to five rows; legs without cached game logs, nflverse weeks, or injury reports show fewer drivers, and missing or kicked-off selections render an inline empty state instead of an error.
- Legacy `?signal=` query parameters on `GET /research/explore` are silently ignored (returning HTTP 200 with normal results and no `signal=` push URL) so old bookmarks do not fail.

## Follow-ups

None.

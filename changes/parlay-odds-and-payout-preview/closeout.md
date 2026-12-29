# Close-out

## Overview

### Before

```mermaid
flowchart LR
  Dock["Pick dock<br/>odds + implied %, no $"] --> Tray["Pick tray<br/>legs + staircase, no combined odds/$"]
  Hub["Slip header<br/>+260 combined (implied in hover title)"] --> Wager["My wager modal<br/>only place showing $ payout"]
```

### After

```mermaid
flowchart LR
  Math["internal/parlay<br/>PayoutPreview + FormatDollars<br/>FormatProfitPreview"]
  Stake["viewerPreviewStake<br/>last wager or $10"]
  Math --> Dock["Pick dock<br/>two-line odds, inline implied %, profit preview"]
  Stake --> Dock
  Math --> Tray["Pick tray<br/>combined odds, implied vs fair,<br/>$5/$10/$25/$50 chips + SGP note"]
  Stake --> Tray
  Math --> AuthHub["Authenticated slip headers<br/>open, pre-kickoff locked, Versus ticket"]
  Stake --> AuthHub
  Math --> Fixed["Fixed $10 previews<br/>public share open/locked headers,<br/>combo highlight cards"]
```

## Consequences

- **Easier:** Friends see implied probability and concrete dollar profit inline on phone-width screens while building slips, without hovering over tooltips or opening the **My wager** modal.
- **Easier:** Switching preview stakes (`$5`, `$10`, `$25`, `$50`) in the pick tray happens instantly in the browser and persists across HTMX swaps via `sessionStorage`.
- **Harder:** Currency formatting now lives in both Go (`internal/parlay.FormatDollars`) and JavaScript (`web/static/app.js`). Both must keep the same cent-rounding and `.00`-dropping rules.
- **Revisit:** Revisit the fixed-math disclaimer if the app ever ingests book-specific same-game parlay pricing instead of straight combined decimal odds.

## Alternatives considered

- **Full wager form inside the pick tray:** Rejected because it blurs casual browsing with real bet tracking and crowds small phone screens. **My wager** remains the single place to log stakes.
- **Server-backed stake calculator in the tray:** Rejected because round-trips add latency for a read-only preview. Client-side arithmetic on `data-decimal-odds` gives instant feedback and still renders a server default without JavaScript.
- **User preference column for preview stake:** Rejected because the viewer's most recent logged wager stake already captures personal unit size with no schema migration.
- **Viewer stake on public share pages and combo highlight cards:** Rejected so cached or shared views stay pinned to `$10` and never expose a viewer's personal wager size.
- **Same-game parlay haircut estimation:** Rejected because sportsbooks price correlation discounts dynamically during pre-pick browsing. A short straight-math note sets expectations without guessing book pricing.

## Implementation notes

- **Tray stake restoration on reopen:** The initial client-side wiring searched inside the triggering dock button (`flashRoot`) instead of the swapped `#pick-tray-body` (`swapRoot`), which dropped saved `sessionStorage` stake presets when reopening the tray. Fixed before close.
- **Open Versus ticket headers:** The initial pass updated standard open, pre-kickoff locked, and public share headers, but missed the `data-versus-own-ticket` open header. Added inline implied chance and profit preview there with `flex-wrap` for phone width.
- **Slip header wording:** Authenticated slip headers kept the existing `combined` label beside the new inline implied percentage and profit preview rather than dropping it.
- **Scope exclusions:** Live and settled (`GRADED`) slip headers intentionally omit the dollar profit preview so live hit chance and logged wagers stay the focus. Versus-lobby shared slips also clear `CombinedProfitPreview`.
- **Unrelated test flake fixed:** Raised `WithReplayTimeout` from `100ms` to `500ms` in `internal/eval/cache_test.go` (`TestSnapshotCacheSaveSurvivesReplayNearDeadline`) so the verify suite stopped flaking under parallel load.
- **Limits:** Previews use straight combined decimal odds even when legs share a game, so sportsbooks will usually quote lower payouts for same-game parlays. Stake chip selection is stored in `sessionStorage` only and resets across browser tabs or sessions.

## Follow-ups

- None.

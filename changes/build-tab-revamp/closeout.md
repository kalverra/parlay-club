# Close-out

## Overview

### Before

```mermaid
flowchart LR
  TAB["Research tab (/research)"] --> SEARCH["Search + dropdowns + filter chips"]
  SEARCH --> FLAT["Flat bet cards"]
  FLAT -->|"tap each card"| DETAIL["Bet / Player sheet"]
  FLAT -->|"modal add"| SLIP["Separate slip screen"]
```

### After

```mermaid
flowchart LR
  TAB["Build tab (/build, /research alias)"] --> SHELL["Draft-first #build-workbench<br/>(phone dock / desktop column)"]
  SHELL --> SWITCH["HTMX view switcher"]
  SWITCH --> FITS["Best Fits (default)<br/>(strict +EV, Auto-Finish, visual proofs)"]
  SWITCH --> SCRIPTS["Game Scripts<br/>(1 top leg/game, collapsed SGP stack)"]
  SWITCH --> EXPLORE["Explore<br/>(search + filters + slip impact)"]
  FITS --> CARDS["Proof cards + shared term-tip legend"]
  SCRIPTS --> CARDS
  EXPLORE --> CARDS
  CARDS -->|"1-tap add / batch / remove<br/>(OOB #build-workbench)"| SHELL
```

## Consequences

- **Easier:** Members discover picks, check live Parlay grade/pacing/conflict deltas, and assemble a solo Draft or club slip in one screen instead of hopping between Research, modals, and the pick board.
- **Easier:** Strict `+EV` badges (`>= 0.5%` on `sharp`, `consensus`, or `two_way` `FairRef` sources) and glossary-backed `term-tip` pop-ups explain value and stat terms in plain language without drifting from `/docs/glossary`.
- **Harder:** Keeping `/build` and `/research` fast and under the 150 KB HTML cap requires bounding `analyzer.ReviewSlip` calls (prefiltered pools in `Best Fits`, `Game Scripts`, and `Explore`) and keeping `term-tip` pop-ups in a shared legend strip instead of repeating them on every card.
- **Harder:** Target-slip resolution must route every read through `slips.LoadView` / `slips.LoadViews` and normalize stale `?slip_id=` parameters across tabs and `Hx-Push-Url` to preserve Versus privacy and avoid broken links.
- **Revisit:** Revisit the `0.5%` `+EV` floor and the shared `term-tip` legend placement if real use shows tight markets hide useful small edges or phone readers want pop-ups directly inside each card.

## Alternatives considered

- **Keep Research as a standalone search-first screen:** Rejected because members still had to bounce to the pick board to see how a leg affects grade, pacing, or conflicts.
- **Client-side JS framework for the workbench:** Rejected in favor of HTMX OOB `#build-workbench` swaps and server-rendered HTML/CSS, matching the rest of the app and avoiding duplicated analyzer logic.
- **Show `+EV` on one-way ATD estimates (`FairSourceOneWayEst`) or relax it into a loose badge:** Rejected because an assumed static hold would produce misleading `+EV` badges and hurt trust.
- **Lead Game Scripts with same-game parlay stacks:** Rejected because books tax correlated SGP payouts; each script leads with one clean cross-game leg and tucks any Green-lint SGP pair behind a collapsed disclaimer.
- **Add a duplicate `key-number` slug or repeat `term-tip` pop-ups on every card:** Rejected to avoid duplicate `/docs/glossary` entries and keep phone HTML payloads well under 150 KB.

## Implementation notes

- `analyzer.ComputeEV` adds a `1e-9` float boundary slack (`evBoundarySlack`) so exact boundaries like `0.50` fair probability at `+101` evaluate as `Positive: true` instead of failing on IEEE 754 rounding.
- Reused the existing `key-numbers` (plural) glossary slug and existing `add-leg` / `add-all-legs` `data-track` names so `/docs/glossary` stays duplicate-free and `TestTemplatesMarkEveryButtonAndSavingControl` does not fail on unused allowlist entries.
- Full open slips remain visible and selected in `#build-slip-select` with Slip Impact previews, while disabling `+ Add` (`AddPostURL` gated on `slips.StepPick`).
- All Build add and batch forms preserve `is_alt` consistently with Explore, and `Best Fits` / `Game Scripts` score and sort candidates before bounding `analyzer.ReviewSlip` evaluations.
- Limits: `/build` and `/research` read only cached SQLite feeds (early-week slates degrade to game lines and available signals with a "Load props" prompt), `Best Fits` caps default output at `15` cards, and `Explore` enriches up to `30` cards with Slip Impact deltas.

## Follow-ups

- Do a manual phone-width (375 px) and wide-desktop pass on the sticky bottom dock, slide-up tray, and `<details>` `term-tip` pop-ups on mobile Safari to verify there is no double-tap or scroll-trap friction.
- Add a "Show more" control to **Best Fits** if slates with more than 15 strong candidates feel truncated in practice.

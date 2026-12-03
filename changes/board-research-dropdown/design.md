# Design: Add quick research dropdown to game pick board

## Context

`internal/web/pick.go` builds pick-board view models (`PickRowView` in `pick-option` and `pick-ou-option` in
`web/templates/partials.html`), and `internal/web/slips.go` builds highlight leg view models (`LegHighlightView` in
`highlights-strip` in `web/templates/partials.html`). Today those rows set `ResearchURL` via `betResearchHref`, which
renders a plain `<a href="...">Research &rarr;</a>` link that navigates straight to `/research/bet`.

Meanwhile, slip leg rows (`internal/web/slips.go` and `web/templates/partials.html`) already use `<details>` to
lazy-load `/research/bet/preview` (`betPreviewHref` in `internal/web/research.go`) with `hx-trigger="click once"`,
showing line drivers inline with a "Full research →" link.

The game-level header link in `pick-detail` (`Research →` -> `/research?game_id=...`) is a game sheet, not a single bet,
so it stays a direct link.

```mermaid
flowchart LR
  SLIP["Slip leg row"] -->|"ResearchPreviewURL"| PREVIEW["/research/bet/preview"]
  PICK["Pick-board row (PickRowView / LegHighlightView)"] -->|"ResearchURL only"| FULL["/research/bet"]
  PREVIEW -->|"Full research →"| FULL
```

## Approach

Add `ResearchPreviewURL` to `PickRowView` in `internal/web/pick.go` and `LegHighlightView` in `internal/web/slips.go`,
populated alongside `ResearchURL` using `betPreviewHref` for non-`OTHER` markets. Extract a shared template partial
(`bet-research-control`) in `web/templates/partials.html` that renders the `<details>` lazy-load dropdown when
`ResearchPreviewURL` is non-empty and falls back to the direct `ResearchURL` link otherwise.

### Data flow

```mermaid
sequenceDiagram
  participant Browser
  participant PickRow as "Pick-board row (<details>)"
  participant Preview as "GET /research/bet/preview"
  participant Full as "GET /research/bet"

  Browser->>PickRow: Tap "Research ▾"
  PickRow->>Preview: HTMX hx-get (click once)
  Preview-->>PickRow: Inline drivers HTML + "Full research →"
  Browser->>Full: Optional tap "Full research →"
```

### Template placement and phone layout

- In `pick-ou-option` (`web/templates/partials.html`), the `<details>` element sits in the flex-wrap row beside
  `leg-review-pills` with `min-w-0 open:basis-full` so opening the dropdown drops the preview panel onto a full-width
  row below the pills and button without squishing the Over/Under card.
- In `highlights-strip` and `pick-option`, the same shared partial renders beside `leg-review-pills` with
  `min-w-0 open:basis-full`, so the expanded preview spans the card width cleanly on phone screens.
- Using `<details>` + `hx-trigger="click once"` avoids custom JS state, preserves scroll position on the board, and
  makes zero extra paid API calls (the preview endpoint reads cached signals and odds only).

### Trade-offs

- A shared `bet-research-control` partial avoids duplicating the `<details>` markup across slip rows and the three
  pick-board row variants. Slip rows keep their pill styling (`rounded-full border`), while pick-board rows can pass a
  compact link/pill flag or use the same compact trigger so visual hierarchy stays balanced.

## Verification

- Automated tests: `go generate ./...`, `golangci-lint run ./...`, and `go test ./...` (including `internal/web` board
  and preview handler tests verifying `ResearchPreviewURL` is populated on `PickOptionView` and `/research/bet/preview`
  renders valid drivers HTML for board selections).
- Behavioral checks:
  - Single pick-row, paired Over/Under row, and board highlight row each render a `<details>` research dropdown when
    `ResearchPreviewURL` is set, and fall back to `<a href="{{.ResearchURL}}">` when empty.
  - Opening the dropdown fires `GET /research/bet/preview` once, populates `[data-bet-preview-body]`, and includes a
    working link back to `/research/bet` with `from` preserving the board URL.
  - Phone-width (`375px`) layout wraps the expanded preview onto its own full-width line without horizontal overflow.

## Risks

- **HTMX / `<details>` interaction on repeated board swaps:** If a board filter or `+ Add` action replaces `#pick-body`
  via HTMX, any open `<details>` state resets to closed; this is acceptable and matches slip-row behavior.
- **Narrow phone-width wrapping:** In `pick-highlights` (`flex-wrap`), `open:basis-full` must force the `<details>`
  container to wrap cleanly; verified via rendered HTML inspection and phone-width check.

## TODO

### Phase 1: Add quick research dropdown to pick-board rows

Complexity: low (follows the existing slip-row `ResearchPreviewURL` and `/research/bet/preview` pattern across
`internal/web/pick.go` and `web/templates/partials.html` with no new state machines)

Risk: medium (blast radius is limited to pick-board row UI, while Go unit tests do not execute live browser `<details>`
and HTMX swaps end-to-end)

- [x] Populate `ResearchPreviewURL` on `PickOptionView` in `internal/web/pick.go` for board and highlight rows using
  `betPreviewHref`, extract a shared inline-research disclosure partial in `web/templates/partials.html`, and wire
  `pick-row`, `pick-paired-row`, and `pick-highlights` to render it with `open:basis-full` plus tests in
  `internal/web/`.
- [x] Docs: update `docs/` board-and-research documentation if it describes pick-board row research links.

## Reviews

- [x] Final review: agy@gemini-4-neon-low

# Design: Compact clickable tags for Parlay grade and construction flags

## Key decisions

- **Approach:** Replace the full-width `slip-review` card and the duplicated pre-kickoff locked review block in
  `web/templates/partials.html` with one shared wrapping strip of native zero-JS inline-expanding `<details>` tags
  (using `open:basis-full` inside a flex-wrap container, matching `leg-review-pills` and `bet-research-control`), and
  mount that strip in the slip header/summary area above the legs on open slips (matching pre-kickoff locked slips).
  Ruled out a JS `<dialog>` bottom sheet so read-only share pages stay script-free and leg-scroll chips work directly.
- **Touches:** `web/templates/partials.html`, `web/tailwind/input.css` (and generated `web/static/app.css`), web tests
  (`analyzer_test.go`, `slips_test.go`, `share_test.go`, `pick_test.go`), and living docs (`docs/concepts/analyzer.md`,
  `docs/concepts/slips.md`). Must not change `internal/analyzer` math/copy, `SlipReviewView` semantics, or leg pills.
- **Done when:** Open, pre-kickoff locked, live, settled, pick tray, and shared slip views all render **Parlay grade**,
  **Sweat pacing**, and Red/Yellow/Green **Construction review** flags as one compact wrapping strip of clickable
  colored tags that expand their full receipts inline below the row, sitting in the header/summary above the legs on
  open slips and cleanly fitting 375 px phone screens in light and dark themes.

## Context

In `web/templates/partials.html`, `SlipReviewView` (produced by `newSlipReviewView` in `internal/web/review.go`) is
rendered in two different ways across six surfaces:

- `{{define "slip-review"}}` (lines 606–656) renders a full-width `ui-card` containing a full-width `parlay-grade`
  `<details>`, a full-width `data-pacing` box, and a `#construction-review` section of stacked `<article>` banners for
  every `LintView`. It is called at the bottom of live slips, open/settled slips, the pick tray, and both live and
  pre-live/settled shared slips (`/s/{token}`).
- Pre-kickoff locked slips (lines 990–1069) duplicate the markup inline inside the unified ticket card's summary strip,
  already rendering `Parlay` and `Pacing` as compact pills beside `CombinedOdds`, but still dumping full-width
  `<article>` banners for `Lints` directly underneath.

Every data hook (`data-slip-review`, `data-parlay-grade`, `data-parlay-receipt`, `data-parlay-row`, `data-pacing`,
`data-pacing-line`, `data-pacing-note`, `id="construction-review"`, `data-construction-review`, `data-lint`,
`data-lint-severity`) and semantic color class (`.grade-*`, `.lint-red`, `.lint-yellow`, `.lint-green` in
`web/tailwind/input.css`) already exists.

### Before

```mermaid
flowchart TD
  Review["SlipReviewView<br/>(Parlay, Pacing, Lints)"] --> Big["slip-review template<br/>bottom card + stacked banners"]
  Review --> Locked["Locked slip inline copy<br/>compact grade/pacing + stacked banners"]
  Big --> Surfaces["Open, Live, Settled, Tray, Share"]
```

## Approach

### 1. Shared compact `slip-review-tags` strip

Consolidate `slip-review` and `parlay-grade` in `web/templates/partials.html` around one shared tag-strip template
`{{define "slip-review-tags"}}`:

- **Empty guard:** Render nothing when `not (or .Parlay.Has .Pacing.Line .Lints)`.
- **Flex wrap container:** `<div class="flex max-w-full flex-wrap items-start gap-1.5" data-slip-review-tags>` so closed
  tags pack tightly into 1–2 rows on a 375 px phone, while any opened
  `<details class="group max-w-full open:basis-full">` expands cleanly to full width directly beneath its row without
  pushing sibling pills off-screen.
- **Parlay grade tag:**
  - `<details class="group max-w-full open:basis-full" data-parlay-grade="{{.Letter}}">`
  - Pill `<summary>` styled as a rounded full-border badge with `{{.Class}}` (hiding the default marker), showing
    `Parlay {{.Letter}} · {{.Score}}` and a rotating caret.
  - Expanded body (`data-parlay-receipt`): compact card with `Verdict`, help bubble (`/docs/grading#parlay-grade`), and
    `ul` of `data-parlay-row` items via existing `slip-review-row`.
- **Sweat pacing tag:**
  - When `.Pacing.Note` is non-empty: `<details class="group max-w-full open:basis-full" data-pacing>` with neutral pill
    `<summary>` showing `data-pacing-line` (`{{.Pacing.Line}}`) + caret, expanding a compact receipt with
    `data-pacing-note` and `/docs/grading#sweat-pacing` help bubble.
  - When `.Pacing.Note` is empty: compact non-expanding pill (`data-pacing`) with `data-pacing-line` and the help
    bubble.
- **Construction flag tags:**
  - Place `id="construction-review"` and `data-construction-review` on a `<div class="contents">` wrapper (or a minimal
    anchor wrapper that preserves flex wrapping) when `.Lints` is non-empty, so `#construction-review` links from the
    Parlay grade receipt still land cleanly.
  - Each `LintView` renders as
    `<details class="group max-w-full open:basis-full" data-lint="{{.Code}}" data-lint-severity="{{.SeverityKey}}">`:
    - Pill `<summary>` styled as a rounded full-border badge with `{{.Class}}` (hiding the default marker), showing a
      compact severity dot/label, `<span class="truncate">{{.Title}}</span>`, and a rotating caret.
    - Expanded body: bordered card tinted with `{{.Class}}` showing severity label, help bubble
      (`/docs/grading#lint-{{.Code}}`), `Title`, `Detail`, and clickable `#slip-leg-{{.LegID}}` leg chips.
- **`slip-review` wrapper:** Keep `{{define "slip-review"}}` as a thin `ui-card` wrapper around `slip-review-tags` (with
  `data-slip-review`) for surfaces that sit outside a header card (live, settled, pick tray, share).

### 2. Header placement on open slips and locked-strip deduplication

- **Open slips (`#slip-panel`):** Render `{{template "slip-review-tags" .Slip.Review}}` inside the open slip `<header>`
  card (with a subtle top hairline divider below the metadata / sibling switcher, inside a `data-slip-review` block),
  and remove the duplicate bottom `{{template "slip-review" .Slip.Review}}` when `.Slip.Open` is true. Settled non-live
  slips keep `slip-review` cleanly in the card flow without duplication.
- **Pre-kickoff locked slips:** Replace the duplicated inline `data-parlay-grade`, `data-pacing`, and
  `#construction-review` `<article>` stack in the locked summary strip with
  `{{template "slip-review-tags" .Slip.Review}}` right below/beside `CombinedOdds`, eliminating the duplicate markup.
- **CSS (`web/tailwind/input.css`):** Verify `.lint-red`, `.lint-yellow`, `.lint-green` look crisp as pill summaries in
  both light and dark themes (border, subtle tinted background, high-contrast ink) and rebuild `web/static/app.css` via
  `go generate ./...`.

### After

```mermaid
flowchart TD
  Review["SlipReviewView"] --> Tags["slip-review-tags [shared]<br/>Parlay pill · Pacing pill · Red/Yellow/Green pills"]
  Tags --> OpenLocked["Open & Locked slip headers<br/>(above legs)"]
  Tags --> Other["Live, Settled, Tray, Share<br/>(compact ui-card strip)"]
  Tags --> Inline["Tap any tag -> open:basis-full receipt (0 JS)"]
```

## Verification

- Standard verification (`go generate ./...`, `go test -short ./...`, `golangci-lint run ./...`, `good-vibes docs lint`)
  passes.
- **Server-rendered HTML tests:** Update/verify `internal/web/analyzer_test.go`, `slips_test.go`, `pick_test.go`, and
  `share_test.go` to assert that:
  - All `data-parlay-grade`, `data-parlay-receipt`, `data-pacing`, `data-construction-review`, `data-lint`,
    `data-lint-severity`, `#slip-leg-*` links, and `/docs/grading#lint-*` help bubbles still render.
  - Open slips render `data-slip-review` above member legs (not duplicated at the bottom).
  - Pre-kickoff locked slips render lint flags as `<details data-lint=...>` pills rather than stacked `<article>` cards.
  - Empty reviews (no grade, no pacing, no lints) still omit the container completely.
- **Phone visual check (sandbox):** Check open, locked, live, settled, tray, and share views at 375 px in light and dark
  themes: tap Parlay grade, pacing, and Red/Yellow/Green tags to confirm full-width inline expansion, zero horizontal
  overflow, and `#slip-leg-*` scroll links.

## Risks

- **`display: contents` anchor target quirk in Safari/WebKit:** Some mobile browsers ignore fragment scrolling to an
  element with `display: contents`. Mitigation: keep `id="construction-review"` on a non-`contents` wrapper (or on the
  shared `data-slip-review` container) so `#construction-review` links from the Parlay grade receipt scroll reliably on
  iOS Safari.
- **Existing tests asserting `<article ... data-lint>` or bottom-of-page ordering:** Update any structural HTML
  assertions in `analyzer_test.go` or `slips_test.go` to match the new `<details data-lint=...>` tag markup and
  open-slip header placement.

## TODO

### Phase 1: Unify slip-review into compact inline-expanding colored tags

Complexity: low (template consolidation using existing `SlipReviewView` fields, CSS tokens, and `open:basis-full`
`<details>` pattern)

Risk: medium (touches shared review markup across six mobile surfaces where wrapping and iOS Safari anchor behavior are
only partially covered by HTML tests)

- [x] Build the shared `slip-review-tags` partial in `web/templates/partials.html` (colored `<details>` pills for
      **Parlay grade**, **Sweat pacing**, and Red/Yellow/Green construction flags expanding inline receipts with zero
      JS), refine pill styling in `web/tailwind/input.css` + `go generate ./...`, and update `slip-review` to wrap it
      with updated tests in `internal/web/analyzer_test.go`, `pick_test.go`, and `share_test.go`.

### Phase 2: Mount tag strip in open-slip header, deduplicate locked strip, and update docs

Complexity: low (replaces duplicate locked-slip markup and moves open-slip `slip-review` into the header card)

Risk: medium (changes open and pre-kickoff locked slip layout order on mobile; requires verifying no duplicate review
sections and clean 375 px spacing)

- [x] Move the compact tag strip into the open-slip header card above the legs (removing the duplicate bottom review on
      open slips), replace the duplicated pre-kickoff locked slip review block with `slip-review-tags`, update
      `internal/web/slips_test.go`, and update `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium

# Close-out

## Overview

```mermaid
flowchart LR
  subgraph Before["Before"]
    B1["Open slip"] --> B2["Legs first, tall review card at bottom"]
    B3["Pre-kickoff locked slip"] --> B4["Compact grade/pacing pills + stacked flag banners"]
    B5["Live / Settled / Tray / Share"] --> B6["Tall review card at bottom"]
  end
  subgraph After["After"]
    A1["Open & Locked slips"] --> A2["Shared slip-review-tags in header above legs"]
    A3["Live / Settled / Tray / Share"] --> A4["Same slip-review-tags in compact ui-card"]
    A2 --> A5["Tap any tag -> inline details receipt (0 JS)"]
    A4 --> A5
  end
```

## Consequences

- Easier: Every review surface (open, pre-kickoff locked, live, settled, pick tray, and read-only share) renders one shared `slip-review-tags` partial with zero added JavaScript, removing drift between open and locked slip layouts.
- Easier: Members see the Parlay grade, Sweat pacing, and Red/Yellow construction heads-ups above the legs on open slips without scrolling past every pick on a phone.
- Easier: Leg jump chips inside an expanded flag receipt scroll directly to `#slip-leg-*` without dismissing a modal first.
- Harder: Fragment links depend on keeping `id="construction-review"` and `data-construction-review` on the non-`contents` flex wrapper rather than wrapping lints in `display: contents`.
- Revisit: If a single slip accumulates many construction flags, the wrapping tag strip could still push legs down on narrow phone screens and warrant grouping or collapsing lower-severity flags.

## Alternatives considered

- **JavaScript `<dialog>` bottom sheet:** Rejected because leg **Hit chance** and **Price tag** pills already use native inline `<details>` disclosures. A JS sheet would add client script, break parity on the read-only share view, and get in the way of leg jump chips scrolling to picks.
- **Compacting the review strip at the bottom of open slips:** Rejected because it would keep Red conflicts and Yellow heads-ups below the fold while members are building the ticket and leave open slips inconsistent with pre-kickoff locked slips.
- **`display: contents` wrapper for `#construction-review`:** Rejected because mobile Safari/WebKit can ignore fragment scrolling to elements with `display: contents`; the anchor lives directly on the non-`contents` flex wrapper instead.

## Implementation notes

- **No Tailwind source changes were needed:** The plan left room to tweak `web/tailwind/input.css`, but existing `.lint-red`, `.lint-yellow`, `.lint-green`, and `.grade-*` tokens already provide crisp borders, tinted backgrounds, and contrast across `paper-turf`, `redzone`, and `almanac`. Only the generated `web/static/app.css` was rebuilt.
- **Browser verification limit:** Automated server-rendered HTML tests cover the new markup, hooks, and empty-review omission, but live browser verification at 375 px in light and dark themes (including iOS Safari scrolling to `#construction-review`) was not run during implementation.

## Follow-ups

- Verify open, pre-kickoff locked, live, settled, pick tray, and shared slip views in a real browser at 375 px width across light and dark themes: tap Parlay grade, Sweat pacing, and Red/Yellow/Green tags to confirm full-width inline expansion, zero horizontal overflow, `#slip-leg-*` jumps, and iOS Safari scrolling to `#construction-review`.

# Proposed Changes Roadmap

Prioritized order for UI & wager-data changes in `changes/`. Check off items as each change is closed
(`good-vibes done <slug>` or merged to `main`).

## Wave 1: Design System & Audit Gate

Land these first so tokens, contrast rules, button tiers, and type roles are settled before restructuring screens.

- [x] **1. `contrast-safe-themes`** (`status: implemented`, accepted) — [proposal](contrast-safe-themes/proposal.md) |
      [design](contrast-safe-themes/design.md)
  - Named text/bg pairs, 4.5:1 across all 5 themes, retire 90 contrast allowances, 5-theme audit default.
- [x] **2. `one-accent-per-screen`** (`status: implemented`, accepted) — [proposal](one-accent-per-screen/proposal.md) |
      [design](one-accent-per-screen/design.md)
  - Primary/secondary/quiet action tiers, `<= 1` filled primary CTA per screen, enforced by phone audit.
- [x] **3. `type-scale-roles`** (`status: implemented`, accepted) — [proposal](type-scale-roles/proposal.md) |
      [design](type-scale-roles/design.md)
  - Three named type roles (`page title`, uppercase `section label`, `card title`) + contract test.

## Wave 2: Core Sunday Screens & Data Integrity

Can run `record-real-wager-odds` and `share-page-front-door` in parallel or ahead of Wave 2 screen restructures.

- [x] **4. `record-real-wager-odds`** (`status: implemented`, accepted) —
      [proposal](record-real-wager-odds/proposal.md) | [design](record-real-wager-odds/design.md)
  - Stop prefilling straight math in My Wager; add "price unknown"; capture straight-math baseline at save. (Urgent
    data-integrity fix; independent of CSS.)
- [x] **5. `week-now-and-club`** (`status: implemented`, accepted) — [proposal](week-now-and-club/proposal.md) |
      [design](week-now-and-club/design.md)
  - Restructure `/week` into `Now` (active slip, live strip, Pick-Em) + compact `Club` strip.
- [x] **6. `live-today-board`** (`status: implemented`, accepted) — [proposal](live-today-board/proposal.md) |
      [design](live-today-board/design.md)
  - Turn `/live` from slip index into per-game today board using existing streamed scores, plays, and chances.
- [x] **7. `pick-dock-slim`** (`status: implemented`, accepted) — [proposal](pick-dock-slim/proposal.md) |
      [design](pick-dock-slim/design.md)
  - Two-state pick dock (full on pick change, slim otherwise) with dynamic bottom reserve.
- [ ] **8. `share-page-front-door`** (`status: designed`, accepted) — [proposal](share-page-front-door/proposal.md) |
      [design](share-page-front-door/design.md)
  - Add 1-line explainer + return-path sign-in link to public share page. (Low complexity/risk; quick win anytime.)

## Wave 3: Badge & Leg-Row Interaction Chain

- [ ] **9. `price-tag-badge-explainer`** (`status: designed`, **NOT YET ACCEPTED**,
      `depends_on: chance-badge-explainer`) — [proposal](price-tag-badge-explainer/proposal.md) |
      [design](price-tag-badge-explainer/design.md)
  - Shared explainer popup for `Good Price` / `Fair Price` / `Rip Off` badges; action-wins-tap rule.
  - Note: Needs `good-vibes accept price-tag-badge-explainer` and verification that `chance-badge-explainer` is already
    landed.
- [ ] **10. `slip-leg-row-one-tap`** (`status: designed`, accepted, `depends_on: price-tag-badge-explainer`) —
      [proposal](slip-leg-row-one-tap/proposal.md) | [design](slip-leg-row-one-tap/design.md)
  - Make slip leg row a single tap target opening leg sheet; move Edit/Delete/Research/Take into sheet.

## Completed Outside Wave Sequence

- [x] **`tighten-promising-picks`** (`status: implemented`) — [proposal](tighten-promising-picks/proposal.md)
  - Require meaningful usage gap, exclude shaded hot-streak lines, and fix eval single-book noise.

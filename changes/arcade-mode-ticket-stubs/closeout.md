# Close-out

## Overview

Single-Player, Co-Op, and Versus now share one arcade look across every screen that names a mode, driven by per-theme
mode tokens and one `ModePresentation` value. The old `modeBadgeClass` string, legacy `ModeBadge` / `ModeClass`
fields, and muted mode pills are gone.

### Before

```mermaid
flowchart TD
  MODE["slips.EffectiveDisplayMode"] --> CLASS["modeBadgeClass<br/>(accent or muted gray pill)"]
  CLASS --> PILLS["Inline pills beside slate/week metadata<br/>on week, slip, manage, live, record"]
  HOME["home() handler<br/>(name + summary only)"] --> FLAT["group-list<br/>(solo and groups mixed)"]
  JS["app.js toggles bg-accent / text-*"] --> TOGGLE["slip.html<br/>2-button Co-Op / Versus toggle"]
  PILLS --> HIST["Recent Slips / Record Book<br/>(no mode column)"]
```

### After

```mermaid
flowchart TD
  MODE["slips.EffectiveDisplayMode"] --> PRES["web.ModePresentation<br/>(Key, Code, LogCode, Label, AriaLabel)"]
  TOKENS["--mode-solo/coop/versus tokens<br/>per theme + .ui-ticket-stub, .ui-mode-*"] --> CSS["web/tailwind/input.css"]
  PRES --> EMBLEM["mode-emblem / mode-log-emblem partials"]
  CSS --> EMBLEM
  PRES --> HOMEH["home() handler<br/>(members, headline mode, solo W-L streak)"]
  HOMEH --> HOMET["Home arcade select<br/>(1P hero + perforated group stubs)"]
  PRES --> TILES["slip.html<br/>.ui-mode-tile CO-OP / VERSUS"]
  JS["app.js sets value, aria-pressed, panel"] --> TILES
  EMBLEM --> RAILS["Week spotlight, slip & manage headers<br/>(mode rails, ticket stubs)"]
  EMBLEM --> BANNERS["Live & Upcoming cards<br/>(mode banners, privacy intact)"]
  EMBLEM --> LOG["Recent Slips & Record Book<br/>(fixed 1P/CO/VS column + outcome stamps)"]
```

## Consequences

- **Easier:** Telling a solo card, a Co-Op slip, and a Versus match apart at a glance on Home, Create, slips, Live, and
  history, across all three themes.
- **Easier:** Changing mode presentation in one place. `ModePresentation` feeds every emblem and banner, and the
  `mode-log-emblem` sibling reuses the same value for compact history codes.
- **Easier:** Keeping Versus outcome stamps consistent. Recent Slips and Record Book both go through the same ranking
  path and `versusOutcomeStamp`.
- **Easier:** Testing mode presentation and accurate `1P` vs `CO` history rows. `ModePresentationForTest` exposes the
  mapping, and one `slipMemberCounts` helper carries the per-slip member lookup and DB timing.
- **Harder:** Keeping `.ui-ticket-stub` notches looking right. They paint with `var(--page)`, so a stub must sit
  directly on the page canvas, not inside a `--surface` card.
- **Harder:** Reading `week.html` and `record.html`, where Match Log rows carry emblems, outcome stamps, and (for
  Versus) podium and winner lines together.
- **Revisit:** Per-row `SlipMembers` lookups on `/record` to derive Co-Op `1P` vs `CO`; fine at current volumes, but it
  grows with graded slip count and could be batched.

## Alternatives considered

- **Richer inline badges only.** Rejected: it would leave Home, Create, and Live structurally identical across modes
  and keep mode competing with slate and week tags.
- **Full HUD layout divergence per mode.** Rejected: custom progress layouts and per-mode widgets add heavy template
  complexity and risk breaking phone-width density across three themes.
- **Reuse generic tokens (`--positive`, `--danger`, `--accent`) for mode colors.** Rejected: modes would read as
  win/loss/warning states. Each mode has its own semantic tokens, and redzone overrides them for dark contrast.
- **Persist Single-Player in SQLite.** Rejected as out of scope: `EffectiveDisplayMode` keeps deriving it from group
  and slip membership, so no schema or rule change was needed.
- **Toggle tile classes in JS.** Rejected: CSS `[aria-pressed="true"]` owns all active tile styling, so the click
  handler only sets the input value, `aria-pressed`, and `versusPanel.hidden`.
- **Extend `mode-emblem` with a log flag.** Rejected in favor of a sibling `mode-log-emblem` partial using
  `ModePresentation.LogCode` and `.ui-mode-emblem--log`, keeping each partial simple.

## Implementation notes

- `.ui-ticket-stub`'s base border rule appears later in `input.css` and overrode `.ui-mode-rail`'s left stripe. The fix
  is the explicit `.ui-ticket-stub.ui-mode-rail { border-left-width: 5px; }` rule.
- A group whose latest week has only graded slips counts as idle (`HasActiveSlip` false). Its card still shows the
  result summary, but no emblem.
- The solo Home hero gets its double steel-blue border from inline `--mode-solo*` styles over `.ui-card` rather than a
  dedicated component class.
- Spotlight night stubs use a fixed `w-24` right panel, so long Next step labels wrap inside it at phone width.
- `mode-emblem` is registered in `partialFiles` so tests can render it directly through `Renderer.RenderPartial`.
- `groupWeekSummary` now returns a `homeWeekState` struct rather than a bare label.
- Mode tile icon and flow colors use inline `var(--tile-color)` / `var(--tile-ink)` styles over `.ui-mode-tile`
  custom properties, matching the inline-style pattern in `group-list`.
- The mode tile click handler has source-assertion and server-rendered markup tests only; no browser-level JS test
  covers the toggle.

## Follow-ups

- Add a browser-level test that clicks the Co-Op / Versus mode tiles on `/slips/new` and asserts `aria-pressed`,
  `input.value`, and the Versus rules panel, plus a phone-width pass across all three themes.
- Batch the Co-Op member-count lookup on `/record` (currently one `SlipMembers` query per graded Co-Op slip) into a
  single query once history lists grow.
- Let `.ui-ticket-stub` notches adapt to their container (for example a notch-color custom property) so stubs can live
  inside `--surface` cards without showing the wrong notch color.

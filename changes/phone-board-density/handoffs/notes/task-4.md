## Done

- Rebuilt `pick-detail` sticky chrome with `top-12 sm:top-14`, a single-row header (icon back link, matchup, kickoff/venue, `Filters`/`Refresh`/`Research` compact triggers), compact market tabs, and an overlaid filter panel integrated into the header. Sticky chrome drops from `176px` to `95px` at `412px`.
- Kept the filter disclosure contract intact inside the header: `data-keep-open="detail-filters"` and `data-detail-filters` stay on the `<details>`, with the same team/group/sort controls and push URLs.
- Tightened `pick-slate` cards to `.ui-card-pad`, wrapped the matchup with `.ui-identity-wrap`, and replaced the stacked `<dl>` line rows with one compact inline Spread/Total/Moneyline strip plus compact grade/top-props row.
- Switched signal chips, window chips, slate refresh, and detail tabs/filter actions to `.ui-chip--compact` with expanded hit areas; updated `TestPickControlsMeetTheTouchTarget` and the market-strip assertion in `static_test.go`, and regenerated `web/static/app.css`.
- Verified in headless Chrome against the Sunday sandbox at `360 × 800`, `412 × 915`, and `448 × 997`: no document horizontal overflow, `44px` detail header row at `412`/`448` (`66px` wrapped at `360`), filter panel fits within the viewport, and pick-board/Research HTML budgets stay green.

## Deviations

- The design's `~120px` first-market-card target cannot be met from the viewport top as written. `pick.html` renders the slip title (`28px`, or `80px` on `/build` with the switcher) and the `44px` boost bar above `#pick-detail`, plus layout padding, so `#pick-detail` itself starts at `155px` at `412 × 915`. The pick-detail chrome is now `95px` (`176px` before), putting the first market card `103px` below the detail top and `258px` from the viewport top. Hitting a literal `128px` viewport offset requires hiding/collapsing the pick-page slip header and boost bar on phones, which is outside this task.
- The filter summary (`Market · Popular` / active filters) now lives at the top of the opened filter panel rather than in the collapsed trigger; the trigger stays a compact `Filters` chip with an active dot so the header row fits at phone width. `data-detail-filters-summary` remains inside the disclosure for state/tests.

## Open issues

- `pick-slate` cards with split lines still grow taller (`~193px` at `360`/`412`) because `split-line-badge` keeps its logo/chance markup; single-line cards are now `118–136px`. A follow-up could give slate split lines the same lean labeled text treatment.
- At `360px`, a four-character matchup like `CIN @ ATL` still wraps to three lines inside the single flex header row (`66px` tall). It does not overflow horizontally, but a later pass could shrink or icon-only the header actions below `sm` to keep the row at one line.
- The game shelf still mounts above the sticky header inside `#pick-detail` on the default `All` tab, so its height pushes the sticky header down before scrolling.

## Next-phase notes

- Core screen sweeps can reuse the compact chip, card-pad, identity-wrap, and overlaid disclosure patterns from this header; check `@layer components` ordering still holds.
- The future `phone-audit` should account for the pick-page title/boost bar and the featured shelf when measuring the first market card, or measure the offset from `#pick-detail` to the first `[data-section]`; a viewport-absolute `<= 128px` assertion will fail until the pick shell itself is compacted.
- Compact controls have a `32px` visual box with a `::after` hit area; audit touch targets by accounting for the `.ui-chip--compact::after` and `.ui-segmented > *::after` expansion rather than raw `getBoundingClientRect()` height.

## Commit

feat(pick): compact pick detail chrome and slate cards

Tapping into a game on a phone spent too much vertical chrome on a wrapped header, a separate filter row, and stacked game-card lines. The detail chrome and filter disclosure now share one compact bar and slate cards use the phone density primitives while preserving every hook and HTML budget.

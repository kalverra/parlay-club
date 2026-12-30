## Done

- Collapsed `pick-detail`'s `Team`, `Group`, `Sort`, and price-key controls into one `<details data-detail-filters data-keep-open="detail-filters">` bar whose summary shows the active filters (`Filters · Market · Popular`) and highlights when a non-default team, grouping, or sort is selected.
- Added `FiltersSummary` and `FiltersActive` to `PickDetailView`, computed in `detailFilterSummary`, without changing any link hrefs, `hx-get`, `hx-push-url`, or `hx-indicator` attributes.
- Split the `slip.html` creation form into three headed fieldsets (`data-slip-section="basics"`, `"mode"`, `"slate"`): Basics, Mode & rules, and Slate & members, and moved the Create slip button onto `.ui-btn ui-btn--primary`.
- Added tests asserting the collapsed filter bar, active summary/highlight, preserved links, and the three slip-creation sections (including the solo-group layout).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The filter disclosure relies on `data-keep-open="detail-filters"` so the existing pick-detail open-state preservation reopens it across swaps; keep that key unique from section keys.
- `detailFilterSummary` treats `tf=""`, `group=category`, and `sort=popular` as defaults; update those defaults there if the board defaults change.
- The slip form's inner one-off and recurring fieldsets are nested inside the `Slate & members` fieldset; keep `data-slip-mode-panel` and `data-slip-versus-panel` hooks if the layout changes.

## Commit

feat(ui): declutter pick filters and slip form

Pick detail crammed team, group, sort, and price-key controls onto the main canvas, and the slip creator stacked every field without grouping. Folding the secondary filters into a summary disclosure and chunking the creation form into Basics, Mode & rules, and Slate & members keeps each phone screen focused.

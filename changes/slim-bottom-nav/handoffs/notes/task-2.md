# Task 2 note

## Done

- Rendered the top-bar `data-group-switcher` for `1+` groups in `web/templates/layout.html`; single-group users now get a popover with their active group linking straight to `/groups/{id}/week`, an `Active` badge, and a `Manage groups` link to `/groups`.
- Kept the multi-group switcher's `POST /groups/switch` form list unchanged.
- Replaced `TestLayoutHidesGroupSwitcherForOneGroup` with `TestLayoutShowsGroupSwitcherForOneGroup`, locking in the switcher markup, `/groups` link, and absence of a switch form for a lone group.

## Deviations

- The tighter phone header paddings/gap (`gap-1.5 px-2.5 sm:gap-2 sm:px-3`) and `ml-auto` right-side wrapper with no empty `flex-1` spacer were already present in the base branch; `TestLayoutHeaderUniversalSearchFitsPhoneWidth` already guards them. No header spacing code needed changing.
- For single-group users the popover renders a direct Week link instead of the switch form, since there is no other group to switch to.

## Open issues

- Phase 2 still needs to relocate Pick-Em/Record Book destinations, set `TabWeek` on `/pickem` and back links on `/pickem` and `/record`, add `GET /groups/{id}/record`, and update living docs.

## Next-phase notes

- `data-group-switcher` now renders on every page that has at least one group option; public share pages still omit it because they pass no groups.
- The single-group test name changed, so any references to `TestLayoutHidesGroupSwitcherForOneGroup` are gone.

## Commit

feat(nav): show group switcher for solo groups

Single-group users had no header path to group management once the Groups tab left the bottom bar. The header now always offers the group switcher popover with a direct Week link and Manage groups.

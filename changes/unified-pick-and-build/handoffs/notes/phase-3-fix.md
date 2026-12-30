## Done

- Added `risk` to `pickState` (omitted from URLs at Balanced), read it as a typed `board.RiskMode` in `pickPageData`, `pickSlateData`, `pickDetailFeaturedShelf`, and the shelf handler, and removed the hard-coded `RiskBalanced` mounts and `ParseRiskMode` string round-trips.
- Made shelf swaps return an out-of-band `#pick-state` so a chosen Finish style survives `+ Add` and keeps the shelf controls in sync.
- Collapsed the duplicate `from=board` + `shelf=1` branch in `addLeg`; shelf forms now post `from=pick`.
- Extracted `featured-leg-inputs` for the Quick Pick, Finish, and Stack batch forms, and restored the Finish style chips to tracked `<button>` controls using `data-track="highlight-risk"`, `data-risk-mode`, and `aria-pressed`.
- Removed unread shelf view fields and the duplicate `data-shelf-kind` attribute, updated the affected tests, and added a regression check for risk persistence.

## Deviations

None.

## Open issues

- Risk chip swaps update the clicked shelf and `#pick-state` out of band; the hidden duplicate Week shelf copy refreshes on the next full `#pick-body` swap.

## Next-phase notes

- `pickState.RiskMode` now carries the Finish style in URLs, hidden fields, and HTMX requests; `state.riskMode()` defaults zero values to Balanced.
- Shelf add forms use `from=pick`; `shelf=1` is retired.
- The `/slips/{id}/pick/shelf` partial now includes an out-of-band `#pick-state` element when rendered by the shelf handler; do not wrap its response in another out-of-band swap.

## Commit

fix(pick): keep featured shelf style across adds

The Finish card style and shelf add forms carried conflicting risk state, so a chosen style reverted to Balanced and shelf copies drifted. Risk now lives in `pickState`, shelf swaps refresh `#pick-state` out of band, and the duplicate shelf form markup and handler branch are removed.

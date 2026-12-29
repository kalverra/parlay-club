# Phase 1 fix

## Done

- Read-only pick boards no longer apply per-leg Versus eligibility marks, filter rows under `eligible=1`, or offer the Hit % sort when the slip is not editable; added a locked per-leg Versus board/detail test.
- Removed the `market_type` fallback from `pickSwap`; the swap sheet now reads only `market`.
- Deleted the unused `TrayLegView.RawOdds` field and its assignment.
- Deleted the duplicated `expectedEdge` assertion block in `internal/research/pricing_test.go`.

## Deviations

None.

## Open issues

- Non-editable (locked or graded) pick boards still load rows without signals, so `Report.Hit` is empty there and no chance pills render. Phase 2's price-chance conversion must resolve a chance for those read-only board rows from the analyzer if every visible price needs one.

## Next-phase notes

- `pickSwap` only accepts `market` now; `SwapURL` already emits it.
- `TrayLegView` no longer carries a raw odds integer; use the resolved Hit chance for display work.
- Versus eligibility marks, the eligible filter, and the Hit % sort chip are gated on `slip.Status.IsEditable()`.

## Commit

fix(pick): guard Versus rules on locked boards

Locked pick boards no longer mark every line outside Versus rules, drop rows under the eligible filter, or offer the Hit % sort. Also remove the unused swap query alias, the dead tray odds field, and the duplicate pricing assertion.

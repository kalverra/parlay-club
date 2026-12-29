## Done

- Added the 7 boost goal query fields (`bb`, `bp`, `bt`, `bl`, `bo`, `blo`, `bg`) with validation/clamping, `WithBoost`, and `NonBoostHiddenFields` in `internal/web/pick_state.go` so boost state round-trips through URLs, `#pick-state`, and pick board actions while staying omitted on normal URLs.
- Added `PickBoostBarView` and `buildPickBoostBar` in `internal/web/pick_boost.go`, registered the `pick-boost-bar` partial in `internal/web/render.go`, wired `Boost`, `boost_open=1`, and OOB `boost_sync=1` updates in `internal/web/pick.go`, and rendered the collapsible 3-tap Boost Goal bar (presets `DK 25% SGP+`, `FD 30% 3+ Leg`, `50% SGP`, `Clear`, and custom controls) on `web/templates/pick.html` and `web/templates/partials.html`.
- Added the solo `+ Use a profit boost` shortcut linking to `/slips/draft?week={id}&boost_open=1` on `web/templates/week.html` (`internal/web/home.go`) and forwarded `boost_open=1` in `startDraftSlip` (`internal/web/slips.go`).
- Registered `boost-goal-toggle`, `boost-goal-preset`, `boost-goal-clear`, and `boost-goal-apply` in `internal/web/engagement.go`.
- Added boost round-trip/validation tests in `internal/web/pick_state_internal_test.go` and handler tests in `internal/web/pick_boost_test.go`, and scoped `TestPickBoardWiresHTMXIndicators` in `internal/web/pick_test.go` to `#pick-slate` so it checks the search form rather than the Boost Goal bar above `#pick-body`. Verified with `good-vibes verify lint` (0 issues) and `good-vibes verify test` (PASS).

## Deviations

- Placed `PickBoostBarView` and its builders in a new `internal/web/pick_boost.go` file instead of appending to `internal/web/pick.go`.
- Added a one-shot `boost_sync=1` query param on preset, clear, and apply requests so `#pick-boost-bar` swaps out-of-band without disturbing normal search/filter swaps or polluting `Hx-Push-Url`.
- Added `SelectedBook` and `SelectedType` string fields to `PickBoostBarView` so `html/template` compares strings cleanly against `board.BoostType`.

## Open issues

None.

## Next-phase notes

- Task 4 can read `state.Boost` directly in `internal/web/pick.go` (`dockFrom`, tray, and highlights) and pass `boost_sync` / OOB dock updates as needed when a Boost Goal is applied or cleared.
- Remember that `html/template` escapes `+` as `&#43;` in HTML text when writing web assertions.

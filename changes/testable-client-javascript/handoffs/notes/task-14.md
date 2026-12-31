# Task 14: Move pick state, the dock, and stake preview

## Done

- Moved scroll and pick-detail open-state preservation into `web/client/features/scroll-state.ts`, optimistic picks into `web/client/features/optimistic-picks.ts`, interaction feedback into `web/client/features/feedback.ts`, dock reserve/pulse into `web/client/features/dock.ts`, and stake preview into `web/client/features/stake-preview.ts`, with `core/pulse.ts` holding the shared confirmation pulse.
- Removed the moved code and initialization hooks from `web/client/legacy.ts`; `main.ts` now initializes the five new modules after `initLegacy()` and passes `legacy.syncTrayBankroll` into `initStakePreview` until bankroll previews move in Phase 9.
- Added unit tests for scroll snapshot/restore and detail open-state restore, optimistic pick state and revert, dock reserve and `ResizeObserver` wiring, dock pulse, confirmation/pending feedback, and stake dollar formatting and restoration. Typecheck plus unit tests run in about 1.2 seconds.
- Added four browser behavior tests: scroll and open-state across pick swaps, optimistic pick and rejection revert, dock pulse on add, and stake chip sync between dock and tray, then deleted the five Phase 6 source-string Go tests and marked their rows retired in `changes/testable-client-javascript/source-test-map.md`.
- Verified the full behavior suite (23 tests) and `mise run phone-audit` pass, along with client typecheck, lint, format, build, and `go test -short ./internal/web/ ./web/`.

## Deviations

- `core/pulse.ts` holds `triggerConfirmPulse` and `confirmPulseElements` because both `feedback.ts` and `dock.ts` need the shared pulse behavior.
- `initStakePreview` takes the legacy `syncTrayBankroll` callback as an optional hook instead of importing `legacy.ts`; Phase 9 replaces that hook when bankroll previews move to `features/bankroll.ts` and `initLegacy` can return to `void`.
- The shared morning slip already has its full two legs, so the optimistic and dock-pulse behavior tests use the solo draft slip's pick board with an explicit `?game=` query (`openDraftPick`) to get pickable cells; the scroll test uses the tall draft slate page for window scroll and the draft pick detail for disclosure open-state.

## Open issues

None. Phase 6 client source tests are fully retired.

## Next-phase notes

- The five new feature inits sit after `initLegacy()` in `main.ts`, matching the existing live modules; keep that ordering until `legacy.ts` is removed.
- `openDraftPick(cdp, { game })` in `scripts/client-behavior.test.mjs` opens the solo draft pick board; use it for pick-cell flows because the shared current slip sits at its leg limit.
- `restoreTrayPayoutStake` and `applyPreviewStake` take an optional bankroll sync callback; Phase 9 should move `syncTrayBankroll` into the bankroll module and drop the `LegacyHooks` return from `initLegacy`.

## Commit

feat(client): move pick state and stake preview

The pick state, feedback, dock, and stake preview concerns now have typed modules and executable unit and browser coverage. Moving them out of the legacy script retires their Go source-string tests without losing behavior coverage.

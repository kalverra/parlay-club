## Done

- Updated `docs/concepts/slips.md` to replace per-member lock-in (`lock_in`, `locked_at`, `ErrLockedIn`) with the slip-level `finalize` / `reopen` / `placed` lifecycle, `StepFinalize`, `slip_changed_after_placed` notifications, and zero-typing `My wager` prefill with boost preset chips and auto-placed tracking.
- Updated `docs/concepts/export.md` to document finalize-time link enrichment, the `Placed N of M` bar with member status pills and the 1-tap `I placed it` / `Placed ✓` toggle (`POST /slips/{id}/placed`), and live refreshes from wager saves.
- Updated `docs/reference/routes.md` to replace `POST /slips/{id}/lock` and `POST /slips/{id}/unlock` with `POST /slips/{id}/finalize`, `POST /slips/{id}/reopen`, and `POST /slips/{id}/placed`, document `PUT /slips/{id}/wagers/me` prefill/auto-placed/`Hx-Trigger: slip-updated` behavior, and remove `ErrLockedIn`.
- Verified with `good-vibes docs lint` (0 errors; exit code 0).

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- Phase 3 is complete.

## Commit

Update slip, export, and route docs for finalize flow

Keep the living documentation aligned with the slip-level finalize, reopen, placed tracking, and zero-typing wager prefill behavior introduced across Phases 1 through 3.

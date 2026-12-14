## Done

- Updated `docs/concepts/persistence.md` to document the 50-second `DefaultAcquireWait`, holder/expiry wait logging and `ErrLeaseHeld` details, 3-second `DefaultDrainPollInterval`, `K_REVISION`-based holder IDs, and the `APP_ENV != "prod"` GCS lease guard (`ALLOW_GCS_LEASE=1` override).
- Updated `docs/runbooks/deploy.md` to reflect the 3-second drain poll tick, 50-second startup acquire wait, and troubleshooting entries for non-prod GCS lease refusal and `K_REVISION` holder diagnostics.
- Verified with `good-vibes docs lint` (0 errors, no warnings on the edited docs).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

docs(lease): document rollout lease handoff and guards

Keep persistence and deploy documentation accurate after hardening writer lease handoff timings, revision-based holder identity, and the non-prod GCS lease guard.

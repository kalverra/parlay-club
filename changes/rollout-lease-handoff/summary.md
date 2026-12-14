---
slug: rollout-lease-handoff
run: 20261214-170335-rollout-lease-handoff
outcome: done
generated: 2026-12-14T17:13:57Z
---

# Run summary: rollout-lease-handoff

## Outcome

- Status: done
- Branch: rollout-lease-handoff
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 4
- Duration: 9m25s
- Cost: $—
- Fresh input tokens: 586288
- Cache read tokens: 2645742
- Cache write tokens: 0
- Output tokens: 46111

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-neon-medium | 1859263 | $— |
| gemini-4-hydrogen-medium | 1418878 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 6m4s | 64% |
| Gate checks | 2s | 0% |
| Review | 1m47s | 19% |
| Other | 1m32s | 16% |

## Phases

### Phase 1: Extend acquire wait, log active holder, and fast-poll drain

Tasks:

- [x] Update `internal/lease/lease.go` to set `DefaultAcquireWait = 50 * time.Second`, add `DefaultDrainPollInterval = 3 * time.Second`, wrap `ErrLeaseHeld` with the last observed holder and expiry plus an optional `Manager.OnWait` callback, and poll `ConsumeDrain` on a dedicated `drainPollInterval` ticker in `Watcher.Run` (with `SetDrainPollInterval` for tests). Add unit tests in `internal/lease/lease_test.go` covering holder-annotated `ErrLeaseHeld`, `OnWait` callbacks, and fast drain detection independent of renewal interval.

Phase totals: 1 checkpoints, 1m50s, $—, 547502 input / 10113 output / 444051 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Update `internal/lease/lease.go` to set `DefaultAcquireWait = 50 * time.Second`, add…

- Raised `DefaultAcquireWait` to `50s` and added `DefaultDrainPollInterval` (`3s`) in `internal/lease/lease.go`.
- Updated `Manager.Acquire` to track the last observed active holder, invoke `Manager.OnWait` once per holder change, and wrap `ErrLeaseHeld` with `holder` and `expires_at` on timeout.
- Decoupled drain polling in `Watcher.Run` onto a dedicated `drainPollInterval` ticker with `Watcher.SetDrainPollInterval` for fast tests.
- Added unit tests in `internal/lease/lease_test.go` for holder-annotated `ErrLeaseHeld`, `OnWait` deduplication across renewals and holder changes, and fast drain detection independent of `renewInterval`.

### Phase 2: Revision-aware holder IDs, non-prod lease guard, and docs

Tasks:

- [x] Update `cmd/server/main.go` so `newHolderID()` prefers `K_REVISION` over `os.Hostname()`, `runLeaseAcquire` logs waiting holder details via `mgr.OnWait`, and `newLeaseManager` rejects `gs://` replicas when `APP_ENV != "prod"` unless `ALLOW_GCS_LEASE=1`. Add unit tests in `cmd/server/main_test.go`.
- [x] Update `docs/concepts/persistence.md` and `docs/runbooks/deploy.md` to reflect the 50-second acquire wait, 3-second drain poll interval, revision-based holder IDs, and prod-only GCS lease guard.

Phase totals: 3 checkpoints, 6m33s, $—, 2500100 input / 31709 output / 2082493 cache read / 0 cache write tokens

Checkpoints: task-2, task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Update `cmd/server/main.go` so `newHolderID()` prefers `K_REVISION` over…

- Updated `newHolderID()` in `cmd/server/main.go` to prefer `K_REVISION` over `os.Hostname()`, falling back to `"unknown"` if both are empty.
- Added `newLeaseWaitLogger(w io.Writer)` and wired `mgr.OnWait` in `runLeaseAcquire()` to log the active holder and expiry to stderr when waiting on a held lease.
- Added an `APP_ENV != "prod"` guard in `newLeaseManager()` that rejects `gs://` replicas unless `ALLOW_GCS_LEASE=1` is set.
- Added unit tests in `cmd/server/main_test.go` (`TestNewHolderID`, `TestNewLeaseManagerEnvGuard`, and `TestNewLeaseWaitLogger`).

### Task 3: Update `docs/concepts/persistence.md` and `docs/runbooks/deploy.md` to reflect the…

- Updated `docs/concepts/persistence.md` to document the 50-second `DefaultAcquireWait`, holder/expiry wait logging and `ErrLeaseHeld` details, 3-second `DefaultDrainPollInterval`, `K_REVISION`-based holder IDs, and the `APP_ENV != "prod"` GCS lease guard (`ALLOW_GCS_LEASE=1` override).
- Updated `docs/runbooks/deploy.md` to reflect the 3-second drain poll tick, 50-second startup acquire wait, and troubleshooting entries for non-prod GCS lease refusal and `K_REVISION` holder diagnostics.
- Verified with `good-vibes docs lint` (0 errors, no warnings on the edited docs).

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

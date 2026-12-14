# Design: Harden writer lease handoff and identity during Cloud Run rollouts

## Key decisions

- **Approach:** Increase `lease.DefaultAcquireWait` from `12s` to `50s` (above `DefaultTTL = 45s`) and wrap
  `ErrLeaseHeld` with the current holder and expiry plus optional wait logging in `Manager.Acquire`; poll `drain.req` on
  a dedicated `DefaultDrainPollInterval = 3s` ticker in `Watcher.Run` instead of waiting for the 15s renewal tick;
  prefer `K_REVISION` over `os.Hostname()` in `newHolderID()`; and refuse `gs://` lease acquisition when
  `APP_ENV != "prod"` unless `ALLOW_GCS_LEASE=1` is set.
- **Touches:** `internal/lease/lease.go` (+ tests), `cmd/server/main.go` (+ tests), `docs/concepts/persistence.md`, and
  `docs/runbooks/deploy.md`. Single-instance `maxScale: 1`, Litestream config, `deploy/drain.sh`, and SSE stream
  deadlines stay unchanged.
- **Done when:** A booting revision waits up to 50s for a draining or expiring predecessor (logging the current holder),
  an active revision detects `drain.req` within ~3s instead of 15s, production holder IDs display the Cloud Run revision
  name instead of `localhost`, and a non-prod run pointed at a `gs://` replica URL refuses to acquire the production
  lease unless `ALLOW_GCS_LEASE=1` is explicitly set.

## Context

Cloud Run deploys use a GCS object lock (`<replica>/writer.lock`) acquired by `deploy/entrypoint.sh` via
`/app/server -lease-acquire` before `litestream restore`, renewed every `DefaultRenewInterval` (`15s`) by
`lease.Watcher` (`internal/lease/lease.go`) with `DefaultTTL` (`45s`), and deleted by `/app/server -lease-release` after
Litestream exits.

`deploy/drain.sh` scales the service to `0`, writes `<replica>/drain.req`, and waits for `writer.lock` to disappear on
two consecutive reads. `Watcher.Run` consumes `drain.req` and cancels the server context, which triggers
`stream.Shutdown` (closing open SSE streams) and graceful HTTP/Litestream exit.

Four timing and identity gaps remain:

1. `DefaultAcquireWait` is `12s` (`cmd/server/main.go` gives `runLeaseAcquire` `DefaultAcquireWait + 10s`), which is
   shorter than both `DefaultRenewInterval` (`15s`) and `DefaultTTL` (`45s`).
2. `Watcher.Run` only calls `ConsumeDrain` inside the `15s` `renewInterval` ticker case.
3. `newHolderID()` (`cmd/server/main.go:1270`) uses `os.Hostname()`, which is `"localhost"` on Cloud Run Gen2, and
   `Manager.Acquire` returns bare `ErrLeaseHeld` without naming who holds the lock.
4. `newLeaseManager()` enables GCS lease operations whenever `LITESTREAM_REPLICA_URL` or `LITESTREAM_BUCKET` resolves to
   `gs://`, with no `APP_ENV` guard against accidental local/staging runs.

## Approach

### 1. Bounded startup acquire wait and holder diagnostics (`internal/lease`)

```mermaid
sequenceDiagram
  participant Old as Old Revision (Watcher)
  participant GCS as GCS (writer.lock / drain.req)
  participant New as New Revision (-lease-acquire)

  Note over Old,GCS: drain.sh writes drain.req
  loop every 3s (DefaultDrainPollInterval)
    Old->>GCS: ConsumeDrain()
  end
  GCS-->>Old: drain.req found & deleted
  Old->>Old: cancel() -> close SSE -> Litestream flush
  Old->>GCS: Release(writer.lock)

  loop up to 50s (DefaultAcquireWait, every 2s)
    New->>GCS: Read(writer.lock)
    alt still held
      New->>New: log waiting on holder + expires_at
    else absent or expired
      New->>GCS: Write(writer.lock, ifGenMatch)
      GCS-->>New: acquired (newGen)
    end
  end
```

- Raise `DefaultAcquireWait` from `12 * time.Second` to `50 * time.Second` (covers a full 45s TTL plus 5s margin;
  `runLeaseAcquire` already sets its context timeout to `DefaultAcquireWait + 10*time.Second`, giving 60s).
- Add `DefaultDrainPollInterval = 3 * time.Second`.
- In `Manager.Acquire`, track the last observed `Record` (`holder`, `expires_at`). On timeout, return
  `fmt.Errorf("%w (holder=%s expires_at=%s)", ErrLeaseHeld, last.Holder, last.ExpiresAt.UTC().Format(time.RFC3339))` so
  `errors.Is(err, ErrLeaseHeld)` keeps working while logs show the active holder. Add an optional `OnWait func(Record)`
  field on `Manager` so `runLeaseAcquire` can log when it begins waiting on another holder (once per holder change to
  avoid log spam).
- In `Watcher`, add `drainPollInterval time.Duration` (defaulting to `DefaultDrainPollInterval`, configurable via
  `SetDrainPollInterval(d time.Duration)` for fast tests). In `Watcher.Run`, run a second `time.NewTicker` for
  `drainPollInterval` whenever `onDrain != nil` (or read `onDrain` on each drain tick), decoupling drain detection from
  the 15-second lease renewal tick.

### 2. Revision-aware holder ID and non-prod GCS lease guard (`cmd/server/main.go`)

- Update `newHolderID()` to check `strings.TrimSpace(os.Getenv("K_REVISION"))` first; if empty, fall back to
  `os.Hostname()` (and `"unknown"` if empty). Format remains `<prefix>-<pid>-<6-byte-hex>`, e.g.
  `parlay-club-00042-abc-10-1b29c7be98a3`.
- In `newLeaseManager`, after resolving `replicaURL` to a `gs://` URL, check `APP_ENV`: if
  `strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))) != "prod"` and
  `strings.TrimSpace(os.Getenv("ALLOW_GCS_LEASE")) != "1"`, return an error refusing to acquire a production GCS writer
  lease from a non-prod environment.
- Wire `mgr.OnWait` in `runLeaseAcquire` to print a concise stderr notice (`lease held by <holder> until <ts>; waiting`)
  when the observed holder changes.

### 3. Rejected alternatives

- **Having `-lease-acquire` write `drain.req` itself:** Rejected because a misconfigured or canary container starting
  unexpectedly could evict a healthy serving revision. Keeping `drain.req` exclusively in `deploy/drain.sh` preserves
  explicit operator/CI control.
- **Shortening `liveDeadline` (15m SSE lifetime):** Rejected because `drain.req` already closes SSE streams within ~3s
  during deploys, and shortening live SSE lifetimes increases unnecessary client reconnects on game day.

## Verification

- `go test ./internal/lease/... ./cmd/server/...` and `golangci-lint run`.
- Fast drain polling: configure `Watcher` with `renewInterval = 500ms` and `drainPollInterval = 20ms`; trigger drain and
  verify `onDrain` fires well before the renewal tick.
- Acquire wait and holder reporting: stub `Store` with an active holder that releases after two polls -> verify
  `Acquire` succeeds and invokes `OnWait` once; stub an unexpired holder past `waitTimeout` -> verify
  `errors.Is(err, ErrLeaseHeld)` is true and `err.Error()` contains the holder ID and expiry.
- Holder ID & non-prod guard: test `newHolderID()` with and without `K_REVISION`; test `newLeaseManager` rejects `gs://`
  when `APP_ENV=dev` (without `ALLOW_GCS_LEASE=1`), allows it when `APP_ENV=prod`, and allows it when
  `ALLOW_GCS_LEASE=1`.
- Post-deploy verification: trigger a deploy while an SSE stream is open on a slip page, confirm `drain.sh` completes in
  under ~10s, and confirm startup logs show the revision-prefixed holder ID with zero `exit(1)` retries.

## Risks

- **Higher GCS Class B reads from 3s drain polling:** One `GET` per 3 seconds while an instance is active is
  ~1,200 requests/hour (~$0.0005/hr, well inside GCS free tier of 50,000 Class B ops/month for typical Sunday-only
  active hours, and zero when scaled to zero).
- **Startup probe timeout vs. 50s acquire wait:** Cloud Run's default TCP startup probe allows up to 240s, so a 50s
  acquire wait fits comfortably inside the startup budget without triggering premature container kills.
- **Accidental breakage of `deploy/entrypoint.sh` when `APP_ENV` is unset:** `deploy/deploy.sh` always passes
  `APP_ENV=prod` to Cloud Run; local dev does not set `LITESTREAM_REPLICA_URL=gs://...`. Document `ALLOW_GCS_LEASE=1`
  for manual recovery scripts that intentionally test against GCS.

## TODO

### Phase 1: Extend acquire wait, log active holder, and fast-poll drain

Complexity: medium (coordinates retry loop, error wrapping, and dual-ticker watcher lifecycle in `internal/lease`)

Risk: high (lease acquisition, renewal, and drain signaling directly guard SQLite split-brain safety and live rollout
availability)

- [x] Update `internal/lease/lease.go` to set `DefaultAcquireWait = 50 * time.Second`, add
      `DefaultDrainPollInterval = 3 * time.Second`, wrap `ErrLeaseHeld` with the last observed holder and expiry plus an
      optional `Manager.OnWait` callback, and poll `ConsumeDrain` on a dedicated `drainPollInterval` ticker in
      `Watcher.Run` (with `SetDrainPollInterval` for tests). Add unit tests in `internal/lease/lease_test.go` covering
      holder-annotated `ErrLeaseHeld`, `OnWait` callbacks, and fast drain detection independent of renewal interval.

### Phase 2: Revision-aware holder IDs, non-prod lease guard, and docs

Complexity: low (localized env checks in `cmd/server/main.go` and doc updates)

Risk: medium (misconfigured `APP_ENV` check could block legitimate prod boots if not tested carefully; unit tests verify
prod, non-prod, and `ALLOW_GCS_LEASE=1` paths)

- [x] Update `cmd/server/main.go` so `newHolderID()` prefers `K_REVISION` over `os.Hostname()`, `runLeaseAcquire` logs
  waiting holder details via `mgr.OnWait`, and `newLeaseManager` rejects `gs://` replicas when `APP_ENV != "prod"`
  unless `ALLOW_GCS_LEASE=1`. Add unit tests in `cmd/server/main_test.go`.
- [x] Update `docs/concepts/persistence.md` and `docs/runbooks/deploy.md` to reflect the 50-second acquire wait,
  3-second drain poll interval, revision-based holder IDs, and prod-only GCS lease guard.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium

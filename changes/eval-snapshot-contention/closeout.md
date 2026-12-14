# Close-out

## Overview

```mermaid
flowchart LR
  KICK["Page-load refresh kick"] -->|"async + coalesced (evalRunning)"| TRIG["triggerEvalSnapshot"]
  TRIG -->|"only when final games, boxscores, or aliases change"| REPLAY["LoadMarketSlate (15ms game pace + ctx checks)"]
  REPLAY -->|"1 row"| SNAP["UpsertEvalSnapshot"]
  USER["User Pick Requests"] -->|"unblocked"| DB[("SQLite Read Pool")]
```

## Consequences

- **Easier:** Live HTTP and pick requests stay responsive during Sunday morning traffic because no-op nflverse syncs no longer invalidate the snapshot, and real rebuilds run asynchronously with per-game pacing.
- **Easier:** Shutdown cancels and drains in-flight eval rebuilds cleanly through `stopCtx` and `WaitGroup` synchronization under `stopMu`.
- **Harder:** Real full-archive rebuilds take slightly longer in wall-clock time (~3 seconds extra across ~200 final games at 15 ms per game) and can pause on Cloud Run if all requests finish and CPU throttles mid-replay.
- **Revisit:** Revisit full-archive replay if the season archive grows large enough that paced rebuilds approach the 45-second `evalSnapshotTimeout`.

## Alternatives considered

- **Separate Cloud Run instance or scheduled job:** Rejected because SQLite and the SSE hub rely on a single-instance writer model.
- **Disable eval snapshot caching:** Rejected because it would move 26-second archive replay latency onto Market Eval page loads.
- **Per-game evaluated-leg cache table in SQLite:** Rejected because it adds schema migrations, invalidation complexity, and Litestream write volume for rebuilds that only happen when games settle or aliases change.
- **Stub `eval.SnapshotCache.loadSlate` in `refresh` tests:** Rejected during implementation because `loadSlate` is unexported in `package eval`; a package-internal `refreshEval` hook on `refresh.Service` was used instead.

## Implementation notes

- `TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate` needed updating alongside `EvalWatermark` because it previously asserted that any `nflverse:season:*` sync invalidated the snapshot even with no player-alias changes.
- `EvalWatermark` fingerprints `nflverse_player_aliases` by `COUNT(*)` and `MAX(espn_id || ':' || norm_name)`. A same-count swap that deletes one alias and inserts a lexicographically smaller one in a single sync would leave the watermark unchanged, though aliases are additive in practice.
- Changing the watermark format (`nflverse=` to `aliases=`) triggers one async rebuild on the first page load after deploy.
- On Cloud Run, CPU throttling after HTTP responses finish can pause an async eval rebuild until the next request or SSE ping wakes the instance.

## Follow-ups

None.

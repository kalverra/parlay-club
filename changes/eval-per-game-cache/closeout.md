# Close-out

## Overview

### Before

```mermaid
flowchart LR
  WM["Watermark changed<br/>(1 new final game)"] --> SC["SnapshotCache.RefreshIfStale"]
  SC --> REPLAY["LoadMarketSlate<br/>(replay all ~200+ final games, 43-56s CPU)"]
  REPLAY --> EVAL["EvaluateSlate"]
  EVAL --> SNAP["UpsertEvalSnapshot"]
```

### After

```mermaid
flowchart LR
  WM["Watermark changed<br/>(1 new final game)"] --> SC["SnapshotCache.RefreshIfStale"]
  SC --> LOAD["LoadMarketSlateCached"]
  LOAD --> META["Bulk-load EvalGameInputs +<br/>EvalGameCacheEntries"]
  META --> DIFF{"Version & fingerprint match?"}
  DIFF -->|"hit"| HIT["Decode gzipped game payload<br/>(no pace sleep)"]
  DIFF -->|"miss / corrupt"| REPLAY["evaluateFinalGame<br/>+ UpsertEvalGameCache<br/>+ pace sleep"]
  HIT --> ASSEMBLE["Assemble slate in week/game order<br/>+ assignSlateLegIDs (1..N)"]
  REPLAY --> ASSEMBLE
  ASSEMBLE --> EVAL["EvaluateSlate"]
  EVAL --> SNAP["UpsertEvalSnapshot"]
```

## Consequences

- **Easier:** Steady-state snapshot refreshes after one newly finalized game replay only that game instead of the entire season archive, staying well below single-vCPU saturation.
- **Easier:** Cold rebuilds after a deploy, `SnapshotVersion` bump, or alias update persist each game row immediately so an interrupted pass resumes instead of restarting from zero.
- **Easier:** Corrupt or undecodable cache rows self-heal automatically by treating the game as a miss and overwriting it.
- **Harder:** `cachedAnalyzerGame` must mirror any `json:"-"` map fields on `analyzer.Game` (currently `Sharp`, `SharpByLine`, and `Quotes`) as sorted slices. A new `json:"-"` field added to `analyzer.Game` without updating the cache DTO will drop silently unless parity tests catch it.
- **Harder:** `SnapshotVersion` bumps and alias changes invalidate all cached final games at once, triggering a one-time cold rebuild of single-row writes spaced by `GamePace`.
- **Revisit:** If `nflverse_player_aliases` updates become frequent enough to cause disruptive full rebuilds, scope the alias fingerprint to players present in each game instead of fingerprinting globally.
- **Revisit:** If retired game rows ever accumulate in `eval_game_cache`, add explicit pruning alongside primary-key overwrites.

## Alternatives considered

- **Raising the snapshot replay timeout:** Rejected because a longer timeout still burns 45–60+ seconds of single-vCPU time on every newly finalized game and grows linearly through the playoffs.
- **Writing cached games in a single batch at the end of a pass:** Rejected because a cold rebuild interrupted by a timeout or shutdown would lose all work and restart from zero.
- **Moving evals to a second Cloud Run instance or scheduled job:** Rejected to keep the single-instance SQLite writer model and stay within free-tier guardrails.
- **Keeping the prior `adr-eval-snapshot-contention` decision (no per-game cache):** Overturned because final games are written once and stored gzip-compressed, so write volume and Litestream cost stay small compared to repeatedly saturating the CPU.
- **Caching inside `LoadMarketSlate` directly:** Rejected in favor of a separate `LoadMarketSlateCached` loader sharing `evaluateFinalGame` and `assignSlateLegIDs`, leaving `LoadMarketSlate` pure read-only for `cmd/eval` and parity tests.

## Implementation notes

- `HomeScore` and `AwayScore` are `*int`, so `evalGameFingerprint` formats them as `"nil"` or decimal text instead of assuming non-nil integers.
- Sequential `Leg.ID` and `Report.LegID` assignment (`assignSlateLegIDs`) had to run at the end of both `LoadMarketSlate` and `LoadMarketSlateCached` so skipped Push/Void/Pending/NeedsGrading legs do not introduce ID gaps between the two loaders.
- `EvalGameInputs` formats `AliasFingerprint` as `<count>:<maxKey>` even when there are no final games, matching `EvalWatermark`.
- The design did not list the hardcoded schema version assertion in `internal/db/migrate_internal_test.go` (`TestMigration0002PreservesData`), which also had to bump from `38` to `39`.
- `docs/reference/sandbox-replay.md` was updated in the final fix pass so it lists `eval_game_cache` alongside `eval_snapshots` in `resetStatements` order.
- Dropped `omitempty` from `cachedGamePayload.Game` to satisfy `golangci-lint`'s `modernize` check.

## Follow-ups

- Verify production cold-rebuild time, single-game warm-refresh latency, and `eval_game_cache` on-disk size on the single-vCPU Cloud Run instance after deploy.

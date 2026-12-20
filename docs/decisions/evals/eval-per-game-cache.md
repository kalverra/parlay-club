---
id: adr-eval-per-game-cache
title: Cache evaluated games incrementally for market eval snapshots
type: decision
summary: Persist evaluated per-game results so market eval rebuilds only re-replay games whose boxscore, aliases, or snapshot version changed.
area: evals
touched:
    - internal/db
    - internal/db/migrations
    - internal/eval
    - internal/sandbox
related:
    - data-refresh
    - sandbox-replay
    - schema
closed: "2026-12-20"
builds_on:
    - adr-eval-snapshot-backoff
---

# Cache evaluated games incrementally for market eval snapshots

## Context

On December 14, 2026 (`adr-eval-snapshot-contention`), a full-archive eval snapshot rebuild took 26.5 seconds on our
single 1-vCPU Cloud Run instance and caused 11 aborted requests. That change explicitly noted to revisit full-archive
replay once paced rebuilds approached the 45-second timeout.

Five days later, on December 19, 2026, it crossed that line:

- Successful full-archive rebuilds reached 35.8s (`17:20Z`) and 43.3s (`01:09Z`).
- Five consecutive runs timed out between 46.2s and 56.1s (`00:59Z`–`01:04Z`), pegging the single vCPU to 72–85% CPU and
  causing another 11 HTTP 429 aborts.

The backoff and timeout proposal (`eval-snapshot-backoff`) stops the tight retry loop, but it does not shrink the work
itself. Every newly finalized game still forces the server to re-load, re-parse, and re-grade every final game's
archived roster, boxscore, and pre-kickoff odds from scratch. That cost grows linearly with the season and playoffs.

## Goals and non-goals

**Why now:** Full-archive replay already takes ~43 seconds in week 15 and grows with every final game. A single NFL
Sunday slate still costs nearly a minute of single-vCPU replay per refresh.

**Goals:**

- Persist each final game's evaluated market-eval output (compressed) once it is computed—including final games with
  zero pre-kickoff odds or zero settled legs, along with each game's coverage counts and pre-kickoff market/sharp
  context needed for synthetic parlay grading and ticket-hold checks—keyed by game identity, snapshot version, and every
  input that can change it (final scores, archived summary revision, and player aliases).
- On a watermark change, rebuild only the final games that are missing or stale, persisting each rebuilt game as it
  completes so a cold rebuild interrupted by a timeout or shutdown resumes from where it stopped instead of restarting
  from zero.
- Assemble the cached per-game results in deterministic order with freshly assigned sequential leg IDs so incremental
  assembly produces the exact same market-eval report as a full read-only replay.
- Fall back to rebuilding affected games cleanly when the snapshot version bumps, player aliases change, or a sandbox
  reset clears cached data.
- Keep steady-state rebuilds after one newly finalized game fast enough (a few seconds instead of 40+ seconds) to stay
  well below the Cloud Run CPU saturation point.

**Non-goals:**

- Failure backoff, save-timeout separation, and HTTP 429 alerting (handled in `eval-snapshot-backoff`).
- Moving evals to a second Cloud Run instance or scheduled job (single-instance SQLite stays as-is).
- Changing eval grading semantics, market-eval report contents, offline CLI full-replay behavior, or Record Book UI.

## Decision

Cache compressed evaluated results per final game in SQLite so normal snapshot refreshes only replay newly finalized or
updated games, persisting progress incrementally and aggregating the full report from cached per-game entries.

### Before

```mermaid
flowchart LR
  WM["Watermark changed<br/>(1 new final game)"] --> REPLAY["Replay ALL ~200+ final games<br/>(43-56s CPU)"]
  REPLAY --> AGG["Build market report"]
  AGG --> SNAP["Save snapshot"]
```

### After

```mermaid
flowchart LR
  WM["Watermark changed<br/>(1 new final game)"] --> DIFF["Compare final games<br/>against per-game cache"]
  DIFF -->|"only missing or changed"| REPLAY["Replay stale games only<br/>(1-2s CPU)"]
  DIFF -->|"unchanged final games"| HIT["Reuse cached per-game results"]
  REPLAY -->|"persist each game incrementally"| STORE["Write updated per-game rows"]
  STORE --> AGG["Assemble slate + build report"]
  HIT --> AGG
  AGG --> SNAP["Save snapshot"]
```

This beats simply raising the replay timeout further: a longer timeout still burns 45–60+ seconds of 1-vCPU time on
every newly finalized game and grows worse through the playoffs. Persisting each replayed game as it completes also
beats waiting to write at the end of a full pass, because a cold-cache rebuild after deploy or a version bump can make
forward progress even if interrupted by a timeout or shutdown. It also avoids adding a second Cloud Run instance or job,
preserving the single-instance SQLite writer model. Earlier, `adr-eval-snapshot-contention` rejected a per-game cache
because of schema and Litestream write cost, but final games are written once per game and stored compressed, so write
volume stays small compared to repeatedly saturating the CPU.

- **Complexity (`medium`):** Coordinates a new compressed SQLite per-game cache table, per-game invalidation
  fingerprints (final scores, summary revision, alias fingerprint, snapshot version), full pre-kickoff review context
  serialization, and deterministic slate assembly inside the existing eval loader and snapshot cache.
- **Risk (`medium`):** A bad per-game invalidation key, dropped pre-kickoff quote context, or colliding leg IDs could
  silently drift the aggregated market report or miss a boxscore/score correction, though parity tests can compare
  incremental assembly bit-for-bit against the pure full replay.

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

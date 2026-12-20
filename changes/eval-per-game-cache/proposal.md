---
slug: eval-per-game-cache
status: implementing
created: "2026-12-20"
summary: Persist evaluated per-game results so market eval rebuilds only re-replay games whose boxscore, aliases, or snapshot version changed.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-20T13:00:30Z"
depends_on:
    - eval-snapshot-backoff
area: evals
complexity: medium
risk: medium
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
